// This is a generated file - do not edit.
//
// Generated from im/internal/v1/gateway.proto.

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

import '../../channel/v1/channel.pbjson.dart' as $2;
import '../../event/v1/event.pbjson.dart' as $0;
import '../../message/v1/message.pbjson.dart' as $1;
import '../../user/v1/user.pbjson.dart' as $3;

@$core.Deprecated('Use uplinkFrameDescriptor instead')
const UplinkFrame$json = {
  '1': 'UplinkFrame',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'device_id', '3': 2, '4': 1, '5': 9, '10': 'deviceId'},
    {'1': 'conn_id', '3': 3, '4': 1, '5': 9, '10': 'connId'},
    {'1': 'cmd', '3': 4, '4': 1, '5': 13, '10': 'cmd'},
    {'1': 'req_id', '3': 5, '4': 1, '5': 4, '10': 'reqId'},
    {'1': 'body', '3': 6, '4': 1, '5': 12, '10': 'body'},
    {'1': 'trace_id', '3': 7, '4': 1, '5': 9, '10': 'traceId'},
    {'1': 'role', '3': 8, '4': 1, '5': 9, '10': 'role'},
  ],
};

/// Descriptor for `UplinkFrame`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List uplinkFrameDescriptor = $convert.base64Decode(
    'CgtVcGxpbmtGcmFtZRIQCgN1aWQYASABKAlSA3VpZBIbCglkZXZpY2VfaWQYAiABKAlSCGRldm'
    'ljZUlkEhcKB2Nvbm5faWQYAyABKAlSBmNvbm5JZBIQCgNjbWQYBCABKA1SA2NtZBIVCgZyZXFf'
    'aWQYBSABKARSBXJlcUlkEhIKBGJvZHkYBiABKAxSBGJvZHkSGQoIdHJhY2VfaWQYByABKAlSB3'
    'RyYWNlSWQSEgoEcm9sZRgIIAEoCVIEcm9sZQ==');

@$core.Deprecated('Use downlinkFrameDescriptor instead')
const DownlinkFrame$json = {
  '1': 'DownlinkFrame',
  '2': [
    {'1': 'conn_id', '3': 1, '4': 1, '5': 9, '10': 'connId'},
    {'1': 'cmd', '3': 2, '4': 1, '5': 13, '10': 'cmd'},
    {'1': 'req_id', '3': 3, '4': 1, '5': 4, '10': 'reqId'},
    {'1': 'code', '3': 4, '4': 1, '5': 5, '10': 'code'},
    {'1': 'msg', '3': 5, '4': 1, '5': 9, '10': 'msg'},
    {'1': 'body', '3': 6, '4': 1, '5': 12, '10': 'body'},
  ],
};

/// Descriptor for `DownlinkFrame`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List downlinkFrameDescriptor = $convert.base64Decode(
    'Cg1Eb3dubGlua0ZyYW1lEhcKB2Nvbm5faWQYASABKAlSBmNvbm5JZBIQCgNjbWQYAiABKA1SA2'
    'NtZBIVCgZyZXFfaWQYAyABKARSBXJlcUlkEhIKBGNvZGUYBCABKAVSBGNvZGUSEAoDbXNnGAUg'
    'ASgJUgNtc2cSEgoEYm9keRgGIAEoDFIEYm9keQ==');

@$core.Deprecated('Use pushTargetDescriptor instead')
const PushTarget$json = {
  '1': 'PushTarget',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'device_id', '3': 2, '4': 1, '5': 9, '10': 'deviceId'},
  ],
};

/// Descriptor for `PushTarget`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pushTargetDescriptor = $convert.base64Decode(
    'CgpQdXNoVGFyZ2V0EhAKA3VpZBgBIAEoCVIDdWlkEhsKCWRldmljZV9pZBgCIAEoCVIIZGV2aW'
    'NlSWQ=');

@$core.Deprecated('Use pushReqDescriptor instead')
const PushReq$json = {
  '1': 'PushReq',
  '2': [
    {
      '1': 'targets',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.im.internal.v1.PushTarget',
      '10': 'targets'
    },
    {
      '1': 'events',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.EventPush',
      '10': 'events'
    },
  ],
};

