// This is a generated file - do not edit.
//
// Generated from im/common/v1/close_codes.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// WebSocket 关闭码（见 docs/design/protocol.md §6）。
/// 关闭原因（close reason）为 JSON，最长 123 字节，例如 {"retry_after":12}。
class CloseCode extends $pb.ProtobufEnum {
  static const CloseCode CLOSE_CODE_UNSPECIFIED =
      CloseCode._(0, _omitEnumNames ? '' : 'CLOSE_CODE_UNSPECIFIED');
  static const CloseCode CLOSE_NORMAL =
      CloseCode._(1000, _omitEnumNames ? '' : 'CLOSE_NORMAL');
  static const CloseCode CLOSE_GOING_AWAY =
      CloseCode._(1001, _omitEnumNames ? '' : 'CLOSE_GOING_AWAY');
  static const CloseCode CLOSE_ABNORMAL =
      CloseCode._(1006, _omitEnumNames ? '' : 'CLOSE_ABNORMAL');

  /// 4xxx 应用层
  static const CloseCode CLOSE_TOKEN_EXPIRED =
      CloseCode._(4001, _omitEnumNames ? '' : 'CLOSE_TOKEN_EXPIRED');
  static const CloseCode CLOSE_KICKED =
      CloseCode._(4002, _omitEnumNames ? '' : 'CLOSE_KICKED');
  static const CloseCode CLOSE_BANNED =
      CloseCode._(4003, _omitEnumNames ? '' : 'CLOSE_BANNED');
  static const CloseCode CLOSE_SDK_TOO_OLD =
      CloseCode._(4004, _omitEnumNames ? '' : 'CLOSE_SDK_TOO_OLD');
  static const CloseCode CLOSE_REPLACED =
      CloseCode._(4005, _omitEnumNames ? '' : 'CLOSE_REPLACED');
  static const CloseCode CLOSE_AUTH_TIMEOUT =
      CloseCode._(4006, _omitEnumNames ? '' : 'CLOSE_AUTH_TIMEOUT');
  static const CloseCode CLOSE_PROTOCOL_ERROR =
      CloseCode._(4007, _omitEnumNames ? '' : 'CLOSE_PROTOCOL_ERROR');
  static const CloseCode CLOSE_OVERLOADED =
      CloseCode._(4010, _omitEnumNames ? '' : 'CLOSE_OVERLOADED');
  static const CloseCode CLOSE_MIGRATING =
      CloseCode._(4011, _omitEnumNames ? '' : 'CLOSE_MIGRATING');

  static const $core.List<CloseCode> values = <CloseCode>[
    CLOSE_CODE_UNSPECIFIED,
    CLOSE_NORMAL,
    CLOSE_GOING_AWAY,
    CLOSE_ABNORMAL,
    CLOSE_TOKEN_EXPIRED,
    CLOSE_KICKED,
    CLOSE_BANNED,
    CLOSE_SDK_TOO_OLD,
    CLOSE_REPLACED,
    CLOSE_AUTH_TIMEOUT,
    CLOSE_PROTOCOL_ERROR,
    CLOSE_OVERLOADED,
    CLOSE_MIGRATING,
  ];

  static final $core.Map<$core.int, CloseCode> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static CloseCode? valueOf($core.int value) => _byValue[value];

  const CloseCode._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
