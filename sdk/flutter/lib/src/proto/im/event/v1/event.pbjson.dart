// This is a generated file - do not edit.
//
// Generated from im/event/v1/event.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports
// ignore_for_file: unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use eventTypeDescriptor instead')
const EventType$json = {
  '1': 'EventType',
  '2': [
    {'1': 'EVENT_TYPE_UNSPECIFIED', '2': 0},
    {'1': 'EVENT_MESSAGE_NEW', '2': 101},
    {'1': 'EVENT_MESSAGE_EDITED', '2': 102},
    {'1': 'EVENT_MESSAGE_RECALLED', '2': 103},
    {'1': 'EVENT_MESSAGE_DELETED', '2': 104},
    {'1': 'EVENT_CHANNEL_CREATED', '2': 110},
    {'1': 'EVENT_CHANNEL_UPDATED', '2': 111},
    {'1': 'EVENT_CHANNEL_OWNER_TRANSFERRED', '2': 112},
    {'1': 'EVENT_CHANNEL_DISMISSED', '2': 113},
    {'1': 'EVENT_MEMBER_ADDED', '2': 120},
    {'1': 'EVENT_MEMBER_REMOVED', '2': 121},
    {'1': 'EVENT_MEMBER_UPDATED', '2': 122},
    {'1': 'EVENT_CONVERSATION_READ', '2': 201},
    {'1': 'EVENT_CONVERSATION_SETTINGS', '2': 202},
    {'1': 'EVENT_CONVERSATION_CLEARED', '2': 203},
    {'1': 'EVENT_CONVERSATION_LEFT', '2': 204},
    {'1': 'EVENT_MESSAGE_HIDDEN', '2': 205},
    {'1': 'EVENT_USER_PROFILE_UPDATED', '2': 230},
    {'1': 'EVENT_PEER_READ', '2': 301},
    {'1': 'EVENT_CHANNEL_NOTIFY', '2': 302},
    {'1': 'EVENT_CUSTOM_SIGNAL', '2': 303},
  ],
};

/// Descriptor for `EventType`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List eventTypeDescriptor = $convert.base64Decode(
    'CglFdmVudFR5cGUSGgoWRVZFTlRfVFlQRV9VTlNQRUNJRklFRBAAEhUKEUVWRU5UX01FU1NBR0'
    'VfTkVXEGUSGAoURVZFTlRfTUVTU0FHRV9FRElURUQQZhIaChZFVkVOVF9NRVNTQUdFX1JFQ0FM'
    'TEVEEGcSGQoVRVZFTlRfTUVTU0FHRV9ERUxFVEVEEGgSGQoVRVZFTlRfQ0hBTk5FTF9DUkVBVE'
    'VEEG4SGQoVRVZFTlRfQ0hBTk5FTF9VUERBVEVEEG8SIwofRVZFTlRfQ0hBTk5FTF9PV05FUl9U'
    'UkFOU0ZFUlJFRBBwEhsKF0VWRU5UX0NIQU5ORUxfRElTTUlTU0VEEHESFgoSRVZFTlRfTUVNQk'
    'VSX0FEREVEEHgSGAoURVZFTlRfTUVNQkVSX1JFTU9WRUQQeRIYChRFVkVOVF9NRU1CRVJfVVBE'
    'QVRFRBB6EhwKF0VWRU5UX0NPTlZFUlNBVElPTl9SRUFEEMkBEiAKG0VWRU5UX0NPTlZFUlNBVE'
    'lPTl9TRVRUSU5HUxDKARIfChpFVkVOVF9DT05WRVJTQVRJT05fQ0xFQVJFRBDLARIcChdFVkVO'
    'VF9DT05WRVJTQVRJT05fTEVGVBDMARIZChRFVkVOVF9NRVNTQUdFX0hJRERFThDNARIfChpFVk'
    'VOVF9VU0VSX1BST0ZJTEVfVVBEQVRFRBDmARIUCg9FVkVOVF9QRUVSX1JFQUQQrQISGQoURVZF'
    'TlRfQ0hBTk5FTF9OT1RJRlkQrgISGAoTRVZFTlRfQ1VTVE9NX1NJR05BTBCvAg==');

