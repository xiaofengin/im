// This is a generated file - do not edit.
//
// Generated from im/message/v1/message.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// 消息类型（Message.type）。内容字段见各 Content 消息，Message.content
/// 存对应类型的 protobuf 编码。客户端遇到不认识的 type 显示占位，不丢弃。
class MsgType extends $pb.ProtobufEnum {
  static const MsgType MSG_TYPE_UNSPECIFIED =
      MsgType._(0, _omitEnumNames ? '' : 'MSG_TYPE_UNSPECIFIED');
  static const MsgType MSG_TEXT =
      MsgType._(1, _omitEnumNames ? '' : 'MSG_TEXT');
  static const MsgType MSG_IMAGE =
      MsgType._(2, _omitEnumNames ? '' : 'MSG_IMAGE');
  static const MsgType MSG_VOICE =
      MsgType._(3, _omitEnumNames ? '' : 'MSG_VOICE');
  static const MsgType MSG_VIDEO =
      MsgType._(4, _omitEnumNames ? '' : 'MSG_VIDEO');
  static const MsgType MSG_FILE =
      MsgType._(5, _omitEnumNames ? '' : 'MSG_FILE');
  static const MsgType MSG_COMMAND =
      MsgType._(6, _omitEnumNames ? '' : 'MSG_COMMAND');
  static const MsgType MSG_CUSTOM =
      MsgType._(100, _omitEnumNames ? '' : 'MSG_CUSTOM');
  static const MsgType MSG_SYSTEM =
      MsgType._(1000, _omitEnumNames ? '' : 'MSG_SYSTEM');

  static const $core.List<MsgType> values = <MsgType>[
    MSG_TYPE_UNSPECIFIED,
    MSG_TEXT,
    MSG_IMAGE,
    MSG_VOICE,
    MSG_VIDEO,
    MSG_FILE,
    MSG_COMMAND,
    MSG_CUSTOM,
    MSG_SYSTEM,
  ];

  static final $core.Map<$core.int, MsgType> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static MsgType? valueOf($core.int value) => _byValue[value];

  const MsgType._(super.value, super.name);
}

/// 消息状态。
class MsgStatus extends $pb.ProtobufEnum {
  static const MsgStatus MSG_STATUS_UNSPECIFIED =
      MsgStatus._(0, _omitEnumNames ? '' : 'MSG_STATUS_UNSPECIFIED');
  static const MsgStatus MSG_STATUS_NORMAL =
      MsgStatus._(1, _omitEnumNames ? '' : 'MSG_STATUS_NORMAL');
  static const MsgStatus MSG_STATUS_RECALLED =
      MsgStatus._(2, _omitEnumNames ? '' : 'MSG_STATUS_RECALLED');
  static const MsgStatus MSG_STATUS_DELETED =
      MsgStatus._(3, _omitEnumNames ? '' : 'MSG_STATUS_DELETED');

  static const $core.List<MsgStatus> values = <MsgStatus>[
    MSG_STATUS_UNSPECIFIED,
    MSG_STATUS_NORMAL,
    MSG_STATUS_RECALLED,
    MSG_STATUS_DELETED,
  ];

  static final $core.List<MsgStatus?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 3);
  static MsgStatus? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const MsgStatus._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
