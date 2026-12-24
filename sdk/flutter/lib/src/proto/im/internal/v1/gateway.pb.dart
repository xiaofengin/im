// This is a generated file - do not edit.
//
// Generated from im/internal/v1/gateway.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../../event/v1/event.pb.dart' as $0;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

/// 网关上行：客户端业务帧经网关转发给 Logic。
/// 按 uid 一致性哈希选择 Logic 实例，保证同一用户的请求有序。
class UplinkFrame extends $pb.GeneratedMessage {
  factory UplinkFrame({
    $core.String? uid,
    $core.String? deviceId,
    $core.String? connId,
    $core.int? cmd,
    $fixnum.Int64? reqId,
    $core.List<$core.int>? body,
    $core.String? traceId,
    $core.String? role,
  }) {
    final result = UplinkFrame._();
    if (uid != null) result.uid = uid;
    if (deviceId != null) result.deviceId = deviceId;
    if (connId != null) result.connId = connId;
    if (cmd != null) result.cmd = cmd;
    if (reqId != null) result.reqId = reqId;
    if (body != null) result.body = body;
    if (traceId != null) result.traceId = traceId;
    if (role != null) result.role = role;
    return result;
  }

  UplinkFrame._();

  factory UplinkFrame.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UplinkFrame()..mergeFromBuffer(data, registry);
  factory UplinkFrame.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UplinkFrame()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UplinkFrame',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: UplinkFrame.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'deviceId')
    ..aOS(3, _omitFieldNames ? '' : 'connId')
    ..aI(4, _omitFieldNames ? '' : 'cmd', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(5, _omitFieldNames ? '' : 'reqId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'body', $pb.PbFieldType.OY)
    ..aOS(7, _omitFieldNames ? '' : 'traceId')
    ..aOS(8, _omitFieldNames ? '' : 'role')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UplinkFrame clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UplinkFrame copyWith(void Function(UplinkFrame) updates) =>
      super.copyWith((message) => updates(message as UplinkFrame))
          as UplinkFrame;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UplinkFrame() / UplinkFrame.new instead')
  static UplinkFrame create() => UplinkFrame._();
  static $pb.GeneratedMessage $_createMessage() => UplinkFrame._();
  @$core.override
  UplinkFrame createEmptyInstance() => UplinkFrame._();
  @$core.pragma('dart2js:noInline')
  static UplinkFrame getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UplinkFrame>(
          UplinkFrame.$_createMessage);
  static UplinkFrame? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceId => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get connId => $_getSZ(2);
  @$pb.TagNumber(3)
  set connId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasConnId() => $_has(2);
  @$pb.TagNumber(3)
  void clearConnId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get cmd => $_getIZ(3);
  @$pb.TagNumber(4)
  set cmd($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCmd() => $_has(3);
  @$pb.TagNumber(4)
  void clearCmd() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get reqId => $_getI64(4);
  @$pb.TagNumber(5)
  set reqId($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasReqId() => $_has(4);
  @$pb.TagNumber(5)
  void clearReqId() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get body => $_getN(5);
  @$pb.TagNumber(6)
  set body($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasBody() => $_has(5);
  @$pb.TagNumber(6)
  void clearBody() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get traceId => $_getSZ(6);
  @$pb.TagNumber(7)
  set traceId($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasTraceId() => $_has(6);
  @$pb.TagNumber(7)
  void clearTraceId() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get role => $_getSZ(7);
  @$pb.TagNumber(8)
  set role($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasRole() => $_has(7);
  @$pb.TagNumber(8)
  void clearRole() => $_clearField(8);
}

/// Logic 返回给网关的下行帧：网关按 conn_id 找到连接写回客户端。
class DownlinkFrame extends $pb.GeneratedMessage {
  factory DownlinkFrame({
    $core.String? connId,
    $core.int? cmd,
    $fixnum.Int64? reqId,
    $core.int? code,
    $core.String? msg,
    $core.List<$core.int>? body,
  }) {
    final result = DownlinkFrame._();
    if (connId != null) result.connId = connId;
    if (cmd != null) result.cmd = cmd;
    if (reqId != null) result.reqId = reqId;
    if (code != null) result.code = code;
    if (msg != null) result.msg = msg;
    if (body != null) result.body = body;
    return result;
  }

  DownlinkFrame._();

  factory DownlinkFrame.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownlinkFrame()..mergeFromBuffer(data, registry);
  factory DownlinkFrame.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DownlinkFrame()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DownlinkFrame',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: DownlinkFrame.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'connId')
    ..aI(2, _omitFieldNames ? '' : 'cmd', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'reqId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(4, _omitFieldNames ? '' : 'code')
    ..aOS(5, _omitFieldNames ? '' : 'msg')
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'body', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownlinkFrame clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DownlinkFrame copyWith(void Function(DownlinkFrame) updates) =>
      super.copyWith((message) => updates(message as DownlinkFrame))
          as DownlinkFrame;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DownlinkFrame() / DownlinkFrame.new instead')
  static DownlinkFrame create() => DownlinkFrame._();
  static $pb.GeneratedMessage $_createMessage() => DownlinkFrame._();
  @$core.override
  DownlinkFrame createEmptyInstance() => DownlinkFrame._();
  @$core.pragma('dart2js:noInline')
  static DownlinkFrame getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DownlinkFrame>(
          DownlinkFrame.$_createMessage);
  static DownlinkFrame? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get connId => $_getSZ(0);
  @$pb.TagNumber(1)
  set connId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasConnId() => $_has(0);
  @$pb.TagNumber(1)
  void clearConnId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get cmd => $_getIZ(1);
  @$pb.TagNumber(2)
  set cmd($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCmd() => $_has(1);
  @$pb.TagNumber(2)
  void clearCmd() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get reqId => $_getI64(2);
  @$pb.TagNumber(3)
  set reqId($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReqId() => $_has(2);
  @$pb.TagNumber(3)
  void clearReqId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get code => $_getIZ(3);
  @$pb.TagNumber(4)
  set code($core.int value) => $_setSignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCode() => $_has(3);
  @$pb.TagNumber(4)
  void clearCode() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get msg => $_getSZ(4);
  @$pb.TagNumber(5)
  set msg($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMsg() => $_has(4);
  @$pb.TagNumber(5)
  void clearMsg() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get body => $_getN(5);
  @$pb.TagNumber(6)
  set body($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasBody() => $_has(5);
  @$pb.TagNumber(6)
  void clearBody() => $_clearField(6);
}

/// 批量推送目标。
class PushTarget extends $pb.GeneratedMessage {
  factory PushTarget({
    $core.String? uid,
    $core.String? deviceId,
  }) {
    final result = PushTarget._();
    if (uid != null) result.uid = uid;
    if (deviceId != null) result.deviceId = deviceId;
    return result;
  }

  PushTarget._();

  factory PushTarget.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushTarget()..mergeFromBuffer(data, registry);
  factory PushTarget.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushTarget()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PushTarget',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: PushTarget.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'deviceId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushTarget clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushTarget copyWith(void Function(PushTarget) updates) =>
      super.copyWith((message) => updates(message as PushTarget)) as PushTarget;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PushTarget() / PushTarget.new instead')
  static PushTarget create() => PushTarget._();
  static $pb.GeneratedMessage $_createMessage() => PushTarget._();
  @$core.override
  PushTarget createEmptyInstance() => PushTarget._();
  @$core.pragma('dart2js:noInline')
  static PushTarget getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PushTarget>(PushTarget.$_createMessage);
  static PushTarget? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceId => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceId() => $_clearField(2);
}

/// Logic → Gateway：推送事件。
class PushReq extends $pb.GeneratedMessage {
  factory PushReq({
    $core.Iterable<PushTarget>? targets,
    $0.EventPush? events,
  }) {
    final result = PushReq._();
    if (targets != null) result.targets.addAll(targets);
    if (events != null) result.events = events;
    return result;
  }

  PushReq._();

  factory PushReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushReq()..mergeFromBuffer(data, registry);
  factory PushReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PushReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: PushReq.$_createMessage)
    ..pPM<PushTarget>(1, _omitFieldNames ? '' : 'targets',
        subBuilder: PushTarget.$_createMessage)
    ..aOM<$0.EventPush>(2, _omitFieldNames ? '' : 'events',
        subBuilder: $0.EventPush.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushReq copyWith(void Function(PushReq) updates) =>
      super.copyWith((message) => updates(message as PushReq)) as PushReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PushReq() / PushReq.new instead')
  static PushReq create() => PushReq._();
  static $pb.GeneratedMessage $_createMessage() => PushReq._();
  @$core.override
  PushReq createEmptyInstance() => PushReq._();
  @$core.pragma('dart2js:noInline')
  static PushReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PushReq>(PushReq.$_createMessage);
  static PushReq? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<PushTarget> get targets => $_getList(0);

  @$pb.TagNumber(2)
  $0.EventPush get events => $_getN(1);
  @$pb.TagNumber(2)
  set events($0.EventPush value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEvents() => $_has(1);
  @$pb.TagNumber(2)
  void clearEvents() => $_clearField(2);
  @$pb.TagNumber(2)
  $0.EventPush ensureEvents() => $_ensure(1);
}

class PushResp extends $pb.GeneratedMessage {
  factory PushResp({
    $core.int? delivered,
  }) {
    final result = PushResp._();
    if (delivered != null) result.delivered = delivered;
    return result;
  }

  PushResp._();

  factory PushResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushResp()..mergeFromBuffer(data, registry);
  factory PushResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PushResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PushResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: PushResp.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'delivered', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PushResp copyWith(void Function(PushResp) updates) =>
      super.copyWith((message) => updates(message as PushResp)) as PushResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PushResp() / PushResp.new instead')
  static PushResp create() => PushResp._();
  static $pb.GeneratedMessage $_createMessage() => PushResp._();
  @$core.override
  PushResp createEmptyInstance() => PushResp._();
  @$core.pragma('dart2js:noInline')
  static PushResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PushResp>(PushResp.$_createMessage);
  static PushResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get delivered => $_getIZ(0);
  @$pb.TagNumber(1)
  set delivered($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDelivered() => $_has(0);
  @$pb.TagNumber(1)
  void clearDelivered() => $_clearField(1);
}

/// Logic → Gateway：踢下线。
class KickReq extends $pb.GeneratedMessage {
  factory KickReq({
    $core.String? uid,
    $core.String? deviceClass,
    $core.int? reason,
    $core.String? deviceId,
  }) {
    final result = KickReq._();
    if (uid != null) result.uid = uid;
    if (deviceClass != null) result.deviceClass = deviceClass;
    if (reason != null) result.reason = reason;
    if (deviceId != null) result.deviceId = deviceId;
    return result;
  }

  KickReq._();

  factory KickReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickReq()..mergeFromBuffer(data, registry);
  factory KickReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KickReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: KickReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'deviceClass')
    ..aI(3, _omitFieldNames ? '' : 'reason', fieldType: $pb.PbFieldType.OU3)
    ..aOS(4, _omitFieldNames ? '' : 'deviceId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickReq copyWith(void Function(KickReq) updates) =>
      super.copyWith((message) => updates(message as KickReq)) as KickReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KickReq() / KickReq.new instead')
  static KickReq create() => KickReq._();
  static $pb.GeneratedMessage $_createMessage() => KickReq._();
  @$core.override
  KickReq createEmptyInstance() => KickReq._();
  @$core.pragma('dart2js:noInline')
  static KickReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<KickReq>(KickReq.$_createMessage);
  static KickReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceClass => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceClass($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceClass() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceClass() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get reason => $_getIZ(2);
  @$pb.TagNumber(3)
  set reason($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasReason() => $_has(2);
  @$pb.TagNumber(3)
  void clearReason() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get deviceId => $_getSZ(3);
  @$pb.TagNumber(4)
  set deviceId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDeviceId() => $_has(3);
  @$pb.TagNumber(4)
  void clearDeviceId() => $_clearField(4);
}

class KickResp extends $pb.GeneratedMessage {
  factory KickResp({
    $core.int? kicked,
  }) {
    final result = KickResp._();
    if (kicked != null) result.kicked = kicked;
    return result;
  }

  KickResp._();

  factory KickResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickResp()..mergeFromBuffer(data, registry);
  factory KickResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KickResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: KickResp.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'kicked', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickResp copyWith(void Function(KickResp) updates) =>
      super.copyWith((message) => updates(message as KickResp)) as KickResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KickResp() / KickResp.new instead')
  static KickResp create() => KickResp._();
  static $pb.GeneratedMessage $_createMessage() => KickResp._();
  @$core.override
  KickResp createEmptyInstance() => KickResp._();
  @$core.pragma('dart2js:noInline')
  static KickResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<KickResp>(KickResp.$_createMessage);
  static KickResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get kicked => $_getIZ(0);
  @$pb.TagNumber(1)
  set kicked($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKicked() => $_has(0);
  @$pb.TagNumber(1)
  void clearKicked() => $_clearField(1);
}

/// Logic → Gateway：向本网关的全部在线连接广播事件（如系统公告）。
/// 与 Push 的区别是不用列举目标，由网关本地遍历全部在线连接扇出。
class BroadcastReq extends $pb.GeneratedMessage {
  factory BroadcastReq({
    $0.EventPush? events,
    $core.String? deviceClass,
  }) {
    final result = BroadcastReq._();
    if (events != null) result.events = events;
    if (deviceClass != null) result.deviceClass = deviceClass;
    return result;
  }

  BroadcastReq._();

  factory BroadcastReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BroadcastReq()..mergeFromBuffer(data, registry);
  factory BroadcastReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BroadcastReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BroadcastReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: BroadcastReq.$_createMessage)
    ..aOM<$0.EventPush>(1, _omitFieldNames ? '' : 'events',
        subBuilder: $0.EventPush.$_createMessage)
    ..aOS(2, _omitFieldNames ? '' : 'deviceClass')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BroadcastReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BroadcastReq copyWith(void Function(BroadcastReq) updates) =>
      super.copyWith((message) => updates(message as BroadcastReq))
          as BroadcastReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BroadcastReq() / BroadcastReq.new instead')
  static BroadcastReq create() => BroadcastReq._();
  static $pb.GeneratedMessage $_createMessage() => BroadcastReq._();
  @$core.override
  BroadcastReq createEmptyInstance() => BroadcastReq._();
  @$core.pragma('dart2js:noInline')
  static BroadcastReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<BroadcastReq>(
          BroadcastReq.$_createMessage);
  static BroadcastReq? _defaultInstance;

  @$pb.TagNumber(1)
  $0.EventPush get events => $_getN(0);
  @$pb.TagNumber(1)
  set events($0.EventPush value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasEvents() => $_has(0);
  @$pb.TagNumber(1)
  void clearEvents() => $_clearField(1);
  @$pb.TagNumber(1)
  $0.EventPush ensureEvents() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get deviceClass => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceClass($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceClass() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceClass() => $_clearField(2);
}

class BroadcastResp extends $pb.GeneratedMessage {
  factory BroadcastResp({
    $core.int? delivered,
  }) {
    final result = BroadcastResp._();
    if (delivered != null) result.delivered = delivered;
    return result;
  }

  BroadcastResp._();

  factory BroadcastResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BroadcastResp()..mergeFromBuffer(data, registry);
  factory BroadcastResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      BroadcastResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BroadcastResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: BroadcastResp.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'delivered', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BroadcastResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BroadcastResp copyWith(void Function(BroadcastResp) updates) =>
      super.copyWith((message) => updates(message as BroadcastResp))
          as BroadcastResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use BroadcastResp() / BroadcastResp.new instead')
  static BroadcastResp create() => BroadcastResp._();
  static $pb.GeneratedMessage $_createMessage() => BroadcastResp._();
  @$core.override
  BroadcastResp createEmptyInstance() => BroadcastResp._();
  @$core.pragma('dart2js:noInline')
  static BroadcastResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<BroadcastResp>(
          BroadcastResp.$_createMessage);
  static BroadcastResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get delivered => $_getIZ(0);
  @$pb.TagNumber(1)
  set delivered($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasDelivered() => $_has(0);
  @$pb.TagNumber(1)
  void clearDelivered() => $_clearField(1);
}

class Empty extends $pb.GeneratedMessage {
  factory Empty() => Empty._();

  Empty._();

  factory Empty.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Empty()..mergeFromBuffer(data, registry);
  factory Empty.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Empty()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Empty',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.internal.v1'),
      createEmptyInstance: Empty.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Empty clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Empty copyWith(void Function(Empty) updates) =>
      super.copyWith((message) => updates(message as Empty)) as Empty;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Empty() / Empty.new instead')
  static Empty create() => Empty._();
  static $pb.GeneratedMessage $_createMessage() => Empty._();
  @$core.override
  Empty createEmptyInstance() => Empty._();
  @$core.pragma('dart2js:noInline')
  static Empty getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Empty>(Empty.$_createMessage);
  static Empty? _defaultInstance;
}

class GatewayApi {
  final $pb.RpcClient _client;

  GatewayApi(this._client);

  /// 上行：网关把客户端帧流式转给 Logic，Logic 的响应流回网关。
  $async.Future<DownlinkFrame> uplink(
          $pb.ClientContext? ctx, UplinkFrame request) =>
      _client.invoke<DownlinkFrame>(
          ctx, 'Gateway', 'Uplink', request, DownlinkFrame());

  /// 下行：Logic 主动推送 / 踢人 / 广播。
  $async.Future<PushResp> push($pb.ClientContext? ctx, PushReq request) =>
      _client.invoke<PushResp>(ctx, 'Gateway', 'Push', request, PushResp());
  $async.Future<KickResp> kick($pb.ClientContext? ctx, KickReq request) =>
      _client.invoke<KickResp>(ctx, 'Gateway', 'Kick', request, KickResp());
  $async.Future<BroadcastResp> broadcast(
          $pb.ClientContext? ctx, BroadcastReq request) =>
      _client.invoke<BroadcastResp>(
          ctx, 'Gateway', 'Broadcast', request, BroadcastResp());
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
