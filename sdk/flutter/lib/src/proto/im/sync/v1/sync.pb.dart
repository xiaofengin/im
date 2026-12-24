// This is a generated file - do not edit.
//
// Generated from im/sync/v1/sync.proto.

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
import '../../event/v1/event.pb.dart' as $0;
import '../../message/v1/message.pb.dart' as $2;
import 'sync.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'sync.pbenum.dart';

/// 按 user_seq 拉取用户事件（多端同步）。
/// 截断判定：服务端 min_seq > since_seq + 1 时 truncated=true
/// （不能用 since_seq < min_seq：新用户 since_seq=0、min_seq=1 会误判）。
class SyncUserEventsReq extends $pb.GeneratedMessage {
  factory SyncUserEventsReq({
    $fixnum.Int64? sinceSeq,
    $core.int? limit,
  }) {
    final result = SyncUserEventsReq._();
    if (sinceSeq != null) result.sinceSeq = sinceSeq;
    if (limit != null) result.limit = limit;
    return result;
  }

  SyncUserEventsReq._();

  factory SyncUserEventsReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncUserEventsReq()..mergeFromBuffer(data, registry);
  factory SyncUserEventsReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncUserEventsReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncUserEventsReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncUserEventsReq.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'sinceSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(2, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncUserEventsReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncUserEventsReq copyWith(void Function(SyncUserEventsReq) updates) =>
      super.copyWith((message) => updates(message as SyncUserEventsReq))
          as SyncUserEventsReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SyncUserEventsReq() / SyncUserEventsReq.new instead')
  static SyncUserEventsReq create() => SyncUserEventsReq._();
  static $pb.GeneratedMessage $_createMessage() => SyncUserEventsReq._();
  @$core.override
  SyncUserEventsReq createEmptyInstance() => SyncUserEventsReq._();
  @$core.pragma('dart2js:noInline')
  static SyncUserEventsReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SyncUserEventsReq>(
          SyncUserEventsReq.$_createMessage);
  static SyncUserEventsReq? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get sinceSeq => $_getI64(0);
  @$pb.TagNumber(1)
  set sinceSeq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSinceSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearSinceSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get limit => $_getIZ(1);
  @$pb.TagNumber(2)
  set limit($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLimit() => $_has(1);
  @$pb.TagNumber(2)
  void clearLimit() => $_clearField(2);
}

class SyncUserEventsResp extends $pb.GeneratedMessage {
  factory SyncUserEventsResp({
    $core.Iterable<$0.Event>? events,
    $fixnum.Int64? maxSeq,
    $core.bool? hasMore,
    $core.bool? truncated,
    $fixnum.Int64? minSeq,
  }) {
    final result = SyncUserEventsResp._();
    if (events != null) result.events.addAll(events);
    if (maxSeq != null) result.maxSeq = maxSeq;
    if (hasMore != null) result.hasMore = hasMore;
    if (truncated != null) result.truncated = truncated;
    if (minSeq != null) result.minSeq = minSeq;
    return result;
  }

  SyncUserEventsResp._();

