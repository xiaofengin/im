// This is a generated file - do not edit.
//
// Generated from im/frame/v1/auth.proto.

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

@$core.Deprecated('Use authReqDescriptor instead')
const AuthReq$json = {
  '1': 'AuthReq',
  '2': [
    {'1': 'token', '3': 1, '4': 1, '5': 9, '10': 'token'},
    {'1': 'device_id', '3': 2, '4': 1, '5': 9, '10': 'deviceId'},
    {
      '1': 'platform',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.im.common.v1.Platform',
      '10': 'platform'
    },
    {'1': 'device_name', '3': 4, '4': 1, '5': 9, '10': 'deviceName'},
    {'1': 'app_version', '3': 5, '4': 1, '5': 9, '10': 'appVersion'},
    {'1': 'sdk_version', '3': 6, '4': 1, '5': 9, '10': 'sdkVersion'},
    {'1': 'proto_version', '3': 7, '4': 1, '5': 13, '10': 'protoVersion'},
  ],
};

/// Descriptor for `AuthReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List authReqDescriptor = $convert.base64Decode(
    'CgdBdXRoUmVxEhQKBXRva2VuGAEgASgJUgV0b2tlbhIbCglkZXZpY2VfaWQYAiABKAlSCGRldm'
    'ljZUlkEjIKCHBsYXRmb3JtGAMgASgOMhYuaW0uY29tbW9uLnYxLlBsYXRmb3JtUghwbGF0Zm9y'
    'bRIfCgtkZXZpY2VfbmFtZRgEIAEoCVIKZGV2aWNlTmFtZRIfCgthcHBfdmVyc2lvbhgFIAEoCV'
    'IKYXBwVmVyc2lvbhIfCgtzZGtfdmVyc2lvbhgGIAEoCVIKc2RrVmVyc2lvbhIjCg1wcm90b192'
    'ZXJzaW9uGAcgASgNUgxwcm90b1ZlcnNpb24=');

@$core.Deprecated('Use authRespDescriptor instead')
const AuthResp$json = {
  '1': 'AuthResp',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'server_time', '3': 2, '4': 1, '5': 3, '10': 'serverTime'},
    {'1': 'heartbeat_sec', '3': 3, '4': 1, '5': 13, '10': 'heartbeatSec'},
    {'1': 'user_seq', '3': 4, '4': 1, '5': 4, '10': 'userSeq'},
    {
      '1': 'config',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.im.frame.v1.ClientConfig',
      '10': 'config'
    },
  ],
};

/// Descriptor for `AuthResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List authRespDescriptor = $convert.base64Decode(
    'CghBdXRoUmVzcBIQCgN1aWQYASABKAlSA3VpZBIfCgtzZXJ2ZXJfdGltZRgCIAEoA1IKc2Vydm'
    'VyVGltZRIjCg1oZWFydGJlYXRfc2VjGAMgASgNUgxoZWFydGJlYXRTZWMSGQoIdXNlcl9zZXEY'
    'BCABKARSB3VzZXJTZXESMQoGY29uZmlnGAUgASgLMhkuaW0uZnJhbWUudjEuQ2xpZW50Q29uZm'
    'lnUgZjb25maWc=');

@$core.Deprecated('Use clientConfigDescriptor instead')
const ClientConfig$json = {
  '1': 'ClientConfig',
  '2': [
    {
      '1': 'recall_window_sec',
      '3': 1,
      '4': 1,
      '5': 13,
      '10': 'recallWindowSec'
    },
    {'1': 'edit_window_sec', '3': 2, '4': 1, '5': 13, '10': 'editWindowSec'},
    {'1': 'text_max_len', '3': 3, '4': 1, '5': 13, '10': 'textMaxLen'},
    {
      '1': 'group_full_push_threshold',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'groupFullPushThreshold'
    },
  ],
};

/// Descriptor for `ClientConfig`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clientConfigDescriptor = $convert.base64Decode(
    'CgxDbGllbnRDb25maWcSKgoRcmVjYWxsX3dpbmRvd19zZWMYASABKA1SD3JlY2FsbFdpbmRvd1'
    'NlYxImCg9lZGl0X3dpbmRvd19zZWMYAiABKA1SDWVkaXRXaW5kb3dTZWMSIAoMdGV4dF9tYXhf'
    'bGVuGAMgASgNUgp0ZXh0TWF4TGVuEjkKGWdyb3VwX2Z1bGxfcHVzaF90aHJlc2hvbGQYBCABKA'
    '1SFmdyb3VwRnVsbFB1c2hUaHJlc2hvbGQ=');

@$core.Deprecated('Use kickNotifyDescriptor instead')
const KickNotify$json = {
  '1': 'KickNotify',
  '2': [
    {'1': 'reason', '3': 1, '4': 1, '5': 13, '10': 'reason'},
    {
      '1': 'by_platform',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.im.common.v1.Platform',
      '10': 'byPlatform'
    },
    {'1': 'by_device_name', '3': 3, '4': 1, '5': 9, '10': 'byDeviceName'},
    {'1': 'at', '3': 4, '4': 1, '5': 3, '10': 'at'},
  ],
};

/// Descriptor for `KickNotify`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List kickNotifyDescriptor = $convert.base64Decode(
    'CgpLaWNrTm90aWZ5EhYKBnJlYXNvbhgBIAEoDVIGcmVhc29uEjcKC2J5X3BsYXRmb3JtGAIgAS'
    'gOMhYuaW0uY29tbW9uLnYxLlBsYXRmb3JtUgpieVBsYXRmb3JtEiQKDmJ5X2RldmljZV9uYW1l'
    'GAMgASgJUgxieURldmljZU5hbWUSDgoCYXQYBCABKANSAmF0');

@$core.Deprecated('Use pingReqDescriptor instead')
const PingReq$json = {
  '1': 'PingReq',
  '2': [
    {
      '1': 'background',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'background',
      '17': true
    },
  ],
  '8': [
    {'1': '_background'},
  ],
};

/// Descriptor for `PingReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pingReqDescriptor = $convert.base64Decode(
    'CgdQaW5nUmVxEiMKCmJhY2tncm91bmQYASABKAhIAFIKYmFja2dyb3VuZIgBAUINCgtfYmFja2'
    'dyb3VuZA==');

@$core.Deprecated('Use logoutReqDescriptor instead')
const LogoutReq$json = {
  '1': 'LogoutReq',
};

/// Descriptor for `LogoutReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List logoutReqDescriptor =
    $convert.base64Decode('CglMb2dvdXRSZXE=');

@$core.Deprecated('Use refreshTokenReqDescriptor instead')
const RefreshTokenReq$json = {
  '1': 'RefreshTokenReq',
  '2': [
    {'1': 'token', '3': 1, '4': 1, '5': 9, '10': 'token'},
  ],
};

/// Descriptor for `RefreshTokenReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List refreshTokenReqDescriptor = $convert
    .base64Decode('Cg9SZWZyZXNoVG9rZW5SZXESFAoFdG9rZW4YASABKAlSBXRva2Vu');

@$core.Deprecated('Use refreshTokenRespDescriptor instead')
const RefreshTokenResp$json = {
  '1': 'RefreshTokenResp',
  '2': [
    {'1': 'expires_at', '3': 1, '4': 1, '5': 4, '10': 'expiresAt'},
  ],
};

/// Descriptor for `RefreshTokenResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List refreshTokenRespDescriptor = $convert.base64Decode(
    'ChBSZWZyZXNoVG9rZW5SZXNwEh0KCmV4cGlyZXNfYXQYASABKARSCWV4cGlyZXNBdA==');
