// This is a generated file - do not edit.
//
// Generated from im/frame/v1/frame.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// 帧标志位（Frame.flags）。
class FrameFlag extends $pb.ProtobufEnum {
  static const FrameFlag FRAME_FLAG_UNSPECIFIED =
      FrameFlag._(0, _omitEnumNames ? '' : 'FRAME_FLAG_UNSPECIFIED');
  static const FrameFlag FLAG_GZIP =
      FrameFlag._(1, _omitEnumNames ? '' : 'FLAG_GZIP');
  static const FrameFlag FLAG_RESPONSE =
      FrameFlag._(2, _omitEnumNames ? '' : 'FLAG_RESPONSE');

  static const $core.List<FrameFlag> values = <FrameFlag>[
    FRAME_FLAG_UNSPECIFIED,
    FLAG_GZIP,
    FLAG_RESPONSE,
  ];

  static final $core.List<FrameFlag?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static FrameFlag? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const FrameFlag._(super.value, super.name);
}

/// 命令号。完整语义见 protocol.md §4。
/// 600–699 为原好友关系命令段，已废弃，编号保留不复用。
class Cmd extends $pb.ProtobufEnum {
  static const Cmd CMD_UNSPECIFIED =
      Cmd._(0, _omitEnumNames ? '' : 'CMD_UNSPECIFIED');

  /// ---------- 1xx 连接 ----------
  static const Cmd CMD_AUTH = Cmd._(100, _omitEnumNames ? '' : 'CMD_AUTH');
  static const Cmd CMD_PING = Cmd._(101, _omitEnumNames ? '' : 'CMD_PING');
  static const Cmd CMD_KICK = Cmd._(103, _omitEnumNames ? '' : 'CMD_KICK');
  static const Cmd CMD_LOGOUT = Cmd._(104, _omitEnumNames ? '' : 'CMD_LOGOUT');
  static const Cmd CMD_REFRESH_TOKEN =
      Cmd._(105, _omitEnumNames ? '' : 'CMD_REFRESH_TOKEN');

  /// ---------- 2xx 消息 ----------
  static const Cmd CMD_SEND_MSG =
      Cmd._(200, _omitEnumNames ? '' : 'CMD_SEND_MSG');
  static const Cmd CMD_EDIT_MSG =
      Cmd._(201, _omitEnumNames ? '' : 'CMD_EDIT_MSG');
  static const Cmd CMD_RECALL_MSG =
      Cmd._(202, _omitEnumNames ? '' : 'CMD_RECALL_MSG');
  static const Cmd CMD_DELETE_MSG =
      Cmd._(203, _omitEnumNames ? '' : 'CMD_DELETE_MSG');
  static const Cmd CMD_CLEAR_HISTORY =
      Cmd._(204, _omitEnumNames ? '' : 'CMD_CLEAR_HISTORY');
  static const Cmd CMD_MARK_READ =
      Cmd._(205, _omitEnumNames ? '' : 'CMD_MARK_READ');

  /// ---------- 3xx 同步与查询 ----------
  static const Cmd CMD_SYNC_USER_EVENTS =
      Cmd._(300, _omitEnumNames ? '' : 'CMD_SYNC_USER_EVENTS');
  static const Cmd CMD_SYNC_CHANNEL_EVENTS =
      Cmd._(301, _omitEnumNames ? '' : 'CMD_SYNC_CHANNEL_EVENTS');
  static const Cmd CMD_SYNC_CONVERSATIONS =
      Cmd._(302, _omitEnumNames ? '' : 'CMD_SYNC_CONVERSATIONS');
  static const Cmd CMD_GET_CONVERSATION =
      Cmd._(303, _omitEnumNames ? '' : 'CMD_GET_CONVERSATION');
  static const Cmd CMD_GET_MESSAGES =
      Cmd._(304, _omitEnumNames ? '' : 'CMD_GET_MESSAGES');
  static const Cmd CMD_GET_READ_RECEIPT =
      Cmd._(305, _omitEnumNames ? '' : 'CMD_GET_READ_RECEIPT');

  /// ---------- 4xx 服务端推送 ----------
  static const Cmd CMD_EVENT_PUSH =
      Cmd._(400, _omitEnumNames ? '' : 'CMD_EVENT_PUSH');

