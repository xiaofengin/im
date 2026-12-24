// This is a generated file - do not edit.
//
// Generated from im/signal/v1/signal.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

/// 自定义信令（cmd 900），为音视频信令等场景预留。
/// 透传给目标在线用户（事件 custom.signal），不存储、不保证送达。
class CustomSignalReq extends $pb.GeneratedMessage {
  factory CustomSignalReq({
    $core.String? targetUid,
    $core.String? cid,
    $core.List<$core.int>? payload,
  }) {
    final result = CustomSignalReq._();
    if (targetUid != null) result.targetUid = targetUid;
    if (cid != null) result.cid = cid;
    if (payload != null) result.payload = payload;
    return result;
  }

  CustomSignalReq._();

  factory CustomSignalReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignalReq()..mergeFromBuffer(data, registry);
  factory CustomSignalReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignalReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CustomSignalReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.signal.v1'),
      createEmptyInstance: CustomSignalReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'targetUid')
    ..aOS(2, _omitFieldNames ? '' : 'cid')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'payload', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignalReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignalReq copyWith(void Function(CustomSignalReq) updates) =>
      super.copyWith((message) => updates(message as CustomSignalReq))
          as CustomSignalReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CustomSignalReq() / CustomSignalReq.new instead')
  static CustomSignalReq create() => CustomSignalReq._();
  static $pb.GeneratedMessage $_createMessage() => CustomSignalReq._();
  @$core.override
  CustomSignalReq createEmptyInstance() => CustomSignalReq._();
  @$core.pragma('dart2js:noInline')
  static CustomSignalReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CustomSignalReq>(
          CustomSignalReq.$_createMessage);
  static CustomSignalReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get targetUid => $_getSZ(0);
  @$pb.TagNumber(1)
  set targetUid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTargetUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearTargetUid() => $_clearField(1);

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

class CustomSignalResp extends $pb.GeneratedMessage {
  factory CustomSignalResp() => CustomSignalResp._();

  CustomSignalResp._();

  factory CustomSignalResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignalResp()..mergeFromBuffer(data, registry);
  factory CustomSignalResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomSignalResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CustomSignalResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.signal.v1'),
      createEmptyInstance: CustomSignalResp.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignalResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomSignalResp copyWith(void Function(CustomSignalResp) updates) =>
      super.copyWith((message) => updates(message as CustomSignalResp))
          as CustomSignalResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CustomSignalResp() / CustomSignalResp.new instead')
  static CustomSignalResp create() => CustomSignalResp._();
  static $pb.GeneratedMessage $_createMessage() => CustomSignalResp._();
  @$core.override
  CustomSignalResp createEmptyInstance() => CustomSignalResp._();
  @$core.pragma('dart2js:noInline')
  static CustomSignalResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CustomSignalResp>(
          CustomSignalResp.$_createMessage);
  static CustomSignalResp? _defaultInstance;
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
