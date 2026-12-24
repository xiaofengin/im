// This is a generated file - do not edit.
//
// Generated from im/event/v1/event.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../../channel/v1/channel.pb.dart' as $1;
import '../../message/v1/message.pb.dart' as $0;
import '../../user/v1/user.pb.dart' as $2;
import 'event.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'event.pbenum.dart';

enum Event_Payload {
  messageNew,
  messageEdited,
  messageRecalled,
  messageDeleted,
  channelCreated,
  channelUpdated,
  channelOwnerTransferred,
  channelDismissed,
  membersAdded,
  membersRemoved,
  memberUpdated,
  conversationRead,
  conversationSettings,
  conversationCleared,
  conversationLeft,
  messageHidden,
  userProfileUpdated,
  peerRead,
  channelNotify,
  customSignal,
  notSet
}

/// 统一事件结构（cmd 400 推送、cmd 300/301 同步都返回这个）。
/// 幂等应用：会话事件按 (cid, channel_seq)，用户事件按 user_seq。
class Event extends $pb.GeneratedMessage {
  factory Event({
    EventType? type,
    $core.String? cid,
    $fixnum.Int64? channelSeq,
    $fixnum.Int64? userSeq,
    $fixnum.Int64? msgIndex,
    $core.String? operatorUid,
    $fixnum.Int64? createdAt,
    $0.Message? messageNew,
    MessageEdited? messageEdited,
    MessageRecalled? messageRecalled,
    MessageDeleted? messageDeleted,
    $1.GroupInfo? channelCreated,
    ChannelUpdated? channelUpdated,
    OwnerTransferred? channelOwnerTransferred,
    ChannelDismissed? channelDismissed,
    MembersAdded? membersAdded,
    MembersRemoved? membersRemoved,
    MemberUpdated? memberUpdated,
    ConversationRead? conversationRead,
    ConversationSettings? conversationSettings,
    ConversationCleared? conversationCleared,
    ConversationLeft? conversationLeft,
    MessageHidden? messageHidden,
    $2.User? userProfileUpdated,
    PeerRead? peerRead,
    ChannelNotify? channelNotify,
    CustomSignal? customSignal,
  }) {
    final result = Event._();
    if (type != null) result.type = type;
    if (cid != null) result.cid = cid;
    if (channelSeq != null) result.channelSeq = channelSeq;
    if (userSeq != null) result.userSeq = userSeq;
    if (msgIndex != null) result.msgIndex = msgIndex;
    if (operatorUid != null) result.operatorUid = operatorUid;
    if (createdAt != null) result.createdAt = createdAt;
    if (messageNew != null) result.messageNew = messageNew;
    if (messageEdited != null) result.messageEdited = messageEdited;
    if (messageRecalled != null) result.messageRecalled = messageRecalled;
    if (messageDeleted != null) result.messageDeleted = messageDeleted;
    if (channelCreated != null) result.channelCreated = channelCreated;
    if (channelUpdated != null) result.channelUpdated = channelUpdated;
    if (channelOwnerTransferred != null)
      result.channelOwnerTransferred = channelOwnerTransferred;
    if (channelDismissed != null) result.channelDismissed = channelDismissed;
    if (membersAdded != null) result.membersAdded = membersAdded;
    if (membersRemoved != null) result.membersRemoved = membersRemoved;
    if (memberUpdated != null) result.memberUpdated = memberUpdated;
    if (conversationRead != null) result.conversationRead = conversationRead;
    if (conversationSettings != null)
      result.conversationSettings = conversationSettings;
    if (conversationCleared != null)
      result.conversationCleared = conversationCleared;
    if (conversationLeft != null) result.conversationLeft = conversationLeft;
    if (messageHidden != null) result.messageHidden = messageHidden;
    if (userProfileUpdated != null)
      result.userProfileUpdated = userProfileUpdated;
    if (peerRead != null) result.peerRead = peerRead;
    if (channelNotify != null) result.channelNotify = channelNotify;
    if (customSignal != null) result.customSignal = customSignal;
    return result;
  }

  Event._();

