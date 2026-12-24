// This is a generated file - do not edit.
//
// Generated from im/common/v1/errors.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// 错误码定义（唯一权威来源）。
/// 完整语义见 docs/design/protocol.md §7。规则：
///   - 0 表示成功
///   - 10xxx 通用 / 11xxx 鉴权 / 20xxx 消息 / 30xxx 会话与群组
///   - 40xxx 预留（原好友关系错误码，已废弃不复用）
///   - 50xxx 内容审核（预留）/ 60xxx 权限
///   - 新增只追加，不删除、不重编号；废弃的编号保留
class Code extends $pb.ProtobufEnum {
  static const Code CODE_UNSPECIFIED =
      Code._(0, _omitEnumNames ? '' : 'CODE_UNSPECIFIED');

  /// ---------- 10xxx 通用 ----------
  static const Code CODE_INTERNAL_ERROR =
      Code._(10001, _omitEnumNames ? '' : 'CODE_INTERNAL_ERROR');
  static const Code CODE_INVALID_PARAM =
      Code._(10002, _omitEnumNames ? '' : 'CODE_INVALID_PARAM');
  static const Code CODE_RATE_LIMITED =
      Code._(10003, _omitEnumNames ? '' : 'CODE_RATE_LIMITED');
  static const Code CODE_TIMEOUT =
      Code._(10004, _omitEnumNames ? '' : 'CODE_TIMEOUT');
  static const Code CODE_UNSUPPORTED_CMD =
      Code._(10005, _omitEnumNames ? '' : 'CODE_UNSUPPORTED_CMD');
  static const Code CODE_BUSY =
      Code._(10006, _omitEnumNames ? '' : 'CODE_BUSY');

  /// ---------- 11xxx 鉴权 ----------
  static const Code CODE_TOKEN_INVALID =
      Code._(11001, _omitEnumNames ? '' : 'CODE_TOKEN_INVALID');
  static const Code CODE_TOKEN_EXPIRED =
      Code._(11002, _omitEnumNames ? '' : 'CODE_TOKEN_EXPIRED');
  static const Code CODE_ACCOUNT_DISABLED =
      Code._(11003, _omitEnumNames ? '' : 'CODE_ACCOUNT_DISABLED');
  static const Code CODE_SDK_TOO_OLD =
      Code._(11004, _omitEnumNames ? '' : 'CODE_SDK_TOO_OLD');
  static const Code CODE_UNAUTHENTICATED =
      Code._(11005, _omitEnumNames ? '' : 'CODE_UNAUTHENTICATED');
  static const Code CODE_DEVICE_LIMIT =
      Code._(11006, _omitEnumNames ? '' : 'CODE_DEVICE_LIMIT');

  /// ---------- 20xxx 消息 ----------
  static const Code CODE_MSG_NOT_FOUND =
      Code._(20001, _omitEnumNames ? '' : 'CODE_MSG_NOT_FOUND');
  static const Code CODE_MSG_INVALID =
      Code._(20002, _omitEnumNames ? '' : 'CODE_MSG_INVALID');
  static const Code CODE_RECALL_WINDOW_EXPIRED =
      Code._(20003, _omitEnumNames ? '' : 'CODE_RECALL_WINDOW_EXPIRED');
  static const Code CODE_EDIT_WINDOW_EXPIRED =
      Code._(20004, _omitEnumNames ? '' : 'CODE_EDIT_WINDOW_EXPIRED');
  static const Code CODE_MSG_FORBIDDEN =
      Code._(20005, _omitEnumNames ? '' : 'CODE_MSG_FORBIDDEN');
  static const Code CODE_MSG_TYPE_NOT_EDITABLE =
      Code._(20006, _omitEnumNames ? '' : 'CODE_MSG_TYPE_NOT_EDITABLE');
  static const Code CODE_MSG_GONE =
      Code._(20007, _omitEnumNames ? '' : 'CODE_MSG_GONE');

