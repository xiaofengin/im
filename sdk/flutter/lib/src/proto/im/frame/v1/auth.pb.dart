// This is a generated file - do not edit.
//
// Generated from im/frame/v1/auth.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import '../../common/v1/types.pbenum.dart' as $0;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class AuthReq extends $pb.GeneratedMessage {
  factory AuthReq({
    $core.String? token,
    $core.String? deviceId,
    $0.Platform? platform,
    $core.String? deviceName,
    $core.String? appVersion,
    $core.String? sdkVersion,
    $core.int? protoVersion,
  }) {
    final result = AuthReq._();
    if (token != null) result.token = token;
    if (deviceId != null) result.deviceId = deviceId;
    if (platform != null) result.platform = platform;
    if (deviceName != null) result.deviceName = deviceName;
    if (appVersion != null) result.appVersion = appVersion;
    if (sdkVersion != null) result.sdkVersion = sdkVersion;
    if (protoVersion != null) result.protoVersion = protoVersion;
    return result;
  }

  AuthReq._();

  factory AuthReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AuthReq()..mergeFromBuffer(data, registry);
  factory AuthReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AuthReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AuthReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: AuthReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'token')
    ..aOS(2, _omitFieldNames ? '' : 'deviceId')
    ..aE<$0.Platform>(3, _omitFieldNames ? '' : 'platform',
        enumValues: $0.Platform.values)
    ..aOS(4, _omitFieldNames ? '' : 'deviceName')
    ..aOS(5, _omitFieldNames ? '' : 'appVersion')
    ..aOS(6, _omitFieldNames ? '' : 'sdkVersion')
    ..aI(7, _omitFieldNames ? '' : 'protoVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AuthReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AuthReq copyWith(void Function(AuthReq) updates) =>
      super.copyWith((message) => updates(message as AuthReq)) as AuthReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AuthReq() / AuthReq.new instead')
  static AuthReq create() => AuthReq._();
  static $pb.GeneratedMessage $_createMessage() => AuthReq._();
  @$core.override
  AuthReq createEmptyInstance() => AuthReq._();
  @$core.pragma('dart2js:noInline')
  static AuthReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AuthReq>(AuthReq.$_createMessage);
  static AuthReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get token => $_getSZ(0);
  @$pb.TagNumber(1)
  set token($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasToken() => $_has(0);
  @$pb.TagNumber(1)
  void clearToken() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get deviceId => $_getSZ(1);
  @$pb.TagNumber(2)
  set deviceId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDeviceId() => $_has(1);
  @$pb.TagNumber(2)
  void clearDeviceId() => $_clearField(2);

  @$pb.TagNumber(3)
  $0.Platform get platform => $_getN(2);
  @$pb.TagNumber(3)
  set platform($0.Platform value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasPlatform() => $_has(2);
  @$pb.TagNumber(3)
  void clearPlatform() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get deviceName => $_getSZ(3);
  @$pb.TagNumber(4)
  set deviceName($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasDeviceName() => $_has(3);
  @$pb.TagNumber(4)
  void clearDeviceName() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get appVersion => $_getSZ(4);
  @$pb.TagNumber(5)
  set appVersion($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasAppVersion() => $_has(4);
  @$pb.TagNumber(5)
  void clearAppVersion() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get sdkVersion => $_getSZ(5);
  @$pb.TagNumber(6)
  set sdkVersion($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasSdkVersion() => $_has(5);
  @$pb.TagNumber(6)
  void clearSdkVersion() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get protoVersion => $_getIZ(6);
  @$pb.TagNumber(7)
  set protoVersion($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasProtoVersion() => $_has(6);
  @$pb.TagNumber(7)
  void clearProtoVersion() => $_clearField(7);
}

class AuthResp extends $pb.GeneratedMessage {
  factory AuthResp({
    $core.String? uid,
    $fixnum.Int64? serverTime,
    $core.int? heartbeatSec,
    $fixnum.Int64? userSeq,
    ClientConfig? config,
  }) {
    final result = AuthResp._();
    if (uid != null) result.uid = uid;
    if (serverTime != null) result.serverTime = serverTime;
    if (heartbeatSec != null) result.heartbeatSec = heartbeatSec;
    if (userSeq != null) result.userSeq = userSeq;
    if (config != null) result.config = config;
    return result;
  }

  AuthResp._();

  factory AuthResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AuthResp()..mergeFromBuffer(data, registry);
  factory AuthResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AuthResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AuthResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: AuthResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aInt64(2, _omitFieldNames ? '' : 'serverTime')
    ..aI(3, _omitFieldNames ? '' : 'heartbeatSec',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(4, _omitFieldNames ? '' : 'userSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<ClientConfig>(5, _omitFieldNames ? '' : 'config',
        subBuilder: ClientConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AuthResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AuthResp copyWith(void Function(AuthResp) updates) =>
      super.copyWith((message) => updates(message as AuthResp)) as AuthResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AuthResp() / AuthResp.new instead')
  static AuthResp create() => AuthResp._();
  static $pb.GeneratedMessage $_createMessage() => AuthResp._();
  @$core.override
  AuthResp createEmptyInstance() => AuthResp._();
  @$core.pragma('dart2js:noInline')
  static AuthResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AuthResp>(AuthResp.$_createMessage);
  static AuthResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get serverTime => $_getI64(1);
  @$pb.TagNumber(2)
  set serverTime($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasServerTime() => $_has(1);
  @$pb.TagNumber(2)
  void clearServerTime() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get heartbeatSec => $_getIZ(2);
  @$pb.TagNumber(3)
  set heartbeatSec($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHeartbeatSec() => $_has(2);
  @$pb.TagNumber(3)
  void clearHeartbeatSec() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get userSeq => $_getI64(3);
  @$pb.TagNumber(4)
  set userSeq($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasUserSeq() => $_has(3);
  @$pb.TagNumber(4)
  void clearUserSeq() => $_clearField(4);

  @$pb.TagNumber(5)
  ClientConfig get config => $_getN(4);
  @$pb.TagNumber(5)
  set config(ClientConfig value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasConfig() => $_has(4);
  @$pb.TagNumber(5)
  void clearConfig() => $_clearField(5);
  @$pb.TagNumber(5)
  ClientConfig ensureConfig() => $_ensure(4);
}

/// 客户端需要知道的运行期配置（服务端下发，热更新）。
class ClientConfig extends $pb.GeneratedMessage {
  factory ClientConfig({
    $core.int? recallWindowSec,
    $core.int? editWindowSec,
    $core.int? textMaxLen,
    $core.int? groupFullPushThreshold,
  }) {
    final result = ClientConfig._();
    if (recallWindowSec != null) result.recallWindowSec = recallWindowSec;
    if (editWindowSec != null) result.editWindowSec = editWindowSec;
    if (textMaxLen != null) result.textMaxLen = textMaxLen;
    if (groupFullPushThreshold != null)
      result.groupFullPushThreshold = groupFullPushThreshold;
    return result;
  }

  ClientConfig._();

  factory ClientConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientConfig()..mergeFromBuffer(data, registry);
  factory ClientConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClientConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClientConfig',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: ClientConfig.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'recallWindowSec',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2, _omitFieldNames ? '' : 'editWindowSec',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'textMaxLen', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'groupFullPushThreshold',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClientConfig copyWith(void Function(ClientConfig) updates) =>
      super.copyWith((message) => updates(message as ClientConfig))
          as ClientConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ClientConfig() / ClientConfig.new instead')
  static ClientConfig create() => ClientConfig._();
  static $pb.GeneratedMessage $_createMessage() => ClientConfig._();
  @$core.override
  ClientConfig createEmptyInstance() => ClientConfig._();
  @$core.pragma('dart2js:noInline')
  static ClientConfig getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ClientConfig>(
          ClientConfig.$_createMessage);
  static ClientConfig? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get recallWindowSec => $_getIZ(0);
  @$pb.TagNumber(1)
  set recallWindowSec($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRecallWindowSec() => $_has(0);
  @$pb.TagNumber(1)
  void clearRecallWindowSec() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get editWindowSec => $_getIZ(1);
  @$pb.TagNumber(2)
  set editWindowSec($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasEditWindowSec() => $_has(1);
  @$pb.TagNumber(2)
  void clearEditWindowSec() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get textMaxLen => $_getIZ(2);
  @$pb.TagNumber(3)
  set textMaxLen($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasTextMaxLen() => $_has(2);
  @$pb.TagNumber(3)
  void clearTextMaxLen() => $_clearField(3);

  /// 各会话类型的 full_push_threshold（成员数超过则改用 channel.notify 合并通知）
  @$pb.TagNumber(4)
  $core.int get groupFullPushThreshold => $_getIZ(3);
  @$pb.TagNumber(4)
  set groupFullPushThreshold($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasGroupFullPushThreshold() => $_has(3);
  @$pb.TagNumber(4)
  void clearGroupFullPushThreshold() => $_clearField(4);
}

class KickNotify extends $pb.GeneratedMessage {
  factory KickNotify({
    $core.int? reason,
    $0.Platform? byPlatform,
    $core.String? byDeviceName,
    $fixnum.Int64? at,
  }) {
    final result = KickNotify._();
    if (reason != null) result.reason = reason;
    if (byPlatform != null) result.byPlatform = byPlatform;
    if (byDeviceName != null) result.byDeviceName = byDeviceName;
    if (at != null) result.at = at;
    return result;
  }

  KickNotify._();

  factory KickNotify.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickNotify()..mergeFromBuffer(data, registry);
  factory KickNotify.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      KickNotify()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'KickNotify',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: KickNotify.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'reason', fieldType: $pb.PbFieldType.OU3)
    ..aE<$0.Platform>(2, _omitFieldNames ? '' : 'byPlatform',
        enumValues: $0.Platform.values)
    ..aOS(3, _omitFieldNames ? '' : 'byDeviceName')
    ..aInt64(4, _omitFieldNames ? '' : 'at')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickNotify clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  KickNotify copyWith(void Function(KickNotify) updates) =>
      super.copyWith((message) => updates(message as KickNotify)) as KickNotify;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use KickNotify() / KickNotify.new instead')
  static KickNotify create() => KickNotify._();
  static $pb.GeneratedMessage $_createMessage() => KickNotify._();
  @$core.override
  KickNotify createEmptyInstance() => KickNotify._();
  @$core.pragma('dart2js:noInline')
  static KickNotify getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<KickNotify>(KickNotify.$_createMessage);
  static KickNotify? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get reason => $_getIZ(0);
  @$pb.TagNumber(1)
  set reason($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.Platform get byPlatform => $_getN(1);
  @$pb.TagNumber(2)
  set byPlatform($0.Platform value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasByPlatform() => $_has(1);
  @$pb.TagNumber(2)
  void clearByPlatform() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get byDeviceName => $_getSZ(2);
  @$pb.TagNumber(3)
  set byDeviceName($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasByDeviceName() => $_has(2);
  @$pb.TagNumber(3)
  void clearByDeviceName() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get at => $_getI64(3);
  @$pb.TagNumber(4)
  set at($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearAt() => $_clearField(4);
}

class PingReq extends $pb.GeneratedMessage {
  factory PingReq({
    $core.bool? background,
  }) {
    final result = PingReq._();
    if (background != null) result.background = background;
    return result;
  }

  PingReq._();

  factory PingReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingReq()..mergeFromBuffer(data, registry);
  factory PingReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      PingReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'PingReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: PingReq.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'background')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  PingReq copyWith(void Function(PingReq) updates) =>
      super.copyWith((message) => updates(message as PingReq)) as PingReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use PingReq() / PingReq.new instead')
  static PingReq create() => PingReq._();
  static $pb.GeneratedMessage $_createMessage() => PingReq._();
  @$core.override
  PingReq createEmptyInstance() => PingReq._();
  @$core.pragma('dart2js:noInline')
  static PingReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<PingReq>(PingReq.$_createMessage);
  static PingReq? _defaultInstance;

  /// true 表示 App 当前处于后台（用于服务端离线推送判断，含 iOS 后台）；false 前台。
  /// 使用 optional 保留字段存在性：显式 foreground（false）也有非空编码，不会与普通空 body 心跳混淆。
  @$pb.TagNumber(1)
  $core.bool get background => $_getBF(0);
  @$pb.TagNumber(1)
  set background($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasBackground() => $_has(0);
  @$pb.TagNumber(1)
  void clearBackground() => $_clearField(1);
}

class LogoutReq extends $pb.GeneratedMessage {
  factory LogoutReq() => LogoutReq._();

  LogoutReq._();

  factory LogoutReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutReq()..mergeFromBuffer(data, registry);
  factory LogoutReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LogoutReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LogoutReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: LogoutReq.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LogoutReq copyWith(void Function(LogoutReq) updates) =>
      super.copyWith((message) => updates(message as LogoutReq)) as LogoutReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use LogoutReq() / LogoutReq.new instead')
  static LogoutReq create() => LogoutReq._();
  static $pb.GeneratedMessage $_createMessage() => LogoutReq._();
  @$core.override
  LogoutReq createEmptyInstance() => LogoutReq._();
  @$core.pragma('dart2js:noInline')
  static LogoutReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LogoutReq>(LogoutReq.$_createMessage);
  static LogoutReq? _defaultInstance;
}

class RefreshTokenReq extends $pb.GeneratedMessage {
  factory RefreshTokenReq({
    $core.String? token,
  }) {
    final result = RefreshTokenReq._();
    if (token != null) result.token = token;
    return result;
  }

  RefreshTokenReq._();

  factory RefreshTokenReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshTokenReq()..mergeFromBuffer(data, registry);
  factory RefreshTokenReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshTokenReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshTokenReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: RefreshTokenReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'token')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshTokenReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshTokenReq copyWith(void Function(RefreshTokenReq) updates) =>
      super.copyWith((message) => updates(message as RefreshTokenReq))
          as RefreshTokenReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RefreshTokenReq() / RefreshTokenReq.new instead')
  static RefreshTokenReq create() => RefreshTokenReq._();
  static $pb.GeneratedMessage $_createMessage() => RefreshTokenReq._();
  @$core.override
  RefreshTokenReq createEmptyInstance() => RefreshTokenReq._();
  @$core.pragma('dart2js:noInline')
  static RefreshTokenReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RefreshTokenReq>(
          RefreshTokenReq.$_createMessage);
  static RefreshTokenReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get token => $_getSZ(0);
  @$pb.TagNumber(1)
  set token($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasToken() => $_has(0);
  @$pb.TagNumber(1)
  void clearToken() => $_clearField(1);
}

class RefreshTokenResp extends $pb.GeneratedMessage {
  factory RefreshTokenResp({
    $fixnum.Int64? expiresAt,
  }) {
    final result = RefreshTokenResp._();
    if (expiresAt != null) result.expiresAt = expiresAt;
    return result;
  }

  RefreshTokenResp._();

  factory RefreshTokenResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshTokenResp()..mergeFromBuffer(data, registry);
  factory RefreshTokenResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RefreshTokenResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RefreshTokenResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: RefreshTokenResp.$_createMessage)
    ..a<$fixnum.Int64>(
        1, _omitFieldNames ? '' : 'expiresAt', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshTokenResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RefreshTokenResp copyWith(void Function(RefreshTokenResp) updates) =>
      super.copyWith((message) => updates(message as RefreshTokenResp))
          as RefreshTokenResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RefreshTokenResp() / RefreshTokenResp.new instead')
  static RefreshTokenResp create() => RefreshTokenResp._();
  static $pb.GeneratedMessage $_createMessage() => RefreshTokenResp._();
  @$core.override
  RefreshTokenResp createEmptyInstance() => RefreshTokenResp._();
  @$core.pragma('dart2js:noInline')
  static RefreshTokenResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RefreshTokenResp>(
          RefreshTokenResp.$_createMessage);
  static RefreshTokenResp? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get expiresAt => $_getI64(0);
  @$pb.TagNumber(1)
  set expiresAt($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasExpiresAt() => $_has(0);
  @$pb.TagNumber(1)
  void clearExpiresAt() => $_clearField(1);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
