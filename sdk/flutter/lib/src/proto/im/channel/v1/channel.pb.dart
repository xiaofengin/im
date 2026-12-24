// This is a generated file - do not edit.
//
// Generated from im/channel/v1/channel.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../../message/v1/message.pb.dart' as $0;
import 'channel.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'channel.pbenum.dart';

/// 会话摘要（SYNC_CONVERSATIONS / GET_CONVERSATION 返回，见 protocol.md §8.3）。
/// start_seq / unread_count 等服务端实时计算。
class Conversation extends $pb.GeneratedMessage {
  factory Conversation({
    $core.String? cid,
    ConvType? type,
    $core.String? name,
    $core.String? avatar,
    $core.String? peerUid,
    $core.int? status,
    $core.String? ownerUid,
    $core.int? memberCount,
    $core.bool? muteAll,
    $core.int? inviteMode,
    $core.String? notice,
    $core.List<$core.int>? extra,
    $core.int? myRole,
    $fixnum.Int64? myMutedUntil,
    $core.bool? left,
    $fixnum.Int64? maxSeq,
    $fixnum.Int64? startSeq,
    $fixnum.Int64? msgCount,
    $fixnum.Int64? readSeq,
    $fixnum.Int64? readMsgIndex,
    $core.int? unreadCount,
    $fixnum.Int64? peerReadSeq,
    $fixnum.Int64? clearSeq,
    $core.bool? pinned,
    $fixnum.Int64? pinnedAt,
    $core.bool? muted,
    $0.Message? lastMsg,
    $fixnum.Int64? lastMsgAt,
  }) {
    final result = Conversation._();
    if (cid != null) result.cid = cid;
    if (type != null) result.type = type;
    if (name != null) result.name = name;
    if (avatar != null) result.avatar = avatar;
    if (peerUid != null) result.peerUid = peerUid;
    if (status != null) result.status = status;
    if (ownerUid != null) result.ownerUid = ownerUid;
    if (memberCount != null) result.memberCount = memberCount;
    if (muteAll != null) result.muteAll = muteAll;
    if (inviteMode != null) result.inviteMode = inviteMode;
    if (notice != null) result.notice = notice;
    if (extra != null) result.extra = extra;
    if (myRole != null) result.myRole = myRole;
    if (myMutedUntil != null) result.myMutedUntil = myMutedUntil;
    if (left != null) result.left = left;
    if (maxSeq != null) result.maxSeq = maxSeq;
    if (startSeq != null) result.startSeq = startSeq;
    if (msgCount != null) result.msgCount = msgCount;
    if (readSeq != null) result.readSeq = readSeq;
    if (readMsgIndex != null) result.readMsgIndex = readMsgIndex;
    if (unreadCount != null) result.unreadCount = unreadCount;
    if (peerReadSeq != null) result.peerReadSeq = peerReadSeq;
    if (clearSeq != null) result.clearSeq = clearSeq;
    if (pinned != null) result.pinned = pinned;
    if (pinnedAt != null) result.pinnedAt = pinnedAt;
    if (muted != null) result.muted = muted;
    if (lastMsg != null) result.lastMsg = lastMsg;
    if (lastMsgAt != null) result.lastMsgAt = lastMsgAt;
    return result;
  }

  Conversation._();