@$core.Deprecated('Use eventDescriptor instead')
const Event$json = {
  '1': 'Event',
  '2': [
    {
      '1': 'type',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.im.event.v1.EventType',
      '10': 'type'
    },
    {'1': 'cid', '3': 2, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'channel_seq', '3': 3, '4': 1, '5': 4, '10': 'channelSeq'},
    {'1': 'user_seq', '3': 4, '4': 1, '5': 4, '10': 'userSeq'},
    {'1': 'msg_index', '3': 5, '4': 1, '5': 4, '10': 'msgIndex'},
    {'1': 'operator_uid', '3': 6, '4': 1, '5': 9, '10': 'operatorUid'},
    {'1': 'created_at', '3': 7, '4': 1, '5': 3, '10': 'createdAt'},
    {
      '1': 'message_new',
      '3': 101,
      '4': 1,
      '5': 11,
      '6': '.im.message.v1.Message',
      '9': 0,
      '10': 'messageNew'
    },
    {
      '1': 'message_edited',
      '3': 102,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MessageEdited',
      '9': 0,
      '10': 'messageEdited'
    },
    {
      '1': 'message_recalled',
      '3': 103,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MessageRecalled',
      '9': 0,
      '10': 'messageRecalled'
    },
    {
      '1': 'message_deleted',
      '3': 104,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MessageDeleted',
      '9': 0,
      '10': 'messageDeleted'
    },
    {
      '1': 'channel_created',
      '3': 110,
      '4': 1,
      '5': 11,
      '6': '.im.channel.v1.GroupInfo',
      '9': 0,
      '10': 'channelCreated'
    },
    {
      '1': 'channel_updated',
      '3': 111,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ChannelUpdated',
      '9': 0,
      '10': 'channelUpdated'
    },
    {
      '1': 'channel_owner_transferred',
      '3': 112,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.OwnerTransferred',
      '9': 0,
      '10': 'channelOwnerTransferred'
    },
    {
      '1': 'channel_dismissed',
      '3': 113,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ChannelDismissed',
      '9': 0,
      '10': 'channelDismissed'
    },
    {
      '1': 'members_added',
      '3': 120,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MembersAdded',
      '9': 0,
      '10': 'membersAdded'
    },
    {
      '1': 'members_removed',
      '3': 121,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MembersRemoved',
      '9': 0,
      '10': 'membersRemoved'
    },
    {
      '1': 'member_updated',
      '3': 122,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MemberUpdated',
      '9': 0,
      '10': 'memberUpdated'
    },
    {
      '1': 'conversation_read',
      '3': 201,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ConversationRead',
      '9': 0,
      '10': 'conversationRead'
    },
    {
      '1': 'conversation_settings',
      '3': 202,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ConversationSettings',
      '9': 0,
      '10': 'conversationSettings'
    },
    {
      '1': 'conversation_cleared',
      '3': 203,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ConversationCleared',
      '9': 0,
      '10': 'conversationCleared'
    },
    {
      '1': 'conversation_left',
      '3': 204,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ConversationLeft',
      '9': 0,
      '10': 'conversationLeft'
    },
    {
      '1': 'message_hidden',
      '3': 205,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.MessageHidden',
      '9': 0,
      '10': 'messageHidden'
    },
    {
      '1': 'user_profile_updated',
      '3': 230,
      '4': 1,
      '5': 11,
      '6': '.im.user.v1.User',
      '9': 0,
      '10': 'userProfileUpdated'
    },
    {
      '1': 'peer_read',
      '3': 301,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.PeerRead',
      '9': 0,
      '10': 'peerRead'
    },
    {
      '1': 'channel_notify',
      '3': 302,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.ChannelNotify',
      '9': 0,
      '10': 'channelNotify'
    },
    {
      '1': 'custom_signal',
      '3': 303,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.CustomSignal',
      '9': 0,
      '10': 'customSignal'
    },
  ],
  '8': [
    {'1': 'payload'},
  ],
};

