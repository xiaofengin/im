// This is a generated file - do not edit.
//
// Generated from im/frame/v1/config.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

/// SDK 初始化配置（gomobile NewClient 的 configPB）。
class SDKConfig extends $pb.GeneratedMessage {
  factory SDKConfig({
    $core.Iterable<$core.String>? wsUrls,
    $core.int? heartbeatSec,
    $core.int? logLevel,
    $core.String? apiUrl,
  }) {
    final result = SDKConfig._();
    if (wsUrls != null) result.wsUrls.addAll(wsUrls);
    if (heartbeatSec != null) result.heartbeatSec = heartbeatSec;
    if (logLevel != null) result.logLevel = logLevel;
    if (apiUrl != null) result.apiUrl = apiUrl;
    return result;
  }

  SDKConfig._();

  factory SDKConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SDKConfig()..mergeFromBuffer(data, registry);
  factory SDKConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SDKConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SDKConfig',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.frame.v1'),
      createEmptyInstance: SDKConfig.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'wsUrls')
    ..aI(2, _omitFieldNames ? '' : 'heartbeatSec',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(3, _omitFieldNames ? '' : 'logLevel')
    ..aOS(4, _omitFieldNames ? '' : 'apiUrl')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SDKConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SDKConfig copyWith(void Function(SDKConfig) updates) =>
      super.copyWith((message) => updates(message as SDKConfig)) as SDKConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SDKConfig() / SDKConfig.new instead')
  static SDKConfig create() => SDKConfig._();
  static $pb.GeneratedMessage $_createMessage() => SDKConfig._();
  @$core.override
  SDKConfig createEmptyInstance() => SDKConfig._();
  @$core.pragma('dart2js:noInline')
  static SDKConfig getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SDKConfig>(SDKConfig.$_createMessage);
  static SDKConfig? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get wsUrls => $_getList(0);

  @$pb.TagNumber(2)
  $core.int get heartbeatSec => $_getIZ(1);
  @$pb.TagNumber(2)
  set heartbeatSec($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasHeartbeatSec() => $_has(1);
  @$pb.TagNumber(2)
  void clearHeartbeatSec() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get logLevel => $_getIZ(2);
  @$pb.TagNumber(3)
  set logLevel($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLogLevel() => $_has(2);
  @$pb.TagNumber(3)
  void clearLogLevel() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get apiUrl => $_getSZ(3);
  @$pb.TagNumber(4)
  set apiUrl($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasApiUrl() => $_has(3);
  @$pb.TagNumber(4)
  void clearApiUrl() => $_clearField(4);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
