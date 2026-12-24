// This is a generated file - do not edit.
//
// Generated from im/signal/v1/signal.proto.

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

@$core.Deprecated('Use customSignalReqDescriptor instead')
const CustomSignalReq$json = {
  '1': 'CustomSignalReq',
  '2': [
    {'1': 'target_uid', '3': 1, '4': 1, '5': 9, '10': 'targetUid'},
    {'1': 'cid', '3': 2, '4': 1, '5': 9, '10': 'cid'},
    {'1': 'payload', '3': 3, '4': 1, '5': 12, '10': 'payload'},
  ],
};

/// Descriptor for `CustomSignalReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List customSignalReqDescriptor = $convert.base64Decode(
    'Cg9DdXN0b21TaWduYWxSZXESHQoKdGFyZ2V0X3VpZBgBIAEoCVIJdGFyZ2V0VWlkEhAKA2NpZB'
    'gCIAEoCVIDY2lkEhgKB3BheWxvYWQYAyABKAxSB3BheWxvYWQ=');

@$core.Deprecated('Use customSignalRespDescriptor instead')
const CustomSignalResp$json = {
  '1': 'CustomSignalResp',
};

/// Descriptor for `CustomSignalResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List customSignalRespDescriptor =
    $convert.base64Decode('ChBDdXN0b21TaWduYWxSZXNw');