/// Descriptor for `Event`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List eventDescriptor = $convert.base64Decode(
    'CgVFdmVudBIqCgR0eXBlGAEgASgOMhYuaW0uZXZlbnQudjEuRXZlbnRUeXBlUgR0eXBlEhAKA2'
    'NpZBgCIAEoCVIDY2lkEh8KC2NoYW5uZWxfc2VxGAMgASgEUgpjaGFubmVsU2VxEhkKCHVzZXJf'
    'c2VxGAQgASgEUgd1c2VyU2VxEhsKCW1zZ19pbmRleBgFIAEoBFIIbXNnSW5kZXgSIQoMb3Blcm'
    'F0b3JfdWlkGAYgASgJUgtvcGVyYXRvclVpZBIdCgpjcmVhdGVkX2F0GAcgASgDUgljcmVhdGVk'
    'QXQSOQoLbWVzc2FnZV9uZXcYZSABKAsyFi5pbS5tZXNzYWdlLnYxLk1lc3NhZ2VIAFIKbWVzc2'
    'FnZU5ldxJDCg5tZXNzYWdlX2VkaXRlZBhmIAEoCzIaLmltLmV2ZW50LnYxLk1lc3NhZ2VFZGl0'
    'ZWRIAFINbWVzc2FnZUVkaXRlZBJJChBtZXNzYWdlX3JlY2FsbGVkGGcgASgLMhwuaW0uZXZlbn'
    'QudjEuTWVzc2FnZVJlY2FsbGVkSABSD21lc3NhZ2VSZWNhbGxlZBJGCg9tZXNzYWdlX2RlbGV0'
    'ZWQYaCABKAsyGy5pbS5ldmVudC52MS5NZXNzYWdlRGVsZXRlZEgAUg5tZXNzYWdlRGVsZXRlZB'
    'JDCg9jaGFubmVsX2NyZWF0ZWQYbiABKAsyGC5pbS5jaGFubmVsLnYxLkdyb3VwSW5mb0gAUg5j'
    'aGFubmVsQ3JlYXRlZBJGCg9jaGFubmVsX3VwZGF0ZWQYbyABKAsyGy5pbS5ldmVudC52MS5DaG'
    'FubmVsVXBkYXRlZEgAUg5jaGFubmVsVXBkYXRlZBJbChljaGFubmVsX293bmVyX3RyYW5zZmVy'
    'cmVkGHAgASgLMh0uaW0uZXZlbnQudjEuT3duZXJUcmFuc2ZlcnJlZEgAUhdjaGFubmVsT3duZX'
    'JUcmFuc2ZlcnJlZBJMChFjaGFubmVsX2Rpc21pc3NlZBhxIAEoCzIdLmltLmV2ZW50LnYxLkNo'
    'YW5uZWxEaXNtaXNzZWRIAFIQY2hhbm5lbERpc21pc3NlZBJACg1tZW1iZXJzX2FkZGVkGHggAS'
    'gLMhkuaW0uZXZlbnQudjEuTWVtYmVyc0FkZGVkSABSDG1lbWJlcnNBZGRlZBJGCg9tZW1iZXJz'
    'X3JlbW92ZWQYeSABKAsyGy5pbS5ldmVudC52MS5NZW1iZXJzUmVtb3ZlZEgAUg5tZW1iZXJzUm'
    'Vtb3ZlZBJDCg5tZW1iZXJfdXBkYXRlZBh6IAEoCzIaLmltLmV2ZW50LnYxLk1lbWJlclVwZGF0'
    'ZWRIAFINbWVtYmVyVXBkYXRlZBJNChFjb252ZXJzYXRpb25fcmVhZBjJASABKAsyHS5pbS5ldm'
    'VudC52MS5Db252ZXJzYXRpb25SZWFkSABSEGNvbnZlcnNhdGlvblJlYWQSWQoVY29udmVyc2F0'
    'aW9uX3NldHRpbmdzGMoBIAEoCzIhLmltLmV2ZW50LnYxLkNvbnZlcnNhdGlvblNldHRpbmdzSA'
    'BSFGNvbnZlcnNhdGlvblNldHRpbmdzElYKFGNvbnZlcnNhdGlvbl9jbGVhcmVkGMsBIAEoCzIg'
    'LmltLmV2ZW50LnYxLkNvbnZlcnNhdGlvbkNsZWFyZWRIAFITY29udmVyc2F0aW9uQ2xlYXJlZB'
    'JNChFjb252ZXJzYXRpb25fbGVmdBjMASABKAsyHS5pbS5ldmVudC52MS5Db252ZXJzYXRpb25M'
    'ZWZ0SABSEGNvbnZlcnNhdGlvbkxlZnQSRAoObWVzc2FnZV9oaWRkZW4YzQEgASgLMhouaW0uZX'
    'ZlbnQudjEuTWVzc2FnZUhpZGRlbkgAUg1tZXNzYWdlSGlkZGVuEkUKFHVzZXJfcHJvZmlsZV91'
    'cGRhdGVkGOYBIAEoCzIQLmltLnVzZXIudjEuVXNlckgAUhJ1c2VyUHJvZmlsZVVwZGF0ZWQSNQ'
    'oJcGVlcl9yZWFkGK0CIAEoCzIVLmltLmV2ZW50LnYxLlBlZXJSZWFkSABSCHBlZXJSZWFkEkQK'
    'DmNoYW5uZWxfbm90aWZ5GK4CIAEoCzIaLmltLmV2ZW50LnYxLkNoYW5uZWxOb3RpZnlIAFINY2'
    'hhbm5lbE5vdGlmeRJBCg1jdXN0b21fc2lnbmFsGK8CIAEoCzIZLmltLmV2ZW50LnYxLkN1c3Rv'
    'bVNpZ25hbEgAUgxjdXN0b21TaWduYWxCCQoHcGF5bG9hZA==');