  /// ---------- 30xxx 会话与群组 ----------
  static const Code CODE_CONV_NOT_FOUND =
      Code._(30001, _omitEnumNames ? '' : 'CODE_CONV_NOT_FOUND');
  static const Code CODE_NOT_MEMBER =
      Code._(30002, _omitEnumNames ? '' : 'CODE_NOT_MEMBER');
  static const Code CODE_GROUP_DISMISSED =
      Code._(30003, _omitEnumNames ? '' : 'CODE_GROUP_DISMISSED');
  static const Code CODE_GROUP_FULL =
      Code._(30004, _omitEnumNames ? '' : 'CODE_GROUP_FULL');
  static const Code CODE_YOU_ARE_MUTED =
      Code._(30005, _omitEnumNames ? '' : 'CODE_YOU_ARE_MUTED');
  static const Code CODE_GROUP_MUTED =
      Code._(30006, _omitEnumNames ? '' : 'CODE_GROUP_MUTED');
  static const Code CODE_NO_ADMIN_ROLE =
      Code._(30007, _omitEnumNames ? '' : 'CODE_NO_ADMIN_ROLE');
  static const Code CODE_ALREADY_MEMBER =
      Code._(30008, _omitEnumNames ? '' : 'CODE_ALREADY_MEMBER');
  static const Code CODE_OWNER_CANNOT_QUIT =
      Code._(30009, _omitEnumNames ? '' : 'CODE_OWNER_CANNOT_QUIT');
  static const Code CODE_CANNOT_SELF =
      Code._(30010, _omitEnumNames ? '' : 'CODE_CANNOT_SELF');
  static const Code CODE_USER_NOT_FOUND =
      Code._(30011, _omitEnumNames ? '' : 'CODE_USER_NOT_FOUND');

  /// ---------- 50xxx 内容审核（预留，本期不返回） ----------
  static const Code CODE_CONTENT_VIOLATION =
      Code._(50001, _omitEnumNames ? '' : 'CODE_CONTENT_VIOLATION');

  /// ---------- 60xxx 权限 ----------
  static const Code CODE_ADMIN_REQUIRED =
      Code._(60001, _omitEnumNames ? '' : 'CODE_ADMIN_REQUIRED');

  static const $core.List<Code> values = <Code>[
    CODE_UNSPECIFIED,
    CODE_INTERNAL_ERROR,
    CODE_INVALID_PARAM,
    CODE_RATE_LIMITED,
    CODE_TIMEOUT,
    CODE_UNSUPPORTED_CMD,
    CODE_BUSY,
    CODE_TOKEN_INVALID,
    CODE_TOKEN_EXPIRED,
    CODE_ACCOUNT_DISABLED,
    CODE_SDK_TOO_OLD,
    CODE_UNAUTHENTICATED,
    CODE_DEVICE_LIMIT,
    CODE_MSG_NOT_FOUND,
    CODE_MSG_INVALID,
    CODE_RECALL_WINDOW_EXPIRED,
    CODE_EDIT_WINDOW_EXPIRED,
    CODE_MSG_FORBIDDEN,
    CODE_MSG_TYPE_NOT_EDITABLE,
    CODE_MSG_GONE,
    CODE_CONV_NOT_FOUND,
    CODE_NOT_MEMBER,
    CODE_GROUP_DISMISSED,
    CODE_GROUP_FULL,
    CODE_YOU_ARE_MUTED,
    CODE_GROUP_MUTED,
    CODE_NO_ADMIN_ROLE,
    CODE_ALREADY_MEMBER,
    CODE_OWNER_CANNOT_QUIT,
    CODE_CANNOT_SELF,
    CODE_USER_NOT_FOUND,
    CODE_CONTENT_VIOLATION,
    CODE_ADMIN_REQUIRED,
  ];

  static final $core.Map<$core.int, Code> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static Code? valueOf($core.int value) => _byValue[value];

  const Code._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
