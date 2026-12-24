// This is a generated file - do not edit.
//
// Generated from im/message/v1/message.proto.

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

@$core.Deprecated('Use msgTypeDescriptor instead')
const MsgType$json = {
  '1': 'MsgType',
  '2': [
    {'1': 'MSG_TYPE_UNSPECIFIED', '2': 0},
    {'1': 'MSG_TEXT', '2': 1},
    {'1': 'MSG_IMAGE', '2': 2},
    {'1': 'MSG_VOICE', '2': 3},
    {'1': 'MSG_VIDEO', '2': 4},
    {'1': 'MSG_FILE', '2': 5},
    {'1': 'MSG_COMMAND', '2': 6},
    {'1': 'MSG_CUSTOM', '2': 100},
    {'1': 'MSG_SYSTEM', '2': 1000},
  ],
};

/// Descriptor for `MsgType`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List msgTypeDescriptor = $convert.base64Decode(
    'CgdNc2dUeXBlEhgKFE1TR19UWVBFX1VOU1BFQ0lGSUVEEAASDAoITVNHX1RFWFQQARINCglNU0'
    'dfSU1BR0UQAhINCglNU0dfVk9JQ0UQAxINCglNU0dfVklERU8QBBIMCghNU0dfRklMRRAFEg8K'
    'C01TR19DT01NQU5EEAYSDgoKTVNHX0NVU1RPTRBkEg8KCk1TR19TWVNURU0Q6Ac=');

@$core.Deprecated('Use msgStatusDescriptor instead')
const MsgStatus$json = {
  '1': 'MsgStatus',
  '2': [
    {'1': 'MSG_STATUS_UNSPECIFIED', '2': 0},
    {'1': 'MSG_STATUS_NORMAL', '2': 1},
    {'1': 'MSG_STATUS_RECALLED', '2': 2},
    {'1': 'MSG_STATUS_DELETED', '2': 3},
  ],
};

/// Descriptor for `MsgStatus`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List msgStatusDescriptor = $convert.base64Decode(
    'CglNc2dTdGF0dXMSGgoWTVNHX1NUQVRVU19VTlNQRUNJRklFRBAAEhUKEU1TR19TVEFUVVNfTk'
    '9STUFMEAESFwoTTVNHX1NUQVRVU19SRUNBTExFRBACEhYKEk1TR19TVEFUVVNfREVMRVRFRBAD');

@$core.Deprecated('Use messageDescriptor instead')
const Message$json = {
  '1': 'Message',
  '2': [
    {'1': 'cid', '3': 1, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'seq', '3': 2, '4': 1, '5': 4, '10': 'seq'},
    {'1': 'msg_id', '3': 3, '4': 1, '5': 4, '10': 'msgId'},
    {'1': 'client_msg_id', '3': 4, '4': 1, '5': 9, '10': 'clientMsgId'},
    {'1': 'sender_uid', '3': 5, '4': 1, '5': 9, '10': 'senderUid'},
    {
      '1': 'type',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.im.message.v1.MsgType',
      '10': 'type'
    },
    {'1': 'content', '3': 7, '4': 1, '5': 12, '10': 'content'},
    {
      '1': 'status',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.im.message.v1.MsgStatus',
      '10': 'status'
    },
    {'1': 'version', '3': 9, '4': 1, '5': 13, '10': 'version'},
    {'1': 'edited_at', '3': 10, '4': 1, '5': 3, '10': 'editedAt'},
    {'1': 'msg_index', '3': 11, '4': 1, '5': 4, '10': 'msgIndex'},
    {'1': 'created_at', '3': 12, '4': 1, '5': 3, '10': 'createdAt'},
  ],
};

