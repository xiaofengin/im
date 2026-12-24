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

import 'package:protobuf/protobuf.dart' as $pb;

/// 会话类型。
class ConvType extends $pb.ProtobufEnum {
  static const ConvType CONV_TYPE_UNSPECIFIED =
      ConvType._(0, _omitEnumNames ? '' : 'CONV_TYPE_UNSPECIFIED');
  static const ConvType CONV_TYPE_SINGLE =
      ConvType._(1, _omitEnumNames ? '' : 'CONV_TYPE_SINGLE');
  static const ConvType CONV_TYPE_GROUP =
      ConvType._(2, _omitEnumNames ? '' : 'CONV_TYPE_GROUP');
  static const ConvType CONV_TYPE_LIVE =
      ConvType._(3, _omitEnumNames ? '' : 'CONV_TYPE_LIVE');
  static const ConvType CONV_TYPE_SYSTEM =
      ConvType._(4, _omitEnumNames ? '' : 'CONV_TYPE_SYSTEM');

  static const $core.List<ConvType> values = <ConvType>[
    CONV_TYPE_UNSPECIFIED,
    CONV_TYPE_SINGLE,
    CONV_TYPE_GROUP,
    CONV_TYPE_LIVE,
    CONV_TYPE_SYSTEM,
  ];

  static final $core.List<ConvType?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 4);
  static ConvType? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const ConvType._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
