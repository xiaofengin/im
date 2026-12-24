import 'dart:async';

import 'package:flutter/services.dart';

import 'im_api.g.dart';
import 'proto/im/channel/v1/channel.pb.dart' as channelpb;
import 'proto/im/event/v1/event.pb.dart' as eventpb;
import 'proto/im/frame/v1/auth.pb.dart' as authframepb;
import 'proto/im/message/v1/message.pb.dart' as msgpb;
import 'proto/im/message/v1/ops.pb.dart' as opspb;
import 'proto/im/sync/v1/sync.pb.dart' as syncpb;
import 'proto/im/user/v1/user.pb.dart' as userpb;

export 'im_api.g.dart' show ImConnectionStateData, ImSdkHostApi;

class ImUploadProgress {
  final String taskId;
  final int sentBytes;
  final int totalBytes;
  const ImUploadProgress(this.taskId, this.sentBytes, this.totalBytes);

  double get ratio => totalBytes <= 0 ? 0 : sentBytes / totalBytes;
}

/// Dart 侧高层客户端：Stream 事件流 + Future async 接口。
/// 跨通道传输 protobuf bytes，解码全部使用 `protoc-gen-dart` 生成的类。
class ImSdkClient implements ImSdkFlutterApi {
  ImSdkClient({ImSdkHostApi? hostApi, BinaryMessenger? binaryMessenger})
    : _host = hostApi ?? ImSdkHostApi(binaryMessenger: binaryMessenger),
      _messenger = binaryMessenger {
    ImSdkFlutterApi.setUp(this, binaryMessenger: binaryMessenger);
  }

  final ImSdkHostApi _host;
  final BinaryMessenger? _messenger;

  final StreamController<ImConnectionStateData> _stateCtrl =
      StreamController<ImConnectionStateData>.broadcast();
  final StreamController<eventpb.Event> _eventCtrl =
      StreamController<eventpb.Event>.broadcast();
  final StreamController<ImUploadProgress> _progressCtrl =
      StreamController<ImUploadProgress>.broadcast();

  Stream<ImConnectionStateData> get connectionStates => _stateCtrl.stream;
  Stream<eventpb.Event> get events => _eventCtrl.stream;
  Stream<ImUploadProgress> get uploadProgress => _progressCtrl.stream;

  @override
  void onConnectionState(ImConnectionStateData state) {
    if (!_stateCtrl.isClosed) _stateCtrl.add(state);
  }

  @override
  void onEvent(String eventType, Uint8List eventProtoBytes) {
    if (_eventCtrl.isClosed) return;
    try {
      _eventCtrl.add(eventpb.Event.fromBuffer(eventProtoBytes));
    } catch (e, st) {
      _eventCtrl.addError(e, st);
    }
  }

  @override
  void onUploadProgress(String taskId, int sentBytes, int totalBytes) {
    if (!_progressCtrl.isClosed) {
      _progressCtrl.add(ImUploadProgress(taskId, sentBytes, totalBytes));
    }
  }

  Future<void> configure(List<String> wsUrls, {String apiUrl = ''}) =>
      _host.configure(wsUrls, apiUrl);

  Future<authframepb.AuthResp?> login(String uid, String token) async {
    final b = await _host.login(uid, token);
    return b.isEmpty ? null : authframepb.AuthResp.fromBuffer(b);
  }

  Future<void> logout() => _host.logout();
  Future<void> setToken(String token) => _host.setToken(token);
  Future<void> setNetworkState(bool available, int networkType) =>
      _host.setNetworkState(available, networkType);
  Future<void> setAppState(bool foreground) => _host.setAppState(foreground);
  Future<int> getConnectionState() => _host.getConnectionState();

  Future<channelpb.Conversation> createConversation(String peerUid) async =>
      channelpb.Conversation.fromBuffer(
        await _host.createConversation(peerUid),
      );

  Future<syncpb.SyncConversationsResp> getConversations({
    int sinceTs = 0,
    String cursor = '',
    int limit = 200,
  }) async => syncpb.SyncConversationsResp.fromBuffer(
    await _host.getConversations(sinceTs, cursor, limit),
  );

  Future<void> setConversationPinned(String cid, bool pinned) =>
      _host.setConversationPinned(cid, pinned);
  Future<void> setConversationMuted(String cid, bool muted) =>
      _host.setConversationMuted(cid, muted);

  Future<syncpb.GetMessagesResp> getMessagesLocal(
    String cid, {
    int anchorSeq = 0,
    int direction = 1,
    int limit = 50,
  }) async => syncpb.GetMessagesResp.fromBuffer(
    await _host.getMessagesLocal(cid, anchorSeq, direction, limit),
  );