/// Descriptor for `Message`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List messageDescriptor = $convert.base64Decode(
    'CgdNZXNzYWdlEhAKA2NpZBgBIAEoCVIDY2lkEhAKA3NlcRgCIAEoBFIDc2VxEhUKBm1zZ19pZB'
    'gDIAEoBFIFbXNnSWQSIgoNY2xpZW50X21zZ19pZBgEIAEoCVILY2xpZW50TXNnSWQSHQoKc2Vu'
    'ZGVyX3VpZBgFIAEoCVIJc2VuZGVyVWlkEioKBHR5cGUYBiABKA4yFi5pbS5tZXNzYWdlLnYxLk'
    '1zZ1R5cGVSBHR5cGUSGAoHY29udGVudBgHIAEoDFIHY29udGVudBIwCgZzdGF0dXMYCCABKA4y'
    'GC5pbS5tZXNzYWdlLnYxLk1zZ1N0YXR1c1IGc3RhdHVzEhgKB3ZlcnNpb24YCSABKA1SB3Zlcn'
    'Npb24SGwoJZWRpdGVkX2F0GAogASgDUghlZGl0ZWRBdBIbCgltc2dfaW5kZXgYCyABKARSCG1z'
    'Z0luZGV4Eh0KCmNyZWF0ZWRfYXQYDCABKANSCWNyZWF0ZWRBdA==');

