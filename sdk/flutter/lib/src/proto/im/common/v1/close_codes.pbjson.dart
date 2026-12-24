// This is a generated file - do not edit.
//
// Generated from im/common/v1/close_codes.proto.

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

@$core.Deprecated('Use closeCodeDescriptor instead')
const CloseCode$json = {
  '1': 'CloseCode',
  '2': [
    {'1': 'CLOSE_CODE_UNSPECIFIED', '2': 0},
    {'1': 'CLOSE_NORMAL', '2': 1000},
    {'1': 'CLOSE_GOING_AWAY', '2': 1001},
    {'1': 'CLOSE_ABNORMAL', '2': 1006},
    {'1': 'CLOSE_TOKEN_EXPIRED', '2': 4001},
    {'1': 'CLOSE_KICKED', '2': 4002},
    {'1': 'CLOSE_BANNED', '2': 4003},
    {'1': 'CLOSE_SDK_TOO_OLD', '2': 4004},
    {'1': 'CLOSE_REPLACED', '2': 4005},
    {'1': 'CLOSE_AUTH_TIMEOUT', '2': 4006},
    {'1': 'CLOSE_PROTOCOL_ERROR', '2': 4007},
    {'1': 'CLOSE_OVERLOADED', '2': 4010},
    {'1': 'CLOSE_MIGRATING', '2': 4011},
  ],
};

/// Descriptor for `CloseCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List closeCodeDescriptor = $convert.base64Decode(
    'CglDbG9zZUNvZGUSGgoWQ0xPU0VfQ09ERV9VTlNQRUNJRklFRBAAEhEKDENMT1NFX05PUk1BTB'
    'DoBxIVChBDTE9TRV9HT0lOR19BV0FZEOkHEhMKDkNMT1NFX0FCTk9STUFMEO4HEhgKE0NMT1NF'
    'X1RPS0VOX0VYUElSRUQQoR8SEQoMQ0xPU0VfS0lDS0VEEKIfEhEKDENMT1NFX0JBTk5FRBCjHx'
    'IWChFDTE9TRV9TREtfVE9PX09MRBCkHxITCg5DTE9TRV9SRVBMQUNFRBClHxIXChJDTE9TRV9B'
    'VVRIX1RJTUVPVVQQph8SGQoUQ0xPU0VfUFJPVE9DT0xfRVJST1IQpx8SFQoQQ0xPU0VfT1ZFUk'
    'xPQURFRBCqHxIUCg9DTE9TRV9NSUdSQVRJTkcQqx8=');
