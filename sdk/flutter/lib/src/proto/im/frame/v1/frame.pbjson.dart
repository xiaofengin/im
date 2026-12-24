// This is a generated file - do not edit.
//
// Generated from im/frame/v1/frame.proto.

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

@$core.Deprecated('Use frameFlagDescriptor instead')
const FrameFlag$json = {
  '1': 'FrameFlag',
  '2': [
    {'1': 'FRAME_FLAG_UNSPECIFIED', '2': 0},
    {'1': 'FLAG_GZIP', '2': 1},
    {'1': 'FLAG_RESPONSE', '2': 2},
  ],
};

/// Descriptor for `FrameFlag`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List frameFlagDescriptor = $convert.base64Decode(
    'CglGcmFtZUZsYWcSGgoWRlJBTUVfRkxBR19VTlNQRUNJRklFRBAAEg0KCUZMQUdfR1pJUBABEh'
    'EKDUZMQUdfUkVTUE9OU0UQAg==');

@$core.Deprecated('Use cmdDescriptor instead')
const Cmd$json = {
  '1': 'Cmd',
  '2': [
    {'1': 'CMD_UNSPECIFIED', '2': 0},
    {'1': 'CMD_AUTH', '2': 100},
    {'1': 'CMD_PING', '2': 101},
    {'1': 'CMD_KICK', '2': 103},
    {'1': 'CMD_LOGOUT', '2': 104},
    {'1': 'CMD_REFRESH_TOKEN', '2': 105},
    {'1': 'CMD_SEND_MSG', '2': 200},
    {'1': 'CMD_EDIT_MSG', '2': 201},
    {'1': 'CMD_RECALL_MSG', '2': 202},
    {'1': 'CMD_DELETE_MSG', '2': 203},
    {'1': 'CMD_CLEAR_HISTORY', '2': 204},
    {'1': 'CMD_MARK_READ', '2': 205},
    {'1': 'CMD_SYNC_USER_EVENTS', '2': 300},
    {'1': 'CMD_SYNC_CHANNEL_EVENTS', '2': 301},
    {'1': 'CMD_SYNC_CONVERSATIONS', '2': 302},
    {'1': 'CMD_GET_CONVERSATION', '2': 303},
    {'1': 'CMD_GET_MESSAGES', '2': 304},
    {'1': 'CMD_GET_READ_RECEIPT', '2': 305},
    {'1': 'CMD_EVENT_PUSH', '2': 400},
    {'1': 'CMD_SET_CONV_SETTINGS', '2': 500},
    {'1': 'CMD_CREATE_CONVERSATION', '2': 501},
    {'1': 'CMD_CREATE_GROUP', '2': 510},
    {'1': 'CMD_UPDATE_GROUP', '2': 511},
    {'1': 'CMD_DISMISS_GROUP', '2': 512},
    {'1': 'CMD_TRANSFER_GROUP', '2': 513},
    {'1': 'CMD_ADD_MEMBERS', '2': 514},
    {'1': 'CMD_REMOVE_MEMBERS', '2': 515},
    {'1': 'CMD_QUIT_GROUP', '2': 516},
    {'1': 'CMD_SET_MEMBER_ROLE', '2': 517},
    {'1': 'CMD_MUTE_MEMBER', '2': 518},
    {'1': 'CMD_MUTE_ALL', '2': 519},
    {'1': 'CMD_GET_GROUP', '2': 520},
    {'1': 'CMD_GET_MEMBERS', '2': 521},
    {'1': 'CMD_GET_USERS', '2': 700},
    {'1': 'CMD_UPDATE_PROFILE', '2': 701},
    {'1': 'CMD_GET_SETTINGS', '2': 702},
    {'1': 'CMD_UPDATE_SETTINGS', '2': 703},
    {'1': 'CMD_SET_PUSH_TOKEN', '2': 704},
    {'1': 'CMD_GET_UPLOAD_URL', '2': 705},
    {'1': 'CMD_ADMIN_DISABLE_USER', '2': 800},
    {'1': 'CMD_ADMIN_ENABLE_USER', '2': 801},
    {'1': 'CMD_ADMIN_KICK_USER', '2': 802},
    {'1': 'CMD_ADMIN_SEND_NOTICE', '2': 803},
    {'1': 'CMD_CUSTOM_SIGNAL', '2': 900},
  ],
};

