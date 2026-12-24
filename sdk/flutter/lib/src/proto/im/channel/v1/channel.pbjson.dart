// This is a generated file - do not edit.
//
// Generated from im/channel/v1/channel.proto.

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

@$core.Deprecated('Use convTypeDescriptor instead')
const ConvType$json = {
  '1': 'ConvType',
  '2': [
    {'1': 'CONV_TYPE_UNSPECIFIED', '2': 0},
    {'1': 'CONV_TYPE_SINGLE', '2': 1},
    {'1': 'CONV_TYPE_GROUP', '2': 2},
    {'1': 'CONV_TYPE_LIVE', '2': 3},
    {'1': 'CONV_TYPE_SYSTEM', '2': 4},
  ],
};

/// Descriptor for `ConvType`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List convTypeDescriptor = $convert.base64Decode(
    'CghDb252VHlwZRIZChVDT05WX1RZUEVfVU5TUEVDSUZJRUQQABIUChBDT05WX1RZUEVfU0lOR0'
    'xFEAESEwoPQ09OVl9UWVBFX0dST1VQEAISEgoOQ09OVl9UWVBFX0xJVkUQAxIUChBDT05WX1RZ'
    'UEVfU1lTVEVNEAQ=');

@$core.Deprecated('Use conversationDescriptor instead')
const Conversation$json = {
  '1': 'Conversation',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {
      '1': 'type',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.im.channel.v1.ConvType',
      '10': 'type'
    },
    {'1': 'name', '3': 3, '4': 1, '5': 9, '10': 'name'},
    {'1': 'avatar', '3': 4, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'peer_uid', '3': 5, '4': 1, '5': 9, '10': 'peerUid'},
    {'1': 'status', '3': 6, '4': 1, '5': 13, '10': 'status'},
    {'1': 'owner_uid', '3': 7, '4': 1, '5': 9, '10': 'ownerUid'},
    {'1': 'member_count', '3': 8, '4': 1, '5': 13, '10': 'memberCount'},
    {'1': 'mute_all', '3': 9, '4': 1, '5': 8, '10': 'muteAll'},
    {'1': 'invite_mode', '3': 10, '4': 1, '5': 13, '10': 'inviteMode'},
    {'1': 'notice', '3': 11, '4': 1, '5': 9, '10': 'notice'},
    {'1': 'extra', '3': 12, '4': 1, '5': 12, '10': 'extra'},
    {'1': 'my_role', '3': 13, '4': 1, '5': 13, '10': 'myRole'},
    {'1': 'my_muted_until', '3': 14, '4': 1, '5': 3, '10': 'myMutedUntil'},
    {'1': 'left', '3': 15, '4': 1, '5': 8, '10': 'left'},
    {'1': 'max_seq', '3': 16, '4': 1, '5': 4, '10': 'maxSeq'},
    {'1': 'start_seq', '3': 17, '4': 1, '5': 4, '10': 'startSeq'},
    {'1': 'msg_count', '3': 18, '4': 1, '5': 4, '10': 'msgCount'},
    {'1': 'read_seq', '3': 19, '4': 1, '5': 4, '10': 'readSeq'},
    {'1': 'read_msg_index', '3': 20, '4': 1, '5': 4, '10': 'readMsgIndex'},
    {'1': 'unread_count', '3': 21, '4': 1, '5': 13, '10': 'unreadCount'},
    {'1': 'peer_read_seq', '3': 22, '4': 1, '5': 4, '10': 'peerReadSeq'},
    {'1': 'clear_seq', '3': 23, '4': 1, '5': 4, '10': 'clearSeq'},
    {'1': 'pinned', '3': 24, '4': 1, '5': 8, '10': 'pinned'},
    {'1': 'pinned_at', '3': 25, '4': 1, '5': 3, '10': 'pinnedAt'},
    {'1': 'muted', '3': 26, '4': 1, '5': 8, '10': 'muted'},
    {
      '1': 'last_msg',
      '3': 27,
      '4': 1,
      '5': 11,
      '6': '.im.message.v1.Message',
      '10': 'lastMsg'
    },
    {'1': 'last_msg_at', '3': 28, '4': 1, '5': 3, '10': 'lastMsgAt'},
  ],
};

