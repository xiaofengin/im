import 'package:pigeon/pigeon.dart';

@ConfigurePigeon(
  PigeonOptions(
    dartOut: 'lib/src/im_api.g.dart',
    kotlinOut: 'android/src/main/kotlin/com/xiaofeng/im_flutter_sdk/ImApi.g.kt',
    kotlinOptions: KotlinOptions(package: 'com.xiaofeng.im_flutter_sdk'),
    swiftOut: 'ios/Classes/ImApi.g.swift',
    dartPackageName: 'im_flutter_sdk',
  ),
)
class ImConnectionStateData {
  ImConnectionStateData({required this.state, required this.reason});
  int state;
  int reason;
}

/// Host → Flutter 事件回调（protobuf bytes 跨通道传输，Dart 端用生成类解码）。
@FlutterApi()
abstract class ImSdkFlutterApi {
  void onConnectionState(ImConnectionStateData state);
  void onEvent(String eventType, Uint8List eventProtoBytes);
  void onUploadProgress(String taskId, int sentBytes, int totalBytes);
}

/// Flutter → Host 方法：返回字节均为对应 protobuf Response 序列化结果（或成功空字节）。
@HostApi()
abstract class ImSdkHostApi {
  void configure(List<String> wsUrls, String apiUrl);
  @async
  Uint8List login(String uid, String token);
  @async
  Uint8List logout();
  void setToken(String token);
  void setNetworkState(bool available, int networkType);
  void setAppState(bool foreground);
  int getConnectionState();

  @async
  Uint8List createConversation(String peerUid);
  @async
  Uint8List getConversations(int sinceTs, String cursor, int limit);
  @async
  Uint8List setConversationPinned(String cid, bool pinned);
  @async
  Uint8List setConversationMuted(String cid, bool muted);

  @async
  Uint8List getMessagesLocal(String cid, int anchorSeq, int direction, int limit);
  @async
  Uint8List getMessagesRemote(String cid, int anchorSeq, int direction, int limit);
  @async
  Uint8List sendMessage(String cid, int type, Uint8List content, String clientMsgId);
  @async
  Uint8List editMessage(String cid, int seq, Uint8List content);
  @async
  Uint8List recallMessage(String cid, int seq);
  @async
  Uint8List deleteMessage(String cid, List<int> seqs, bool forAll);
  @async
  Uint8List clearHistory(String cid);
  @async
  Uint8List markRead(String cid, int seq);
  @async
  Uint8List searchLocal(String keyword, String cid, int limit);

  @async
  Uint8List createGroup(String name, List<String> memberUids, String avatar, String notice);
  @async
  Uint8List updateGroup(String cid, String name, String avatar, String notice, int inviteMode);
  @async
  Uint8List dismissGroup(String cid);
  @async
  Uint8List transferGroup(String cid, String newOwnerUid);
  @async
  Uint8List addMembers(String cid, List<String> uids);
  @async
  Uint8List removeMembers(String cid, List<String> uids);
  @async
  Uint8List quitGroup(String cid);
  @async
  Uint8List setMemberRole(String cid, String uid, int role);
  @async
  Uint8List muteMember(String cid, String uid, int durationSec);
  @async
  Uint8List muteAll(String cid, bool muteAll);
  @async
  Uint8List getGroup(String cid);
  @async
  Uint8List getMembers(String cid, String cursor, int limit);

  @async
  Uint8List uploadFile(String fileName, String mimeType, String filePath, Uint8List data, int messageType);
  void cancelUpload(String taskId);
  @async
  Uint8List setPushToken(String token, String provider);
}