  /// ---------- 5xx 会话与群组 ----------
  static const Cmd CMD_SET_CONV_SETTINGS =
      Cmd._(500, _omitEnumNames ? '' : 'CMD_SET_CONV_SETTINGS');
  static const Cmd CMD_CREATE_CONVERSATION =
      Cmd._(501, _omitEnumNames ? '' : 'CMD_CREATE_CONVERSATION');
  static const Cmd CMD_CREATE_GROUP =
      Cmd._(510, _omitEnumNames ? '' : 'CMD_CREATE_GROUP');
  static const Cmd CMD_UPDATE_GROUP =
      Cmd._(511, _omitEnumNames ? '' : 'CMD_UPDATE_GROUP');
  static const Cmd CMD_DISMISS_GROUP =
      Cmd._(512, _omitEnumNames ? '' : 'CMD_DISMISS_GROUP');
  static const Cmd CMD_TRANSFER_GROUP =
      Cmd._(513, _omitEnumNames ? '' : 'CMD_TRANSFER_GROUP');
  static const Cmd CMD_ADD_MEMBERS =
      Cmd._(514, _omitEnumNames ? '' : 'CMD_ADD_MEMBERS');
  static const Cmd CMD_REMOVE_MEMBERS =
      Cmd._(515, _omitEnumNames ? '' : 'CMD_REMOVE_MEMBERS');
  static const Cmd CMD_QUIT_GROUP =
      Cmd._(516, _omitEnumNames ? '' : 'CMD_QUIT_GROUP');
  static const Cmd CMD_SET_MEMBER_ROLE =
      Cmd._(517, _omitEnumNames ? '' : 'CMD_SET_MEMBER_ROLE');
  static const Cmd CMD_MUTE_MEMBER =
      Cmd._(518, _omitEnumNames ? '' : 'CMD_MUTE_MEMBER');
  static const Cmd CMD_MUTE_ALL =
      Cmd._(519, _omitEnumNames ? '' : 'CMD_MUTE_ALL');
  static const Cmd CMD_GET_GROUP =
      Cmd._(520, _omitEnumNames ? '' : 'CMD_GET_GROUP');
  static const Cmd CMD_GET_MEMBERS =
      Cmd._(521, _omitEnumNames ? '' : 'CMD_GET_MEMBERS');

  /// ---------- 7xx 用户 ----------
  static const Cmd CMD_GET_USERS =
      Cmd._(700, _omitEnumNames ? '' : 'CMD_GET_USERS');
  static const Cmd CMD_UPDATE_PROFILE =
      Cmd._(701, _omitEnumNames ? '' : 'CMD_UPDATE_PROFILE');
  static const Cmd CMD_GET_SETTINGS =
      Cmd._(702, _omitEnumNames ? '' : 'CMD_GET_SETTINGS');
  static const Cmd CMD_UPDATE_SETTINGS =
      Cmd._(703, _omitEnumNames ? '' : 'CMD_UPDATE_SETTINGS');
  static const Cmd CMD_SET_PUSH_TOKEN =
      Cmd._(704, _omitEnumNames ? '' : 'CMD_SET_PUSH_TOKEN');
  static const Cmd CMD_GET_UPLOAD_URL =
      Cmd._(705, _omitEnumNames ? '' : 'CMD_GET_UPLOAD_URL');

  /// ---------- 8xx 管理（admin） ----------
  static const Cmd CMD_ADMIN_DISABLE_USER =
      Cmd._(800, _omitEnumNames ? '' : 'CMD_ADMIN_DISABLE_USER');
  static const Cmd CMD_ADMIN_ENABLE_USER =
      Cmd._(801, _omitEnumNames ? '' : 'CMD_ADMIN_ENABLE_USER');
  static const Cmd CMD_ADMIN_KICK_USER =
      Cmd._(802, _omitEnumNames ? '' : 'CMD_ADMIN_KICK_USER');
  static const Cmd CMD_ADMIN_SEND_NOTICE =
      Cmd._(803, _omitEnumNames ? '' : 'CMD_ADMIN_SEND_NOTICE');

  /// ---------- 9xx 自定义信令 ----------
  static const Cmd CMD_CUSTOM_SIGNAL =
      Cmd._(900, _omitEnumNames ? '' : 'CMD_CUSTOM_SIGNAL');

  static const $core.List<Cmd> values = <Cmd>[
    CMD_UNSPECIFIED,
    CMD_AUTH,
    CMD_PING,
    CMD_KICK,
    CMD_LOGOUT,
    CMD_REFRESH_TOKEN,
    CMD_SEND_MSG,
    CMD_EDIT_MSG,
    CMD_RECALL_MSG,
    CMD_DELETE_MSG,
    CMD_CLEAR_HISTORY,
    CMD_MARK_READ,
    CMD_SYNC_USER_EVENTS,
    CMD_SYNC_CHANNEL_EVENTS,
    CMD_SYNC_CONVERSATIONS,
    CMD_GET_CONVERSATION,
    CMD_GET_MESSAGES,
    CMD_GET_READ_RECEIPT,
    CMD_EVENT_PUSH,
    CMD_SET_CONV_SETTINGS,
    CMD_CREATE_CONVERSATION,
    CMD_CREATE_GROUP,
    CMD_UPDATE_GROUP,
    CMD_DISMISS_GROUP,
    CMD_TRANSFER_GROUP,
    CMD_ADD_MEMBERS,
    CMD_REMOVE_MEMBERS,
    CMD_QUIT_GROUP,
    CMD_SET_MEMBER_ROLE,
    CMD_MUTE_MEMBER,
    CMD_MUTE_ALL,
    CMD_GET_GROUP,
    CMD_GET_MEMBERS,
    CMD_GET_USERS,
    CMD_UPDATE_PROFILE,
    CMD_GET_SETTINGS,
    CMD_UPDATE_SETTINGS,
    CMD_SET_PUSH_TOKEN,
    CMD_GET_UPLOAD_URL,
    CMD_ADMIN_DISABLE_USER,
    CMD_ADMIN_ENABLE_USER,
    CMD_ADMIN_KICK_USER,
    CMD_ADMIN_SEND_NOTICE,
    CMD_CUSTOM_SIGNAL,
  ];

  static final $core.Map<$core.int, Cmd> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static Cmd? valueOf($core.int value) => _byValue[value];

  const Cmd._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
