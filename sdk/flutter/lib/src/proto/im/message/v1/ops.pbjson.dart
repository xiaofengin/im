// This is a generated file - do not edit.
//
// Generated from im/message/v1/ops.proto.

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

@$core.Deprecated('Use deleteScopeDescriptor instead')
const DeleteScope$json = {
  '1': 'DeleteScope',
  '2': [
    {'1': 'DELETE_SCOPE_UNSPECIFIED', '2': 0},
    {'1': 'DELETE_SCOPE_SELF', '2': 1},
    {'1': 'DELETE_SCOPE_ALL', '2': 2},
  ],
};

/// Descriptor for `DeleteScope`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List deleteScopeDescriptor = $convert.base64Decode(
    'CgtEZWxldGVTY29wZRIcChhERUxFVEVfU0NPUEVfVU5TUEVDSUZJRUQQABIVChFERUxFVEVfU0'
    'NPUEVfU0VMRhABEhQKEERFTEVURV9TQ09QRV9BTEwQAg==');

@$core.Deprecated('Use sendMsgReqDescriptor instead')
const SendMsgReq$json = {
  '1': 'SendMsgReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {
      '1': 'type',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.im.message.v1.MsgType',
      '10': 'type'
    },
    {'1': 'content', '3': 3, '4': 1, '5': 12, '10': 'content'},
    {'1': 'client_msg_id', '3': 4, '4': 1, '5': 9, '10': 'clientMsgId'},
  ],
};

/// Descriptor for `SendMsgReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List sendMsgReqDescriptor = $convert.base64Decode(
    'CgpTZW5kTXNnUmVxEhAKA2NpZBgBIAEoCVIDY2lkEioKBHR5cGUYAiABKA4yFi5pbS5tZXNzYW'
    'dlLnYxLk1zZ1R5cGVSBHR5cGUSGAoHY29udGVudBgDIAEoDFIHY29udGVudBIiCg1jbGllbnRf'
    'bXNnX2lkGAQgASgJUgtjbGllbnRNc2dJZA==');

@$core.Deprecated('Use sendMsgRespDescriptor instead')
const SendMsgResp$json = {
  '1': 'SendMsgResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'msg_id', '3': 3, '4': 1, '5': 4, '10': 'msgId'},
    {'1': 'created_at', '3': 4, '4': 1, '5': 3, '10': 'createdAt'},
    {'1': 'client_msg_id', '3': 5, '4': 1, '5': 9, '10': 'clientMsgId'},
  ],
};

/// Descriptor for `SendMsgResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List sendMsgRespDescriptor = $convert.base64Decode(
    'CgtTZW5kTXNnUmVzcBIQCgNjaWQYASABKAlSA2NpZBIQCgNzZXEYAiABKARSA3NlcRIVCgZtc2'
    'dfaWQYAyABKARSBW1zZ0lkEh0KCmNyZWF0ZWRfYXQYBCABKANSCWNyZWF0ZWRBdBIiCg1jbGll'
    'bnRfbXNnX2lkGAUgASgJUgtjbGllbnRNc2dJZA==');

@$core.Deprecated('Use sendWithAttachmentReqDescriptor instead')
const SendWithAttachmentReq$json = {
  '1': 'SendWithAttachmentReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'message_type', '3': 2, '4': 1, '5': 13, '10': 'messageType'},
    {'1': 'file_path', '3': 3, '4': 1, '5': 9, '10': 'filePath'},
    {'1': 'data', '3': 4, '4': 1, '5': 12, '10': 'data'},
    {'1': 'file_name', '3': 5, '4': 1, '5': 9, '10': 'fileName'},
    {'1': 'mime_type', '3': 6, '4': 1, '5': 9, '10': 'mimeType'},
    {'1': 'duration_ms', '3': 7, '4': 1, '5': 4, '10': 'durationMs'},
    {'1': 'width', '3': 8, '4': 1, '5': 13, '10': 'width'},
    {'1': 'height', '3': 9, '4': 1, '5': 13, '10': 'height'},
    {'1': 'client_msg_id', '3': 10, '4': 1, '5': 9, '10': 'clientMsgId'},
    {'1': 'max_retries', '3': 11, '4': 1, '5': 5, '10': 'maxRetries'},
  ],
};

