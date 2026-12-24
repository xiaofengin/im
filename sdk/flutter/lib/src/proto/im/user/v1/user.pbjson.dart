// This is a generated file - do not edit.
//
// Generated from im/user/v1/user.proto.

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

@$core.Deprecated('Use userDescriptor instead')
const User$json = {
  '1': 'User',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'nickname', '3': 2, '4': 1, '5': 9, '10': 'nickname'},
    {'1': 'avatar', '3': 3, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'extra', '3': 4, '4': 1, '5': 12, '10': 'extra'},
    {'1': 'updated_at', '3': 5, '4': 1, '5': 3, '10': 'updatedAt'},
  ],
};

/// Descriptor for `User`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List userDescriptor = $convert.base64Decode(
    'CgRVc2VyEhAKA3VpZBgBIAEoCVIDdWlkEhoKCG5pY2tuYW1lGAIgASgJUghuaWNrbmFtZRIWCg'
    'ZhdmF0YXIYAyABKAlSBmF2YXRhchIUCgVleHRyYRgEIAEoDFIFZXh0cmESHQoKdXBkYXRlZF9h'
    'dBgFIAEoA1IJdXBkYXRlZEF0');

@$core.Deprecated('Use getUsersReqDescriptor instead')
const GetUsersReq$json = {
  '1': 'GetUsersReq',
  '2': [
    {'1': 'uids', '3': 1, '4': 3, '5': 9, '10': 'uids'},
  ],
};

/// Descriptor for `GetUsersReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getUsersReqDescriptor =
    $convert.base64Decode('CgtHZXRVc2Vyc1JlcRISCgR1aWRzGAEgAygJUgR1aWRz');

@$core.Deprecated('Use getUsersRespDescriptor instead')
const GetUsersResp$json = {
  '1': 'GetUsersResp',
  '2': [
    {
      '1': 'users',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.user.v1.User',
      '10': 'users'
    },
    {'1': 'missing_uids', '3': 2, '4': 3, '5': 9, '10': 'missingUids'},
  ],
};

/// Descriptor for `GetUsersResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getUsersRespDescriptor = $convert.base64Decode(
    'CgxHZXRVc2Vyc1Jlc3ASJgoFdXNlcnMYASADKAsyEC5pbS51c2VyLnYxLlVzZXJSBXVzZXJzEi'
    'EKDG1pc3NpbmdfdWlkcxgCIAMoCVILbWlzc2luZ1VpZHM=');

@$core.Deprecated('Use updateProfileReqDescriptor instead')
const UpdateProfileReq$json = {
  '1': 'UpdateProfileReq',
  '2': [
    {'1': 'nickname', '3': 1, '4': 1, '5': 9, '10': 'nickname'},
    {'1': 'avatar', '3': 2, '4': 1, '5': 9, '10': 'avatar'},
    {'1': 'extra', '3': 3, '4': 1, '5': 12, '10': 'extra'},
  ],
};

/// Descriptor for `UpdateProfileReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateProfileReqDescriptor = $convert.base64Decode(
    'ChBVcGRhdGVQcm9maWxlUmVxEhoKCG5pY2tuYW1lGAEgASgJUghuaWNrbmFtZRIWCgZhdmF0YX'
    'IYAiABKAlSBmF2YXRhchIUCgVleHRyYRgDIAEoDFIFZXh0cmE=');

@$core.Deprecated('Use setPushTokenReqDescriptor instead')
const SetPushTokenReq$json = {
  '1': 'SetPushTokenReq',
  '2': [
    {'1': 'token', '3': 1, '4': 1, '5': 9, '10': 'token'},
    {'1': 'provider', '3': 2, '4': 1, '5': 9, '10': 'provider'},
  ],
};

/// Descriptor for `SetPushTokenReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setPushTokenReqDescriptor = $convert.base64Decode(
    'Cg9TZXRQdXNoVG9rZW5SZXESFAoFdG9rZW4YASABKAlSBXRva2VuEhoKCHByb3ZpZGVyGAIgAS'
    'gJUghwcm92aWRlcg==');

@$core.Deprecated('Use getUploadUrlReqDescriptor instead')
const GetUploadUrlReq$json = {
  '1': 'GetUploadUrlReq',
  '2': [
    {'1': 'file_name', '3': 1, '4': 1, '5': 9, '10': 'fileName'},
    {'1': 'file_size', '3': 2, '4': 1, '5': 4, '10': 'fileSize'},
    {'1': 'mime_type', '3': 3, '4': 1, '5': 9, '10': 'mimeType'},
    {'1': 'message_type', '3': 4, '4': 1, '5': 13, '10': 'messageType'},
  ],
};

/// Descriptor for `GetUploadUrlReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getUploadUrlReqDescriptor = $convert.base64Decode(
    'Cg9HZXRVcGxvYWRVcmxSZXESGwoJZmlsZV9uYW1lGAEgASgJUghmaWxlTmFtZRIbCglmaWxlX3'
    'NpemUYAiABKARSCGZpbGVTaXplEhsKCW1pbWVfdHlwZRgDIAEoCVIIbWltZVR5cGUSIQoMbWVz'
    'c2FnZV90eXBlGAQgASgNUgttZXNzYWdlVHlwZQ==');

