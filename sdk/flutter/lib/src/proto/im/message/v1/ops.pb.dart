// This is a generated file - do not edit.
//
// Generated from im/message/v1/ops.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'message.pbenum.dart' as $0;
import 'ops.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'ops.pbenum.dart';

/// 会话必须先创建（见 conversation.md），不存在返回 CODE_CONV_NOT_FOUND。
/// 幂等键：(cid, sender, client_msg_id)，重复请求返回原 seq 和 msg_id。
class SendMsgReq extends $pb.GeneratedMessage {
  factory SendMsgReq({
    $core.String? cid,
    $0.MsgType? type,
    $core.List<$core.int>? content,
    $core.String? clientMsgId,
  }) {
    final result = SendMsgReq._();
    if (cid != null) result.cid = cid;
    if (type != null) result.type = type;
    if (content != null) result.content = content;
    if (clientMsgId != null) result.clientMsgId = clientMsgId;
    return result;
  }

  SendMsgReq._();

  factory SendMsgReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendMsgReq()..mergeFromBuffer(data, registry);
  factory SendMsgReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendMsgReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SendMsgReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: SendMsgReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aE<$0.MsgType>(2, _omitFieldNames ? '' : 'type',
        enumValues: $0.MsgType.values)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'content', $pb.PbFieldType.OY)
    ..aOS(4, _omitFieldNames ? '' : 'clientMsgId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendMsgReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendMsgReq copyWith(void Function(SendMsgReq) updates) =>
      super.copyWith((message) => updates(message as SendMsgReq)) as SendMsgReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SendMsgReq() / SendMsgReq.new instead')
  static SendMsgReq create() => SendMsgReq._();
  static $pb.GeneratedMessage $_createMessage() => SendMsgReq._();
  @$core.override
  SendMsgReq createEmptyInstance() => SendMsgReq._();
  @$core.pragma('dart2js:noInline')
  static SendMsgReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SendMsgReq>(SendMsgReq.$_createMessage);
  static SendMsgReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $0.MsgType get type => $_getN(1);
  @$pb.TagNumber(2)
  set type($0.MsgType value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get content => $_getN(2);
  @$pb.TagNumber(3)
  set content($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasContent() => $_has(2);
  @$pb.TagNumber(3)
  void clearContent() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get clientMsgId => $_getSZ(3);
  @$pb.TagNumber(4)
  set clientMsgId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasClientMsgId() => $_has(3);
  @$pb.TagNumber(4)
  void clearClientMsgId() => $_clearField(4);
}

class SendMsgResp extends $pb.GeneratedMessage {
  factory SendMsgResp({
    $core.String? cid,
    $fixnum.Int64? seq,
    $fixnum.Int64? msgId,
    $fixnum.Int64? createdAt,
    $core.String? clientMsgId,
  }) {
    final result = SendMsgResp._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    if (msgId != null) result.msgId = msgId;
    if (createdAt != null) result.createdAt = createdAt;
    if (clientMsgId != null) result.clientMsgId = clientMsgId;
    return result;
  }

  SendMsgResp._();

  factory SendMsgResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendMsgResp()..mergeFromBuffer(data, registry);
  factory SendMsgResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendMsgResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SendMsgResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: SendMsgResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'msgId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(4, _omitFieldNames ? '' : 'createdAt')
    ..aOS(5, _omitFieldNames ? '' : 'clientMsgId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendMsgResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendMsgResp copyWith(void Function(SendMsgResp) updates) =>
      super.copyWith((message) => updates(message as SendMsgResp))
          as SendMsgResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SendMsgResp() / SendMsgResp.new instead')
  static SendMsgResp create() => SendMsgResp._();
  static $pb.GeneratedMessage $_createMessage() => SendMsgResp._();
  @$core.override
  SendMsgResp createEmptyInstance() => SendMsgResp._();
  @$core.pragma('dart2js:noInline')
  static SendMsgResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SendMsgResp>(
          SendMsgResp.$_createMessage);
  static SendMsgResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get msgId => $_getI64(2);
  @$pb.TagNumber(3)
  set msgId($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMsgId() => $_has(2);
  @$pb.TagNumber(3)
  void clearMsgId() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get createdAt => $_getI64(3);
  @$pb.TagNumber(4)
  set createdAt($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasCreatedAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearCreatedAt() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get clientMsgId => $_getSZ(4);
  @$pb.TagNumber(5)
  set clientMsgId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasClientMsgId() => $_has(4);
  @$pb.TagNumber(5)
  void clearClientMsgId() => $_clearField(5);
}

class SendWithAttachmentReq extends $pb.GeneratedMessage {
  factory SendWithAttachmentReq({
    $core.String? cid,
    $core.int? messageType,
    $core.String? filePath,
    $core.List<$core.int>? data,
    $core.String? fileName,
    $core.String? mimeType,
    $fixnum.Int64? durationMs,
    $core.int? width,
    $core.int? height,
    $core.String? clientMsgId,
    $core.int? maxRetries,
  }) {
    final result = SendWithAttachmentReq._();
    if (cid != null) result.cid = cid;
    if (messageType != null) result.messageType = messageType;
    if (filePath != null) result.filePath = filePath;
    if (data != null) result.data = data;
    if (fileName != null) result.fileName = fileName;
    if (mimeType != null) result.mimeType = mimeType;
    if (durationMs != null) result.durationMs = durationMs;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (clientMsgId != null) result.clientMsgId = clientMsgId;
    if (maxRetries != null) result.maxRetries = maxRetries;
    return result;
  }

  SendWithAttachmentReq._();

  factory SendWithAttachmentReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendWithAttachmentReq()..mergeFromBuffer(data, registry);
  factory SendWithAttachmentReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SendWithAttachmentReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SendWithAttachmentReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: SendWithAttachmentReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..aI(2, _omitFieldNames ? '' : 'messageType',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(3, _omitFieldNames ? '' : 'filePath')
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..aOS(5, _omitFieldNames ? '' : 'fileName')
    ..aOS(6, _omitFieldNames ? '' : 'mimeType')
    ..a<$fixnum.Int64>(
        7, _omitFieldNames ? '' : 'durationMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(8, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(9, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..aOS(10, _omitFieldNames ? '' : 'clientMsgId')
    ..aI(11, _omitFieldNames ? '' : 'maxRetries')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendWithAttachmentReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SendWithAttachmentReq copyWith(
          void Function(SendWithAttachmentReq) updates) =>
      super.copyWith((message) => updates(message as SendWithAttachmentReq))
          as SendWithAttachmentReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SendWithAttachmentReq() / SendWithAttachmentReq.new instead')
  static SendWithAttachmentReq create() => SendWithAttachmentReq._();
  static $pb.GeneratedMessage $_createMessage() => SendWithAttachmentReq._();
  @$core.override
  SendWithAttachmentReq createEmptyInstance() => SendWithAttachmentReq._();
  @$core.pragma('dart2js:noInline')
  static SendWithAttachmentReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SendWithAttachmentReq>(
          SendWithAttachmentReq.$_createMessage);
  static SendWithAttachmentReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get messageType => $_getIZ(1);
  @$pb.TagNumber(2)
  set messageType($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMessageType() => $_has(1);
  @$pb.TagNumber(2)
  void clearMessageType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get filePath => $_getSZ(2);
  @$pb.TagNumber(3)
  set filePath($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasFilePath() => $_has(2);
  @$pb.TagNumber(3)
  void clearFilePath() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get data => $_getN(3);
  @$pb.TagNumber(4)
  set data($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasData() => $_has(3);
  @$pb.TagNumber(4)
  void clearData() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get fileName => $_getSZ(4);
  @$pb.TagNumber(5)
  set fileName($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasFileName() => $_has(4);
  @$pb.TagNumber(5)
  void clearFileName() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get mimeType => $_getSZ(5);
  @$pb.TagNumber(6)
  set mimeType($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasMimeType() => $_has(5);
  @$pb.TagNumber(6)
  void clearMimeType() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get durationMs => $_getI64(6);
  @$pb.TagNumber(7)
  set durationMs($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasDurationMs() => $_has(6);
  @$pb.TagNumber(7)
  void clearDurationMs() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get width => $_getIZ(7);
  @$pb.TagNumber(8)
  set width($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasWidth() => $_has(7);
  @$pb.TagNumber(8)
  void clearWidth() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get height => $_getIZ(8);
  @$pb.TagNumber(9)
  set height($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasHeight() => $_has(8);
  @$pb.TagNumber(9)
  void clearHeight() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get clientMsgId => $_getSZ(9);
  @$pb.TagNumber(10)
  set clientMsgId($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasClientMsgId() => $_has(9);
  @$pb.TagNumber(10)
  void clearClientMsgId() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get maxRetries => $_getIZ(10);
  @$pb.TagNumber(11)
  set maxRetries($core.int value) => $_setSignedInt32(10, value);
  @$pb.TagNumber(11)
  $core.bool hasMaxRetries() => $_has(10);
  @$pb.TagNumber(11)
  void clearMaxRetries() => $_clearField(11);
}

/// 只能编辑自己发的消息，且在编辑时限内；产生事件 message.edited。
class EditMsgReq extends $pb.GeneratedMessage {
  factory EditMsgReq({
    $core.String? cid,
    $fixnum.Int64? seq,
    $core.List<$core.int>? content,
  }) {
    final result = EditMsgReq._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    if (content != null) result.content = content;
    return result;
  }

  EditMsgReq._();

  factory EditMsgReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EditMsgReq()..mergeFromBuffer(data, registry);
  factory EditMsgReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EditMsgReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EditMsgReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: EditMsgReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'content', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EditMsgReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EditMsgReq copyWith(void Function(EditMsgReq) updates) =>
      super.copyWith((message) => updates(message as EditMsgReq)) as EditMsgReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EditMsgReq() / EditMsgReq.new instead')
  static EditMsgReq create() => EditMsgReq._();
  static $pb.GeneratedMessage $_createMessage() => EditMsgReq._();
  @$core.override
  EditMsgReq createEmptyInstance() => EditMsgReq._();
  @$core.pragma('dart2js:noInline')
  static EditMsgReq getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EditMsgReq>(EditMsgReq.$_createMessage);
  static EditMsgReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get content => $_getN(2);
  @$pb.TagNumber(3)
  set content($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasContent() => $_has(2);
  @$pb.TagNumber(3)
  void clearContent() => $_clearField(3);
}

class EditMsgResp extends $pb.GeneratedMessage {
  factory EditMsgResp({
    $core.String? cid,
    $fixnum.Int64? seq,
    $core.int? version,
    $fixnum.Int64? editedAt,
  }) {
    final result = EditMsgResp._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    if (version != null) result.version = version;
    if (editedAt != null) result.editedAt = editedAt;
    return result;
  }

  EditMsgResp._();

  factory EditMsgResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EditMsgResp()..mergeFromBuffer(data, registry);
  factory EditMsgResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EditMsgResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EditMsgResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: EditMsgResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(3, _omitFieldNames ? '' : 'version', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(4, _omitFieldNames ? '' : 'editedAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EditMsgResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EditMsgResp copyWith(void Function(EditMsgResp) updates) =>
      super.copyWith((message) => updates(message as EditMsgResp))
          as EditMsgResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use EditMsgResp() / EditMsgResp.new instead')
  static EditMsgResp create() => EditMsgResp._();
  static $pb.GeneratedMessage $_createMessage() => EditMsgResp._();
  @$core.override
  EditMsgResp createEmptyInstance() => EditMsgResp._();
  @$core.pragma('dart2js:noInline')
  static EditMsgResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<EditMsgResp>(
          EditMsgResp.$_createMessage);
  static EditMsgResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get version => $_getIZ(2);
  @$pb.TagNumber(3)
  set version($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get editedAt => $_getI64(3);
  @$pb.TagNumber(4)
  set editedAt($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasEditedAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearEditedAt() => $_clearField(4);
}

/// 本人在时限内；群主和群管理员可不限时撤回成员消息；admin 不受限制。
class RecallMsgReq extends $pb.GeneratedMessage {
  factory RecallMsgReq({
    $core.String? cid,
    $fixnum.Int64? seq,
  }) {
    final result = RecallMsgReq._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    return result;
  }

  RecallMsgReq._();

  factory RecallMsgReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecallMsgReq()..mergeFromBuffer(data, registry);
  factory RecallMsgReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecallMsgReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecallMsgReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: RecallMsgReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecallMsgReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecallMsgReq copyWith(void Function(RecallMsgReq) updates) =>
      super.copyWith((message) => updates(message as RecallMsgReq))
          as RecallMsgReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RecallMsgReq() / RecallMsgReq.new instead')
  static RecallMsgReq create() => RecallMsgReq._();
  static $pb.GeneratedMessage $_createMessage() => RecallMsgReq._();
  @$core.override
  RecallMsgReq createEmptyInstance() => RecallMsgReq._();
  @$core.pragma('dart2js:noInline')
  static RecallMsgReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RecallMsgReq>(
          RecallMsgReq.$_createMessage);
  static RecallMsgReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);
}

class RecallMsgResp extends $pb.GeneratedMessage {
  factory RecallMsgResp({
    $core.String? cid,
    $fixnum.Int64? seq,
  }) {
    final result = RecallMsgResp._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    return result;
  }

  RecallMsgResp._();

  factory RecallMsgResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecallMsgResp()..mergeFromBuffer(data, registry);
  factory RecallMsgResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RecallMsgResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RecallMsgResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: RecallMsgResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecallMsgResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RecallMsgResp copyWith(void Function(RecallMsgResp) updates) =>
      super.copyWith((message) => updates(message as RecallMsgResp))
          as RecallMsgResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RecallMsgResp() / RecallMsgResp.new instead')
  static RecallMsgResp create() => RecallMsgResp._();
  static $pb.GeneratedMessage $_createMessage() => RecallMsgResp._();
  @$core.override
  RecallMsgResp createEmptyInstance() => RecallMsgResp._();
  @$core.pragma('dart2js:noInline')
  static RecallMsgResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<RecallMsgResp>(
          RecallMsgResp.$_createMessage);
  static RecallMsgResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);
}

class DeleteMsgReq extends $pb.GeneratedMessage {
  factory DeleteMsgReq({
    $core.String? cid,
    $core.Iterable<$fixnum.Int64>? seq,
    DeleteScope? scope,
  }) {
    final result = DeleteMsgReq._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq.addAll(seq);
    if (scope != null) result.scope = scope;
    return result;
  }

  DeleteMsgReq._();

  factory DeleteMsgReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteMsgReq()..mergeFromBuffer(data, registry);
  factory DeleteMsgReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteMsgReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteMsgReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: DeleteMsgReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..p<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.KU6)
    ..aE<DeleteScope>(3, _omitFieldNames ? '' : 'scope',
        enumValues: DeleteScope.values)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteMsgReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteMsgReq copyWith(void Function(DeleteMsgReq) updates) =>
      super.copyWith((message) => updates(message as DeleteMsgReq))
          as DeleteMsgReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DeleteMsgReq() / DeleteMsgReq.new instead')
  static DeleteMsgReq create() => DeleteMsgReq._();
  static $pb.GeneratedMessage $_createMessage() => DeleteMsgReq._();
  @$core.override
  DeleteMsgReq createEmptyInstance() => DeleteMsgReq._();
  @$core.pragma('dart2js:noInline')
  static DeleteMsgReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DeleteMsgReq>(
          DeleteMsgReq.$_createMessage);
  static DeleteMsgReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$fixnum.Int64> get seq => $_getList(1);

  @$pb.TagNumber(3)
  DeleteScope get scope => $_getN(2);
  @$pb.TagNumber(3)
  set scope(DeleteScope value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasScope() => $_has(2);
  @$pb.TagNumber(3)
  void clearScope() => $_clearField(3);
}

class DeleteMsgResp extends $pb.GeneratedMessage {
  factory DeleteMsgResp({
    $core.String? cid,
    $core.Iterable<$fixnum.Int64>? seq,
  }) {
    final result = DeleteMsgResp._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq.addAll(seq);
    return result;
  }

  DeleteMsgResp._();

  factory DeleteMsgResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteMsgResp()..mergeFromBuffer(data, registry);
  factory DeleteMsgResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      DeleteMsgResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'DeleteMsgResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: DeleteMsgResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..p<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.KU6)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteMsgResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  DeleteMsgResp copyWith(void Function(DeleteMsgResp) updates) =>
      super.copyWith((message) => updates(message as DeleteMsgResp))
          as DeleteMsgResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use DeleteMsgResp() / DeleteMsgResp.new instead')
  static DeleteMsgResp create() => DeleteMsgResp._();
  static $pb.GeneratedMessage $_createMessage() => DeleteMsgResp._();
  @$core.override
  DeleteMsgResp createEmptyInstance() => DeleteMsgResp._();
  @$core.pragma('dart2js:noInline')
  static DeleteMsgResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<DeleteMsgResp>(
          DeleteMsgResp.$_createMessage);
  static DeleteMsgResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $pb.PbList<$fixnum.Int64> get seq => $_getList(1);
}

/// 清空自己在该会话的聊天记录（clear_seq），历史对本人不可见。
class ClearHistoryReq extends $pb.GeneratedMessage {
  factory ClearHistoryReq({
    $core.String? cid,
  }) {
    final result = ClearHistoryReq._();
    if (cid != null) result.cid = cid;
    return result;
  }

  ClearHistoryReq._();

  factory ClearHistoryReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearHistoryReq()..mergeFromBuffer(data, registry);
  factory ClearHistoryReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearHistoryReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearHistoryReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: ClearHistoryReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearHistoryReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearHistoryReq copyWith(void Function(ClearHistoryReq) updates) =>
      super.copyWith((message) => updates(message as ClearHistoryReq))
          as ClearHistoryReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ClearHistoryReq() / ClearHistoryReq.new instead')
  static ClearHistoryReq create() => ClearHistoryReq._();
  static $pb.GeneratedMessage $_createMessage() => ClearHistoryReq._();
  @$core.override
  ClearHistoryReq createEmptyInstance() => ClearHistoryReq._();
  @$core.pragma('dart2js:noInline')
  static ClearHistoryReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ClearHistoryReq>(
          ClearHistoryReq.$_createMessage);
  static ClearHistoryReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);
}

class ClearHistoryResp extends $pb.GeneratedMessage {
  factory ClearHistoryResp({
    $core.String? cid,
    $fixnum.Int64? clearSeq,
  }) {
    final result = ClearHistoryResp._();
    if (cid != null) result.cid = cid;
    if (clearSeq != null) result.clearSeq = clearSeq;
    return result;
  }

  ClearHistoryResp._();

  factory ClearHistoryResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearHistoryResp()..mergeFromBuffer(data, registry);
  factory ClearHistoryResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ClearHistoryResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ClearHistoryResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: ClearHistoryResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'clearSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearHistoryResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ClearHistoryResp copyWith(void Function(ClearHistoryResp) updates) =>
      super.copyWith((message) => updates(message as ClearHistoryResp))
          as ClearHistoryResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ClearHistoryResp() / ClearHistoryResp.new instead')
  static ClearHistoryResp create() => ClearHistoryResp._();
  static $pb.GeneratedMessage $_createMessage() => ClearHistoryResp._();
  @$core.override
  ClearHistoryResp createEmptyInstance() => ClearHistoryResp._();
  @$core.pragma('dart2js:noInline')
  static ClearHistoryResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ClearHistoryResp>(
          ClearHistoryResp.$_createMessage);
  static ClearHistoryResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get clearSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set clearSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasClearSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearClearSeq() => $_clearField(2);
}

/// 上报已读 seq；服务端 1 秒内合并写入（事件 conversation.read、peer.read）。
class MarkReadReq extends $pb.GeneratedMessage {
  factory MarkReadReq({
    $core.String? cid,
    $fixnum.Int64? seq,
  }) {
    final result = MarkReadReq._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    return result;
  }

  MarkReadReq._();

  factory MarkReadReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MarkReadReq()..mergeFromBuffer(data, registry);
  factory MarkReadReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MarkReadReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MarkReadReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: MarkReadReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MarkReadReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MarkReadReq copyWith(void Function(MarkReadReq) updates) =>
      super.copyWith((message) => updates(message as MarkReadReq))
          as MarkReadReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MarkReadReq() / MarkReadReq.new instead')
  static MarkReadReq create() => MarkReadReq._();
  static $pb.GeneratedMessage $_createMessage() => MarkReadReq._();
  @$core.override
  MarkReadReq createEmptyInstance() => MarkReadReq._();
  @$core.pragma('dart2js:noInline')
  static MarkReadReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MarkReadReq>(
          MarkReadReq.$_createMessage);
  static MarkReadReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);
}

class MarkReadResp extends $pb.GeneratedMessage {
  factory MarkReadResp({
    $core.String? cid,
    $fixnum.Int64? readSeq,
  }) {
    final result = MarkReadResp._();
    if (cid != null) result.cid = cid;
    if (readSeq != null) result.readSeq = readSeq;
    return result;
  }

  MarkReadResp._();

  factory MarkReadResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MarkReadResp()..mergeFromBuffer(data, registry);
  factory MarkReadResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      MarkReadResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'MarkReadResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: MarkReadResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'readSeq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MarkReadResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  MarkReadResp copyWith(void Function(MarkReadResp) updates) =>
      super.copyWith((message) => updates(message as MarkReadResp))
          as MarkReadResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use MarkReadResp() / MarkReadResp.new instead')
  static MarkReadResp create() => MarkReadResp._();
  static $pb.GeneratedMessage $_createMessage() => MarkReadResp._();
  @$core.override
  MarkReadResp createEmptyInstance() => MarkReadResp._();
  @$core.pragma('dart2js:noInline')
  static MarkReadResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<MarkReadResp>(
          MarkReadResp.$_createMessage);
  static MarkReadResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get readSeq => $_getI64(1);
  @$pb.TagNumber(2)
  set readSeq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasReadSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearReadSeq() => $_clearField(2);
}

/// 群聊某条消息的已读情况。成员数超过 full_push_threshold 时只返回人数。
class GetReadReceiptReq extends $pb.GeneratedMessage {
  factory GetReadReceiptReq({
    $core.String? cid,
    $fixnum.Int64? seq,
  }) {
    final result = GetReadReceiptReq._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    return result;
  }

  GetReadReceiptReq._();

  factory GetReadReceiptReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetReadReceiptReq()..mergeFromBuffer(data, registry);
  factory GetReadReceiptReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetReadReceiptReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetReadReceiptReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: GetReadReceiptReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetReadReceiptReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetReadReceiptReq copyWith(void Function(GetReadReceiptReq) updates) =>
      super.copyWith((message) => updates(message as GetReadReceiptReq))
          as GetReadReceiptReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetReadReceiptReq() / GetReadReceiptReq.new instead')
  static GetReadReceiptReq create() => GetReadReceiptReq._();
  static $pb.GeneratedMessage $_createMessage() => GetReadReceiptReq._();
  @$core.override
  GetReadReceiptReq createEmptyInstance() => GetReadReceiptReq._();
  @$core.pragma('dart2js:noInline')
  static GetReadReceiptReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetReadReceiptReq>(
          GetReadReceiptReq.$_createMessage);
  static GetReadReceiptReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get cid => $_getSZ(0);
  @$pb.TagNumber(1)
  set cid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCid() => $_has(0);
  @$pb.TagNumber(1)
  void clearCid() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get seq => $_getI64(1);
  @$pb.TagNumber(2)
  set seq($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSeq() => $_has(1);
  @$pb.TagNumber(2)
  void clearSeq() => $_clearField(2);
}

class GetReadReceiptResp extends $pb.GeneratedMessage {
  factory GetReadReceiptResp({
    $core.int? readCount,
    $core.int? unreadCount,
    $core.Iterable<$core.String>? readUids,
  }) {
    final result = GetReadReceiptResp._();
    if (readCount != null) result.readCount = readCount;
    if (unreadCount != null) result.unreadCount = unreadCount;
    if (readUids != null) result.readUids.addAll(readUids);
    return result;
  }

  GetReadReceiptResp._();

  factory GetReadReceiptResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetReadReceiptResp()..mergeFromBuffer(data, registry);
  factory GetReadReceiptResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetReadReceiptResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetReadReceiptResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: GetReadReceiptResp.$_createMessage)
    ..aI(1, _omitFieldNames ? '' : 'readCount', fieldType: $pb.PbFieldType.OU3)
    ..aI(2, _omitFieldNames ? '' : 'unreadCount',
        fieldType: $pb.PbFieldType.OU3)
    ..pPS(3, _omitFieldNames ? '' : 'readUids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetReadReceiptResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetReadReceiptResp copyWith(void Function(GetReadReceiptResp) updates) =>
      super.copyWith((message) => updates(message as GetReadReceiptResp))
          as GetReadReceiptResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetReadReceiptResp() / GetReadReceiptResp.new instead')
  static GetReadReceiptResp create() => GetReadReceiptResp._();
  static $pb.GeneratedMessage $_createMessage() => GetReadReceiptResp._();
  @$core.override
  GetReadReceiptResp createEmptyInstance() => GetReadReceiptResp._();
  @$core.pragma('dart2js:noInline')
  static GetReadReceiptResp getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetReadReceiptResp>(
          GetReadReceiptResp.$_createMessage);
  static GetReadReceiptResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get readCount => $_getIZ(0);
  @$pb.TagNumber(1)
  set readCount($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasReadCount() => $_has(0);
  @$pb.TagNumber(1)
  void clearReadCount() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get unreadCount => $_getIZ(1);
  @$pb.TagNumber(2)
  set unreadCount($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUnreadCount() => $_has(1);
  @$pb.TagNumber(2)
  void clearUnreadCount() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get readUids => $_getList(2);
}

/// ========== 本地全文搜索（SDK 内部，不经过服务端） ==========
class SearchLocalReq extends $pb.GeneratedMessage {
  factory SearchLocalReq({
    $core.String? keyword,
    $core.String? cid,
    $core.String? senderUid,
    $0.MsgType? msgType,
    $fixnum.Int64? before,
    $fixnum.Int64? after,
    $core.int? limit,
  }) {
    final result = SearchLocalReq._();
    if (keyword != null) result.keyword = keyword;
    if (cid != null) result.cid = cid;
    if (senderUid != null) result.senderUid = senderUid;
    if (msgType != null) result.msgType = msgType;
    if (before != null) result.before = before;
    if (after != null) result.after = after;
    if (limit != null) result.limit = limit;
    return result;
  }

  SearchLocalReq._();

  factory SearchLocalReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SearchLocalReq()..mergeFromBuffer(data, registry);
  factory SearchLocalReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SearchLocalReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SearchLocalReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: SearchLocalReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'keyword')
    ..aOS(2, _omitFieldNames ? '' : 'cid')
    ..aOS(3, _omitFieldNames ? '' : 'senderUid')
    ..aE<$0.MsgType>(4, _omitFieldNames ? '' : 'msgType',
        enumValues: $0.MsgType.values)
    ..aInt64(5, _omitFieldNames ? '' : 'before')
    ..aInt64(6, _omitFieldNames ? '' : 'after')
    ..aI(7, _omitFieldNames ? '' : 'limit', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SearchLocalReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SearchLocalReq copyWith(void Function(SearchLocalReq) updates) =>
      super.copyWith((message) => updates(message as SearchLocalReq))
          as SearchLocalReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SearchLocalReq() / SearchLocalReq.new instead')
  static SearchLocalReq create() => SearchLocalReq._();
  static $pb.GeneratedMessage $_createMessage() => SearchLocalReq._();
  @$core.override
  SearchLocalReq createEmptyInstance() => SearchLocalReq._();
  @$core.pragma('dart2js:noInline')
  static SearchLocalReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SearchLocalReq>(
          SearchLocalReq.$_createMessage);
  static SearchLocalReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get keyword => $_getSZ(0);
  @$pb.TagNumber(1)
  set keyword($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKeyword() => $_has(0);
  @$pb.TagNumber(1)
  void clearKeyword() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get cid => $_getSZ(1);
  @$pb.TagNumber(2)
  set cid($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCid() => $_has(1);
  @$pb.TagNumber(2)
  void clearCid() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get senderUid => $_getSZ(2);
  @$pb.TagNumber(3)
  set senderUid($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSenderUid() => $_has(2);
  @$pb.TagNumber(3)
  void clearSenderUid() => $_clearField(3);

  @$pb.TagNumber(4)
  $0.MsgType get msgType => $_getN(3);
  @$pb.TagNumber(4)
  set msgType($0.MsgType value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasMsgType() => $_has(3);
  @$pb.TagNumber(4)
  void clearMsgType() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get before => $_getI64(4);
  @$pb.TagNumber(5)
  set before($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasBefore() => $_has(4);
  @$pb.TagNumber(5)
  void clearBefore() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get after => $_getI64(5);
  @$pb.TagNumber(6)
  set after($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAfter() => $_has(5);
  @$pb.TagNumber(6)
  void clearAfter() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get limit => $_getIZ(6);
  @$pb.TagNumber(7)
  set limit($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasLimit() => $_has(6);
  @$pb.TagNumber(7)
  void clearLimit() => $_clearField(7);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