  factory SyncUserEventsResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncUserEventsResp()..mergeFromBuffer(data, registry);
  factory SyncUserEventsResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncUserEventsResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncUserEventsResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncUserEventsResp.$_createMessage)
    ..pPM<$0.Event>(1, _omitFieldNames ? '' : 'events',
        subBuilder: $0.Event.$_createMessage)
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'maxSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'hasMore')
    ..aOB(4, _omitFieldNames ? '' : 'truncated')
    ..a<$fixnum.Int64>(5, _omitFieldNames ? '' : 'minSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncUserEventsResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncUserEventsResp copyWith(void Function(SyncUserEventsResp) updates) =>
      super.copyWith((message) => updates(message as SyncUserEventsResp))
          as SyncUserEventsResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SyncUserEventsResp() / SyncUserEventsResp.new instead')
  static SyncUserEventsResp create() => SyncUserEventsResp._();
  static $pb.GeneratedMessage $_createMessage() => SyncUserEventsResp._();
  @$core.override
  SyncUserEventsResp createEmptyInstance() => SyncUserEventsResp._();
  @$core.pragma('dart2js:noInline')
  static SyncUserEventsResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SyncUserEventsResp>(
          SyncUserEventsResp.$_createMessage);
  static SyncUserEventsResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$0.Event> get events => $_getList(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get maxSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set maxSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMaxSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearMaxSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get hasMore => $_getBF(2);
  @$pb.TagNumber(3)
  set hasMore($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHasMore() => $_has(2);
  @$pb.TagNumber(3)
  void clearHasMore() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get truncated => $_getBF(3);
  @$pb.TagNumber(4)
  set truncated($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTruncated() => $_has(3);
  @$pb.TagNumber(4)
  void clearTruncated() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get minSeq => $_getI64(4);
  @$pb.TagNumber(5)
  set minSeq($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMinSeq() => $_has(4);
  @$pb.TagNumber(5)
  void clearMinSeq() => $_clearField(5);
}

/// 按 channel_seq 拉取会话事件。
/// 只返回 [max(after_seq+1, start_seq), end_seq] 区间：
///   start_seq = max(min_seq, joined_seq, clear_seq + 1)
///   end_seq   = left_seq > 0 ? left_seq : channels.max_seq（本人可见终点）
/// 已退出的成员返回空列表（退出由 SYNC_USER_EVENTS 的 conversation.left 告知）。
/// 隐藏消息（仅自己删除）不在此过滤，由事件 205 同步、客户端本地隐藏，
/// 否则会破坏 seq 连续性，被客户端误判为空洞。
class SyncChannelEventsReq extends $pb.GeneratedMessage {
  factory SyncChannelEventsReq({
    $core.String? cid,
    $fixnum.Int64? afterSeq,
    $core.int? limit,
  }) {
    final result = SyncChannelEventsReq._();
    if (cid != null) result.cid = cid;
    if (afterSeq != null) result.afterSeq = afterSeq;
    if (limit != null) result.limit = limit;
    return result;
  }

  SyncChannelEventsReq._();

  factory SyncChannelEventsReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncChannelEventsReq()..mergeFromBuffer(data, registry);
  factory SyncChannelEventsReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncChannelEventsReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncChannelEventsReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncChannelEventsReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'afterSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(3, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncChannelEventsReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncChannelEventsReq copyWith(void Function(SyncChannelEventsReq) updates) =>
      super.copyWith((message) => updates(message as SyncChannelEventsReq))
          as SyncChannelEventsReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SyncChannelEventsReq() / SyncChannelEventsReq.new instead')
  static SyncChannelEventsReq create() => SyncChannelEventsReq._();
  static $pb.GeneratedMessage $_createMessage() => SyncChannelEventsReq._();
  @$core.override
  SyncChannelEventsReq createEmptyInstance() => SyncChannelEventsReq._();
  @$core.pragma('dart2js:noInline')
  static SyncChannelEventsReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SyncChannelEventsReq>(
          SyncChannelEventsReq.$_createMessage);
  static SyncChannelEventsReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get afterSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set afterSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAfterSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearAfterSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get limit => $_getIZ(2);
  @$pb.TagNumber(3)
  set limit($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLimit() => $_has(2);
  @$pb.TagNumber(3)
  void clearLimit() => $_clearField(3);
}

class SyncChannelEventsResp extends $pb.GeneratedMessage {
  factory SyncChannelEventsResp({
    $core.Iterable<$0.Event>? events,
    $fixnum.Int64? maxSeq,
    $core.bool? hasMore,
    $core.bool? truncated,
    $fixnum.Int64? startSeq,
  }) {
    final result = SyncChannelEventsResp._();
    if (events != null) result.events.addAll(events);
    if (maxSeq != null) result.maxSeq = maxSeq;
    if (hasMore != null) result.hasMore = hasMore;
    if (truncated != null) result.truncated = truncated;
    if (startSeq != null) result.startSeq = startSeq;
    return result;
  }

  SyncChannelEventsResp._();

  factory SyncChannelEventsResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncChannelEventsResp()..mergeFromBuffer(data, registry);
  factory SyncChannelEventsResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncChannelEventsResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncChannelEventsResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncChannelEventsResp.$_createMessage)
    ..pPM<$0.Event>(1, _omitFieldNames ? '' : 'events',
        subBuilder: $0.Event.$_createMessage)
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'maxSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(3, _omitFieldNames ? '' : 'hasMore')
    ..aOB(4, _omitFieldNames ? '' : 'truncated')
    ..a<$fixnum.Int64>(
        5, _omitFieldNames ? '' : 'startSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncChannelEventsResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncChannelEventsResp copyWith(
          void Function(SyncChannelEventsResp) updates) =>
      super.copyWith((message) => updates(message as SyncChannelEventsResp))
          as SyncChannelEventsResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SyncChannelEventsResp() / SyncChannelEventsResp.new instead')
  static SyncChannelEventsResp create() => SyncChannelEventsResp._();
  static $pb.GeneratedMessage $_createMessage() => SyncChannelEventsResp._();
  @$core.override
  SyncChannelEventsResp createEmptyInstance() => SyncChannelEventsResp._();
  @$core.pragma('dart2js:noInline')
  static SyncChannelEventsResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SyncChannelEventsResp>(
          SyncChannelEventsResp.$_createMessage);
  static SyncChannelEventsResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$0.Event> get events => $_getList(0);

  @$pb.TagNumber(2)
  $fixnum.Int64 get maxSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set maxSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMaxSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearMaxSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.bool get hasMore => $_getBF(2);
  @$pb.TagNumber(3)
  set hasMore($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHasMore() => $_has(2);
  @$pb.TagNumber(3)
  void clearHasMore() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get truncated => $_getBF(3);
  @$pb.TagNumber(4)
  set truncated($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTruncated() => $_has(3);
  @$pb.TagNumber(4)
  void clearTruncated() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get startSeq => $_getI64(4);
  @$pb.TagNumber(5)
  set startSeq($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasStartSeq() => $_has(4);
  @$pb.TagNumber(5)
  void clearStartSeq() => $_clearField(5);
}

/// 增量拉取有变化的会话（服务端只返回 left_seq = 0 的会话）。
/// since_ts 用上次返回的 sync_ts；服务端回看 5 分钟，可能返回重复会话，
/// 客户端覆盖更新即可。sync_ts 在整轮分页前取快照，保持不变。
class SyncConversationsReq extends $pb.GeneratedMessage {
  factory SyncConversationsReq({
    $fixnum.Int64? sinceTs,
    $core.String? cursor,
    $core.int? limit,
  }) {
    final result = SyncConversationsReq._();
    if (sinceTs != null) result.sinceTs = sinceTs;
    if (cursor != null) result.cursor = cursor;
    if (limit != null) result.limit = limit;
    return result;
  }

  SyncConversationsReq._();

  factory SyncConversationsReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncConversationsReq()..mergeFromBuffer(data, registry);
  factory SyncConversationsReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncConversationsReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncConversationsReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncConversationsReq.$_createMessage)
    ..aInt64(1, _omitFieldNames ? '' : 'sinceTs')
    ..aOS(2, _omitFieldNames ? '' : 'cursor')
    ..aI(3, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncConversationsReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncConversationsReq copyWith(void Function(SyncConversationsReq) updates) =>
      super.copyWith((message) => updates(message as SyncConversationsReq))
          as SyncConversationsReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SyncConversationsReq() / SyncConversationsReq.new instead')
  static SyncConversationsReq create() => SyncConversationsReq._();
  static $pb.GeneratedMessage $_createMessage() => SyncConversationsReq._();
  @$core.override
  SyncConversationsReq createEmptyInstance() => SyncConversationsReq._();
  @$core.pragma('dart2js:noInline')
  static SyncConversationsReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SyncConversationsReq>(
          SyncConversationsReq.$_createMessage);
  static SyncConversationsReq? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get sinceTs => $_getI64(0);
  @$pb.TagNumber(1)
  set sinceTs($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSinceTs() => $_has(0);
  @$pb.TagNumber(1)
  void clearSinceTs() => $_clearField(1);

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

class SyncConversationsResp extends $pb.GeneratedMessage {
  factory SyncConversationsResp({
    $core.Iterable<$1.Conversation>? conversations,
    $core.String? nextCursor,
    $fixnum.Int64? syncTs,
  }) {
    final result = SyncConversationsResp._();
    if (conversations != null) result.conversations.addAll(conversations);
    if (nextCursor != null) result.nextCursor = nextCursor;
    if (syncTs != null) result.syncTs = syncTs;
    return result;
  }

  SyncConversationsResp._();

  factory SyncConversationsResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncConversationsResp()..mergeFromBuffer(data, registry);
  factory SyncConversationsResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SyncConversationsResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SyncConversationsResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: SyncConversationsResp.$_createMessage)
    ..pPM<$1.Conversation>(1, _omitFieldNames ? '' : 'conversations',
        subBuilder: $1.Conversation.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'nextCursor')
    ..aInt64(3, _omitFieldNames ? '' : 'syncTs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncConversationsResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SyncConversationsResp copyWith(
          void Function(SyncConversationsResp) updates) =>
      super.copyWith((message) => updates(message as SyncConversationsResp))
          as SyncConversationsResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SyncConversationsResp() / SyncConversationsResp.new instead')
  static SyncConversationsResp create() => SyncConversationsResp._();
  static $pb.GeneratedMessage $_createMessage() => SyncConversationsResp._();
  @$core.override
  SyncConversationsResp createEmptyInstance() => SyncConversationsResp._();
  @$core.pragma('dart2js:noInline')
  static SyncConversationsResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SyncConversationsResp>(
          SyncConversationsResp.$_createMessage);
  static SyncConversationsResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$1.Conversation> get conversations => $_getList(0);

  @$pb.TagNumber(2)
  $core.String get nextCursor => $_getSZ(1);
  @$pb.TagNumber(2)
  set nextCursor($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNextCursor() => $_has(1);
  @$pb.TagNumber(2)
  void clearNextCursor() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get syncTs => $_getI64(2);
  @$pb.TagNumber(3)
  set syncTs($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSyncTs() => $_has(2);
  @$pb.TagNumber(3)
  void clearSyncTs() => $_clearField(3);
}

class GetMessagesReq extends $pb.GeneratedMessage {
  factory GetMessagesReq({
    $core.String? cid,
    $fixnum.Int64? anchorSeq,
    PageDirection? direction,
    $core.int? limit,
  }) {
    final result = GetMessagesReq._();
    if (cid != null) result.cid = cid;
    if (anchorSeq != null) result.anchorSeq = anchorSeq;
    if (direction != null) result.direction = direction;
    if (limit != null) result.limit = limit;
    return result;
  }

  GetMessagesReq._();

  factory GetMessagesReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMessagesReq()..mergeFromBuffer(data, registry);
  factory GetMessagesReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMessagesReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMessagesReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: GetMessagesReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'anchorSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aE<PageDirection>(3, _omitFieldNames ? '' : 'direction',
        enumValues: PageDirection.values)
    ..aI(4, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMessagesReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMessagesReq copyWith(void Function(GetMessagesReq) updates) =>
      super.copyWith((message) => updates(message as GetMessagesReq))
          as GetMessagesReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMessagesReq() / GetMessagesReq.new instead')
  static GetMessagesReq create() => GetMessagesReq._();
  static $pb.GeneratedMessage $_createMessage() => GetMessagesReq._();
  @$core.override
  GetMessagesReq createEmptyInstance() => GetMessagesReq._();
  @$core.pragma('dart2js:noInline')
  static GetMessagesReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMessagesReq>(
          GetMessagesReq.$_createMessage);
  static GetMessagesReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get anchorSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set anchorSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAnchorSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearAnchorSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  PageDirection get direction => $_getN(2);
  @$pb.TagNumber(3)
  set direction(PageDirection value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasDirection() => $_has(2);
  @$pb.TagNumber(3)
  void clearDirection() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get limit => $_getIZ(3);
  @$pb.TagNumber(4)
  set limit($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasLimit() => $_has(3);
  @$pb.TagNumber(4)
  void clearLimit() => $_clearField(4);
}

class GetMessagesResp extends $pb.GeneratedMessage {
  factory GetMessagesResp({
    $core.Iterable<$2.Message>? messages,
    $core.bool? hasMore,
    $fixnum.Int64? startSeq,
    $core.bool? expired,
  }) {
    final result = GetMessagesResp._();
    if (messages != null) result.messages.addAll(messages);
    if (hasMore != null) result.hasMore = hasMore;
    if (startSeq != null) result.startSeq = startSeq;
    if (expired != null) result.expired = expired;
    return result;
  }

  GetMessagesResp._();

  factory GetMessagesResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMessagesResp()..mergeFromBuffer(data, registry);
  factory GetMessagesResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetMessagesResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetMessagesResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.sync.v1'),
      createEmptyInstance: GetMessagesResp.$_createMessage)
    ..pPM<$2.Message>(1, _omitFieldNames ? '' : 'messages',
        subBuilder: $2.Message.$_createMessage)
    ..aOB(2, _omitFieldNames ? '' : 'hasMore')
    ..a<$fixnum.Int64>(
        3, _omitFieldNames ? '' : 'startSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(4, _omitFieldNames ? '' : 'expired')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMessagesResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetMessagesResp copyWith(void Function(GetMessagesResp) updates) =>
      super.copyWith((message) => updates(message as GetMessagesResp))
          as GetMessagesResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetMessagesResp() / GetMessagesResp.new instead')
  static GetMessagesResp create() => GetMessagesResp._();
  static $pb.GeneratedMessage $_createMessage() => GetMessagesResp._();
  @$core.override
  GetMessagesResp createEmptyInstance() => GetMessagesResp._();
  @$core.pragma('dart2js:noInline')
  static GetMessagesResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetMessagesResp>(
          GetMessagesResp.$_createMessage);
  static GetMessagesResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$2.Message> get messages => $_getList(0);

  @$pb.TagNumber(2)
  $core.bool get hasMore => $_getBF(1);
  @$pb.TagNumber(2)
  set hasMore($core.bool value) => $_setBool(1, value);
  @$pb.TagNumber(2)
  $core.bool hasHasMore() => $_has(1);
  @$pb.TagNumber(2)
  void clearHasMore() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get startSeq => $_getI64(2);
  @$pb.TagNumber(3)
  set startSeq($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasStartSeq() => $_has(2);
  @$pb.TagNumber(3)
  void clearStartSeq() => $_clearField(3);

  /// 向上翻页时已触及服务端保留边界且更早消息已被保留期清理，UI 提示「更早的消息已过期」。
  @$pb.TagNumber(4)
  $core.bool get expired => $_getBF(3);
  @$pb.TagNumber(4)
  set expired($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExpired() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpired() => $_clearField(4);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