  factory Conversation.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Conversation()..mergeFromBuffer(data, registry);
  factory Conversation.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Conversation()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Conversation',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: Conversation.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aE<ConvType>(2, _omitFieldNames ? '' : 'type',
        enumValues: ConvType.values)
    ..aOS(3, _omitFieldNames ? '' : 'name')
    ..aOS(4, _omitFieldNames ? '' : 'avatar')
    ..aOS(5, _omitFieldNames ? '' : 'peerUid')
    ..aI(6, _omitFieldNames ? '' : 'status', fieldType: $pb.PbFieldType.OU3)
    ..aOS(7, _omitFieldNames ? '' : 'ownerUid')
    ..aI(8, _omitFieldNames ? '' : 'memberCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(9, _omitFieldNames ? '' : 'muteAll')
    ..aI(10, _omitFieldNames ? '' : 'inviteMode',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(11, _omitFieldNames ? '' : 'notice')
    ..a<$core.List<$core.int>>(
        12, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..aI(13, _omitFieldNames ? '' : 'myRole', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(14, _omitFieldNames ? '' : 'myMutedUntil')
    ..aOB(15, _omitFieldNames ? '' : 'left')
    ..a<$fixnum.Int64>(16, _omitFieldNames ? '' : 'maxSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        17, _omitFieldNames ? '' : 'startSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        18, _omitFieldNames ? '' : 'msgCount', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        19, _omitFieldNames ? '' : 'readSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        20, _omitFieldNames ? '' : 'readMsgIndex', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(21, _omitFieldNames ? '' : 'unreadCount',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        22, _omitFieldNames ? '' : 'peerReadSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        23, _omitFieldNames ? '' : 'clearSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(24, _omitFieldNames ? '' : 'pinned')
    ..aInt64(25, _omitFieldNames ? '' : 'pinnedAt')
    ..aOB(26, _omitFieldNames ? '' : 'muted')
    ..aOM<$0.Message>(27, _omitFieldNames ? '' : 'lastMsg',
        subBuilder: $0.Message.$_createMessage)
    ..aInt64(28, _omitFieldNames ? '' : 'lastMsgAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Conversation clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Conversation copyWith(void Function(Conversation) updates) =>
      super.copyWith((message) => updates(message as Conversation))
          as Conversation;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Conversation() / Conversation.new instead')
  static Conversation create() => Conversation._();
  static $pb.GeneratedMessage $_createMessage() => Conversation._();
  @$core.override
  Conversation createEmptyInstance() => Conversation._();
  @$core.pragma('dart2js:noInline')
  static Conversation getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<Conversation>(
          Conversation.$_createMessage);
  static Conversation? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  ConvType get type => $_getN(1);
  @$pb.TagNumber(2)
  set type(ConvType value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get name => $_getSZ(2);
  @$pb.TagNumber(3)
  set name($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasName() => $_has(2);
  @$pb.TagNumber(3)
  void clearName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get avatar => $_getSZ(3);
  @$pb.TagNumber(4)
  set avatar($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAvatar() => $_has(3);
  @$pb.TagNumber(4)
  void clearAvatar() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get peerUid => $_getSZ(4);
  @$pb.TagNumber(5)
  set peerUid($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasPeerUid() => $_has(4);
  @$pb.TagNumber(5)
  void clearPeerUid() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get status => $_getIZ(5);
  @$pb.TagNumber(6)
  set status($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStatus() => $_has(5);
  @$pb.TagNumber(6)
  void clearStatus() => $_clearField(6);

  /// 群聊字段
  @$pb.TagNumber(7)
  $core.String get ownerUid => $_getSZ(6);
  @$pb.TagNumber(7)
  set ownerUid($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasOwnerUid() => $_has(6);
  @$pb.TagNumber(7)
  void clearOwnerUid() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get memberCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set memberCount($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasMemberCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearMemberCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get muteAll => $_getBF(8);
  @$pb.TagNumber(9)
  set muteAll($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(9)
  $core.bool hasMuteAll() => $_has(8);
  @$pb.TagNumber(9)
  void clearMuteAll() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get inviteMode => $_getIZ(9);
  @$pb.TagNumber(10)
  set inviteMode($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasInviteMode() => $_has(9);
  @$pb.TagNumber(10)
  void clearInviteMode() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.String get notice => $_getSZ(10);
  @$pb.TagNumber(11)
  set notice($core.String value) => $_setString(10, value);
  @$pb.TagNumber(11)
  $core.bool hasNotice() => $_has(10);
  @$pb.TagNumber(11)
  void clearNotice() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.List<$core.int> get extra => $_getN(11);
  @$pb.TagNumber(12)
  set extra($core.List<$core.int> value) => $_setBytes(11, value);
  @$pb.TagNumber(12)
  $core.bool hasExtra() => $_has(11);
  @$pb.TagNumber(12)
  void clearExtra() => $_clearField(12);

  /// 本人状态
  @$pb.TagNumber(13)
  $core.int get myRole => $_getIZ(12);
  @$pb.TagNumber(13)
  set myRole($core.int value) => $_setUnsignedInt32(12, value);
  @$pb.TagNumber(13)
  $core.bool hasMyRole() => $_has(12);
  @$pb.TagNumber(13)
  void clearMyRole() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get myMutedUntil => $_getI64(13);
  @$pb.TagNumber(14)
  set myMutedUntil($fixnum.Int64 value) => $_setInt64(13, value);
  @$pb.TagNumber(14)
  $core.bool hasMyMutedUntil() => $_has(13);
  @$pb.TagNumber(14)
  void clearMyMutedUntil() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.bool get left => $_getBF(14);
  @$pb.TagNumber(15)
  set left($core.bool value) => $_setBool(14, value);
  @$pb.TagNumber(15)
  $core.bool hasLeft() => $_has(14);
  @$pb.TagNumber(15)
  void clearLeft() => $_clearField(15);

  /// 游标与未读
  @$pb.TagNumber(16)
  $fixnum.Int64 get maxSeq => $_getI64(15);
  @$pb.TagNumber(16)
  set maxSeq($fixnum.Int64 value) => $_setInt64(15, value);
  @$pb.TagNumber(16)
  $core.bool hasMaxSeq() => $_has(15);
  @$pb.TagNumber(16)
  void clearMaxSeq() => $_clearField(16);

  @$pb.TagNumber(17)
  $fixnum.Int64 get startSeq => $_getI64(16);
  @$pb.TagNumber(17)
  set startSeq($fixnum.Int64 value) => $_setInt64(16, value);
  @$pb.TagNumber(17)
  $core.bool hasStartSeq() => $_has(16);
  @$pb.TagNumber(17)
  void clearStartSeq() => $_clearField(17);

  @$pb.TagNumber(18)
  $fixnum.Int64 get msgCount => $_getI64(17);
  @$pb.TagNumber(18)
  set msgCount($fixnum.Int64 value) => $_setInt64(17, value);
  @$pb.TagNumber(18)
  $core.bool hasMsgCount() => $_has(17);
  @$pb.TagNumber(18)
  void clearMsgCount() => $_clearField(18);

  @$pb.TagNumber(19)
  $fixnum.Int64 get readSeq => $_getI64(18);
  @$pb.TagNumber(19)
  set readSeq($fixnum.Int64 value) => $_setInt64(18, value);
  @$pb.TagNumber(19)
  $core.bool hasReadSeq() => $_has(18);
  @$pb.TagNumber(19)
  void clearReadSeq() => $_clearField(19);

  @$pb.TagNumber(20)
  $fixnum.Int64 get readMsgIndex => $_getI64(19);
  @$pb.TagNumber(20)
  set readMsgIndex($fixnum.Int64 value) => $_setInt64(19, value);
  @$pb.TagNumber(20)
  $core.bool hasReadMsgIndex() => $_has(19);
  @$pb.TagNumber(20)
  void clearReadMsgIndex() => $_clearField(20);

  @$pb.TagNumber(21)
  $core.int get unreadCount => $_getIZ(20);
  @$pb.TagNumber(21)
  set unreadCount($core.int value) => $_setUnsignedInt32(20, value);
  @$pb.TagNumber(21)
  $core.bool hasUnreadCount() => $_has(20);
  @$pb.TagNumber(21)
  void clearUnreadCount() => $_clearField(21);

  @$pb.TagNumber(22)
  $fixnum.Int64 get peerReadSeq => $_getI64(21);
  @$pb.TagNumber(22)
  set peerReadSeq($fixnum.Int64 value) => $_setInt64(21, value);
  @$pb.TagNumber(22)
  $core.bool hasPeerReadSeq() => $_has(21);
  @$pb.TagNumber(22)
  void clearPeerReadSeq() => $_clearField(22);

  @$pb.TagNumber(23)
  $fixnum.Int64 get clearSeq => $_getI64(22);
  @$pb.TagNumber(23)
  set clearSeq($fixnum.Int64 value) => $_setInt64(22, value);
  @$pb.TagNumber(23)
  $core.bool hasClearSeq() => $_has(22);
  @$pb.TagNumber(23)
  void clearClearSeq() => $_clearField(23);

  /// 本人设置
  @$pb.TagNumber(24)
  $core.bool get pinned => $_getBF(23);
  @$pb.TagNumber(24)
  set pinned($core.bool value) => $_setBool(23, value);
  @$pb.TagNumber(24)
  $core.bool hasPinned() => $_has(23);
  @$pb.TagNumber(24)
  void clearPinned() => $_clearField(24);

  @$pb.TagNumber(25)
  $fixnum.Int64 get pinnedAt => $_getI64(24);
  @$pb.TagNumber(25)
  set pinnedAt($fixnum.Int64 value) => $_setInt64(24, value);
  @$pb.TagNumber(25)
  $core.bool hasPinnedAt() => $_has(24);
  @$pb.TagNumber(25)
  void clearPinnedAt() => $_clearField(25);

  @$pb.TagNumber(26)
  $core.bool get muted => $_getBF(25);
  @$pb.TagNumber(26)
  set muted($core.bool value) => $_setBool(25, value);
  @$pb.TagNumber(26)
  $core.bool hasMuted() => $_has(25);
  @$pb.TagNumber(26)
  void clearMuted() => $_clearField(26);

  /// 最后一条消息
  @$pb.TagNumber(27)
  $0.Message get lastMsg => $_getN(26);
  @$pb.TagNumber(27)
  set lastMsg($0.Message value) => $_setField(27, value);
  @$pb.TagNumber(27)
  $core.bool hasLastMsg() => $_has(26);
  @$pb.TagNumber(27)
  void clearLastMsg() => $_clearField(27);
  @$pb.TagNumber(27)
  $0.Message ensureLastMsg() => $_ensure(26);

  @$pb.TagNumber(28)
  $fixnum.Int64 get lastMsgAt => $_getI64(27);
  @$pb.TagNumber(28)
  set lastMsgAt($fixnum.Int64 value) => $_setInt64(27, value);
  @$pb.TagNumber(28)
  $core.bool hasLastMsgAt() => $_has(27);
  @$pb.TagNumber(28)
  void clearLastMsgAt() => $_clearField(28);
}

/// 群资料。
class GroupInfo extends $pb.GeneratedMessage {
  factory GroupInfo({
    $core.String? cid,
    $core.String? name,
    $core.String? avatar,
    $core.String? notice,
    $core.String? ownerUid,
    $core.int? memberCount,
    $core.int? maxMembers,
    $core.bool? muteAll,
    $core.int? inviteMode,
    $core.int? status,
    $core.List<$core.int>? extra,
    $fixnum.Int64? createdAt,
    $fixnum.Int64? memberVersion,
  }) {
    final result = GroupInfo._();
    if (cid != null) result.cid = cid;
    if (name != null) result.name = name;
    if (avatar != null) result.avatar = avatar;
    if (notice != null) result.notice = notice;
    if (ownerUid != null) result.ownerUid = ownerUid;
    if (memberCount != null) result.memberCount = memberCount;
    if (maxMembers != null) result.maxMembers = maxMembers;
    if (muteAll != null) result.muteAll = muteAll;
    if (inviteMode != null) result.inviteMode = inviteMode;
    if (status != null) result.status = status;
    if (extra != null) result.extra = extra;
    if (createdAt != null) result.createdAt = createdAt;
    if (memberVersion != null) result.memberVersion = memberVersion;
    return result;
  }

  GroupInfo._();

  factory GroupInfo.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GroupInfo()..mergeFromBuffer(data, registry);
  factory GroupInfo.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GroupInfo()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GroupInfo',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GroupInfo.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..aOS(3, _omitFieldNames ? '' : 'avatar')
    ..aOS(4, _omitFieldNames ? '' : 'notice')
    ..aOS(5, _omitFieldNames ? '' : 'ownerUid')
    ..aI(6, _omitFieldNames ? '' : 'memberCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(7, _omitFieldNames ? '' : 'maxMembers', fieldType: $pb.PbFieldType.OU3)
    ..aOB(8, _omitFieldNames ? '' : 'muteAll')
    ..aI(9, _omitFieldNames ? '' : 'inviteMode', fieldType: $pb.PbFieldType.OU3)
    ..aI(10, _omitFieldNames ? '' : 'status', fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        11, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..aInt64(12, _omitFieldNames ? '' : 'createdAt')
    ..a<$fixnum.Int64>(
        13, _omitFieldNames ? '' : 'memberVersion', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GroupInfo clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GroupInfo copyWith(void Function(GroupInfo) updates) =>
      super.copyWith((message) => updates(message as GroupInfo)) as GroupInfo;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GroupInfo() / GroupInfo.new instead')
  static GroupInfo create() => GroupInfo._();
  static $pb.GeneratedMessage $_createMessage() => GroupInfo._();
  @$core.override
  GroupInfo createEmptyInstance() => GroupInfo._();
  @$core.pragma('dart2js:noInline')
  static GroupInfo getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GroupInfo>(GroupInfo.$_createMessage);
  static GroupInfo? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get avatar => $_getSZ(2);
  @$pb.TagNumber(3)
  set avatar($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAvatar() => $_has(2);
  @$pb.TagNumber(3)
  void clearAvatar() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get notice => $_getSZ(3);
  @$pb.TagNumber(4)
  set notice($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasNotice() => $_has(3);
  @$pb.TagNumber(4)
  void clearNotice() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get ownerUid => $_getSZ(4);
  @$pb.TagNumber(5)
  set ownerUid($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasOwnerUid() => $_has(4);
  @$pb.TagNumber(5)
  void clearOwnerUid() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get memberCount => $_getIZ(5);
  @$pb.TagNumber(6)
  set memberCount($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasMemberCount() => $_has(5);
  @$pb.TagNumber(6)
  void clearMemberCount() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get maxMembers => $_getIZ(6);
  @$pb.TagNumber(7)
  set maxMembers($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasMaxMembers() => $_has(6);
  @$pb.TagNumber(7)
  void clearMaxMembers() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get muteAll => $_getBF(7);
  @$pb.TagNumber(8)
  set muteAll($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasMuteAll() => $_has(7);
  @$pb.TagNumber(8)
  void clearMuteAll() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get inviteMode => $_getIZ(8);
  @$pb.TagNumber(9)
  set inviteMode($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasInviteMode() => $_has(8);
  @$pb.TagNumber(9)
  void clearInviteMode() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get status => $_getIZ(9);
  @$pb.TagNumber(10)
  set status($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasStatus() => $_has(9);
  @$pb.TagNumber(10)
  void clearStatus() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.List<$core.int> get extra => $_getN(10);
  @$pb.TagNumber(11)
  set extra($core.List<$core.int> value) => $_setBytes(10, value);
  @$pb.TagNumber(11)
  $core.bool hasExtra() => $_has(10);
  @$pb.TagNumber(11)
  void clearExtra() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get createdAt => $_getI64(11);
  @$pb.TagNumber(12)
  set createdAt($fixnum.Int64 value) => $_setInt64(11, value);
  @$pb.TagNumber(12)
  $core.bool hasCreatedAt() => $_has(11);
  @$pb.TagNumber(12)
  void clearCreatedAt() => $_clearField(12);

  @$pb.TagNumber(13)
  $fixnum.Int64 get memberVersion => $_getI64(12);
  @$pb.TagNumber(13)
  set memberVersion($fixnum.Int64 value) => $_setInt64(12, value);
  @$pb.TagNumber(13)
  $core.bool hasMemberVersion() => $_has(12);
  @$pb.TagNumber(13)
  void clearMemberVersion() => $_clearField(13);
}

/// 群成员。
class GroupMember extends $pb.GeneratedMessage {
  factory GroupMember({
    $core.String? uid,
    $core.int? role,
    $fixnum.Int64? mutedUntil,
    $core.String? inviterUid,
    $fixnum.Int64? joinedAt,
  }) {
    final result = GroupMember._();
    if (uid != null) result.uid = uid;
    if (role != null) result.role = role;
    if (mutedUntil != null) result.mutedUntil = mutedUntil;
    if (inviterUid != null) result.inviterUid = inviterUid;
    if (joinedAt != null) result.joinedAt = joinedAt;
    return result;
  }

  GroupMember._();

  factory GroupMember.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GroupMember()..mergeFromBuffer(data, registry);
  factory GroupMember.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GroupMember()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GroupMember',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GroupMember.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aI(2, _omitFieldNames ? '' : 'role', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(3, _omitFieldNames ? '' : 'mutedUntil')
    ..aOS(4, _omitFieldNames ? '' : 'inviterUid')
    ..aInt64(5, _omitFieldNames ? '' : 'joinedAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GroupMember clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GroupMember copyWith(void Function(GroupMember) updates) =>
      super.copyWith((message) => updates(message as GroupMember))
          as GroupMember;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GroupMember() / GroupMember.new instead')
  static GroupMember create() => GroupMember._();
  static $pb.GeneratedMessage $_createMessage() => GroupMember._();
  @$core.override
  GroupMember createEmptyInstance() => GroupMember._();
  @$core.pragma('dart2js:noInline')
  static GroupMember getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GroupMember>(
          GroupMember.$_createMessage);
  static GroupMember? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get role => $_getIZ(1);
  @$pb.TagNumber(2)
  set role($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasRole() => $_has(1);
  @$pb.TagNumber(2)
  void clearRole() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get mutedUntil => $_getI64(2);
  @$pb.TagNumber(3)
  set mutedUntil($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMutedUntil() => $_has(2);
  @$pb.TagNumber(3)
  void clearMutedUntil() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get inviterUid => $_getSZ(3);
  @$pb.TagNumber(4)
  set inviterUid($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasInviterUid() => $_has(3);
  @$pb.TagNumber(4)
  void clearInviterUid() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get joinedAt => $_getI64(4);
  @$pb.TagNumber(5)
  set joinedAt($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasJoinedAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearJoinedAt() => $_clearField(5);
}

class SetConvSettingsReq extends $pb.GeneratedMessage {
  factory SetConvSettingsReq({
    $core.String? cid,
    $core.bool? pinned,
    $core.bool? muted,
  }) {
    final result = SetConvSettingsReq._();
    if (cid != null) result.cid = cid;
    if (pinned != null) result.pinned = pinned;
    if (muted != null) result.muted = muted;
    return result;
  }

  SetConvSettingsReq._();

  factory SetConvSettingsReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetConvSettingsReq()..mergeFromBuffer(data, registry);
  factory SetConvSettingsReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetConvSettingsReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetConvSettingsReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: SetConvSettingsReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOB(2, _omitFieldNames ? '' : 'pinned')
    ..aOB(3, _omitFieldNames ? '' : 'muted')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetConvSettingsReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetConvSettingsReq copyWith(void Function(SetConvSettingsReq) updates) =>
      super.copyWith((message) => updates(message as SetConvSettingsReq))
          as SetConvSettingsReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetConvSettingsReq() / SetConvSettingsReq.new instead')
  static SetConvSettingsReq create() => SetConvSettingsReq._();
  static $pb.GeneratedMessage $_createMessage() => SetConvSettingsReq._();
  @$core.override
  SetConvSettingsReq createEmptyInstance() => SetConvSettingsReq._();
  @$core.pragma('dart2js:noInline')
  static SetConvSettingsReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetConvSettingsReq>(
          SetConvSettingsReq.$_createMessage);
  static SetConvSettingsReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get pinned => $_getBF(1);
  @$pb.TagNumber(2)
  set pinned($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPinned() => $_has(1);
  @$pb.TagNumber(2)
  void clearPinned() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get muted => $_getBF(2);
  @$pb.TagNumber(3)
  set muted($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMuted() => $_has(2);
  @$pb.TagNumber(3)
  void clearMuted() => $_clearField(3);
}

/// 创建单聊会话（cmd 501，参考 Stream channel.create）。
/// cid 按双方 uid 排序生成（s:小uid:大uid），幂等。
class CreateConversationReq extends $pb.GeneratedMessage {
  factory CreateConversationReq({
    $core.String? peerUid,
  }) {
    final result = CreateConversationReq._();
    if (peerUid != null) result.peerUid = peerUid;
    return result;
  }

  CreateConversationReq._();

  factory CreateConversationReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreateConversationReq()..mergeFromBuffer(data, registry);
  factory CreateConversationReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreateConversationReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CreateConversationReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: CreateConversationReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'peerUid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreateConversationReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreateConversationReq copyWith(
          void Function(CreateConversationReq) updates) =>
      super.copyWith((message) => updates(message as CreateConversationReq))
          as CreateConversationReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use CreateConversationReq() / CreateConversationReq.new instead')
  static CreateConversationReq create() => CreateConversationReq._();
  static $pb.GeneratedMessage $_createMessage() => CreateConversationReq._();
  @$core.override
  CreateConversationReq createEmptyInstance() => CreateConversationReq._();
  @$core.pragma('dart2js:noInline')
  static CreateConversationReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<CreateConversationReq>(
          CreateConversationReq.$_createMessage);
  static CreateConversationReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get peerUid => $_getSZ(0);
  @$pb.TagNumber(1)
  set peerUid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasPeerUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearPeerUid() => $_clearField(1);
}

class CreateGroupReq extends $pb.GeneratedMessage {
  factory CreateGroupReq({
    $core.String? name,
    $core.String? avatar,
    $core.String? notice,
    $core.Iterable<$core.String>? memberUids,
    $core.String? createReqId,
    $core.List<$core.int>? extra,
  }) {
    final result = CreateGroupReq._();
    if (name != null) result.name = name;
    if (avatar != null) result.avatar = avatar;
    if (notice != null) result.notice = notice;
    if (memberUids != null) result.memberUids.addAll(memberUids);
    if (createReqId != null) result.createReqId = createReqId;
    if (extra != null) result.extra = extra;
    return result;
  }

  CreateGroupReq._();

  factory CreateGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreateGroupReq()..mergeFromBuffer(data, registry);
  factory CreateGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CreateGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CreateGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: CreateGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'name')
    ..aOS(2, _omitFieldNames ? '' : 'avatar')
    ..aOS(3, _omitFieldNames ? '' : 'notice')
    ..pPS(4, _omitFieldNames ? '' : 'memberUids')
    ..aOS(5, _omitFieldNames ? '' : 'createReqId')
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreateGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CreateGroupReq copyWith(void Function(CreateGroupReq) updates) =>
      super.copyWith((message) => updates(message as CreateGroupReq))
          as CreateGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CreateGroupReq() / CreateGroupReq.new instead')
  static CreateGroupReq create() => CreateGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => CreateGroupReq._();
  @$core.override
  CreateGroupReq createEmptyInstance() => CreateGroupReq._();
  @$core.pragma('dart2js:noInline')
  static CreateGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CreateGroupReq>(
          CreateGroupReq.$_createMessage);
  static CreateGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get name => $_getSZ(0);
  @$pb.TagNumber(1)
  set name($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasName() => $_has(0);
  @$pb.TagNumber(1)
  void clearName() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get avatar => $_getSZ(1);
  @$pb.TagNumber(2)
  set avatar($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAvatar() => $_has(1);
  @$pb.TagNumber(2)
  void clearAvatar() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get notice => $_getSZ(2);
  @$pb.TagNumber(3)
  set notice($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasNotice() => $_has(2);
  @$pb.TagNumber(3)
  void clearNotice() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get memberUids => $_getList(3);

  @$pb.TagNumber(5)
  $core.String get createReqId => $_getSZ(4);
  @$pb.TagNumber(5)
  set createReqId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCreateReqId() => $_has(4);
  @$pb.TagNumber(5)
  void clearCreateReqId() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get extra => $_getN(5);
  @$pb.TagNumber(6)
  set extra($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExtra() => $_has(5);
  @$pb.TagNumber(6)
  void clearExtra() => $_clearField(6);
}

class AddMembersReq extends $pb.GeneratedMessage {
  factory AddMembersReq({
    $core.String? cid,
    $core.Iterable<$core.String>? uids,
  }) {
    final result = AddMembersReq._();
    if (cid != null) result.cid = cid;
    if (uids != null) result.uids.addAll(uids);
    return result;
  }

  AddMembersReq._();

  factory AddMembersReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddMembersReq()..mergeFromBuffer(data, registry);
  factory AddMembersReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddMembersReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddMembersReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: AddMembersReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..pPS(2, _omitFieldNames ? '' : 'uids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddMembersReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddMembersReq copyWith(void Function(AddMembersReq) updates) =>
      super.copyWith((message) => updates(message as AddMembersReq))
          as AddMembersReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AddMembersReq() / AddMembersReq.new instead')
  static AddMembersReq create() => AddMembersReq._();
  static $pb.GeneratedMessage $_createMessage() => AddMembersReq._();
  @$core.override
  AddMembersReq createEmptyInstance() => AddMembersReq._();
  @$core.pragma('dart2js:noInline')
  static AddMembersReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AddMembersReq>(
          AddMembersReq.$_createMessage);
  static AddMembersReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$core.String> get uids => $_getList(1);
}

class AddMembersResp extends $pb.GeneratedMessage {
  factory AddMembersResp({
    $core.Iterable<$core.String>? addedUids,
    $core.Iterable<$core.String>? failedUids,
  }) {
    final result = AddMembersResp._();
    if (addedUids != null) result.addedUids.addAll(addedUids);
    if (failedUids != null) result.failedUids.addAll(failedUids);
    return result;
  }

  AddMembersResp._();

  factory AddMembersResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddMembersResp()..mergeFromBuffer(data, registry);
  factory AddMembersResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddMembersResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddMembersResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: AddMembersResp.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'addedUids')
    ..pPS(2, _omitFieldNames ? '' : 'failedUids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddMembersResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddMembersResp copyWith(void Function(AddMembersResp) updates) =>
      super.copyWith((message) => updates(message as AddMembersResp))
          as AddMembersResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AddMembersResp() / AddMembersResp.new instead')
  static AddMembersResp create() => AddMembersResp._();
  static $pb.GeneratedMessage $_createMessage() => AddMembersResp._();
  @$core.override
  AddMembersResp createEmptyInstance() => AddMembersResp._();
  @$core.pragma('dart2js:noInline')
  static AddMembersResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AddMembersResp>(
          AddMembersResp.$_createMessage);
  static AddMembersResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get addedUids => $_getList(0);

  @$pb.TagNumber(2)
  $pb.PbList<$core.String> get failedUids => $_getList(1);
}

class RemoveMembersReq extends $pb.GeneratedMessage {
  factory RemoveMembersReq({
    $core.String? cid,
    $core.Iterable<$core.String>? uids,
  }) {
    final result = RemoveMembersReq._();
    if (cid != null) result.cid = cid;
    if (uids != null) result.uids.addAll(uids);
    return result;
  }

  RemoveMembersReq._();

  factory RemoveMembersReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoveMembersReq()..mergeFromBuffer(data, registry);
  factory RemoveMembersReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RemoveMembersReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RemoveMembersReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: RemoveMembersReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..pPS(2, _omitFieldNames ? '' : 'uids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoveMembersReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RemoveMembersReq copyWith(void Function(RemoveMembersReq) updates) =>
      super.copyWith((message) => updates(message as RemoveMembersReq))
          as RemoveMembersReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RemoveMembersReq() / RemoveMembersReq.new instead')
  static RemoveMembersReq create() => RemoveMembersReq._();
  static $pb.GeneratedMessage $_createMessage() => RemoveMembersReq._();
  @$core.override
  RemoveMembersReq createEmptyInstance() => RemoveMembersReq._();
  @$core.pragma('dart2js:noInline')
  static RemoveMembersReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RemoveMembersReq>(
          RemoveMembersReq.$_createMessage);
  static RemoveMembersReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$core.String> get uids => $_getList(1);
}

class QuitGroupReq extends $pb.GeneratedMessage {
  factory QuitGroupReq({
    $core.String? cid,
  }) {
    final result = QuitGroupReq._();
    if (cid != null) result.cid = cid;
    return result;
  }

  QuitGroupReq._();

  factory QuitGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      QuitGroupReq()..mergeFromBuffer(data, registry);
  factory QuitGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      QuitGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'QuitGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: QuitGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  QuitGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  QuitGroupReq copyWith(void Function(QuitGroupReq) updates) =>
      super.copyWith((message) => updates(message as QuitGroupReq))
          as QuitGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use QuitGroupReq() / QuitGroupReq.new instead')
  static QuitGroupReq create() => QuitGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => QuitGroupReq._();
  @$core.override
  QuitGroupReq createEmptyInstance() => QuitGroupReq._();
  @$core.pragma('dart2js:noInline')
  static QuitGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<QuitGroupReq>(
          QuitGroupReq.$_createMessage);
  static QuitGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);
}

class UpdateGroupReq extends $pb.GeneratedMessage {
  factory UpdateGroupReq({
    $core.String? cid,
    $core.String? name,
    $core.String? avatar,
    $core.String? notice,
    $core.int? inviteMode,
    $core.List<$core.int>? extra,
  }) {
    final result = UpdateGroupReq._();
    if (cid != null) result.cid = cid;
    if (name != null) result.name = name;
    if (avatar != null) result.avatar = avatar;
    if (notice != null) result.notice = notice;
    if (inviteMode != null) result.inviteMode = inviteMode;
    if (extra != null) result.extra = extra;
    return result;
  }

  UpdateGroupReq._();

  factory UpdateGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateGroupReq()..mergeFromBuffer(data, registry);
  factory UpdateGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: UpdateGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..aOS(3, _omitFieldNames ? '' : 'avatar')
    ..aOS(4, _omitFieldNames ? '' : 'notice')
    ..aI(5, _omitFieldNames ? '' : 'inviteMode', fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateGroupReq copyWith(void Function(UpdateGroupReq) updates) =>
      super.copyWith((message) => updates(message as UpdateGroupReq))
          as UpdateGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UpdateGroupReq() / UpdateGroupReq.new instead')
  static UpdateGroupReq create() => UpdateGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => UpdateGroupReq._();
  @$core.override
  UpdateGroupReq createEmptyInstance() => UpdateGroupReq._();
  @$core.pragma('dart2js:noInline')
  static UpdateGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UpdateGroupReq>(
          UpdateGroupReq.$_createMessage);
  static UpdateGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get avatar => $_getSZ(2);
  @$pb.TagNumber(3)
  set avatar($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAvatar() => $_has(2);
  @$pb.TagNumber(3)
  void clearAvatar() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get notice => $_getSZ(3);
  @$pb.TagNumber(4)
  set notice($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasNotice() => $_has(3);
  @$pb.TagNumber(4)
  void clearNotice() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get inviteMode => $_getIZ(4);
  @$pb.TagNumber(5)
  set inviteMode($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasInviteMode() => $_has(4);
  @$pb.TagNumber(5)
  void clearInviteMode() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get extra => $_getN(5);
  @$pb.TagNumber(6)
  set extra($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExtra() => $_has(5);
  @$pb.TagNumber(6)
  void clearExtra() => $_clearField(6);
}

class DismissGroupReq extends $pb.GeneratedMessage {
  factory DismissGroupReq({
    $core.String? cid,
  }) {
    final result = DismissGroupReq._();
    if (cid != null) result.cid = cid;
    return result;
  }

  DismissGroupReq._();

  factory DismissGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DismissGroupReq()..mergeFromBuffer(data, registry);
  factory DismissGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DismissGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DismissGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: DismissGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DismissGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DismissGroupReq copyWith(void Function(DismissGroupReq) updates) =>
      super.copyWith((message) => updates(message as DismissGroupReq))
          as DismissGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DismissGroupReq() / DismissGroupReq.new instead')
  static DismissGroupReq create() => DismissGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => DismissGroupReq._();
  @$core.override
  DismissGroupReq createEmptyInstance() => DismissGroupReq._();
  @$core.pragma('dart2js:noInline')
  static DismissGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DismissGroupReq>(
          DismissGroupReq.$_createMessage);
  static DismissGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);
}

class TransferGroupReq extends $pb.GeneratedMessage {
  factory TransferGroupReq({
    $core.String? cid,
    $core.String? newOwnerUid,
  }) {
    final result = TransferGroupReq._();
    if (cid != null) result.cid = cid;
    if (newOwnerUid != null) result.newOwnerUid = newOwnerUid;
    return result;
  }

  TransferGroupReq._();

  factory TransferGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TransferGroupReq()..mergeFromBuffer(data, registry);
  factory TransferGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TransferGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TransferGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: TransferGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'newOwnerUid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TransferGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TransferGroupReq copyWith(void Function(TransferGroupReq) updates) =>
      super.copyWith((message) => updates(message as TransferGroupReq))
          as TransferGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TransferGroupReq() / TransferGroupReq.new instead')
  static TransferGroupReq create() => TransferGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => TransferGroupReq._();
  @$core.override
  TransferGroupReq createEmptyInstance() => TransferGroupReq._();
  @$core.pragma('dart2js:noInline')
  static TransferGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TransferGroupReq>(
          TransferGroupReq.$_createMessage);
  static TransferGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get newOwnerUid => $_getSZ(1);
  @$pb.TagNumber(2)
  set newOwnerUid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNewOwnerUid() => $_has(1);
  @$pb.TagNumber(2)
  void clearNewOwnerUid() => $_clearField(2);
}

class SetMemberRoleReq extends $pb.GeneratedMessage {
  factory SetMemberRoleReq({
    $core.String? cid,
    $core.String? uid,
    $core.int? role,
  }) {
    final result = SetMemberRoleReq._();
    if (cid != null) result.cid = cid;
    if (uid != null) result.uid = uid;
    if (role != null) result.role = role;
    return result;
  }

  SetMemberRoleReq._();

  factory SetMemberRoleReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetMemberRoleReq()..mergeFromBuffer(data, registry);
  factory SetMemberRoleReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetMemberRoleReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetMemberRoleReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: SetMemberRoleReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'uid')
    ..aI(3, _omitFieldNames ? '' : 'role', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetMemberRoleReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetMemberRoleReq copyWith(void Function(SetMemberRoleReq) updates) =>
      super.copyWith((message) => updates(message as SetMemberRoleReq))
          as SetMemberRoleReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetMemberRoleReq() / SetMemberRoleReq.new instead')
  static SetMemberRoleReq create() => SetMemberRoleReq._();
  static $pb.GeneratedMessage $_createMessage() => SetMemberRoleReq._();
  @$core.override
  SetMemberRoleReq createEmptyInstance() => SetMemberRoleReq._();
  @$core.pragma('dart2js:noInline')
  static SetMemberRoleReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SetMemberRoleReq>(
          SetMemberRoleReq.$_createMessage);
  static SetMemberRoleReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get uid => $_getSZ(1);
  @$pb.TagNumber(2)
  set uid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUid() => $_has(1);
  @$pb.TagNumber(2)
  void clearUid() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get role => $_getIZ(2);
  @$pb.TagNumber(3)
  set role($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRole() => $_has(2);
  @$pb.TagNumber(3)
  void clearRole() => $_clearField(3);
}

class MuteMemberReq extends $pb.GeneratedMessage {
  factory MuteMemberReq({
    $core.String? cid,
    $core.String? uid,
    $fixnum.Int64? durationSec,
  }) {
    final result = MuteMemberReq._();
    if (cid != null) result.cid = cid;
    if (uid != null) result.uid = uid;
    if (durationSec != null) result.durationSec = durationSec;
    return result;
  }

  MuteMemberReq._();

  factory MuteMemberReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MuteMemberReq()..mergeFromBuffer(data, registry);
  factory MuteMemberReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MuteMemberReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MuteMemberReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: MuteMemberReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'uid')
    ..aInt64(3, _omitFieldNames ? '' : 'durationSec')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MuteMemberReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MuteMemberReq copyWith(void Function(MuteMemberReq) updates) =>
      super.copyWith((message) => updates(message as MuteMemberReq))
          as MuteMemberReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MuteMemberReq() / MuteMemberReq.new instead')
  static MuteMemberReq create() => MuteMemberReq._();
  static $pb.GeneratedMessage $_createMessage() => MuteMemberReq._();
  @$core.override
  MuteMemberReq createEmptyInstance() => MuteMemberReq._();
  @$core.pragma('dart2js:noInline')
  static MuteMemberReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MuteMemberReq>(
          MuteMemberReq.$_createMessage);
  static MuteMemberReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get uid => $_getSZ(1);
  @$pb.TagNumber(2)
  set uid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUid() => $_has(1);
  @$pb.TagNumber(2)
  void clearUid() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get durationSec => $_getI64(2);
  @$pb.TagNumber(3)
  set durationSec($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDurationSec() => $_has(2);
  @$pb.TagNumber(3)
  void clearDurationSec() => $_clearField(3);
}

class MuteAllReq extends $pb.GeneratedMessage {
  factory MuteAllReq({
    $core.String? cid,
    $core.bool? muteAll,
  }) {
    final result = MuteAllReq._();
    if (cid != null) result.cid = cid;
    if (muteAll != null) result.muteAll = muteAll;
    return result;
  }

  MuteAllReq._();

  factory MuteAllReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MuteAllReq()..mergeFromBuffer(data, registry);
  factory MuteAllReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MuteAllReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MuteAllReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: MuteAllReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOB(2, _omitFieldNames ? '' : 'muteAll')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MuteAllReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MuteAllReq copyWith(void Function(MuteAllReq) updates) =>
      super.copyWith((message) => updates(message as MuteAllReq)) as MuteAllReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MuteAllReq() / MuteAllReq.new instead')
  static MuteAllReq create() => MuteAllReq._();
  static $pb.GeneratedMessage $_createMessage() => MuteAllReq._();
  @$core.override
  MuteAllReq createEmptyInstance() => MuteAllReq._();
  @$core.pragma('dart2js:noInline')
  static MuteAllReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<MuteAllReq>(MuteAllReq.$_createMessage);
  static MuteAllReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.bool get muteAll => $_getBF(1);
  @$pb.TagNumber(2)
  set muteAll($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMuteAll() => $_has(1);
  @$pb.TagNumber(2)
  void clearMuteAll() => $_clearField(2);
}

class GetGroupReq extends $pb.GeneratedMessage {
  factory GetGroupReq({
    $core.String? cid,
  }) {
    final result = GetGroupReq._();
    if (cid != null) result.cid = cid;
    return result;
  }

  GetGroupReq._();

  factory GetGroupReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetGroupReq()..mergeFromBuffer(data, registry);
  factory GetGroupReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetGroupReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetGroupReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GetGroupReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetGroupReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetGroupReq copyWith(void Function(GetGroupReq) updates) =>
      super.copyWith((message) => updates(message as GetGroupReq))
          as GetGroupReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetGroupReq() / GetGroupReq.new instead')
  static GetGroupReq create() => GetGroupReq._();
  static $pb.GeneratedMessage $_createMessage() => GetGroupReq._();
  @$core.override
  GetGroupReq createEmptyInstance() => GetGroupReq._();
  @$core.pragma('dart2js:noInline')
  static GetGroupReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetGroupReq>(
          GetGroupReq.$_createMessage);
  static GetGroupReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);
}

class GetMembersReq extends $pb.GeneratedMessage {
  factory GetMembersReq({
    $core.String? cid,
    $core.String? cursor,
    $core.int? limit,
  }) {
    final result = GetMembersReq._();
    if (cid != null) result.cid = cid;
    if (cursor != null) result.cursor = cursor;
    if (limit != null) result.limit = limit;
    return result;
  }

  GetMembersReq._();

  factory GetMembersReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMembersReq()..mergeFromBuffer(data, registry);
  factory GetMembersReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMembersReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMembersReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GetMembersReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'cursor')
    ..aI(3, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMembersReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMembersReq copyWith(void Function(GetMembersReq) updates) =>
      super.copyWith((message) => updates(message as GetMembersReq))
          as GetMembersReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMembersReq() / GetMembersReq.new instead')
  static GetMembersReq create() => GetMembersReq._();
  static $pb.GeneratedMessage $_createMessage() => GetMembersReq._();
  @$core.override
  GetMembersReq createEmptyInstance() => GetMembersReq._();
  @$core.pragma('dart2js:noInline')
  static GetMembersReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMembersReq>(
          GetMembersReq.$_createMessage);
  static GetMembersReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get cursor => $_getSZ(1);
  @$pb.TagNumber(2)
  set cursor($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCursor() => $_has(1);
  @$pb.TagNumber(2)
  void clearCursor() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get limit => $_getIZ(2);
  @$pb.TagNumber(3)
  set limit($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLimit() => $_has(2);
  @$pb.TagNumber(3)
  void clearLimit() => $_clearField(3);
}

class GetMembersResp extends $pb.GeneratedMessage {
  factory GetMembersResp({
    $core.Iterable<GroupMember>? members,
    $core.String? nextCursor,
    $fixnum.Int64? memberVersion,
  }) {
    final result = GetMembersResp._();
    if (members != null) result.members.addAll(members);
    if (nextCursor != null) result.nextCursor = nextCursor;
    if (memberVersion != null) result.memberVersion = memberVersion;
    return result;
  }

  GetMembersResp._();

  factory GetMembersResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMembersResp()..mergeFromBuffer(data, registry);
  factory GetMembersResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMembersResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMembersResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GetMembersResp.$_createMessage)
    ..pPM<GroupMember>(1, _omitFieldNames ? '' : 'members',
        subBuilder: GroupMember.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextCursor')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'memberVersion', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMembersResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMembersResp copyWith(void Function(GetMembersResp) updates) =>
      super.copyWith((message) => updates(message as GetMembersResp))
          as GetMembersResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMembersResp() / GetMembersResp.new instead')
  static GetMembersResp create() => GetMembersResp._();
  static $pb.GeneratedMessage $_createMessage() => GetMembersResp._();
  @$core.override
  GetMembersResp createEmptyInstance() => GetMembersResp._();
  @$core.pragma('dart2js:noInline')
  static GetMembersResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMembersResp>(
          GetMembersResp.$_createMessage);
  static GetMembersResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<GroupMember> get members => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextCursor => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextCursor($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextCursor() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextCursor() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get memberVersion => $_getI64(2);
  @$pb.TagNumber(3)
  set memberVersion($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMemberVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearMemberVersion() => $_clearField(3);
}

/// GET_CONVERSATION (cmd 303)
class GetConversationReq extends $pb.GeneratedMessage {
  factory GetConversationReq({
    $core.String? cid,
  }) {
    final result = GetConversationReq._();
    if (cid != null) result.cid = cid;
    return result;
  }

  GetConversationReq._();

  factory GetConversationReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetConversationReq()..mergeFromBuffer(data, registry);
  factory GetConversationReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetConversationReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetConversationReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.channel.v1'),
      createEmptyInstance: GetConversationReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetConversationReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetConversationReq copyWith(void Function(GetConversationReq) updates) =>
      super.copyWith((message) => updates(message as GetConversationReq))
          as GetConversationReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetConversationReq() / GetConversationReq.new instead')
  static GetConversationReq create() => GetConversationReq._();
  static $pb.GeneratedMessage $_createMessage() => GetConversationReq._();
  @$core.override
  GetConversationReq createEmptyInstance() => GetConversationReq._();
  @$core.pragma('dart2js:noInline')
  static GetConversationReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetConversationReq>(
          GetConversationReq.$_createMessage);
  static GetConversationReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
