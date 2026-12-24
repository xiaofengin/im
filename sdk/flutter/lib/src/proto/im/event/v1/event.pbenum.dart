// This is a generated file - do not edit.
//
// Generated from im/event/v1/event.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// 事件类型码（见 protocol.md §5.2）。
class EventType extends $pb.ProtobufEnum {
  static const EventType EVENT_TYPE_UNSPECIFIED =
      EventType._(0, _omitEnumNames ? '' : 'EVENT_TYPE_UNSPECIFIED');

  /// ---------- 会话事件（带 channel_seq，存储，cmd 301 同步） ----------
  static const EventType EVENT_MESSAGE_NEW =
      EventType._(101, _omitEnumNames ? '' : 'EVENT_MESSAGE_NEW');
  static const EventType EVENT_MESSAGE_EDITED =
      EventType._(102, _omitEnumNames ? '' : 'EVENT_MESSAGE_EDITED');
  static const EventType EVENT_MESSAGE_RECALLED =
      EventType._(103, _omitEnumNames ? '' : 'EVENT_MESSAGE_RECALLED');
  static const EventType EVENT_MESSAGE_DELETED =
      EventType._(104, _omitEnumNames ? '' : 'EVENT_MESSAGE_DELETED');
  static const EventType EVENT_CHANNEL_CREATED =
      EventType._(110, _omitEnumNames ? '' : 'EVENT_CHANNEL_CREATED');
  static const EventType EVENT_CHANNEL_UPDATED =
      EventType._(111, _omitEnumNames ? '' : 'EVENT_CHANNEL_UPDATED');
  static const EventType EVENT_CHANNEL_OWNER_TRANSFERRED =
      EventType._(112, _omitEnumNames ? '' : 'EVENT_CHANNEL_OWNER_TRANSFERRED');
  static const EventType EVENT_CHANNEL_DISMISSED =
      EventType._(113, _omitEnumNames ? '' : 'EVENT_CHANNEL_DISMISSED');
  static const EventType EVENT_MEMBER_ADDED =
      EventType._(120, _omitEnumNames ? '' : 'EVENT_MEMBER_ADDED');
  static const EventType EVENT_MEMBER_REMOVED =
      EventType._(121, _omitEnumNames ? '' : 'EVENT_MEMBER_REMOVED');
  static const EventType EVENT_MEMBER_UPDATED =
      EventType._(122, _omitEnumNames ? '' : 'EVENT_MEMBER_UPDATED');

  /// ---------- 用户事件（带 user_seq，存储，cmd 300 同步） ----------
  static const EventType EVENT_CONVERSATION_READ =
      EventType._(201, _omitEnumNames ? '' : 'EVENT_CONVERSATION_READ');
  static const EventType EVENT_CONVERSATION_SETTINGS =
      EventType._(202, _omitEnumNames ? '' : 'EVENT_CONVERSATION_SETTINGS');
  static const EventType EVENT_CONVERSATION_CLEARED =
      EventType._(203, _omitEnumNames ? '' : 'EVENT_CONVERSATION_CLEARED');
  static const EventType EVENT_CONVERSATION_LEFT =
      EventType._(204, _omitEnumNames ? '' : 'EVENT_CONVERSATION_LEFT');
  static const EventType EVENT_MESSAGE_HIDDEN =
      EventType._(205, _omitEnumNames ? '' : 'EVENT_MESSAGE_HIDDEN');
  static const EventType EVENT_USER_PROFILE_UPDATED =
      EventType._(230, _omitEnumNames ? '' : 'EVENT_USER_PROFILE_UPDATED');

  /// ---------- 瞬时事件（不存储，只推在线连接，不保证送达） ----------
  static const EventType EVENT_PEER_READ =
      EventType._(301, _omitEnumNames ? '' : 'EVENT_PEER_READ');
  static const EventType EVENT_CHANNEL_NOTIFY =
      EventType._(302, _omitEnumNames ? '' : 'EVENT_CHANNEL_NOTIFY');
  static const EventType EVENT_CUSTOM_SIGNAL =
      EventType._(303, _omitEnumNames ? '' : 'EVENT_CUSTOM_SIGNAL');

  static const $core.List<EventType> values = <EventType>[
    EVENT_TYPE_UNSPECIFIED,
    EVENT_MESSAGE_NEW,
    EVENT_MESSAGE_EDITED,
    EVENT_MESSAGE_RECALLED,
    EVENT_MESSAGE_DELETED,
    EVENT_CHANNEL_CREATED,
    EVENT_CHANNEL_UPDATED,
    EVENT_CHANNEL_OWNER_TRANSFERRED,
    EVENT_CHANNEL_DISMISSED,
    EVENT_MEMBER_ADDED,
    EVENT_MEMBER_REMOVED,
    EVENT_MEMBER_UPDATED,
    EVENT_CONVERSATION_READ,
    EVENT_CONVERSATION_SETTINGS,
    EVENT_CONVERSATION_CLEARED,
    EVENT_CONVERSATION_LEFT,
    EVENT_MESSAGE_HIDDEN,
    EVENT_USER_PROFILE_UPDATED,
    EVENT_PEER_READ,
    EVENT_CHANNEL_NOTIFY,
    EVENT_CUSTOM_SIGNAL,
  ];

  static final $core.Map<$core.int, EventType> _byValue =
      $pb.ProtobufEnum.initByValue(values);
  static EventType? valueOf($core.int value) => _byValue[value];

  const EventType._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