@$core.Deprecated('Use eventPushDescriptor instead')
const EventPush$json = {
  '1': 'EventPush',
  '2': [
    {
      '1': 'events',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.event.v1.Event',
      '10': 'events'
    },
  ],
};

/// Descriptor for `EventPush`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List eventPushDescriptor = $convert.base64Decode(
    'CglFdmVudFB1c2gSKgoGZXZlbnRzGAEgAygLMhIuaW0uZXZlbnQudjEuRXZlbnRSBmV2ZW50cw'
    '==');

@$core.Deprecated('Use messageEditedDescriptor instead')
const MessageEdited$json = {
  '1': 'MessageEdited',
  '2': [
    {'1': 'seq', '3': 1, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'content', '3': 2, '4': 1, '5': 12, '10': 'content'},
    {'1': 'version', '3': 3, '4': 1, '5': 13, '10': 'version'},
    {'1': 'edited_at', '3': 4, '4': 1, '5': 3, '10': 'editedAt'},
  ],
};

/// Descriptor for `MessageEdited`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List messageEditedDescriptor = $convert.base64Decode(
    'Cg1NZXNzYWdlRWRpdGVkEhAKA3NlcRgBIAEoBFIDc2VxEhgKB2NvbnRlbnQYAiABKAxSB2Nvbn'
    'RlbnQSGAoHdmVyc2lvbhgDIAEoDVIHdmVyc2lvbhIbCgllZGl0ZWRfYXQYBCABKANSCGVkaXRl'
    'ZEF0');

