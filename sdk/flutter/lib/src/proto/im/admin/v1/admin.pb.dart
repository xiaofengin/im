// This is a generated file - do not edit.
//
// Generated from im/admin/v1/admin.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class AdminDisableUserReq extends $pb.GeneratedMessage {
  factory AdminDisableUserReq({
    $core.String? uid,
  }) {
    final result = AdminDisableUserReq._();
    if (uid != null) result.uid = uid;
    return result;
  }

  AdminDisableUserReq._();

  factory AdminDisableUserReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminDisableUserReq()..mergeFromBuffer(data, registry);
  factory AdminDisableUserReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminDisableUserReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdminDisableUserReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.admin.v1'),
      createEmptyInstance: AdminDisableUserReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminDisableUserReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminDisableUserReq copyWith(void Function(AdminDisableUserReq) updates) =>
      super.copyWith((message) => updates(message as AdminDisableUserReq))
          as AdminDisableUserReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use AdminDisableUserReq() / AdminDisableUserReq.new instead')
  static AdminDisableUserReq create() => AdminDisableUserReq._();
  static $pb.GeneratedMessage $_createMessage() => AdminDisableUserReq._();
  @$core.override
  AdminDisableUserReq createEmptyInstance() => AdminDisableUserReq._();
  @$core.pragma('dart2js:noInline')
  static AdminDisableUserReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdminDisableUserReq>(
          AdminDisableUserReq.$_createMessage);
  static AdminDisableUserReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);
}

class AdminEnableUserReq extends $pb.GeneratedMessage {
  factory AdminEnableUserReq({
    $core.String? uid,
  }) {
    final result = AdminEnableUserReq._();
    if (uid != null) result.uid = uid;
    return result;
  }

  AdminEnableUserReq._();

  factory AdminEnableUserReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminEnableUserReq()..mergeFromBuffer(data, registry);
  factory AdminEnableUserReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminEnableUserReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdminEnableUserReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.admin.v1'),
      createEmptyInstance: AdminEnableUserReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminEnableUserReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminEnableUserReq copyWith(void Function(AdminEnableUserReq) updates) =>
      super.copyWith((message) => updates(message as AdminEnableUserReq))
          as AdminEnableUserReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AdminEnableUserReq() / AdminEnableUserReq.new instead')
  static AdminEnableUserReq create() => AdminEnableUserReq._();
  static $pb.GeneratedMessage $_createMessage() => AdminEnableUserReq._();
  @$core.override
  AdminEnableUserReq createEmptyInstance() => AdminEnableUserReq._();
  @$core.pragma('dart2js:noInline')
  static AdminEnableUserReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdminEnableUserReq>(
          AdminEnableUserReq.$_createMessage);
  static AdminEnableUserReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);
}

class AdminKickUserReq extends $pb.GeneratedMessage {
  factory AdminKickUserReq({
    $core.String? uid,
    $core.String? deviceClass,
  }) {
    final result = AdminKickUserReq._();
    if (uid != null) result.uid = uid;
    if (deviceClass != null) result.deviceClass = deviceClass;
    return result;
  }

  AdminKickUserReq._();

  factory AdminKickUserReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminKickUserReq()..mergeFromBuffer(data, registry);
  factory AdminKickUserReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminKickUserReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdminKickUserReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.admin.v1'),
      createEmptyInstance: AdminKickUserReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'deviceClass')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminKickUserReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminKickUserReq copyWith(void Function(AdminKickUserReq) updates) =>
      super.copyWith((message) => updates(message as AdminKickUserReq))
          as AdminKickUserReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AdminKickUserReq() / AdminKickUserReq.new instead')
  static AdminKickUserReq create() => AdminKickUserReq._();
  static $pb.GeneratedMessage $_createMessage() => AdminKickUserReq._();
  @$core.override
  AdminKickUserReq createEmptyInstance() => AdminKickUserReq._();
  @$core.pragma('dart2js:noInline')
  static AdminKickUserReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<AdminKickUserReq>(
          AdminKickUserReq.$_createMessage);
  static AdminKickUserReq? _defaultInstance;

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
}

class AdminSendNoticeReq extends $pb.GeneratedMessage {
  factory AdminSendNoticeReq({
    $core.String? uid,
    $core.String? title,
    $core.String? text,
    $core.List<$core.int>? data,
  }) {
    final result = AdminSendNoticeReq._();
    if (uid != null) result.uid = uid;
    if (title != null) result.title = title;
    if (text != null) result.text = text;
    if (data != null) result.data = data;
    return result;
  }

  AdminSendNoticeReq._();

  factory AdminSendNoticeReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminSendNoticeReq()..mergeFromBuffer(data, registry);
  factory AdminSendNoticeReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AdminSendNoticeReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AdminSendNoticeReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.admin.v1'),
      createEmptyInstance: AdminSendNoticeReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'title')
    ..aOS(3, _omitFieldNames ? '' : 'text')
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminSendNoticeReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AdminSendNoticeReq copyWith(void Function(AdminSendNoticeReq) updates) =>
      super.copyWith((message) => updates(message as AdminSendNoticeReq))
          as AdminSendNoticeReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AdminSendNoticeReq() / AdminSendNoticeReq.new instead')
  static AdminSendNoticeReq create() => AdminSendNoticeReq._();
  static $pb.GeneratedMessage $_createMessage() => AdminSendNoticeReq._();
  @$core.override
  AdminSendNoticeReq createEmptyInstance() => AdminSendNoticeReq._();
  @$core.pragma('dart2js:noInline')
  static AdminSendNoticeReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AdminSendNoticeReq>(
          AdminSendNoticeReq.$_createMessage);
  static AdminSendNoticeReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get title => $_getSZ(1);
  @$pb.TagNumber(2)
  set title($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTitle() => $_has(1);
  @$pb.TagNumber(2)
  void clearTitle() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get text => $_getSZ(2);
  @$pb.TagNumber(3)
  set text($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasText() => $_has(2);
  @$pb.TagNumber(3)
  void clearText() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get data => $_getN(3);
  @$pb.TagNumber(4)
  set data($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasData() => $_has(3);
  @$pb.TagNumber(4)
  void clearData() => $_clearField(4);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
