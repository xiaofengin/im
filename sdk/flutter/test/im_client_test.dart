import 'dart:async';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart' show Int64;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:im_flutter_sdk/im_flutter_sdk.dart';
import 'package:im_flutter_sdk/src/proto/im/message/v1/ops.pb.dart' as ops;

void main() {
  final binding = TestWidgetsFlutterBinding.ensureInitialized();
  const codec = ImSdkHostApi.pigeonChannelCodec;
  const prefix = 'dev.flutter.pigeon.im_flutter_sdk.ImSdkHostApi.';

  tearDown(() {
    final m = binding.defaultBinaryMessenger;
    for (final method in [
      'createConversation',
      'sendMessage',
      'getMessagesLocal',
    ]) {
      m.setMockMessageHandler('$prefix$method', null);
    }
  });

  test(
    'HostApi protobuf bytes roundtrip via Pigeon codec and typed decode',
    () async {
      final messenger = binding.defaultBinaryMessenger;
      messenger.setMockMessageHandler('${prefix}createConversation', (
        ByteData? msg,
      ) async {
        final args = codec.decodeMessage(msg!)! as List<Object?>;
        expect(args[0], 'bob');
        final conv = Conversation(
          cid: 's:alice:bob',
          type: ConvType.CONV_TYPE_SINGLE,
          peerUid: 'bob',
        );
        return codec.encodeMessage(<Object?>[conv.writeToBuffer()]);
      });
      messenger.setMockMessageHandler('${prefix}sendMessage', (
        ByteData? msg,
      ) async {
        final args = codec.decodeMessage(msg!)! as List<Object?>;
        expect(args[0], 's:alice:bob');
        expect(args[1], 1);
        final text = TextContent.fromBuffer(args[2]! as Uint8List);
        expect(text.text, '你好 Flutter');
        final ack = ops.SendMsgResp(
          cid: 's:alice:bob',
          seq: Int64(42),
          msgId: Int64(900000000000001),
          clientMsgId: args[3] as String? ?? 'cm1',
        );
        return codec.encodeMessage(<Object?>[ack.writeToBuffer()]);
      });
      messenger.setMockMessageHandler('${prefix}getMessagesLocal', (
        ByteData? msg,
      ) async {
        final m = Message(
          cid: 's:alice:bob',
          seq: Int64(42),
          senderUid: 'alice',
          content: TextContent(text: 'history').writeToBuffer(),
        );
        final resp = GetMessagesResp(
          messages: [m],
          hasMore: true,
          startSeq: Int64(1),
        );
        return codec.encodeMessage(<Object?>[resp.writeToBuffer()]);
      });

      final client = ImSdkClient(
        hostApi: ImSdkHostApi(binaryMessenger: messenger),
        binaryMessenger: messenger,
      );
      final conv = await client.createConversation('bob');
      expect(conv.cid, 's:alice:bob');
      expect(conv.peerUid, 'bob');

      final ack = await client.sendText(
        's:alice:bob',
        '你好 Flutter',
        clientMsgId: 'cm-test',
      );
      expect(ack.seq, Int64(42));
      expect(ack.msgId, Int64(900000000000001));
      expect(ack.clientMsgId, 'cm-test');

      final page = await client.getMessagesLocal('s:alice:bob');
      expect(page.messages.length, 1);
      expect(
        TextContent.fromBuffer(page.messages.first.content).text,
        'history',
      );
      expect(page.hasMore, isTrue);
      client.dispose();
    },
  );

  test(
    'HostApi business error envelope maps to PlatformException code',
    () async {
      binding.defaultBinaryMessenger.setMockMessageHandler(
        '${prefix}createConversation',
        (ByteData? msg) async {
          return codec.encodeMessage(<Object?>['30001', '会话不存在，请先创建会话', null]);
        },
      );
      final client = ImSdkClient(
        hostApi: ImSdkHostApi(binaryMessenger: binding.defaultBinaryMessenger),
        binaryMessenger: binding.defaultBinaryMessenger,
      );
      try {
        await client.createConversation('ghost');
        fail('expected PlatformException');
      } on PlatformException catch (e) {
        expect(e.code, '30001');
        expect(e.message, contains('会话不存在'));
      } finally {
        client.dispose();
      }
    },
  );

  test(
    'Incoming native events are decoded into Stream via generated protobuf',
    () async {
      final client = ImSdkClient(
        hostApi: ImSdkHostApi(binaryMessenger: binding.defaultBinaryMessenger),
        binaryMessenger: binding.defaultBinaryMessenger,
      );

      final eventsFuture = client.events.first;
      final ev = Event(
        type: EventType.EVENT_MESSAGE_NEW,
        cid: 'g:777',
        channelSeq: Int64(9),
        messageNew: Message(
          cid: 'g:777',
          seq: Int64(9),
          content: TextContent(text: 'stream push').writeToBuffer(),
        ),
      );
      final evPayload = codec.encodeMessage(<Object?>[
        'EVENT_MESSAGE_NEW',
        ev.writeToBuffer(),
      ]);
      await binding.defaultBinaryMessenger.handlePlatformMessage(
        'dev.flutter.pigeon.im_flutter_sdk.ImSdkFlutterApi.onEvent',
        evPayload,
        (_) {},
      );
      final received = await eventsFuture.timeout(const Duration(seconds: 3));
      expect(received.cid, 'g:777');
      expect(received.channelSeq, Int64(9));
      expect(received.type, EventType.EVENT_MESSAGE_NEW);
      expect(received.messageNew.content, isNotEmpty);

      final stateFuture = client.connectionStates.first;
      final statePayload = codec.encodeMessage(<Object?>[
        ImConnectionStateData(state: 3, reason: 0),
      ]);
      await binding.defaultBinaryMessenger.handlePlatformMessage(
        'dev.flutter.pigeon.im_flutter_sdk.ImSdkFlutterApi.onConnectionState',
        statePayload,
        (_) {},
      );
      final state = await stateFuture.timeout(const Duration(seconds: 3));
      expect(state.state, 3);
      client.dispose();
    },
  );
}