@$core.Deprecated('Use messageRecalledDescriptor instead')
const MessageRecalled$json = {
  '1': 'MessageRecalled',
  '2': [
    {'1': 'seq', '3': 1, '4': 1, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `MessageRecalled`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List messageRecalledDescriptor =
    $convert.base64Decode('Cg9NZXNzYWdlUmVjYWxsZWQSEAoDc2VxGAEgASgEUgNzZXE=');

@$core.Deprecated('Use messageDeletedDescriptor instead')
const MessageDeleted$json = {
  '1': 'MessageDeleted',
  '2': [
    {'1': 'seq', '3': 1, '4': 3, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `MessageDeleted`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List messageDeletedDescriptor =
    $convert.base64Decode('Cg5NZXNzYWdlRGVsZXRlZBIQCgNzZXEYASADKARSA3NlcQ==');

@$core.Deprecated('Use channelUpdatedDescriptor instead')
const ChannelUpdated$json = {
  '1': 'ChannelUpdated',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '9': 0, '10': 'name', '17': true},
    {'1': 'avatar', '3': 2, '4': 1, '5': 9, '9': 1, '10': 'avatar', '17': true},
    {'1': 'notice', '3': 3, '4': 1, '5': 9, '9': 2, '10': 'notice', '17': true},
    {
      '1': 'invite_mode',
      '3': 4,
      '4': 1,
      '5': 13,
      '9': 3,
      '10': 'inviteMode',
      '17': true
    },
    {
      '1': 'mute_all',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 4,
      '10': 'muteAll',
      '17': true
    },
    {'1': 'extra', '3': 6, '4': 1, '5': 12, '10': 'extra'},
  ],
  '8': [
    {'1': '_name'},
    {'1': '_avatar'},
    {'1': '_notice'},
    {'1': '_invite_mode'},
    {'1': '_mute_all'},
  ],
};

/// Descriptor for `ChannelUpdated`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List channelUpdatedDescriptor = $convert.base64Decode(
    'Cg5DaGFubmVsVXBkYXRlZBIXCgRuYW1lGAEgASgJSABSBG5hbWWIAQESGwoGYXZhdGFyGAIgAS'
    'gJSAFSBmF2YXRhcogBARIbCgZub3RpY2UYAyABKAlIAlIGbm90aWNliAEBEiQKC2ludml0ZV9t'
    'b2RlGAQgASgNSANSCmludml0ZU1vZGWIAQESHgoIbXV0ZV9hbGwYBSABKAhIBFIHbXV0ZUFsbI'
    'gBARIUCgVleHRyYRgGIAEoDFIFZXh0cmFCBwoFX25hbWVCCQoHX2F2YXRhckIJCgdfbm90aWNl'
    'Qg4KDF9pbnZpdGVfbW9kZUILCglfbXV0ZV9hbGw=');

@$core.Deprecated('Use channelDismissedDescriptor instead')
const ChannelDismissed$json = {
  '1': 'ChannelDismissed',
};

/// Descriptor for `ChannelDismissed`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List channelDismissedDescriptor =
    $convert.base64Decode('ChBDaGFubmVsRGlzbWlzc2Vk');

@$core.Deprecated('Use ownerTransferredDescriptor instead')
const OwnerTransferred$json = {
  '1': 'OwnerTransferred',
  '2': [
    {'1': 'old_owner_uid', '3': 1, '4': 1, '5': 9, '10': 'oldOwnerUid'},
    {'1': 'new_owner_uid', '3': 2, '4': 1, '5': 9, '10': 'newOwnerUid'},
  ],
};

/// Descriptor for `OwnerTransferred`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ownerTransferredDescriptor = $convert.base64Decode(
    'ChBPd25lclRyYW5zZmVycmVkEiIKDW9sZF9vd25lcl91aWQYASABKAlSC29sZE93bmVyVWlkEi'
    'IKDW5ld19vd25lcl91aWQYAiABKAlSC25ld093bmVyVWlk');

@$core.Deprecated('Use membersAddedDescriptor instead')
const MembersAdded$json = {
  '1': 'MembersAdded',
  '2': [
    {
      '1': 'members',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.channel.v1.GroupMember',
      '10': 'members'
    },
  ],
};

/// Descriptor for `MembersAdded`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List membersAddedDescriptor = $convert.base64Decode(
    'CgxNZW1iZXJzQWRkZWQSNAoHbWVtYmVycxgBIAMoCzIaLmltLmNoYW5uZWwudjEuR3JvdXBNZW'
    '1iZXJSB21lbWJlcnM=');

@$core.Deprecated('Use membersRemovedDescriptor instead')
const MembersRemoved$json = {
  '1': 'MembersRemoved',
  '2': [
    {'1': 'uids', '3': 1, '4': 3, '5': 9, '10': 'uids'},
    {'1': 'reason', '3': 2, '4': 1, '5': 13, '10': 'reason'},
  ],
};

/// Descriptor for `MembersRemoved`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List membersRemovedDescriptor = $convert.base64Decode(
    'Cg5NZW1iZXJzUmVtb3ZlZBISCgR1aWRzGAEgAygJUgR1aWRzEhYKBnJlYXNvbhgCIAEoDVIGcm'
    'Vhc29u');

@$core.Deprecated('Use memberUpdatedDescriptor instead')
const MemberUpdated$json = {
  '1': 'MemberUpdated',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'role', '3': 2, '4': 1, '5': 13, '10': 'role'},
    {'1': 'muted_until', '3': 3, '4': 1, '5': 3, '10': 'mutedUntil'},
  ],
};

/// Descriptor for `MemberUpdated`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List memberUpdatedDescriptor = $convert.base64Decode(
    'Cg1NZW1iZXJVcGRhdGVkEhAKA3VpZBgBIAEoCVIDdWlkEhIKBHJvbGUYAiABKA1SBHJvbGUSHw'
    'oLbXV0ZWRfdW50aWwYAyABKANSCm11dGVkVW50aWw=');

@$core.Deprecated('Use conversationReadDescriptor instead')
const ConversationRead$json = {
  '1': 'ConversationRead',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'read_seq', '3': 2, '4': 1, '5': 4, '10': 'readSeq'},
    {'1': 'read_msg_index', '3': 3, '4': 1, '5': 4, '10': 'readMsgIndex'},
  ],
};

/// Descriptor for `ConversationRead`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List conversationReadDescriptor = $convert.base64Decode(
    'ChBDb252ZXJzYXRpb25SZWFkEhAKA2NpZBgBIAEoCVIDY2lkEhkKCHJlYWRfc2VxGAIgASgEUg'
    'dyZWFkU2VxEiQKDnJlYWRfbXNnX2luZGV4GAMgASgEUgxyZWFkTXNnSW5kZXg=');

