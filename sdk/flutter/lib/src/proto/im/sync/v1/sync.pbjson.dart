// This is a generated file - do not edit.
//
// Generated from im/sync/v1/sync.proto.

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

@$core.Deprecated('Use pageDirectionDescriptor instead')
const PageDirection$json = {
  '1': 'PageDirection',
  '2': [
    {'1': 'PAGE_DIRECTION_UNSPECIFIED', '2': 0},
    {'1': 'PAGE_BEFORE', '2': 1},
    {'1': 'PAGE_AFTER', '2': 2},
  ],
};

/// Descriptor for `PageDirection`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List pageDirectionDescriptor = $convert.base64Decode(
    'Cg1QYWdlRGlyZWN0aW9uEh4KGlBBR0VfRElSRUNUSU9OX1VOU1BFQ0lGSUVEEAASDwoLUEFHRV'
    '9CRUZPUkUQARIOCgpQQUdFX0FGVEVSEAI=');

@$core.Deprecated('Use syncUserEventsReqDescriptor instead')
const SyncUserEventsReq$json = {
  '1': 'SyncUserEventsReq',
  '2': [
    {'1': 'since_seq', '3': 1, '4': 1, '5': 4, '10': 'sinceSeq'},
    {'1': 'limit', '3': 2, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `SyncUserEventsReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncUserEventsReqDescriptor = $convert.base64Decode(
    'ChFTeW5jVXNlckV2ZW50c1JlcRIbCglzaW5jZV9zZXEYASABKARSCHNpbmNlU2VxEhQKBWxpbW'
    'l0GAIgASgNUgVsaW1pdA==');

@$core.Deprecated('Use syncUserEventsRespDescriptor instead')
const SyncUserEventsResp$json = {
  '1': 'SyncUserEventsResp',
  '2': [
    {
      '1': 'events',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.event.v1.Event',
      '10': 'events'
    },
    {'1': 'max_seq', '3': 2, '4': 1, '5': 4, '10': 'maxSeq'},
    {'1': 'has_more', '3': 3, '4': 1, '5': 8, '10': 'hasMore'},
    {'1': 'truncated', '3': 4, '4': 1, '5': 8, '10': 'truncated'},
    {'1': 'min_seq', '3': 5, '4': 1, '5': 4, '10': 'minSeq'},
  ],
};

/// Descriptor for `SyncUserEventsResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncUserEventsRespDescriptor = $convert.base64Decode(
    'ChJTeW5jVXNlckV2ZW50c1Jlc3ASKgoGZXZlbnRzGAEgAygLMhIuaW0uZXZlbnQudjEuRXZlbn'
    'RSBmV2ZW50cxIXCgdtYXhfc2VxGAIgASgEUgZtYXhTZXESGQoIaGFzX21vcmUYAyABKAhSB2hh'
    'c01vcmUSHAoJdHJ1bmNhdGVkGAQgASgIUgl0cnVuY2F0ZWQSFwoHbWluX3NlcRgFIAEoBFIGbW'
    'luU2Vx');

@$core.Deprecated('Use syncChannelEventsReqDescriptor instead')
const SyncChannelEventsReq$json = {
  '1': 'SyncChannelEventsReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'after_seq', '3': 2, '4': 1, '5': 4, '10': 'afterSeq'},
    {'1': 'limit', '3': 3, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `SyncChannelEventsReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncChannelEventsReqDescriptor = $convert.base64Decode(
    'ChRTeW5jQ2hhbm5lbEV2ZW50c1JlcRIQCgNjaWQYASABKAlSA2NpZBIbCglhZnRlcl9zZXEYAi'
    'ABKARSCGFmdGVyU2VxEhQKBWxpbWl0GAMgASgNUgVsaW1pdA==');

@$core.Deprecated('Use syncChannelEventsRespDescriptor instead')
const SyncChannelEventsResp$json = {
  '1': 'SyncChannelEventsResp',
  '2': [
    {
      '1': 'events',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.event.v1.Event',
      '10': 'events'
    },
    {'1': 'max_seq', '3': 2, '4': 1, '5': 4, '10': 'maxSeq'},
    {'1': 'has_more', '3': 3, '4': 1, '5': 8, '10': 'hasMore'},
    {'1': 'truncated', '3': 4, '4': 1, '5': 8, '10': 'truncated'},
    {'1': 'start_seq', '3': 5, '4': 1, '5': 4, '10': 'startSeq'},
  ],
};

/// Descriptor for `SyncChannelEventsResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncChannelEventsRespDescriptor = $convert.base64Decode(
    'ChVTeW5jQ2hhbm5lbEV2ZW50c1Jlc3ASKgoGZXZlbnRzGAEgAygLMhIuaW0uZXZlbnQudjEuRX'
    'ZlbnRSBmV2ZW50cxIXCgdtYXhfc2VxGAIgASgEUgZtYXhTZXESGQoIaGFzX21vcmUYAyABKAhS'
    'B2hhc01vcmUSHAoJdHJ1bmNhdGVkGAQgASgIUgl0cnVuY2F0ZWQSGwoJc3RhcnRfc2VxGAUgAS'
    'gEUghzdGFydFNlcQ==');

@$core.Deprecated('Use syncConversationsReqDescriptor instead')
const SyncConversationsReq$json = {
  '1': 'SyncConversationsReq',
  '2': [
    {'1': 'since_ts', '3': 1, '4': 1, '5': 3, '10': 'sinceTs'},
    {'1': 'cursor', '3': 2, '4': 1, '5': 9, '10': 'cursor'},
    {'1': 'limit', '3': 3, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `SyncConversationsReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncConversationsReqDescriptor = $convert.base64Decode(
    'ChRTeW5jQ29udmVyc2F0aW9uc1JlcRIZCghzaW5jZV90cxgBIAEoA1IHc2luY2VUcxIWCgZjdX'
    'Jzb3IYAiABKAlSBmN1cnNvchIUCgVsaW1pdBgDIAEoDVIFbGltaXQ=');

@$core.Deprecated('Use syncConversationsRespDescriptor instead')
const SyncConversationsResp$json = {
  '1': 'SyncConversationsResp',
  '2': [
    {
      '1': 'conversations',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.channel.v1.Conversation',
      '10': 'conversations'
    },
    {'1': 'next_cursor', '3': 2, '4': 1, '5': 9, '10': 'nextCursor'},
    {'1': 'sync_ts', '3': 3, '4': 1, '5': 3, '10': 'syncTs'},
  ],
};

/// Descriptor for `SyncConversationsResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List syncConversationsRespDescriptor = $convert.base64Decode(
    'ChVTeW5jQ29udmVyc2F0aW9uc1Jlc3ASQQoNY29udmVyc2F0aW9ucxgBIAMoCzIbLmltLmNoYW'
    '5uZWwudjEuQ29udmVyc2F0aW9uUg1jb252ZXJzYXRpb25zEh8KC25leHRfY3Vyc29yGAIgASgJ'
    'UgpuZXh0Q3Vyc29yEhcKB3N5bmNfdHMYAyABKANSBnN5bmNUcw==');

@$core.Deprecated('Use getMessagesReqDescriptor instead')
const GetMessagesReq$json = {
  '1': 'GetMessagesReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'anchor_seq', '3': 2, '4': 1, '5': 4, '10': 'anchorSeq'},
    {
      '1': 'direction',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.im.sync.v1.PageDirection',
      '10': 'direction'
    },
    {'1': 'limit', '3': 4, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `GetMessagesReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getMessagesReqDescriptor = $convert.base64Decode(
    'Cg5HZXRNZXNzYWdlc1JlcRIQCgNjaWQYASABKAlSA2NpZBIdCgphbmNob3Jfc2VxGAIgASgEUg'
    'lhbmNob3JTZXESNwoJZGlyZWN0aW9uGAMgASgOMhkuaW0uc3luYy52MS5QYWdlRGlyZWN0aW9u'
    'UglkaXJlY3Rpb24SFAoFbGltaXQYBCABKA1SBWxpbWl0');

@$core.Deprecated('Use getMessagesRespDescriptor instead')
const GetMessagesResp$json = {
  '1': 'GetMessagesResp',
  '2': [
    {
      '1': 'messages',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.message.v1.Message',
      '10': 'messages'
    },
    {'1': 'has_more', '3': 2, '4': 1, '5': 8, '10': 'hasMore'},
    {'1': 'start_seq', '3': 3, '4': 1, '5': 4, '10': 'startSeq'},
    {'1': 'expired', '3': 4, '4': 1, '5': 8, '10': 'expired'},
  ],
};

/// Descriptor for `GetMessagesResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getMessagesRespDescriptor = $convert.base64Decode(
    'Cg9HZXRNZXNzYWdlc1Jlc3ASMgoIbWVzc2FnZXMYASADKAsyFi5pbS5tZXNzYWdlLnYxLk1lc3'
    'NhZ2VSCG1lc3NhZ2VzEhkKCGhhc19tb3JlGAIgASgIUgdoYXNNb3JlEhsKCXN0YXJ0X3NlcRgD'
    'IAEoBFIIc3RhcnRTZXESGAoHZXhwaXJlZBgEIAEoCFIHZXhwaXJlZA==');