/// Descriptor for `Conversation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List conversationDescriptor = $convert.base64Decode(
    'CgxDb252ZXJzYXRpb24SEAoDY2lkGAEgASgJUgNjaWQSKwoEdHlwZRgCIAEoDjIXLmltLmNoYW'
    '5uZWwudjEuQ29udlR5cGVSBHR5cGUSEgoEbmFtZRgDIAEoCVIEbmFtZRIWCgZhdmF0YXIYBCAB'
    'KAlSBmF2YXRhchIZCghwZWVyX3VpZBgFIAEoCVIHcGVlclVpZBIWCgZzdGF0dXMYBiABKA1SBn'
    'N0YXR1cxIbCglvd25lcl91aWQYByABKAlSCG93bmVyVWlkEiEKDG1lbWJlcl9jb3VudBgIIAEo'
    'DVILbWVtYmVyQ291bnQSGQoIbXV0ZV9hbGwYCSABKAhSB211dGVBbGwSHwoLaW52aXRlX21vZG'
    'UYCiABKA1SCmludml0ZU1vZGUSFgoGbm90aWNlGAsgASgJUgZub3RpY2USFAoFZXh0cmEYDCAB'
    'KAxSBWV4dHJhEhcKB215X3JvbGUYDSABKA1SBm15Um9sZRIkCg5teV9tdXRlZF91bnRpbBgOIA'
    'EoA1IMbXlNdXRlZFVudGlsEhIKBGxlZnQYDyABKAhSBGxlZnQSFwoHbWF4X3NlcRgQIAEoBFIG'
    'bWF4U2VxEhsKCXN0YXJ0X3NlcRgRIAEoBFIIc3RhcnRTZXESGwoJbXNnX2NvdW50GBIgASgEUg'
    'htc2dDb3VudBIZCghyZWFkX3NlcRgTIAEoBFIHcmVhZFNlcRIkCg5yZWFkX21zZ19pbmRleBgU'
    'IAEoBFIMcmVhZE1zZ0luZGV4EiEKDHVucmVhZF9jb3VudBgVIAEoDVILdW5yZWFkQ291bnQSIg'
    'oNcGVlcl9yZWFkX3NlcRgWIAEoBFILcGVlclJlYWRTZXESGwoJY2xlYXJfc2VxGBcgASgEUghj'
    'bGVhclNlcRIWCgZwaW5uZWQYGCABKAhSBnBpbm5lZBIbCglwaW5uZWRfYXQYGSABKANSCHBpbm'
    '5lZEF0EhQKBW11dGVkGBogASgIUgVtdXRlZBIxCghsYXN0X21zZxgbIAEoCzIWLmltLm1lc3Nh'
    'Z2UudjEuTWVzc2FnZVIHbGFzdE1zZxIeCgtsYXN0X21zZ19hdBgcIAEoA1IJbGFzdE1zZ0F0');

@$core.Deprecated('Use groupInfoDescriptor instead')
const GroupInfo$json = {
  '1': 'GroupInfo',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'avatar', '3': 3, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'notice', '3': 4, '4': 1, '5': 9, '10': 'notice'},
    {'1': 'owner_uid', '3': 5, '4': 1, '5': 9, '10': 'ownerUid'},
    {'1': 'member_count', '3': 6, '4': 1, '5': 13, '10': 'memberCount'},
    {'1': 'max_members', '3': 7, '4': 1, '5': 13, '10': 'maxMembers'},
    {'1': 'mute_all', '3': 8, '4': 1, '5': 8, '10': 'muteAll'},
    {'1': 'invite_mode', '3': 9, '4': 1, '5': 13, '10': 'inviteMode'},
    {'1': 'status', '3': 10, '4': 1, '5': 13, '10': 'status'},
    {'1': 'extra', '3': 11, '4': 1, '5': 12, '10': 'extra'},
    {'1': 'created_at', '3': 12, '4': 1, '5': 3, '10': 'createdAt'},
    {'1': 'member_version', '3': 13, '4': 1, '5': 4, '10': 'memberVersion'},
  ],
};