@$core.Deprecated('Use conversationSettingsDescriptor instead')
const ConversationSettings$json = {
  '1': 'ConversationSettings',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'pinned', '3': 2, '4': 1, '5': 8, '10': 'pinned'},
    {'1': 'pinned_at', '3': 3, '4': 1, '5': 3, '10': 'pinnedAt'},
    {'1': 'muted', '3': 4, '4': 1, '5': 8, '10': 'muted'},
  ],
};

/// Descriptor for `ConversationSettings`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List conversationSettingsDescriptor = $convert.base64Decode(
    'ChRDb252ZXJzYXRpb25TZXR0aW5ncxIQCgNjaWQYASABKAlSA2NpZBIWCgZwaW5uZWQYAiABKA'
    'hSBnBpbm5lZBIbCglwaW5uZWRfYXQYAyABKANSCHBpbm5lZEF0EhQKBW11dGVkGAQgASgIUgVt'
    'dXRlZA==');

@$core.Deprecated('Use conversationClearedDescriptor instead')
const ConversationCleared$json = {
  '1': 'ConversationCleared',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'clear_seq', '3': 2, '4': 1, '5': 4, '10': 'clearSeq'},
  ],
};

/// Descriptor for `ConversationCleared`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List conversationClearedDescriptor = $convert.base64Decode(
    'ChNDb252ZXJzYXRpb25DbGVhcmVkEhAKA2NpZBgBIAEoCVIDY2lkEhsKCWNsZWFyX3NlcRgCIA'
    'EoBFIIY2xlYXJTZXE=');

@$core.Deprecated('Use conversationLeftDescriptor instead')
const ConversationLeft$json = {
  '1': 'ConversationLeft',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'reason', '3': 2, '4': 1, '5': 13, '10': 'reason'},
  ],
};

/// Descriptor for `ConversationLeft`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List conversationLeftDescriptor = $convert.base64Decode(
    'ChBDb252ZXJzYXRpb25MZWZ0EhAKA2NpZBgBIAEoCVIDY2lkEhYKBnJlYXNvbhgCIAEoDVIGcm'
    'Vhc29u');

@$core.Deprecated('Use messageHiddenDescriptor instead')
const MessageHidden$json = {
  '1': 'MessageHidden',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 3, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `MessageHidden`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List messageHiddenDescriptor = $convert.base64Decode(
    'Cg1NZXNzYWdlSGlkZGVuEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3NlcRgCIAMoBFIDc2Vx');

@$core.Deprecated('Use peerReadDescriptor instead')
const PeerRead$json = {
  '1': 'PeerRead',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'uid', '3': 2, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'read_seq', '3': 3, '4': 1, '5': 4, '10': 'readSeq'},
  ],
};

/// Descriptor for `PeerRead`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List peerReadDescriptor = $convert.base64Decode(
    'CghQZWVyUmVhZBIQCgNjaWQYASABKAlSA2NpZBIQCgN1aWQYAiABKAlSA3VpZBIZCghyZWFkX3'
    'NlcRgDIAEoBFIHcmVhZFNlcQ==');

@$core.Deprecated('Use channelNotifyDescriptor instead')
const ChannelNotify$json = {
  '1': 'ChannelNotify',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'max_seq', '3': 2, '4': 1, '5': 4, '10': 'maxSeq'},
  ],
};

/// Descriptor for `ChannelNotify`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List channelNotifyDescriptor = $convert.base64Decode(
    'Cg1DaGFubmVsTm90aWZ5EhAKA2NpZBgBIAEoCVIDY2lkEhcKB21heF9zZXEYAiABKARSBm1heF'
    'NlcQ==');

@$core.Deprecated('Use customSignalDescriptor instead')
const CustomSignal$json = {
  '1': 'CustomSignal',
  '2': [
    {'1': 'from_uid', '3': 1, '4': 1, '5': 9, '10': 'fromUid'},
    {'1': 'cid', '3': 2, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'payload', '3': 3, '4': 1, '5': 12, '10': 'payload'},
  ],
};

/// Descriptor for `CustomSignal`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List customSignalDescriptor = $convert.base64Decode(
    'CgxDdXN0b21TaWduYWwSGQoIZnJvbV91aWQYASABKAlSB2Zyb21VaWQSEAoDY2lkGAIgASgJUg'
    'NjaWQSGAoHcGF5bG9hZBgDIAEoDFIHcGF5bG9hZA==');