/// Descriptor for `Cmd`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List cmdDescriptor = $convert.base64Decode(
    'CgNDbWQSEwoPQ01EX1VOU1BFQ0lGSUVEEAASDAoIQ01EX0FVVEgQZBIMCghDTURfUElORxBlEg'
    'wKCENNRF9LSUNLEGcSDgoKQ01EX0xPR09VVBBoEhUKEUNNRF9SRUZSRVNIX1RPS0VOEGkSEQoM'
    'Q01EX1NFTkRfTVNHEMgBEhEKDENNRF9FRElUX01TRxDJARITCg5DTURfUkVDQUxMX01TRxDKAR'
    'ITCg5DTURfREVMRVRFX01TRxDLARIWChFDTURfQ0xFQVJfSElTVE9SWRDMARISCg1DTURfTUFS'
    'S19SRUFEEM0BEhkKFENNRF9TWU5DX1VTRVJfRVZFTlRTEKwCEhwKF0NNRF9TWU5DX0NIQU5ORU'
    'xfRVZFTlRTEK0CEhsKFkNNRF9TWU5DX0NPTlZFUlNBVElPTlMQrgISGQoUQ01EX0dFVF9DT05W'
    'RVJTQVRJT04QrwISFQoQQ01EX0dFVF9NRVNTQUdFUxCwAhIZChRDTURfR0VUX1JFQURfUkVDRU'
    'lQVBCxAhITCg5DTURfRVZFTlRfUFVTSBCQAxIaChVDTURfU0VUX0NPTlZfU0VUVElOR1MQ9AMS'
    'HAoXQ01EX0NSRUFURV9DT05WRVJTQVRJT04Q9QMSFQoQQ01EX0NSRUFURV9HUk9VUBD+AxIVCh'
    'BDTURfVVBEQVRFX0dST1VQEP8DEhYKEUNNRF9ESVNNSVNTX0dST1VQEIAEEhcKEkNNRF9UUkFO'
    'U0ZFUl9HUk9VUBCBBBIUCg9DTURfQUREX01FTUJFUlMQggQSFwoSQ01EX1JFTU9WRV9NRU1CRV'
    'JTEIMEEhMKDkNNRF9RVUlUX0dST1VQEIQEEhgKE0NNRF9TRVRfTUVNQkVSX1JPTEUQhQQSFAoP'
    'Q01EX01VVEVfTUVNQkVSEIYEEhEKDENNRF9NVVRFX0FMTBCHBBISCg1DTURfR0VUX0dST1VQEI'
    'gEEhQKD0NNRF9HRVRfTUVNQkVSUxCJBBISCg1DTURfR0VUX1VTRVJTELwFEhcKEkNNRF9VUERB'
    'VEVfUFJPRklMRRC9BRIVChBDTURfR0VUX1NFVFRJTkdTEL4FEhgKE0NNRF9VUERBVEVfU0VUVE'
    'lOR1MQvwUSFwoSQ01EX1NFVF9QVVNIX1RPS0VOEMAFEhcKEkNNRF9HRVRfVVBMT0FEX1VSTBDB'
    'BRIbChZDTURfQURNSU5fRElTQUJMRV9VU0VSEKAGEhoKFUNNRF9BRE1JTl9FTkFCTEVfVVNFUh'
    'ChBhIYChNDTURfQURNSU5fS0lDS19VU0VSEKIGEhoKFUNNRF9BRE1JTl9TRU5EX05PVElDRRCj'
    'BhIWChFDTURfQ1VTVE9NX1NJR05BTBCEBw==');

@$core.Deprecated('Use frameDescriptor instead')
const Frame$json = {
  '1': 'Frame',
  '2': [
    {'1': 'cmd', '3': 1, '4': 1, '5': 13, '10': 'cmd'},
    {'1': 'req_id', '3': 2, '4': 1, '5': 4, '10': 'reqId'},
    {'1': 'flags', '3': 3, '4': 1, '5': 13, '10': 'flags'},
    {'1': 'code', '3': 4, '4': 1, '5': 5, '10': 'code'},
    {'1': 'msg', '3': 5, '4': 1, '5': 9, '10': 'msg'},
    {'1': 'body', '3': 6, '4': 1, '5': 12, '10': 'body'},
    {'1': 'trace_id', '3': 7, '4': 1, '5': 9, '10': 'traceId'},
  ],
};

/// Descriptor for `Frame`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List frameDescriptor = $convert.base64Decode(
    'CgVGcmFtZRIQCgNjbWQYASABKA1SA2NtZBIVCgZyZXFfaWQYAiABKARSBXJlcUlkEhQKBWZsYW'
    'dzGAMgASgNUgVmbGFncxISCgRjb2RlGAQgASgFUgRjb2RlEhAKA21zZxgFIAEoCVIDbXNnEhIK'
    'BGJvZHkYBiABKAxSBGJvZHkSGQoIdHJhY2VfaWQYByABKAlSB3RyYWNlSWQ=');