  Future<syncpb.GetMessagesResp> getMessagesRemote(
    String cid, {
    int anchorSeq = 0,
    int direction = 1,
    int limit = 50,
  }) async => syncpb.GetMessagesResp.fromBuffer(
    await _host.getMessagesRemote(cid, anchorSeq, direction, limit),
  );

  Future<opspb.SendMsgResp> sendMessage(
    String cid,
    int type,
    Uint8List content, {
    String clientMsgId = '',
  }) async => opspb.SendMsgResp.fromBuffer(
    await _host.sendMessage(cid, type, content, clientMsgId),
  );

  Future<opspb.SendMsgResp> sendText(
    String cid,
    String text, {
    String clientMsgId = '',
  }) async {
    final content = msgpb.TextContent(text: text).writeToBuffer();
    return sendMessage(cid, 1, content, clientMsgId: clientMsgId);
  }

  Future<opspb.EditMsgResp> editMessage(
    String cid,
    int seq,
    Uint8List content,
  ) async =>
      opspb.EditMsgResp.fromBuffer(await _host.editMessage(cid, seq, content));

  Future<opspb.RecallMsgResp> recallMessage(String cid, int seq) async =>
      opspb.RecallMsgResp.fromBuffer(await _host.recallMessage(cid, seq));

  Future<opspb.DeleteMsgResp> deleteMessage(
    String cid,
    List<int> seqs, {
    bool forAll = false,
  }) async => opspb.DeleteMsgResp.fromBuffer(
    await _host.deleteMessage(cid, seqs, forAll),
  );

  Future<opspb.ClearHistoryResp> clearHistory(String cid) async =>
      opspb.ClearHistoryResp.fromBuffer(await _host.clearHistory(cid));

  Future<opspb.MarkReadResp> markRead(String cid, int seq) async =>
      opspb.MarkReadResp.fromBuffer(await _host.markRead(cid, seq));

  Future<syncpb.GetMessagesResp> searchLocal(
    String keyword, {
    String cid = '',
    int limit = 50,
  }) async => syncpb.GetMessagesResp.fromBuffer(
    await _host.searchLocal(keyword, cid, limit),
  );

  Future<channelpb.Conversation> createGroup(
    String name,
    List<String> memberUids, {
    String avatar = '',
    String notice = '',
  }) async => channelpb.Conversation.fromBuffer(
    await _host.createGroup(name, memberUids, avatar, notice),
  );

  Future<void> updateGroup(
    String cid, {
    String name = '',
    String avatar = '',
    String notice = '',
    int inviteMode = 0,
  }) => _host.updateGroup(cid, name, avatar, notice, inviteMode);

  Future<void> dismissGroup(String cid) => _host.dismissGroup(cid);
  Future<void> transferGroup(String cid, String newOwnerUid) =>
      _host.transferGroup(cid, newOwnerUid);
  Future<void> removeMembers(String cid, List<String> uids) =>
      _host.removeMembers(cid, uids);
  Future<void> quitGroup(String cid) => _host.quitGroup(cid);

  Future<channelpb.AddMembersResp> addMembers(
    String cid,
    List<String> uids,
  ) async =>
      channelpb.AddMembersResp.fromBuffer(await _host.addMembers(cid, uids));

  Future<void> setMemberRole(String cid, String uid, int role) =>
      _host.setMemberRole(cid, uid, role);
  Future<void> muteMember(String cid, String uid, int durationSec) =>
      _host.muteMember(cid, uid, durationSec);
  Future<void> muteAll(String cid, bool muteAll) => _host.muteAll(cid, muteAll);

  Future<channelpb.GroupInfo> getGroup(String cid) async =>
      channelpb.GroupInfo.fromBuffer(await _host.getGroup(cid));

  Future<channelpb.GetMembersResp> getMembers(
    String cid, {
    String cursor = '',
    int limit = 200,
  }) async => channelpb.GetMembersResp.fromBuffer(
    await _host.getMembers(cid, cursor, limit),
  );

  Future<userpb.UploadFileResp> uploadFile(
    String fileName,
    String mimeType, {
    String filePath = '',
    Uint8List? data,
    int messageType = 5,
  }) async => userpb.UploadFileResp.fromBuffer(
    await _host.uploadFile(
      fileName,
      mimeType,
      filePath,
      data ?? Uint8List(0),
      messageType,
    ),
  );

  Future<void> cancelUpload(String taskId) => _host.cancelUpload(taskId);
  Future<void> setPushToken(String token, String provider) =>
      _host.setPushToken(token, provider);

  void dispose() {
    ImSdkFlutterApi.setUp(null, binaryMessenger: _messenger);
    _stateCtrl.close();
    _eventCtrl.close();
    _progressCtrl.close();
  }
}