  factory Event.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Event()..mergeFromBuffer(data, registry);
  factory Event.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Event()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, Event_Payload> _Event_PayloadByTag = {
    101: Event_Payload.messageNew,
    102: Event_Payload.messageEdited,
    103: Event_Payload.messageRecalled,
    104: Event_Payload.messageDeleted,
    110: Event_Payload.channelCreated,
    111: Event_Payload.channelUpdated,
    112: Event_Payload.channelOwnerTransferred,
    113: Event_Payload.channelDismissed,
    120: Event_Payload.membersAdded,
    121: Event_Payload.membersRemoved,
    122: Event_Payload.memberUpdated,
    201: Event_Payload.conversationRead,
    202: Event_Payload.conversationSettings,
    203: Event_Payload.conversationCleared,
    204: Event_Payload.conversationLeft,
    205: Event_Payload.messageHidden,
    230: Event_Payload.userProfileUpdated,
    301: Event_Payload.peerRead,
    302: Event_Payload.channelNotify,
    303: Event_Payload.customSignal,
    0: Event_Payload.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Event',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: Event.$_createMessage)
    ..oo(0, [
      101,
      102,
      103,
      104,
      110,
      111,
      112,
      113,
      120,
      121,
      122,
      201,
      202,
      203,
      204,
      205,
      230,
      301,
      302,
      303
    ])
    ..aE<EventType>(1, _omitFieldNames ? '' : 'type',
        enumValues: EventType.values)
    ..aOS(2, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'channelSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(4, _omitFieldNames ? '' : 'userSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'msgIndex', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(6, _omitFieldNames ? '' : 'operatorUid')
    ..aInt64(7, _omitFieldNames ? '' : 'createdAt')
    ..aOM<$0.Message>(101, _omitFieldNames ? '' : 'messageNew',
        subBuilder: $0.Message.$_createMessage)
    ..aOM<MessageEdited>(102, _omitFieldNames ? '' : 'messageEdited',
        subBuilder: MessageEdited.$_createMessage)
    ..aOM<MessageRecalled>(103, _omitFieldNames ? '' : 'messageRecalled',
        subBuilder: MessageRecalled.$_createMessage)
    ..aOM<MessageDeleted>(104, _omitFieldNames ? '' : 'messageDeleted',
        subBuilder: MessageDeleted.$_createMessage)
    ..aOM<$1.GroupInfo>(110, _omitFieldNames ? '' : 'channelCreated',
        subBuilder: $1.GroupInfo.$_createMessage)
    ..aOM<ChannelUpdated>(111, _omitFieldNames ? '' : 'channelUpdated',
        subBuilder: ChannelUpdated.$_createMessage)
    ..aOM<OwnerTransferred>(
        112, _omitFieldNames ? '' : 'channelOwnerTransferred',
        subBuilder: OwnerTransferred.$_createMessage)
    ..aOM<ChannelDismissed>(113, _omitFieldNames ? '' : 'channelDismissed',
        subBuilder: ChannelDismissed.$_createMessage)
    ..aOM<MembersAdded>(120, _omitFieldNames ? '' : 'membersAdded',
        subBuilder: MembersAdded.$_createMessage)
    ..aOM<MembersRemoved>(121, _omitFieldNames ? '' : 'membersRemoved',
        subBuilder: MembersRemoved.$_createMessage)
    ..aOM<MemberUpdated>(122, _omitFieldNames ? '' : 'memberUpdated',
        subBuilder: MemberUpdated.$_createMessage)
    ..aOM<ConversationRead>(201, _omitFieldNames ? '' : 'conversationRead',
        subBuilder: ConversationRead.$_createMessage)
    ..aOM<ConversationSettings>(
        202, _omitFieldNames ? '' : 'conversationSettings',
        subBuilder: ConversationSettings.$_createMessage)
    ..aOM<ConversationCleared>(
        203, _omitFieldNames ? '' : 'conversationCleared',
        subBuilder: ConversationCleared.$_createMessage)
    ..aOM<ConversationLeft>(204, _omitFieldNames ? '' : 'conversationLeft',
        subBuilder: ConversationLeft.$_createMessage)
    ..aOM<MessageHidden>(205, _omitFieldNames ? '' : 'messageHidden',
        subBuilder: MessageHidden.$_createMessage)
    ..aOM<$2.User>(230, _omitFieldNames ? '' : 'userProfileUpdated',
        subBuilder: $2.User.$_createMessage)
    ..aOM<PeerRead>(301, _omitFieldNames ? '' : 'peerRead',
        subBuilder: PeerRead.$_createMessage)
    ..aOM<ChannelNotify>(302, _omitFieldNames ? '' : 'channelNotify',
        subBuilder: ChannelNotify.$_createMessage)
    ..aOM<CustomSignal>(303, _omitFieldNames ? '' : 'customSignal',
        subBuilder: CustomSignal.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Event clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Event copyWith(void Function(Event) updates) =>
      super.copyWith((message) => updates(message as Event)) as Event;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Event() / Event.new instead')
  static Event create() => Event._();
  static $pb.GeneratedMessage $_createMessage() => Event._();
  @$core.override
  Event createEmptyInstance() => Event._();
  @$core.pragma('dart2js:noInline')
  static Event getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Event>(Event.$_createMessage);
  static Event? _defaultInstance;

  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(104)
  @$pb.TagNumber(110)
  @$pb.TagNumber(111)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(120)
  @$pb.TagNumber(121)
  @$pb.TagNumber(122)
  @$pb.TagNumber(201)
  @$pb.TagNumber(202)
  @$pb.TagNumber(203)
  @$pb.TagNumber(204)
  @$pb.TagNumber(205)
  @$pb.TagNumber(230)
  @$pb.TagNumber(301)
  @$pb.TagNumber(302)
  @$pb.TagNumber(303)
  Event_Payload whichPayload() => _Event_PayloadByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(101)
  @$pb.TagNumber(102)
  @$pb.TagNumber(103)
  @$pb.TagNumber(104)
  @$pb.TagNumber(110)
  @$pb.TagNumber(111)
  @$pb.TagNumber(112)
  @$pb.TagNumber(113)
  @$pb.TagNumber(120)
  @$pb.TagNumber(121)
  @$pb.TagNumber(122)
  @$pb.TagNumber(201)
  @$pb.TagNumber(202)
  @$pb.TagNumber(203)
  @$pb.TagNumber(204)
  @$pb.TagNumber(205)
  @$pb.TagNumber(230)
  @$pb.TagNumber(301)
  @$pb.TagNumber(302)
  @$pb.TagNumber(303)
  void clearPayload() => $_clearField($_whichOneof(0));

  @$pb.TagNumber(1)
  EventType get type => $_getN(0);
  @$pb.TagNumber(1)
  set type(EventType value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasType() => $_has(0);
  @$pb.TagNumber(1)
  void clearType() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get cid => $_getSZ(1);
  @$pb.TagNumber(2)
  set cid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCid() => $_has(1);
  @$pb.TagNumber(2)
  void clearCid() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get channelSeq => $_getI64(2);
  @$pb.TagNumber(3)
  set channelSeq($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasChannelSeq() => $_has(2);
  @$pb.TagNumber(3)
  void clearChannelSeq() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get userSeq => $_getI64(3);
  @$pb.TagNumber(4)
  set userSeq($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasUserSeq() => $_has(3);
  @$pb.TagNumber(4)
  void clearUserSeq() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get msgIndex => $_getI64(4);
  @$pb.TagNumber(5)
  set msgIndex($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMsgIndex() => $_has(4);
  @$pb.TagNumber(5)
  void clearMsgIndex() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get operatorUid => $_getSZ(5);
  @$pb.TagNumber(6)
  set operatorUid($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasOperatorUid() => $_has(5);
  @$pb.TagNumber(6)
  void clearOperatorUid() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get createdAt => $_getI64(6);
  @$pb.TagNumber(7)
  set createdAt($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasCreatedAt() => $_has(6);
  @$pb.TagNumber(7)
  void clearCreatedAt() => $_clearField(7);

  @$pb.TagNumber(101)
  $0.Message get messageNew => $_getN(7);
  @$pb.TagNumber(101)
  set messageNew($0.Message value) => $_setField(101, value);
  @$pb.TagNumber(101)
  $core.bool hasMessageNew() => $_has(7);
  @$pb.TagNumber(101)
  void clearMessageNew() => $_clearField(101);
  @$pb.TagNumber(101)
  $0.Message ensureMessageNew() => $_ensure(7);

  @$pb.TagNumber(102)
  MessageEdited get messageEdited => $_getN(8);
  @$pb.TagNumber(102)
  set messageEdited(MessageEdited value) => $_setField(102, value);
  @$pb.TagNumber(102)
  $core.bool hasMessageEdited() => $_has(8);
  @$pb.TagNumber(102)
  void clearMessageEdited() => $_clearField(102);
  @$pb.TagNumber(102)
  MessageEdited ensureMessageEdited() => $_ensure(8);

  @$pb.TagNumber(103)
  MessageRecalled get messageRecalled => $_getN(9);
  @$pb.TagNumber(103)
  set messageRecalled(MessageRecalled value) => $_setField(103, value);
  @$pb.TagNumber(103)
  $core.bool hasMessageRecalled() => $_has(9);
  @$pb.TagNumber(103)
  void clearMessageRecalled() => $_clearField(103);
  @$pb.TagNumber(103)
  MessageRecalled ensureMessageRecalled() => $_ensure(9);

  @$pb.TagNumber(104)
  MessageDeleted get messageDeleted => $_getN(10);
  @$pb.TagNumber(104)
  set messageDeleted(MessageDeleted value) => $_setField(104, value);
  @$pb.TagNumber(104)
  $core.bool hasMessageDeleted() => $_has(10);
  @$pb.TagNumber(104)
  void clearMessageDeleted() => $_clearField(104);
  @$pb.TagNumber(104)
  MessageDeleted ensureMessageDeleted() => $_ensure(10);

  @$pb.TagNumber(110)
  $1.GroupInfo get channelCreated => $_getN(11);
  @$pb.TagNumber(110)
  set channelCreated($1.GroupInfo value) => $_setField(110, value);
  @$pb.TagNumber(110)
  $core.bool hasChannelCreated() => $_has(11);
  @$pb.TagNumber(110)
  void clearChannelCreated() => $_clearField(110);
  @$pb.TagNumber(110)
  $1.GroupInfo ensureChannelCreated() => $_ensure(11);

  @$pb.TagNumber(111)
  ChannelUpdated get channelUpdated => $_getN(12);
  @$pb.TagNumber(111)
  set channelUpdated(ChannelUpdated value) => $_setField(111, value);
  @$pb.TagNumber(111)
  $core.bool hasChannelUpdated() => $_has(12);
  @$pb.TagNumber(111)
  void clearChannelUpdated() => $_clearField(111);
  @$pb.TagNumber(111)
  ChannelUpdated ensureChannelUpdated() => $_ensure(12);

  @$pb.TagNumber(112)
  OwnerTransferred get channelOwnerTransferred => $_getN(13);
  @$pb.TagNumber(112)
  set channelOwnerTransferred(OwnerTransferred value) => $_setField(112, value);
  @$pb.TagNumber(112)
  $core.bool hasChannelOwnerTransferred() => $_has(13);
  @$pb.TagNumber(112)
  void clearChannelOwnerTransferred() => $_clearField(112);
  @$pb.TagNumber(112)
  OwnerTransferred ensureChannelOwnerTransferred() => $_ensure(13);

  @$pb.TagNumber(113)
  ChannelDismissed get channelDismissed => $_getN(14);
  @$pb.TagNumber(113)
  set channelDismissed(ChannelDismissed value) => $_setField(113, value);
  @$pb.TagNumber(113)
  $core.bool hasChannelDismissed() => $_has(14);
  @$pb.TagNumber(113)
  void clearChannelDismissed() => $_clearField(113);
  @$pb.TagNumber(113)
  ChannelDismissed ensureChannelDismissed() => $_ensure(14);

  @$pb.TagNumber(120)
  MembersAdded get membersAdded => $_getN(15);
  @$pb.TagNumber(120)
  set membersAdded(MembersAdded value) => $_setField(120, value);
  @$pb.TagNumber(120)
  $core.bool hasMembersAdded() => $_has(15);
  @$pb.TagNumber(120)
  void clearMembersAdded() => $_clearField(120);
  @$pb.TagNumber(120)
  MembersAdded ensureMembersAdded() => $_ensure(15);

  @$pb.TagNumber(121)
  MembersRemoved get membersRemoved => $_getN(16);
  @$pb.TagNumber(121)
  set membersRemoved(MembersRemoved value) => $_setField(121, value);
  @$pb.TagNumber(121)
  $core.bool hasMembersRemoved() => $_has(16);
  @$pb.TagNumber(121)
  void clearMembersRemoved() => $_clearField(121);
  @$pb.TagNumber(121)
  MembersRemoved ensureMembersRemoved() => $_ensure(16);

  @$pb.TagNumber(122)
  MemberUpdated get memberUpdated => $_getN(17);
  @$pb.TagNumber(122)
  set memberUpdated(MemberUpdated value) => $_setField(122, value);
  @$pb.TagNumber(122)
  $core.bool hasMemberUpdated() => $_has(17);
  @$pb.TagNumber(122)
  void clearMemberUpdated() => $_clearField(122);
  @$pb.TagNumber(122)
  MemberUpdated ensureMemberUpdated() => $_ensure(17);

  @$pb.TagNumber(201)
  ConversationRead get conversationRead => $_getN(18);
  @$pb.TagNumber(201)
  set conversationRead(ConversationRead value) => $_setField(201, value);
  @$pb.TagNumber(201)
  $core.bool hasConversationRead() => $_has(18);
  @$pb.TagNumber(201)
  void clearConversationRead() => $_clearField(201);
  @$pb.TagNumber(201)
  ConversationRead ensureConversationRead() => $_ensure(18);

  @$pb.TagNumber(202)
  ConversationSettings get conversationSettings => $_getN(19);
  @$pb.TagNumber(202)
  set conversationSettings(ConversationSettings value) =>
      $_setField(202, value);
  @$pb.TagNumber(202)
  $core.bool hasConversationSettings() => $_has(19);
  @$pb.TagNumber(202)
  void clearConversationSettings() => $_clearField(202);
  @$pb.TagNumber(202)
  ConversationSettings ensureConversationSettings() => $_ensure(19);

  @$pb.TagNumber(203)
  ConversationCleared get conversationCleared => $_getN(20);
  @$pb.TagNumber(203)
  set conversationCleared(ConversationCleared value) => $_setField(203, value);
  @$pb.TagNumber(203)
  $core.bool hasConversationCleared() => $_has(20);
  @$pb.TagNumber(203)
  void clearConversationCleared() => $_clearField(203);
  @$pb.TagNumber(203)
  ConversationCleared ensureConversationCleared() => $_ensure(20);

  @$pb.TagNumber(204)
  ConversationLeft get conversationLeft => $_getN(21);
  @$pb.TagNumber(204)
  set conversationLeft(ConversationLeft value) => $_setField(204, value);
  @$pb.TagNumber(204)
  $core.bool hasConversationLeft() => $_has(21);
  @$pb.TagNumber(204)
  void clearConversationLeft() => $_clearField(204);
  @$pb.TagNumber(204)
  ConversationLeft ensureConversationLeft() => $_ensure(21);

  @$pb.TagNumber(205)
  MessageHidden get messageHidden => $_getN(22);
  @$pb.TagNumber(205)
  set messageHidden(MessageHidden value) => $_setField(205, value);
  @$pb.TagNumber(205)
  $core.bool hasMessageHidden() => $_has(22);
  @$pb.TagNumber(205)
  void clearMessageHidden() => $_clearField(205);
  @$pb.TagNumber(205)
  MessageHidden ensureMessageHidden() => $_ensure(22);

  @$pb.TagNumber(230)
  $2.User get userProfileUpdated => $_getN(23);
  @$pb.TagNumber(230)
  set userProfileUpdated($2.User value) => $_setField(230, value);
  @$pb.TagNumber(230)
  $core.bool hasUserProfileUpdated() => $_has(23);
  @$pb.TagNumber(230)
  void clearUserProfileUpdated() => $_clearField(230);
  @$pb.TagNumber(230)
  $2.User ensureUserProfileUpdated() => $_ensure(23);

  @$pb.TagNumber(301)
  PeerRead get peerRead => $_getN(24);
  @$pb.TagNumber(301)
  set peerRead(PeerRead value) => $_setField(301, value);
  @$pb.TagNumber(301)
  $core.bool hasPeerRead() => $_has(24);
  @$pb.TagNumber(301)
  void clearPeerRead() => $_clearField(301);
  @$pb.TagNumber(301)
  PeerRead ensurePeerRead() => $_ensure(24);

  @$pb.TagNumber(302)
  ChannelNotify get channelNotify => $_getN(25);
  @$pb.TagNumber(302)
  set channelNotify(ChannelNotify value) => $_setField(302, value);
  @$pb.TagNumber(302)
  $core.bool hasChannelNotify() => $_has(25);
  @$pb.TagNumber(302)
  void clearChannelNotify() => $_clearField(302);
  @$pb.TagNumber(302)
  ChannelNotify ensureChannelNotify() => $_ensure(25);

  @$pb.TagNumber(303)
  CustomSignal get customSignal => $_getN(26);
  @$pb.TagNumber(303)
  set customSignal(CustomSignal value) => $_setField(303, value);
  @$pb.TagNumber(303)
  $core.bool hasCustomSignal() => $_has(26);
  @$pb.TagNumber(303)
  void clearCustomSignal() => $_clearField(303);
  @$pb.TagNumber(303)
  CustomSignal ensureCustomSignal() => $_ensure(26);
}

/// 事件推送帧（cmd 400 的 body）。可批量，一次连接写入更高效。
class EventPush extends $pb.GeneratedMessage {
  factory EventPush({
    $core.Iterable<Event>? events,
  }) {
    final result = EventPush._();
    if (events != null) result.events.addAll(events);
    return result;
  }

  EventPush._();

  factory EventPush.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventPush()..mergeFromBuffer(data, registry);
  factory EventPush.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EventPush()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EventPush',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: EventPush.$_createMessage)
    ..pPM<Event>(1, _omitFieldNames ? '' : 'events',
        subBuilder: Event.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventPush clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EventPush copyWith(void Function(EventPush) updates) =>
      super.copyWith((message) => updates(message as EventPush)) as EventPush;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EventPush() / EventPush.new instead')
  static EventPush create() => EventPush._();
  static $pb.GeneratedMessage $_createMessage() => EventPush._();
  @$core.override
  EventPush createEmptyInstance() => EventPush._();
  @$core.pragma('dart2js:noInline')
  static EventPush getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EventPush>(EventPush.$_createMessage);
  static EventPush? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<Event> get events => $_getList(0);
}

class MessageEdited extends $pb.GeneratedMessage {
  factory MessageEdited({
    $fixnum.Int64? seq,
    $core.List<$core.int>? content,
    $core.int? version,
    $fixnum.Int64? editedAt,
  }) {
    final result = MessageEdited._();
    if (seq != null) result.seq = seq;
    if (content != null) result.content = content;
    if (version != null) result.version = version;
    if (editedAt != null) result.editedAt = editedAt;
    return result;
  }

  MessageEdited._();

  factory MessageEdited.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageEdited()..mergeFromBuffer(data, registry);
  factory MessageEdited.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageEdited()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MessageEdited',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MessageEdited.$_createMessage)
    ..a<$fixnum.Int64>(1, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'content', $pb.PbFieldType.OY)
    ..aI(3, _omitFieldNames ? '' : 'version', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(4, _omitFieldNames ? '' : 'editedAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageEdited clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageEdited copyWith(void Function(MessageEdited) updates) =>
      super.copyWith((message) => updates(message as MessageEdited))
          as MessageEdited;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MessageEdited() / MessageEdited.new instead')
  static MessageEdited create() => MessageEdited._();
  static $pb.GeneratedMessage $_createMessage() => MessageEdited._();
  @$core.override
  MessageEdited createEmptyInstance() => MessageEdited._();
  @$core.pragma('dart2js:noInline')
  static MessageEdited getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MessageEdited>(
          MessageEdited.$_createMessage);
  static MessageEdited? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get seq => $_getI64(0);
  @$pb.TagNumber(1)
  set seq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get content => $_getN(1);
  @$pb.TagNumber(2)
  set content($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasContent() => $_has(1);
  @$pb.TagNumber(2)
  void clearContent() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get version => $_getIZ(2);
  @$pb.TagNumber(3)
  set version($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get editedAt => $_getI64(3);
  @$pb.TagNumber(4)
  set editedAt($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasEditedAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearEditedAt() => $_clearField(4);
}

class MessageRecalled extends $pb.GeneratedMessage {
  factory MessageRecalled({
    $fixnum.Int64? seq,
  }) {
    final result = MessageRecalled._();
    if (seq != null) result.seq = seq;
    return result;
  }

  MessageRecalled._();

  factory MessageRecalled.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageRecalled()..mergeFromBuffer(data, registry);
  factory MessageRecalled.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageRecalled()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MessageRecalled',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MessageRecalled.$_createMessage)
    ..a<$fixnum.Int64>(1, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageRecalled clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageRecalled copyWith(void Function(MessageRecalled) updates) =>
      super.copyWith((message) => updates(message as MessageRecalled))
          as MessageRecalled;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MessageRecalled() / MessageRecalled.new instead')
  static MessageRecalled create() => MessageRecalled._();
  static $pb.GeneratedMessage $_createMessage() => MessageRecalled._();
  @$core.override
  MessageRecalled createEmptyInstance() => MessageRecalled._();
  @$core.pragma('dart2js:noInline')
  static MessageRecalled getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MessageRecalled>(
          MessageRecalled.$_createMessage);
  static MessageRecalled? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get seq => $_getI64(0);
  @$pb.TagNumber(1)
  set seq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearSeq() => $_clearField(1);
}

class MessageDeleted extends $pb.GeneratedMessage {
  factory MessageDeleted({
    $core.Iterable<$fixnum.Int64>? seq,
  }) {
    final result = MessageDeleted._();
    if (seq != null) result.seq.addAll(seq);
    return result;
  }

  MessageDeleted._();

  factory MessageDeleted.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageDeleted()..mergeFromBuffer(data, registry);
  factory MessageDeleted.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageDeleted()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MessageDeleted',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MessageDeleted.$_createMessage)
    ..p<$fixnum.Int64>(1, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.KU6)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageDeleted clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageDeleted copyWith(void Function(MessageDeleted) updates) =>
      super.copyWith((message) => updates(message as MessageDeleted))
          as MessageDeleted;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MessageDeleted() / MessageDeleted.new instead')
  static MessageDeleted create() => MessageDeleted._();
  static $pb.GeneratedMessage $_createMessage() => MessageDeleted._();
  @$core.override
  MessageDeleted createEmptyInstance() => MessageDeleted._();
  @$core.pragma('dart2js:noInline')
  static MessageDeleted getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MessageDeleted>(
          MessageDeleted.$_createMessage);
  static MessageDeleted? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$fixnum.Int64> get seq => $_getList(0);
}

class ChannelUpdated extends $pb.GeneratedMessage {
  factory ChannelUpdated({
    $core.String? name,
    $core.String? avatar,
    $core.String? notice,
    $core.int? inviteMode,
    $core.bool? muteAll,
    $core.List<$core.int>? extra,
  }) {
    final result = ChannelUpdated._();
    if (name != null) result.name = name;
    if (avatar != null) result.avatar = avatar;
    if (notice != null) result.notice = notice;
    if (inviteMode != null) result.inviteMode = inviteMode;
    if (muteAll != null) result.muteAll = muteAll;
    if (extra != null) result.extra = extra;
    return result;
  }

  ChannelUpdated._();

  factory ChannelUpdated.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelUpdated()..mergeFromBuffer(data, registry);
  factory ChannelUpdated.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelUpdated()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChannelUpdated',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ChannelUpdated.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'name')
    ..aOS(2, _omitFieldNames ? '' : 'avatar')
    ..aOS(3, _omitFieldNames ? '' : 'notice')
    ..aI(4, _omitFieldNames ? '' : 'inviteMode', fieldType: $pb.PbFieldType.OU3)
    ..aOB(5, _omitFieldNames ? '' : 'muteAll')
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelUpdated clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelUpdated copyWith(void Function(ChannelUpdated) updates) =>
      super.copyWith((message) => updates(message as ChannelUpdated))
          as ChannelUpdated;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ChannelUpdated() / ChannelUpdated.new instead')
  static ChannelUpdated create() => ChannelUpdated._();
  static $pb.GeneratedMessage $_createMessage() => ChannelUpdated._();
  @$core.override
  ChannelUpdated createEmptyInstance() => ChannelUpdated._();
  @$core.pragma('dart2js:noInline')
  static ChannelUpdated getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ChannelUpdated>(
          ChannelUpdated.$_createMessage);
  static ChannelUpdated? _defaultInstance;

  /// 只设置有变化的字段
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
  $core.int get inviteMode => $_getIZ(3);
  @$pb.TagNumber(4)
  set inviteMode($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasInviteMode() => $_has(3);
  @$pb.TagNumber(4)
  void clearInviteMode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get muteAll => $_getBF(4);
  @$pb.TagNumber(5)
  set muteAll($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMuteAll() => $_has(4);
  @$pb.TagNumber(5)
  void clearMuteAll() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get extra => $_getN(5);
  @$pb.TagNumber(6)
  set extra($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasExtra() => $_has(5);
  @$pb.TagNumber(6)
  void clearExtra() => $_clearField(6);
}

/// 群解散，载荷为空。
class ChannelDismissed extends $pb.GeneratedMessage {
  factory ChannelDismissed() => ChannelDismissed._();

  ChannelDismissed._();

  factory ChannelDismissed.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelDismissed()..mergeFromBuffer(data, registry);
  factory ChannelDismissed.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelDismissed()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChannelDismissed',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ChannelDismissed.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelDismissed clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelDismissed copyWith(void Function(ChannelDismissed) updates) =>
      super.copyWith((message) => updates(message as ChannelDismissed))
          as ChannelDismissed;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ChannelDismissed() / ChannelDismissed.new instead')
  static ChannelDismissed create() => ChannelDismissed._();
  static $pb.GeneratedMessage $_createMessage() => ChannelDismissed._();
  @$core.override
  ChannelDismissed createEmptyInstance() => ChannelDismissed._();
  @$core.pragma('dart2js:noInline')
  static ChannelDismissed getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ChannelDismissed>(
          ChannelDismissed.$_createMessage);
  static ChannelDismissed? _defaultInstance;
}

class OwnerTransferred extends $pb.GeneratedMessage {
  factory OwnerTransferred({
    $core.String? oldOwnerUid,
    $core.String? newOwnerUid,
  }) {
    final result = OwnerTransferred._();
    if (oldOwnerUid != null) result.oldOwnerUid = oldOwnerUid;
    if (newOwnerUid != null) result.newOwnerUid = newOwnerUid;
    return result;
  }

  OwnerTransferred._();

  factory OwnerTransferred.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OwnerTransferred()..mergeFromBuffer(data, registry);
  factory OwnerTransferred.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      OwnerTransferred()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'OwnerTransferred',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: OwnerTransferred.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'oldOwnerUid')
    ..aOS(2, _omitFieldNames ? '' : 'newOwnerUid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OwnerTransferred clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  OwnerTransferred copyWith(void Function(OwnerTransferred) updates) =>
      super.copyWith((message) => updates(message as OwnerTransferred))
          as OwnerTransferred;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use OwnerTransferred() / OwnerTransferred.new instead')
  static OwnerTransferred create() => OwnerTransferred._();
  static $pb.GeneratedMessage $_createMessage() => OwnerTransferred._();
  @$core.override
  OwnerTransferred createEmptyInstance() => OwnerTransferred._();
  @$core.pragma('dart2js:noInline')
  static OwnerTransferred getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<OwnerTransferred>(
          OwnerTransferred.$_createMessage);
  static OwnerTransferred? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get oldOwnerUid => $_getSZ(0);
  @$pb.TagNumber(1)
  set oldOwnerUid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOldOwnerUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearOldOwnerUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get newOwnerUid => $_getSZ(1);
  @$pb.TagNumber(2)
  set newOwnerUid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNewOwnerUid() => $_has(1);
  @$pb.TagNumber(2)
  void clearNewOwnerUid() => $_clearField(2);
}

class MembersAdded extends $pb.GeneratedMessage {
  factory MembersAdded({
    $core.Iterable<$1.GroupMember>? members,
  }) {
    final result = MembersAdded._();
    if (members != null) result.members.addAll(members);
    return result;
  }

  MembersAdded._();

  factory MembersAdded.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MembersAdded()..mergeFromBuffer(data, registry);
  factory MembersAdded.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MembersAdded()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MembersAdded',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MembersAdded.$_createMessage)
    ..pPM<$1.GroupMember>(1, _omitFieldNames ? '' : 'members',
        subBuilder: $1.GroupMember.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MembersAdded clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MembersAdded copyWith(void Function(MembersAdded) updates) =>
      super.copyWith((message) => updates(message as MembersAdded))
          as MembersAdded;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MembersAdded() / MembersAdded.new instead')
  static MembersAdded create() => MembersAdded._();
  static $pb.GeneratedMessage $_createMessage() => MembersAdded._();
  @$core.override
  MembersAdded createEmptyInstance() => MembersAdded._();
  @$core.pragma('dart2js:noInline')
  static MembersAdded getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MembersAdded>(
          MembersAdded.$_createMessage);
  static MembersAdded? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$1.GroupMember> get members => $_getList(0);
}

class MembersRemoved extends $pb.GeneratedMessage {
  factory MembersRemoved({
    $core.Iterable<$core.String>? uids,
    $core.int? reason,
  }) {
    final result = MembersRemoved._();
    if (uids != null) result.uids.addAll(uids);
    if (reason != null) result.reason = reason;
    return result;
  }

  MembersRemoved._();

  factory MembersRemoved.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MembersRemoved()..mergeFromBuffer(data, registry);
  factory MembersRemoved.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MembersRemoved()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MembersRemoved',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MembersRemoved.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'uids')
    ..aI(2, _omitFieldNames ? '' : 'reason', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MembersRemoved clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MembersRemoved copyWith(void Function(MembersRemoved) updates) =>
      super.copyWith((message) => updates(message as MembersRemoved))
          as MembersRemoved;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MembersRemoved() / MembersRemoved.new instead')
  static MembersRemoved create() => MembersRemoved._();
  static $pb.GeneratedMessage $_createMessage() => MembersRemoved._();
  @$core.override
  MembersRemoved createEmptyInstance() => MembersRemoved._();
  @$core.pragma('dart2js:noInline')
  static MembersRemoved getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MembersRemoved>(
          MembersRemoved.$_createMessage);
  static MembersRemoved? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get uids => $_getList(0);

  @$pb.TagNumber(2)
  $core.int get reason => $_getIZ(1);
  @$pb.TagNumber(2)
  set reason($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);
}

class MemberUpdated extends $pb.GeneratedMessage {
  factory MemberUpdated({
    $core.String? uid,
    $core.int? role,
    $fixnum.Int64? mutedUntil,
  }) {
    final result = MemberUpdated._();
    if (uid != null) result.uid = uid;
    if (role != null) result.role = role;
    if (mutedUntil != null) result.mutedUntil = mutedUntil;
    return result;
  }

  MemberUpdated._();

  factory MemberUpdated.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MemberUpdated()..mergeFromBuffer(data, registry);
  factory MemberUpdated.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MemberUpdated()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MemberUpdated',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MemberUpdated.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aI(2, _omitFieldNames ? '' : 'role', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(3, _omitFieldNames ? '' : 'mutedUntil')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MemberUpdated clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MemberUpdated copyWith(void Function(MemberUpdated) updates) =>
      super.copyWith((message) => updates(message as MemberUpdated))
          as MemberUpdated;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MemberUpdated() / MemberUpdated.new instead')
  static MemberUpdated create() => MemberUpdated._();
  static $pb.GeneratedMessage $_createMessage() => MemberUpdated._();
  @$core.override
  MemberUpdated createEmptyInstance() => MemberUpdated._();
  @$core.pragma('dart2js:noInline')
  static MemberUpdated getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MemberUpdated>(
          MemberUpdated.$_createMessage);
  static MemberUpdated? _defaultInstance;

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
}

class ConversationRead extends $pb.GeneratedMessage {
  factory ConversationRead({
    $core.String? cid,
    $fixnum.Int64? readSeq,
    $fixnum.Int64? readMsgIndex,
  }) {
    final result = ConversationRead._();
    if (cid != null) result.cid = cid;
    if (readSeq != null) result.readSeq = readSeq;
    if (readMsgIndex != null) result.readMsgIndex = readMsgIndex;
    return result;
  }

  ConversationRead._();

  factory ConversationRead.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationRead()..mergeFromBuffer(data, registry);
  factory ConversationRead.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationRead()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConversationRead',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ConversationRead.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'readSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'readMsgIndex', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationRead clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationRead copyWith(void Function(ConversationRead) updates) =>
      super.copyWith((message) => updates(message as ConversationRead))
          as ConversationRead;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConversationRead() / ConversationRead.new instead')
  static ConversationRead create() => ConversationRead._();
  static $pb.GeneratedMessage $_createMessage() => ConversationRead._();
  @$core.override
  ConversationRead createEmptyInstance() => ConversationRead._();
  @$core.pragma('dart2js:noInline')
  static ConversationRead getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ConversationRead>(
          ConversationRead.$_createMessage);
  static ConversationRead? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get readSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set readSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReadSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearReadSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get readMsgIndex => $_getI64(2);
  @$pb.TagNumber(3)
  set readMsgIndex($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReadMsgIndex() => $_has(2);
  @$pb.TagNumber(3)
  void clearReadMsgIndex() => $_clearField(3);
}

class ConversationSettings extends $pb.GeneratedMessage {
  factory ConversationSettings({
    $core.String? cid,
    $core.bool? pinned,
    $fixnum.Int64? pinnedAt,
    $core.bool? muted,
  }) {
    final result = ConversationSettings._();
    if (cid != null) result.cid = cid;
    if (pinned != null) result.pinned = pinned;
    if (pinnedAt != null) result.pinnedAt = pinnedAt;
    if (muted != null) result.muted = muted;
    return result;
  }

  ConversationSettings._();

  factory ConversationSettings.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationSettings()..mergeFromBuffer(data, registry);
  factory ConversationSettings.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationSettings()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConversationSettings',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ConversationSettings.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOB(2, _omitFieldNames ? '' : 'pinned')
    ..aInt64(3, _omitFieldNames ? '' : 'pinnedAt')
    ..aOB(4, _omitFieldNames ? '' : 'muted')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationSettings clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationSettings copyWith(void Function(ConversationSettings) updates) =>
      super.copyWith((message) => updates(message as ConversationSettings))
          as ConversationSettings;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use ConversationSettings() / ConversationSettings.new instead')
  static ConversationSettings create() => ConversationSettings._();
  static $pb.GeneratedMessage $_createMessage() => ConversationSettings._();
  @$core.override
  ConversationSettings createEmptyInstance() => ConversationSettings._();
  @$core.pragma('dart2js:noInline')
  static ConversationSettings getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConversationSettings>(
          ConversationSettings.$_createMessage);
  static ConversationSettings? _defaultInstance;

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
  $fixnum.Int64 get pinnedAt => $_getI64(2);
  @$pb.TagNumber(3)
  set pinnedAt($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPinnedAt() => $_has(2);
  @$pb.TagNumber(3)
  void clearPinnedAt() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get muted => $_getBF(3);
  @$pb.TagNumber(4)
  set muted($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMuted() => $_has(3);
  @$pb.TagNumber(4)
  void clearMuted() => $_clearField(4);
}

class ConversationCleared extends $pb.GeneratedMessage {
  factory ConversationCleared({
    $core.String? cid,
    $fixnum.Int64? clearSeq,
  }) {
    final result = ConversationCleared._();
    if (cid != null) result.cid = cid;
    if (clearSeq != null) result.clearSeq = clearSeq;
    return result;
  }

  ConversationCleared._();

  factory ConversationCleared.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationCleared()..mergeFromBuffer(data, registry);
  factory ConversationCleared.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationCleared()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConversationCleared',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ConversationCleared.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'clearSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationCleared clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationCleared copyWith(void Function(ConversationCleared) updates) =>
      super.copyWith((message) => updates(message as ConversationCleared))
          as ConversationCleared;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use ConversationCleared() / ConversationCleared.new instead')
  static ConversationCleared create() => ConversationCleared._();
  static $pb.GeneratedMessage $_createMessage() => ConversationCleared._();
  @$core.override
  ConversationCleared createEmptyInstance() => ConversationCleared._();
  @$core.pragma('dart2js:noInline')
  static ConversationCleared getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ConversationCleared>(
          ConversationCleared.$_createMessage);
  static ConversationCleared? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get clearSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set clearSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasClearSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearClearSeq() => $_clearField(2);
}

class ConversationLeft extends $pb.GeneratedMessage {
  factory ConversationLeft({
    $core.String? cid,
    $core.int? reason,
  }) {
    final result = ConversationLeft._();
    if (cid != null) result.cid = cid;
    if (reason != null) result.reason = reason;
    return result;
  }

  ConversationLeft._();

  factory ConversationLeft.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationLeft()..mergeFromBuffer(data, registry);
  factory ConversationLeft.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ConversationLeft()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ConversationLeft',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ConversationLeft.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aI(2, _omitFieldNames ? '' : 'reason', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationLeft clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ConversationLeft copyWith(void Function(ConversationLeft) updates) =>
      super.copyWith((message) => updates(message as ConversationLeft))
          as ConversationLeft;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ConversationLeft() / ConversationLeft.new instead')
  static ConversationLeft create() => ConversationLeft._();
  static $pb.GeneratedMessage $_createMessage() => ConversationLeft._();
  @$core.override
  ConversationLeft createEmptyInstance() => ConversationLeft._();
  @$core.pragma('dart2js:noInline')
  static ConversationLeft getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ConversationLeft>(
          ConversationLeft.$_createMessage);
  static ConversationLeft? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get reason => $_getIZ(1);
  @$pb.TagNumber(2)
  set reason($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReason() => $_has(1);
  @$pb.TagNumber(2)
  void clearReason() => $_clearField(2);
}

class MessageHidden extends $pb.GeneratedMessage {
  factory MessageHidden({
    $core.String? cid,
    $core.Iterable<$fixnum.Int64>? seq,
  }) {
    final result = MessageHidden._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq.addAll(seq);
    return result;
  }

  MessageHidden._();

  factory MessageHidden.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageHidden()..mergeFromBuffer(data, registry);
  factory MessageHidden.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MessageHidden()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MessageHidden',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: MessageHidden.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..p<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.KU6)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageHidden clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MessageHidden copyWith(void Function(MessageHidden) updates) =>
      super.copyWith((message) => updates(message as MessageHidden))
          as MessageHidden;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MessageHidden() / MessageHidden.new instead')
  static MessageHidden create() => MessageHidden._();
  static $pb.GeneratedMessage $_createMessage() => MessageHidden._();
  @$core.override
  MessageHidden createEmptyInstance() => MessageHidden._();
  @$core.pragma('dart2js:noInline')
  static MessageHidden getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MessageHidden>(
          MessageHidden.$_createMessage);
  static MessageHidden? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$fixnum.Int64> get seq => $_getList(1);
}

/// 瞬时事件载荷
class PeerRead extends $pb.GeneratedMessage {
  factory PeerRead({
    $core.String? cid,
    $core.String? uid,
    $fixnum.Int64? readSeq,
  }) {
    final result = PeerRead._();
    if (cid != null) result.cid = cid;
    if (uid != null) result.uid = uid;
    if (readSeq != null) result.readSeq = readSeq;
    return result;
  }

  PeerRead._();

  factory PeerRead.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeerRead()..mergeFromBuffer(data, registry);
  factory PeerRead.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PeerRead()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PeerRead',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: PeerRead.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aOS(2, _omitFieldNames ? '' : 'uid')
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'readSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeerRead clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PeerRead copyWith(void Function(PeerRead) updates) =>
      super.copyWith((message) => updates(message as PeerRead)) as PeerRead;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PeerRead() / PeerRead.new instead')
  static PeerRead create() => PeerRead._();
  static $pb.GeneratedMessage $_createMessage() => PeerRead._();
  @$core.override
  PeerRead createEmptyInstance() => PeerRead._();
  @$core.pragma('dart2js:noInline')
  static PeerRead getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PeerRead>(PeerRead.$_createMessage);
  static PeerRead? _defaultInstance;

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
  $fixnum.Int64 get readSeq => $_getI64(2);
  @$pb.TagNumber(3)
  set readSeq($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReadSeq() => $_has(2);
  @$pb.TagNumber(3)
  void clearReadSeq() => $_clearField(3);
}

class ChannelNotify extends $pb.GeneratedMessage {
  factory ChannelNotify({
    $core.String? cid,
    $fixnum.Int64? maxSeq,
  }) {
    final result = ChannelNotify._();
    if (cid != null) result.cid = cid;
    if (maxSeq != null) result.maxSeq = maxSeq;
    return result;
  }

  ChannelNotify._();

  factory ChannelNotify.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelNotify()..mergeFromBuffer(data, registry);
  factory ChannelNotify.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ChannelNotify()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChannelNotify',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: ChannelNotify.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'maxSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelNotify clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChannelNotify copyWith(void Function(ChannelNotify) updates) =>
      super.copyWith((message) => updates(message as ChannelNotify))
          as ChannelNotify;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ChannelNotify() / ChannelNotify.new instead')
  static ChannelNotify create() => ChannelNotify._();
  static $pb.GeneratedMessage $_createMessage() => ChannelNotify._();
  @$core.override
  ChannelNotify createEmptyInstance() => ChannelNotify._();
  @$core.pragma('dart2js:noInline')
  static ChannelNotify getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ChannelNotify>(
          ChannelNotify.$_createMessage);
  static ChannelNotify? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get maxSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set maxSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMaxSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearMaxSeq() => $_clearField(2);
}

class CustomSignal extends $pb.GeneratedMessage {
  factory CustomSignal({
    $core.String? fromUid,
    $core.String? cid,
    $core.List<$core.int>? payload,
  }) {
    final result = CustomSignal._();
    if (fromUid != null) result.fromUid = fromUid;
    if (cid != null) result.cid = cid;
    if (payload != null) result.payload = payload;
    return result;
  }

  CustomSignal._();

  factory CustomSignal.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignal()..mergeFromBuffer(data, registry);
  factory CustomSignal.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignal()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CustomSignal',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.event.v1'),
      createEmptyInstance: CustomSignal.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'fromUid')
    ..aOS(2, _omitFieldNames ? '' : 'cid')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignal clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignal copyWith(void Function(CustomSignal) updates) =>
      super.copyWith((message) => updates(message as CustomSignal))
          as CustomSignal;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CustomSignal() / CustomSignal.new instead')
  static CustomSignal create() => CustomSignal._();
  static $pb.GeneratedMessage $_createMessage() => CustomSignal._();
  @$core.override
  CustomSignal createEmptyInstance() => CustomSignal._();
  @$core.pragma('dart2js:noInline')
  static CustomSignal getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CustomSignal>(
          CustomSignal.$_createMessage);
  static CustomSignal? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get fromUid => $_getSZ(0);
  @$pb.TagNumber(1)
  set fromUid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFromUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearFromUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get cid => $_getSZ(1);
  @$pb.TagNumber(2)
  set cid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCid() => $_has(1);
  @$pb.TagNumber(2)
  void clearCid() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get payload => $_getN(2);
  @$pb.TagNumber(3)
  set payload($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPayload() => $_has(2);
  @$pb.TagNumber(3)
  void clearPayload() => $_clearField(3);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