/// Descriptor for `PushReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pushReqDescriptor = $convert.base64Decode(
    'CgdQdXNoUmVxEjQKB3RhcmdldHMYASADKAsyGi5pbS5pbnRlcm5hbC52MS5QdXNoVGFyZ2V0Ug'
    'd0YXJnZXRzEi4KBmV2ZW50cxgCIAEoCzIWLmltLmV2ZW50LnYxLkV2ZW50UHVzaFIGZXZlbnRz');

@$core.Deprecated('Use pushRespDescriptor instead')
const PushResp$json = {
  '1': 'PushResp',
  '2': [
    {'1': 'delivered', '3': 1, '4': 1, '5': 13, '10': 'delivered'},
  ],
};

/// Descriptor for `PushResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pushRespDescriptor = $convert
    .base64Decode('CghQdXNoUmVzcBIcCglkZWxpdmVyZWQYASABKA1SCWRlbGl2ZXJlZA==');

@$core.Deprecated('Use kickReqDescriptor instead')
const KickReq$json = {
  '1': 'KickReq',
  '2': [
    {'1': 'uid', '3': 1, '4': 1, '5': 9, '10': 'uid'},
    {'1': 'device_class', '3': 2, '4': 1, '5': 9, '10': 'deviceClass'},
    {'1': 'reason', '3': 3, '4': 1, '5': 13, '10': 'reason'},
    {'1': 'device_id', '3': 4, '4': 1, '5': 9, '10': 'deviceId'},
  ],
};

/// Descriptor for `KickReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List kickReqDescriptor = $convert.base64Decode(
    'CgdLaWNrUmVxEhAKA3VpZBgBIAEoCVIDdWlkEiEKDGRldmljZV9jbGFzcxgCIAEoCVILZGV2aW'
    'NlQ2xhc3MSFgoGcmVhc29uGAMgASgNUgZyZWFzb24SGwoJZGV2aWNlX2lkGAQgASgJUghkZXZp'
    'Y2VJZA==');

@$core.Deprecated('Use kickRespDescriptor instead')
const KickResp$json = {
  '1': 'KickResp',
  '2': [
    {'1': 'kicked', '3': 1, '4': 1, '5': 13, '10': 'kicked'},
  ],
};

/// Descriptor for `KickResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List kickRespDescriptor =
    $convert.base64Decode('CghLaWNrUmVzcBIWCgZraWNrZWQYASABKA1SBmtpY2tlZA==');

@$core.Deprecated('Use broadcastReqDescriptor instead')
const BroadcastReq$json = {
  '1': 'BroadcastReq',
  '2': [
    {
      '1': 'events',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.im.event.v1.EventPush',
      '10': 'events'
    },
    {'1': 'device_class', '3': 2, '4': 1, '5': 9, '10': 'deviceClass'},
  ],
};

/// Descriptor for `BroadcastReq`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List broadcastReqDescriptor = $convert.base64Decode(
    'CgxCcm9hZGNhc3RSZXESLgoGZXZlbnRzGAEgASgLMhYuaW0uZXZlbnQudjEuRXZlbnRQdXNoUg'
    'ZldmVudHMSIQoMZGV2aWNlX2NsYXNzGAIgASgJUgtkZXZpY2VDbGFzcw==');

@$core.Deprecated('Use broadcastRespDescriptor instead')
const BroadcastResp$json = {
  '1': 'BroadcastResp',
  '2': [
    {'1': 'delivered', '3': 1, '4': 1, '5': 13, '10': 'delivered'},
  ],
};

/// Descriptor for `BroadcastResp`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List broadcastRespDescriptor = $convert.base64Decode(
    'Cg1Ccm9hZGNhc3RSZXNwEhwKCWRlbGl2ZXJlZBgBIAEoDVIJZGVsaXZlcmVk');

@$core.Deprecated('Use emptyDescriptor instead')
const Empty$json = {
  '1': 'Empty',
};

/// Descriptor for `Empty`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List emptyDescriptor =
    $convert.base64Decode('CgVFbXB0eQ==');