@$core.Deprecated('Use getUploadUrlRespDescriptor instead')
const GetUploadUrlResp$json = {
  '1': 'GetUploadUrlResp',
  '2': [
    {'1': 'upload_url', '3': 1, '4': 1, '5': 9, '10': 'uploadUrl'},
    {'1': 'object_key', '3': 2, '4': 1, '5': 9, '10': 'objectKey'},
    {'1': 'download_url', '3': 3, '4': 1, '5': 9, '10': 'downloadUrl'},
    {'1': 'expires_at', '3': 4, '4': 1, '5': 3, '10': 'expiresAt'},
  ],
};

/// Descriptor for `GetUploadUrlResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getUploadUrlRespDescriptor = $convert.base64Decode(
    'ChBHZXRVcGxvYWRVcmxSZXNwEh0KCnVwbG9hZF91cmwYASABKAlSCXVwbG9hZFVybBIdCgpvYm'
    'plY3Rfa2V5GAIgASgJUglvYmplY3RLZXkSIQoMZG93bmxvYWRfdXJsGAMgASgJUgtkb3dubG9h'
    'ZFVybBIdCgpleHBpcmVzX2F0GAQgASgDUglleHBpcmVzQXQ=');

@$core.Deprecated('Use uploadFileReqDescriptor instead')
const UploadFileReq$json = {
  '1': 'UploadFileReq',
  '2': [
    {'1': 'file_name', '3': 1, '4': 1, '5': 9, '10': 'fileName'},
    {'1': 'file_size', '3': 2, '4': 1, '5': 4, '10': 'fileSize'},
    {'1': 'mime_type', '3': 3, '4': 1, '5': 9, '10': 'mimeType'},
    {'1': 'message_type', '3': 4, '4': 1, '5': 13, '10': 'messageType'},
    {'1': 'data', '3': 5, '4': 1, '5': 12, '10': 'data'},
    {'1': 'file_path', '3': 6, '4': 1, '5': 9, '10': 'filePath'},
    {'1': 'max_retries', '3': 7, '4': 1, '5': 5, '10': 'maxRetries'},
    {'1': 'duration_ms', '3': 8, '4': 1, '5': 4, '10': 'durationMs'},
    {'1': 'width', '3': 9, '4': 1, '5': 13, '10': 'width'},
    {'1': 'height', '3': 10, '4': 1, '5': 13, '10': 'height'},
  ],
};

/// Descriptor for `UploadFileReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uploadFileReqDescriptor = $convert.base64Decode(
    'Cg1VcGxvYWRGaWxlUmVxEhsKCWZpbGVfbmFtZRgBIAEoCVIIZmlsZU5hbWUSGwoJZmlsZV9zaX'
    'plGAIgASgEUghmaWxlU2l6ZRIbCgltaW1lX3R5cGUYAyABKAlSCG1pbWVUeXBlEiEKDG1lc3Nh'
    'Z2VfdHlwZRgEIAEoDVILbWVzc2FnZVR5cGUSEgoEZGF0YRgFIAEoDFIEZGF0YRIbCglmaWxlX3'
    'BhdGgYBiABKAlSCGZpbGVQYXRoEh8KC21heF9yZXRyaWVzGAcgASgFUgptYXhSZXRyaWVzEh8K'
    'C2R1cmF0aW9uX21zGAggASgEUgpkdXJhdGlvbk1zEhQKBXdpZHRoGAkgASgNUgV3aWR0aBIWCg'
    'ZoZWlnaHQYCiABKA1SBmhlaWdodA==');

@$core.Deprecated('Use uploadFileRespDescriptor instead')
const UploadFileResp$json = {
  '1': 'UploadFileResp',
  '2': [
    {'1': 'object_key', '3': 1, '4': 1, '5': 9, '10': 'objectKey'},
    {'1': 'url', '3': 2, '4': 1, '5': 9, '10': 'url'},
    {'1': 'thumb_url', '3': 3, '4': 1, '5': 9, '10': 'thumbUrl'},
    {'1': 'width', '3': 4, '4': 1, '5': 13, '10': 'width'},
    {'1': 'height', '3': 5, '4': 1, '5': 13, '10': 'height'},
    {'1': 'size', '3': 6, '4': 1, '5': 4, '10': 'size'},
    {'1': 'format', '3': 7, '4': 1, '5': 9, '10': 'format'},
    {'1': 'image_content', '3': 8, '4': 1, '5': 12, '10': 'imageContent'},
    {'1': 'file_content', '3': 9, '4': 1, '5': 12, '10': 'fileContent'},
    {'1': 'voice_content', '3': 10, '4': 1, '5': 12, '10': 'voiceContent'},
  ],
};

/// Descriptor for `UploadFileResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uploadFileRespDescriptor = $convert.base64Decode(
    'Cg5VcGxvYWRGaWxlUmVzcBIdCgpvYmplY3Rfa2V5GAEgASgJUglvYmplY3RLZXkSEAoDdXJsGA'
    'IgASgJUgN1cmwSGwoJdGh1bWJfdXJsGAMgASgJUgh0aHVtYlVybBIUCgV3aWR0aBgEIAEoDVIF'
    'd2lkdGgSFgoGaGVpZ2h0GAUgASgNUgZoZWlnaHQSEgoEc2l6ZRgGIAEoBFIEc2l6ZRIWCgZmb3'
    'JtYXQYByABKAlSBmZvcm1hdBIjCg1pbWFnZV9jb250ZW50GAggASgMUgxpbWFnZUNvbnRlbnQS'
    'IQoMZmlsZV9jb250ZW50GAkgASgMUgtmaWxlQ29udGVudBIjCg12b2ljZV9jb250ZW50GAogAS'
    'gMUgx2b2ljZUNvbnRlbnQ=');