/// Descriptor for `GroupInfo`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List groupInfoDescriptor = $convert.base64Decode(
    'CglHcm91cEluZm8SEAoDY2lkGAEgASgJUgNjaWQSEgoEbmFtZRgCIAEoCVIEbmFtZRIWCgZhdm'
    'F0YXIYAyABKAlSBmF2YXRhchIWCgZub3RpY2UYBCABKAlSBm5vdGljZRIbCglvd25lcl91aWQY'
    'BSABKAlSCG93bmVyVWlkEiEKDG1lbWJlcl9jb3VudBgGIAEoDVILbWVtYmVyQ291bnQSHwoLbW'
    'F4X21lbWJlcnMYByABKA1SCm1heE1lbWJlcnMSGQoIbXV0ZV9hbGwYCCABKAhSB211dGVBbGwS'
    'HwoLaW52aXRlX21vZGUYCSABKA1SCmludml0ZU1vZGUSFgoGc3RhdHVzGAogASgNUgZzdGF0dX'
    'MSFAoFZXh0cmEYCyABKAxSBWV4dHJhEh0KCmNyZWF0ZWRfYXQYDCABKANSCWNyZWF0ZWRBdBIl'
    'Cg5tZW1iZXJfdmVyc2lvbhgNIAEoBFINbWVtYmVyVmVyc2lvbg==');

@$core.Deprecated('Use groupMemberDescriptor instead')
const GroupMember$json = {
  '1': 'GroupMember',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'role', '3': 2, '4': 1, '5': 13, '10': 'role'},
    {'1': 'muted_until', '3': 3, '4': 1, '5': 3, '10': 'mutedUntil'},
    {'1': 'inviter_uid', '3': 4, '4': 1, '5': 9, '10': 'inviterUid'},
    {'1': 'joined_at', '3': 5, '4': 1, '5': 3, '10': 'joinedAt'},
  ],
};

/// Descriptor for `GroupMember`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List groupMemberDescriptor = $convert.base64Decode(
    'CgtHcm91cE1lbWJlchIQCgN1aWQYASABKAlSA3VpZBISCgRyb2xlGAIgASgNUgRyb2xlEh8KC2'
    '11dGVkX3VudGlsGAMgASgDUgptdXRlZFVudGlsEh8KC2ludml0ZXJfdWlkGAQgASgJUgppbnZp'
    'dGVyVWlkEhsKCWpvaW5lZF9hdBgFIAEoA1IIam9pbmVkQXQ=');

@$core.Deprecated('Use setConvSettingsReqDescriptor instead')
const SetConvSettingsReq$json = {
  '1': 'SetConvSettingsReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'pinned', '3': 2, '4': 1, '5': 8, '10': 'pinned'},
    {'1': 'muted', '3': 3, '4': 1, '5': 8, '10': 'muted'},
  ],
};

/// Descriptor for `SetConvSettingsReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setConvSettingsReqDescriptor = $convert.base64Decode(
    'ChJTZXRDb252U2V0dGluZ3NSZXESEAoDY2lkGAEgASgJUgNjaWQSFgoGcGlubmVkGAIgASgIUg'
    'ZwaW5uZWQSFAoFbXV0ZWQYAyABKAhSBW11dGVk');

@$core.Deprecated('Use createConversationReqDescriptor instead')
const CreateConversationReq$json = {
  '1': 'CreateConversationReq',
  '2': [
    {'1': 'peer_uid', '3': 1, '4': 1, '5': 9, '10': 'peerUid'},
  ],
};

/// Descriptor for `CreateConversationReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List createConversationReqDescriptor =
    $convert.base64Decode(
        'ChVDcmVhdGVDb252ZXJzYXRpb25SZXESGQoIcGVlcl91aWQYASABKAlSB3BlZXJVaWQ=');