const $core.Map<$core.String, $core.dynamic> GatewayServiceBase$json = {
  '1': 'Gateway',
  '2': [
    {
      '1': 'Uplink',
      '2': '.im.internal.v1.UplinkFrame',
      '3': '.im.internal.v1.DownlinkFrame',
      '5': true,
      '6': true
    },
    {
      '1': 'Push',
      '2': '.im.internal.v1.PushReq',
      '3': '.im.internal.v1.PushResp'
    },
    {
      '1': 'Kick',
      '2': '.im.internal.v1.KickReq',
      '3': '.im.internal.v1.KickResp'
    },
    {
      '1': 'Broadcast',
      '2': '.im.internal.v1.BroadcastReq',
      '3': '.im.internal.v1.BroadcastResp'
    },
  ],
};

@$core.Deprecated('Use gatewayServiceDescriptor instead')
const $core.Map<$core.String, $core.Map<$core.String, $core.dynamic>>
    GatewayServiceBase$messageJson = {
  '.im.internal.v1.UplinkFrame': UplinkFrame$json,
  '.im.internal.v1.DownlinkFrame': DownlinkFrame$json,
  '.im.internal.v1.PushReq': PushReq$json,
  '.im.internal.v1.PushTarget': PushTarget$json,
  '.im.event.v1.EventPush': $0.EventPush$json,
  '.im.event.v1.Event': $0.Event$json,
  '.im.message.v1.Message': $1.Message$json,
  '.im.event.v1.MessageEdited': $0.MessageEdited$json,
  '.im.event.v1.MessageRecalled': $0.MessageRecalled$json,
  '.im.event.v1.MessageDeleted': $0.MessageDeleted$json,
  '.im.channel.v1.GroupInfo': $2.GroupInfo$json,
  '.im.event.v1.ChannelUpdated': $0.ChannelUpdated$json,
  '.im.event.v1.OwnerTransferred': $0.OwnerTransferred$json,
  '.im.event.v1.ChannelDismissed': $0.ChannelDismissed$json,
  '.im.event.v1.MembersAdded': $0.MembersAdded$json,
  '.im.channel.v1.GroupMember': $2.GroupMember$json,
  '.im.event.v1.MembersRemoved': $0.MembersRemoved$json,
  '.im.event.v1.MemberUpdated': $0.MemberUpdated$json,
  '.im.event.v1.ConversationRead': $0.ConversationRead$json,
  '.im.event.v1.ConversationSettings': $0.ConversationSettings$json,
  '.im.event.v1.ConversationCleared': $0.ConversationCleared$json,
  '.im.event.v1.ConversationLeft': $0.ConversationLeft$json,
  '.im.event.v1.MessageHidden': $0.MessageHidden$json,
  '.im.user.v1.User': $3.User$json,
  '.im.event.v1.PeerRead': $0.PeerRead$json,
  '.im.event.v1.ChannelNotify': $0.ChannelNotify$json,
  '.im.event.v1.CustomSignal': $0.CustomSignal$json,
  '.im.internal.v1.PushResp': PushResp$json,
  '.im.internal.v1.KickReq': KickReq$json,
  '.im.internal.v1.KickResp': KickResp$json,
  '.im.internal.v1.BroadcastReq': BroadcastReq$json,
  '.im.internal.v1.BroadcastResp': BroadcastResp$json,
};

/// Descriptor for `Gateway`. Decode as a `google.protobuf.ServiceDescriptorProto`.
final $typed_data.Uint8List gatewayServiceDescriptor = $convert.base64Decode(
    'CgdHYXRld2F5EkgKBlVwbGluaxIbLmltLmludGVybmFsLnYxLlVwbGlua0ZyYW1lGh0uaW0uaW'
    '50ZXJuYWwudjEuRG93bmxpbmtGcmFtZSgBMAESOQoEUHVzaBIXLmltLmludGVybmFsLnYxLlB1'
    'c2hSZXEaGC5pbS5pbnRlcm5hbC52MS5QdXNoUmVzcBI5CgRLaWNrEhcuaW0uaW50ZXJuYWwudj'
    'EuS2lja1JlcRoYLmltLmludGVybmFsLnYxLktpY2tSZXNwEkgKCUJyb2FkY2FzdBIcLmltLmlu'
    'dGVybmFsLnYxLkJyb2FkY2FzdFJlcRodLmltLmludGVybmFsLnYxLkJyb2FkY2FzdFJlc3A=');
