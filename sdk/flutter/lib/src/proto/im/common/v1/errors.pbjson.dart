// This is a generated file - do not edit.
//
// Generated from im/common/v1/errors.proto.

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

@$core.Deprecated('Use codeDescriptor instead')
const Code$json = {
  '1': 'Code',
  '2': [
    {'1': 'CODE_UNSPECIFIED', '2': 0},
    {'1': 'CODE_INTERNAL_ERROR', '2': 10001},
    {'1': 'CODE_INVALID_PARAM', '2': 10002},
    {'1': 'CODE_RATE_LIMITED', '2': 10003},
    {'1': 'CODE_TIMEOUT', '2': 10004},
    {'1': 'CODE_UNSUPPORTED_CMD', '2': 10005},
    {'1': 'CODE_BUSY', '2': 10006},
    {'1': 'CODE_TOKEN_INVALID', '2': 11001},
    {'1': 'CODE_TOKEN_EXPIRED', '2': 11002},
    {'1': 'CODE_ACCOUNT_DISABLED', '2': 11003},
    {'1': 'CODE_SDK_TOO_OLD', '2': 11004},
    {'1': 'CODE_UNAUTHENTICATED', '2': 11005},
    {'1': 'CODE_DEVICE_LIMIT', '2': 11006},
    {'1': 'CODE_MSG_NOT_FOUND', '2': 20001},
    {'1': 'CODE_MSG_INVALID', '2': 20002},
    {'1': 'CODE_RECALL_WINDOW_EXPIRED', '2': 20003},
    {'1': 'CODE_EDIT_WINDOW_EXPIRED', '2': 20004},
    {'1': 'CODE_MSG_FORBIDDEN', '2': 20005},
    {'1': 'CODE_MSG_TYPE_NOT_EDITABLE', '2': 20006},
    {'1': 'CODE_MSG_GONE', '2': 20007},
    {'1': 'CODE_CONV_NOT_FOUND', '2': 30001},
    {'1': 'CODE_NOT_MEMBER', '2': 30002},
    {'1': 'CODE_GROUP_DISMISSED', '2': 30003},
    {'1': 'CODE_GROUP_FULL', '2': 30004},
    {'1': 'CODE_YOU_ARE_MUTED', '2': 30005},
    {'1': 'CODE_GROUP_MUTED', '2': 30006},
    {'1': 'CODE_NO_ADMIN_ROLE', '2': 30007},
    {'1': 'CODE_ALREADY_MEMBER', '2': 30008},
    {'1': 'CODE_OWNER_CANNOT_QUIT', '2': 30009},
    {'1': 'CODE_CANNOT_SELF', '2': 30010},
    {'1': 'CODE_USER_NOT_FOUND', '2': 30011},
    {'1': 'CODE_CONTENT_VIOLATION', '2': 50001},
    {'1': 'CODE_ADMIN_REQUIRED', '2': 60001},
  ],
};

/// Descriptor for `Code`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List codeDescriptor = $convert.base64Decode(
    'CgRDb2RlEhQKEENPREVfVU5TUEVDSUZJRUQQABIYChNDT0RFX0lOVEVSTkFMX0VSUk9SEJFOEh'
    'cKEkNPREVfSU5WQUxJRF9QQVJBTRCSThIWChFDT0RFX1JBVEVfTElNSVRFRBCTThIRCgxDT0RF'
    'X1RJTUVPVVQQlE4SGQoUQ09ERV9VTlNVUFBPUlRFRF9DTUQQlU4SDgoJQ09ERV9CVVNZEJZOEh'
    'cKEkNPREVfVE9LRU5fSU5WQUxJRBD5VRIXChJDT0RFX1RPS0VOX0VYUElSRUQQ+lUSGgoVQ09E'
    'RV9BQ0NPVU5UX0RJU0FCTEVEEPtVEhUKEENPREVfU0RLX1RPT19PTEQQ/FUSGQoUQ09ERV9VTk'
    'FVVEhFTlRJQ0FURUQQ/VUSFgoRQ09ERV9ERVZJQ0VfTElNSVQQ/lUSGAoSQ09ERV9NU0dfTk9U'
    'X0ZPVU5EEKGcARIWChBDT0RFX01TR19JTlZBTElEEKKcARIgChpDT0RFX1JFQ0FMTF9XSU5ET1'
    'dfRVhQSVJFRBCjnAESHgoYQ09ERV9FRElUX1dJTkRPV19FWFBJUkVEEKScARIYChJDT0RFX01T'
    'R19GT1JCSURERU4QpZwBEiAKGkNPREVfTVNHX1RZUEVfTk9UX0VESVRBQkxFEKacARITCg1DT0'
    'RFX01TR19HT05FEKecARIZChNDT0RFX0NPTlZfTk9UX0ZPVU5EELHqARIVCg9DT0RFX05PVF9N'
    'RU1CRVIQsuoBEhoKFENPREVfR1JPVVBfRElTTUlTU0VEELPqARIVCg9DT0RFX0dST1VQX0ZVTE'
    'wQtOoBEhgKEkNPREVfWU9VX0FSRV9NVVRFRBC16gESFgoQQ09ERV9HUk9VUF9NVVRFRBC26gES'
    'GAoSQ09ERV9OT19BRE1JTl9ST0xFELfqARIZChNDT0RFX0FMUkVBRFlfTUVNQkVSELjqARIcCh'
    'ZDT0RFX09XTkVSX0NBTk5PVF9RVUlUELnqARIWChBDT0RFX0NBTk5PVF9TRUxGELrqARIZChND'
    'T0RFX1VTRVJfTk9UX0ZPVU5EELvqARIcChZDT0RFX0NPTlRFTlRfVklPTEFUSU9OENGGAxIZCh'
    'NDT0RFX0FETUlOX1JFUVVJUkVEEOHUAw==');