@$core.Deprecated('Use createGroupReqDescriptor instead')
const CreateGroupReq$json = {
  '1': 'CreateGroupReq',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'avatar', '3': 2, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'notice', '3': 3, '4': 1, '5': 9, '10': 'notice'},
    {'1': 'member_uids', '3': 4, '4': 3, '5': 9, '10': 'memberUids'},
    {'1': 'create_req_id', '3': 5, '4': 1, '5': 9, '10': 'createReqId'},
    {'1': 'extra', '3': 6, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `CreateGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List createGroupReqDescriptor = $convert.base64Decode(
    'Cg5DcmVhdGVHcm91cFJlcRISCgRuYW1lGAEgASgJUgRuYW1lEhYKBmF2YXRhchgCIAEoCVIGYX'
    'ZhdGFyEhYKBm5vdGljZRgDIAEoCVIGbm90aWNlEh8KC21lbWJlcl91aWRzGAQgAygJUgptZW1i'
    'ZXJVaWRzEiIKDWNyZWF0ZV9yZXFfaWQYBSABKAlSC2NyZWF0ZVJlcUlkEhQKBWV4dHJhGAYgAS'
    'gMUgVleHRyYQ==');

@$core.Deprecated('Use addMembersReqDescriptor instead')
const AddMembersReq$json = {
  '1': 'AddMembersReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'uids', '3': 2, '4': 3, '5': 9, '10': 'uids'},
  ],
};

/// Descriptor for `AddMembersReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addMembersReqDescriptor = $convert.base64Decode(
    'Cg1BZGRNZW1iZXJzUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhIKBHVpZHMYAiADKAlSBHVpZHM=');

@$core.Deprecated('Use addMembersRespDescriptor instead')
const AddMembersResp$json = {
  '1': 'AddMembersResp',
  '2': [
    {'1': 'added_uids', '3': 1, '4': 3, '5': 9, '10': 'addedUids'},
    {'1': 'failed_uids', '3': 2, '4': 3, '5': 9, '10': 'failedUids'},
  ],
};

/// Descriptor for `AddMembersResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addMembersRespDescriptor = $convert.base64Decode(
    'Cg5BZGRNZW1iZXJzUmVzcBIdCgphZGRlZF91aWRzGAEgAygJUglhZGRlZFVpZHMSHwoLZmFpbG'
    'VkX3VpZHMYAiADKAlSCmZhaWxlZFVpZHM=');

@$core.Deprecated('Use removeMembersReqDescriptor instead')
const RemoveMembersReq$json = {
  '1': 'RemoveMembersReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'uids', '3': 2, '4': 3, '5': 9, '10': 'uids'},
  ],
};

/// Descriptor for `RemoveMembersReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List removeMembersReqDescriptor = $convert.base64Decode(
    'ChBSZW1vdmVNZW1iZXJzUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhIKBHVpZHMYAiADKAlSBHVpZH'
    'M=');

@$core.Deprecated('Use quitGroupReqDescriptor instead')
const QuitGroupReq$json = {
  '1': 'QuitGroupReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
  ],
};

/// Descriptor for `QuitGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List quitGroupReqDescriptor =
    $convert.base64Decode('CgxRdWl0R3JvdXBSZXESEAoDY2lkGAEgASgJUgNjaWQ=');

@$core.Deprecated('Use updateGroupReqDescriptor instead')
const UpdateGroupReq$json = {
  '1': 'UpdateGroupReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'avatar', '3': 3, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'notice', '3': 4, '4': 1, '5': 9, '10': 'notice'},
    {'1': 'invite_mode', '3': 5, '4': 1, '5': 13, '10': 'inviteMode'},
    {'1': 'extra', '3': 6, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `UpdateGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateGroupReqDescriptor = $convert.base64Decode(
    'Cg5VcGRhdGVHcm91cFJlcRIQCgNjaWQYASABKAlSA2NpZBISCgRuYW1lGAIgASgJUgRuYW1lEh'
    'YKBmF2YXRhchgDIAEoCVIGYXZhdGFyEhYKBm5vdGljZRgEIAEoCVIGbm90aWNlEh8KC2ludml0'
    'ZV9tb2RlGAUgASgNUgppbnZpdGVNb2RlEhQKBWV4dHJhGAYgASgMUgVleHRyYQ==');

@$core.Deprecated('Use dismissGroupReqDescriptor instead')
const DismissGroupReq$json = {
  '1': 'DismissGroupReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
  ],
};

/// Descriptor for `DismissGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List dismissGroupReqDescriptor =
    $convert.base64Decode('Cg9EaXNtaXNzR3JvdXBSZXESEAoDY2lkGAEgASgJUgNjaWQ=');

@$core.Deprecated('Use transferGroupReqDescriptor instead')
const TransferGroupReq$json = {
  '1': 'TransferGroupReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'new_owner_uid', '3': 2, '4': 1, '5': 9, '10': 'newOwnerUid'},
  ],
};

/// Descriptor for `TransferGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List transferGroupReqDescriptor = $convert.base64Decode(
    'ChBUcmFuc2Zlckdyb3VwUmVxEhAKA2NpZBgBIAEoCVIDY2lkEiIKDW5ld19vd25lcl91aWQYAi'
    'ABKAlSC25ld093bmVyVWlk');