/// Descriptor for `SendWithAttachmentReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List sendWithAttachmentReqDescriptor = $convert.base64Decode(
    'ChVTZW5kV2l0aEF0dGFjaG1lbnRSZXESEAoDY2lkGAEgASgJUgNjaWQSIQoMbWVzc2FnZV90eX'
    'BlGAIgASgNUgttZXNzYWdlVHlwZRIbCglmaWxlX3BhdGgYAyABKAlSCGZpbGVQYXRoEhIKBGRh'
    'dGEYBCABKAxSBGRhdGESGwoJZmlsZV9uYW1lGAUgASgJUghmaWxlTmFtZRIbCgltaW1lX3R5cG'
    'UYBiABKAlSCG1pbWVUeXBlEh8KC2R1cmF0aW9uX21zGAcgASgEUgpkdXJhdGlvbk1zEhQKBXdp'
    'ZHRoGAggASgNUgV3aWR0aBIWCgZoZWlnaHQYCSABKA1SBmhlaWdodBIiCg1jbGllbnRfbXNnX2'
    'lkGAogASgJUgtjbGllbnRNc2dJZBIfCgttYXhfcmV0cmllcxgLIAEoBVIKbWF4UmV0cmllcw==');

@$core.Deprecated('Use editMsgReqDescriptor instead')
const EditMsgReq$json = {
  '1': 'EditMsgReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'content', '3': 3, '4': 1, '5': 12, '10': 'content'},
  ],
};

/// Descriptor for `EditMsgReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List editMsgReqDescriptor = $convert.base64Decode(
    'CgpFZGl0TXNnUmVxEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3NlcRgCIAEoBFIDc2VxEhgKB2Nvbn'
    'RlbnQYAyABKAxSB2NvbnRlbnQ=');

@$core.Deprecated('Use editMsgRespDescriptor instead')
const EditMsgResp$json = {
  '1': 'EditMsgResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'version', '3': 3, '4': 1, '5': 13, '10': 'version'},
    {'1': 'edited_at', '3': 4, '4': 1, '5': 3, '10': 'editedAt'},
  ],
};

/// Descriptor for `EditMsgResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List editMsgRespDescriptor = $convert.base64Decode(
    'CgtFZGl0TXNnUmVzcBIQCgNjaWQYASABKAlSA2NpZBIQCgNzZXEYAiABKARSA3NlcRIYCgd2ZX'
    'JzaW9uGAMgASgNUgd2ZXJzaW9uEhsKCWVkaXRlZF9hdBgEIAEoA1IIZWRpdGVkQXQ=');

@$core.Deprecated('Use recallMsgReqDescriptor instead')
const RecallMsgReq$json = {
  '1': 'RecallMsgReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `RecallMsgReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recallMsgReqDescriptor = $convert.base64Decode(
    'CgxSZWNhbGxNc2dSZXESEAoDY2lkGAEgASgJUgNjaWQSEAoDc2VxGAIgASgEUgNzZXE=');

@$core.Deprecated('Use recallMsgRespDescriptor instead')
const RecallMsgResp$json = {
  '1': 'RecallMsgResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `RecallMsgResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recallMsgRespDescriptor = $convert.base64Decode(
    'Cg1SZWNhbGxNc2dSZXNwEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3NlcRgCIAEoBFIDc2Vx');

@$core.Deprecated('Use deleteMsgReqDescriptor instead')
const DeleteMsgReq$json = {
  '1': 'DeleteMsgReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 3, '5': 4, '10': 'seq'},
    {
      '1': 'scope',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.im.message.v1.DeleteScope',
      '10': 'scope'
    },
  ],
};

/// Descriptor for `DeleteMsgReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteMsgReqDescriptor = $convert.base64Decode(
    'CgxEZWxldGVNc2dSZXESEAoDY2lkGAEgASgJUgNjaWQSEAoDc2VxGAIgAygEUgNzZXESMAoFc2'
    'NvcGUYAyABKA4yGi5pbS5tZXNzYWdlLnYxLkRlbGV0ZVNjb3BlUgVzY29wZQ==');

@$core.Deprecated('Use deleteMsgRespDescriptor instead')
const DeleteMsgResp$json = {
  '1': 'DeleteMsgResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 3, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `DeleteMsgResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteMsgRespDescriptor = $convert.base64Decode(
    'Cg1EZWxldGVNc2dSZXNwEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3NlcRgCIAMoBFIDc2Vx');

@$core.Deprecated('Use clearHistoryReqDescriptor instead')
const ClearHistoryReq$json = {
  '1': 'ClearHistoryReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
  ],
};

/// Descriptor for `ClearHistoryReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearHistoryReqDescriptor =
    $convert.base64Decode('Cg9DbGVhckhpc3RvcnlSZXESEAoDY2lkGAEgASgJUgNjaWQ=');