@$core.Deprecated('Use textContentDescriptor instead')
const TextContent$json = {
  '1': 'TextContent',
  '2': [
    {'1': 'text', '3': 1, '4': 1, '5': 9, '10': 'text'},
    {'1': 'extra', '3': 2, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `TextContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List textContentDescriptor = $convert.base64Decode(
    'CgtUZXh0Q29udGVudBISCgR0ZXh0GAEgASgJUgR0ZXh0EhQKBWV4dHJhGAIgASgMUgVleHRyYQ'
    '==');

@$core.Deprecated('Use imageContentDescriptor instead')
const ImageContent$json = {
  '1': 'ImageContent',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'thumb_url', '3': 2, '4': 1, '5': 9, '10': 'thumbUrl'},
    {'1': 'width', '3': 3, '4': 1, '5': 13, '10': 'width'},
    {'1': 'height', '3': 4, '4': 1, '5': 13, '10': 'height'},
    {'1': 'size', '3': 5, '4': 1, '5': 4, '10': 'size'},
    {'1': 'format', '3': 6, '4': 1, '5': 9, '10': 'format'},
    {'1': 'extra', '3': 7, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `ImageContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List imageContentDescriptor = $convert.base64Decode(
    'CgxJbWFnZUNvbnRlbnQSEAoDdXJsGAEgASgJUgN1cmwSGwoJdGh1bWJfdXJsGAIgASgJUgh0aH'
    'VtYlVybBIUCgV3aWR0aBgDIAEoDVIFd2lkdGgSFgoGaGVpZ2h0GAQgASgNUgZoZWlnaHQSEgoE'
    'c2l6ZRgFIAEoBFIEc2l6ZRIWCgZmb3JtYXQYBiABKAlSBmZvcm1hdBIUCgVleHRyYRgHIAEoDF'
    'IFZXh0cmE=');

@$core.Deprecated('Use voiceContentDescriptor instead')
const VoiceContent$json = {
  '1': 'VoiceContent',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'duration_ms', '3': 2, '4': 1, '5': 13, '10': 'durationMs'},
    {'1': 'size', '3': 3, '4': 1, '5': 4, '10': 'size'},
    {'1': 'format', '3': 4, '4': 1, '5': 9, '10': 'format'},
    {'1': 'extra', '3': 5, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `VoiceContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List voiceContentDescriptor = $convert.base64Decode(
    'CgxWb2ljZUNvbnRlbnQSEAoDdXJsGAEgASgJUgN1cmwSHwoLZHVyYXRpb25fbXMYAiABKA1SCm'
    'R1cmF0aW9uTXMSEgoEc2l6ZRgDIAEoBFIEc2l6ZRIWCgZmb3JtYXQYBCABKAlSBmZvcm1hdBIU'
    'CgVleHRyYRgFIAEoDFIFZXh0cmE=');

@$core.Deprecated('Use videoContentDescriptor instead')
const VideoContent$json = {
  '1': 'VideoContent',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'cover_url', '3': 2, '4': 1, '5': 9, '10': 'coverUrl'},
    {'1': 'duration_ms', '3': 3, '4': 1, '5': 13, '10': 'durationMs'},
    {'1': 'width', '3': 4, '4': 1, '5': 13, '10': 'width'},
    {'1': 'height', '3': 5, '4': 1, '5': 13, '10': 'height'},
    {'1': 'size', '3': 6, '4': 1, '5': 4, '10': 'size'},
    {'1': 'extra', '3': 7, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `VideoContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List videoContentDescriptor = $convert.base64Decode(
    'CgxWaWRlb0NvbnRlbnQSEAoDdXJsGAEgASgJUgN1cmwSGwoJY292ZXJfdXJsGAIgASgJUghjb3'
    'ZlclVybBIfCgtkdXJhdGlvbl9tcxgDIAEoDVIKZHVyYXRpb25NcxIUCgV3aWR0aBgEIAEoDVIF'
    'd2lkdGgSFgoGaGVpZ2h0GAUgASgNUgZoZWlnaHQSEgoEc2l6ZRgGIAEoBFIEc2l6ZRIUCgVleH'
    'RyYRgHIAEoDFIFZXh0cmE=');

@$core.Deprecated('Use fileContentDescriptor instead')
const FileContent$json = {
  '1': 'FileContent',
  '2': [
    {'1': 'url', '3': 1, '4': 1, '5': 9, '10': 'url'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'size', '3': 3, '4': 1, '5': 4, '10': 'size'},
    {'1': 'mime', '3': 4, '4': 1, '5': 9, '10': 'mime'},
    {'1': 'extra', '3': 5, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `FileContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fileContentDescriptor = $convert.base64Decode(
    'CgtGaWxlQ29udGVudBIQCgN1cmwYASABKAlSA3VybBISCgRuYW1lGAIgASgJUgRuYW1lEhIKBH'
    'NpemUYAyABKARSBHNpemUSEgoEbWltZRgEIAEoCVIEbWltZRIUCgVleHRyYRgFIAEoDFIFZXh0'
    'cmE=');

@$core.Deprecated('Use commandContentDescriptor instead')
const CommandContent$json = {
  '1': 'CommandContent',
  '2': [
    {'1': 'text', '3': 1, '4': 1, '5': 9, '10': 'text'},
    {'1': 'data', '3': 2, '4': 1, '5': 12, '10': 'data'},
    {'1': 'extra', '3': 3, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `CommandContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List commandContentDescriptor = $convert.base64Decode(
    'Cg5Db21tYW5kQ29udGVudBISCgR0ZXh0GAEgASgJUgR0ZXh0EhIKBGRhdGEYAiABKAxSBGRhdG'
    'ESFAoFZXh0cmEYAyABKAxSBWV4dHJh');

@$core.Deprecated('Use customContentDescriptor instead')
const CustomContent$json = {
  '1': 'CustomContent',
  '2': [
    {'1': 'custom_type', '3': 1, '4': 1, '5': 9, '10': 'customType'},
    {'1': 'data', '3': 2, '4': 1, '5': 12, '10': 'data'},
    {'1': 'extra', '3': 3, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `CustomContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List customContentDescriptor = $convert.base64Decode(
    'Cg1DdXN0b21Db250ZW50Eh8KC2N1c3RvbV90eXBlGAEgASgJUgpjdXN0b21UeXBlEhIKBGRhdG'
    'EYAiABKAxSBGRhdGESFAoFZXh0cmEYAyABKAxSBWV4dHJh');

@$core.Deprecated('Use systemNoticeContentDescriptor instead')
const SystemNoticeContent$json = {
  '1': 'SystemNoticeContent',
  '2': [
    {'1': 'title', '3': 1, '4': 1, '5': 9, '10': 'title'},
    {'1': 'text', '3': 2, '4': 1, '5': 9, '10': 'text'},
    {'1': 'data', '3': 3, '4': 1, '5': 12, '10': 'data'},
    {'1': 'extra', '3': 4, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `SystemNoticeContent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List systemNoticeContentDescriptor = $convert.base64Decode(
    'ChNTeXN0ZW1Ob3RpY2VDb250ZW50EhQKBXRpdGxlGAEgASgJUgV0aXRsZRISCgR0ZXh0GAIgAS'
    'gJUgR0ZXh0EhIKBGRhdGEYAyABKAxSBGRhdGESFAoFZXh0cmEYBCABKAxSBWV4dHJh');