@$core.Deprecated('Use setMemberRoleReqDescriptor instead')
const SetMemberRoleReq$json = {
  '1': 'SetMemberRoleReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'uid', '3': 2, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'role', '3': 3, '4': 1, '5': 13, '10': 'role'},
  ],
};

/// Descriptor for `SetMemberRoleReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setMemberRoleReqDescriptor = $convert.base64Decode(
    'ChBTZXRNZW1iZXJSb2xlUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3VpZBgCIAEoCVIDdWlkEh'
    'IKBHJvbGUYAyABKA1SBHJvbGU=');

@$core.Deprecated('Use muteMemberReqDescriptor instead')
const MuteMemberReq$json = {
  '1': 'MuteMemberReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'uid', '3': 2, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'duration_sec', '3': 3, '4': 1, '5': 3, '10': 'durationSec'},
  ],
};

/// Descriptor for `MuteMemberReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List muteMemberReqDescriptor = $convert.base64Decode(
    'Cg1NdXRlTWVtYmVyUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3VpZBgCIAEoCVIDdWlkEiEKDG'
    'R1cmF0aW9uX3NlYxgDIAEoA1ILZHVyYXRpb25TZWM=');

@$core.Deprecated('Use muteAllReqDescriptor instead')
const MuteAllReq$json = {
  '1': 'MuteAllReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'mute_all', '3': 2, '4': 1, '5': 8, '10': 'muteAll'},
  ],
};

/// Descriptor for `MuteAllReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List muteAllReqDescriptor = $convert.base64Decode(
    'CgpNdXRlQWxsUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhkKCG11dGVfYWxsGAIgASgIUgdtdXRlQW'
    'xs');

@$core.Deprecated('Use getGroupReqDescriptor instead')
const GetGroupReq$json = {
  '1': 'GetGroupReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
  ],
};

/// Descriptor for `GetGroupReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getGroupReqDescriptor =
    $convert.base64Decode('CgtHZXRHcm91cFJlcRIQCgNjaWQYASABKAlSA2NpZA==');

@$core.Deprecated('Use getMembersReqDescriptor instead')
const GetMembersReq$json = {
  '1': 'GetMembersReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'cursor', '3': 2, '4': 1, '5': 9, '10': 'cursor'},
    {'1': 'limit', '3': 3, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `GetMembersReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getMembersReqDescriptor = $convert.base64Decode(
    'Cg1HZXRNZW1iZXJzUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhYKBmN1cnNvchgCIAEoCVIGY3Vyc2'
    '9yEhQKBWxpbWl0GAMgASgNUgVsaW1pdA==');

@$core.Deprecated('Use getMembersRespDescriptor instead')
const GetMembersResp$json = {
  '1': 'GetMembersResp',
  '2': [
    {
      '1': 'members',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.channel.v1.GroupMember',
      '10': 'members'
    },
    {'1': 'next_cursor', '3': 2, '4': 1, '5': 9, '10': 'nextCursor'},
    {'1': 'member_version', '3': 3, '4': 1, '5': 4, '10': 'memberVersion'},
  ],
};

/// Descriptor for `GetMembersResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getMembersRespDescriptor = $convert.base64Decode(
    'Cg5HZXRNZW1iZXJzUmVzcBI0CgdtZW1iZXJzGAEgAygLMhouaW0uY2hhbm5lbC52MS5Hcm91cE'
    '1lbWJlclIHbWVtYmVycxIfCgtuZXh0X2N1cnNvchgCIAEoCVIKbmV4dEN1cnNvchIlCg5tZW1i'
    'ZXJfdmVyc2lvbhgDIAEoBFINbWVtYmVyVmVyc2lvbg==');

@$core.Deprecated('Use getConversationReqDescriptor instead')
const GetConversationReq$json = {
  '1': 'GetConversationReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
  ],
};

/// Descriptor for `GetConversationReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getConversationReqDescriptor = $convert
    .base64Decode('ChJHZXRDb252ZXJzYXRpb25SZXESEAoDY2lkGAEgASgJUgNjaWQ=');