@$core.Deprecated('Use clearHistoryRespDescriptor instead')
const ClearHistoryResp$json = {
  '1': 'ClearHistoryResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'clear_seq', '3': 2, '4': 1, '5': 4, '10': 'clearSeq'},
  ],
};

/// Descriptor for `ClearHistoryResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearHistoryRespDescriptor = $convert.base64Decode(
    'ChBDbGVhckhpc3RvcnlSZXNwEhAKA2NpZBgBIAEoCVIDY2lkEhsKCWNsZWFyX3NlcRgCIAEoBF'
    'IIY2xlYXJTZXE=');

@$core.Deprecated('Use markReadReqDescriptor instead')
const MarkReadReq$json = {
  '1': 'MarkReadReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `MarkReadReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List markReadReqDescriptor = $convert.base64Decode(
    'CgtNYXJrUmVhZFJlcRIQCgNjaWQYASABKAlSA2NpZBIQCgNzZXEYAiABKARSA3NlcQ==');

@$core.Deprecated('Use markReadRespDescriptor instead')
const MarkReadResp$json = {
  '1': 'MarkReadResp',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'read_seq', '3': 2, '4': 1, '5': 4, '10': 'readSeq'},
  ],
};

/// Descriptor for `MarkReadResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List markReadRespDescriptor = $convert.base64Decode(
    'CgxNYXJrUmVhZFJlc3ASEAoDY2lkGAEgASgJUgNjaWQSGQoIcmVhZF9zZXEYAiABKARSB3JlYW'
    'RTZXE=');

@$core.Deprecated('Use getReadReceiptReqDescriptor instead')
const GetReadReceiptReq$json = {
  '1': 'GetReadReceiptReq',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
  ],
};

/// Descriptor for `GetReadReceiptReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getReadReceiptReqDescriptor = $convert.base64Decode(
    'ChFHZXRSZWFkUmVjZWlwdFJlcRIQCgNjaWQYASABKAlSA2NpZBIQCgNzZXEYAiABKARSA3NlcQ'
    '==');

@$core.Deprecated('Use getReadReceiptRespDescriptor instead')
const GetReadReceiptResp$json = {
  '1': 'GetReadReceiptResp',
  '2': [
    {'1': 'read_count', '3': 1, '4': 1, '5': 13, '10': 'readCount'},
    {'1': 'unread_count', '3': 2, '4': 1, '5': 13, '10': 'unreadCount'},
    {'1': 'read_uids', '3': 3, '4': 3, '5': 9, '10': 'readUids'},
  ],
};

/// Descriptor for `GetReadReceiptResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getReadReceiptRespDescriptor = $convert.base64Decode(
    'ChJHZXRSZWFkUmVjZWlwdFJlc3ASHQoKcmVhZF9jb3VudBgBIAEoDVIJcmVhZENvdW50EiEKDH'
    'VucmVhZF9jb3VudBgCIAEoDVILdW5yZWFkQ291bnQSGwoJcmVhZF91aWRzGAMgAygJUghyZWFk'
    'VWlkcw==');

@$core.Deprecated('Use searchLocalReqDescriptor instead')
const SearchLocalReq$json = {
  '1': 'SearchLocalReq',
  '2': [
    {'1': 'keyword', '3': 1, '4': 1, '5': 9, '10': 'keyword'},
    {'1': 'cid', '3': 2, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'sender_uid', '3': 3, '4': 1, '5': 9, '10': 'senderUid'},
    {
      '1': 'msg_type',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.im.message.v1.MsgType',
      '10': 'msgType'
    },
    {'1': 'before', '3': 5, '4': 1, '5': 3, '10': 'before'},
    {'1': 'after', '3': 6, '4': 1, '5': 3, '10': 'after'},
    {'1': 'limit', '3': 7, '4': 1, '5': 13, '10': 'limit'},
  ],
};

/// Descriptor for `SearchLocalReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List searchLocalReqDescriptor = $convert.base64Decode(
    'Cg5TZWFyY2hMb2NhbFJlcRIYCgdrZXl3b3JkGAEgASgJUgdrZXl3b3JkEhAKA2NpZBgCIAEoCV'
    'IDY2lkEh0KCnNlbmRlcl91aWQYAyABKAlSCXNlbmRlclVpZBIxCghtc2dfdHlwZRgEIAEoDjIW'
    'LmltLm1lc3NhZ2UudjEuTXNnVHlwZVIHbXNnVHlwZRIWCgZiZWZvcmUYBSABKANSBmJlZm9yZR'
    'IUCgVhZnRlchgGIAEoA1IFYWZ0ZXISFAoFbGltaXQYByABKA1SBWxpbWl0');
