// This is a generated file - do not edit.
//
// Generated from im/message/v1/message.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'message.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'message.pbenum.dart';

/// 消息（见 protocol.md §8.2）。
class Message extends $pb.GeneratedMessage {
  factory Message({
    $core.String? cid,
    $fixnum.Int64? seq,
    $fixnum.Int64? msgId,
    $core.String? clientMsgId,
    $core.String? senderUid,
    MsgType? type,
    $core.List<$core.int>? content,
    MsgStatus? status,
    $core.int? version,
    $fixnum.Int64? editedAt,
    $fixnum.Int64? msgIndex,
    $fixnum.Int64? createdAt,
  }) {
    final result = Message._();
    if (cid != null) result.cid = cid;
    if (seq != null) result.seq = seq;
    if (msgId != null) result.msgId = msgId;
    if (clientMsgId != null) result.clientMsgId = clientMsgId;
    if (senderUid != null) result.senderUid = senderUid;
    if (type != null) result.type = type;
    if (content != null) result.content = content;
    if (status != null) result.status = status;
    if (version != null) result.version = version;
    if (editedAt != null) result.editedAt = editedAt;
    if (msgIndex != null) result.msgIndex = msgIndex;
    if (createdAt != null) result.createdAt = createdAt;
    return result;
  }

  Message._();

  factory Message.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Message()..mergeFromBuffer(data, registry);
  factory Message.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Message()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Message',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: Message.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'cid')
    ..a<$fixnum.Int64>(2, _omitFieldNames ? '' : 'seq', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'msgId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'clientMsgId')
    ..aOS(5, _omitFieldNames ? '' : 'senderUid')
    ..aE<MsgType>(6, _omitFieldNames ? '' : 'type', enumValues: MsgType.values)
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'content', $pb.PbFieldType.OY)
    ..aE<MsgStatus>(8, _omitFieldNames ? '' : 'status',
        enumValues: MsgStatus.values)
    ..aI(9, _omitFieldNames ? '' : 'version', fieldType: $pb.PbFieldType.OU3)
    ..aInt64(10, _omitFieldNames ? '' : 'editedAt')
    ..a<$fixnum.Int64>(
        11, _omitFieldNames ? '' : 'msgIndex', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aInt64(12, _omitFieldNames ? '' : 'createdAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Message clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Message copyWith(void Function(Message) updates) =>
      super.copyWith((message) => updates(message as Message)) as Message;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Message() / Message.new instead')
  static Message create() => Message._();
  static $pb.GeneratedMessage $_createMessage() => Message._();
  @$core.override
  Message createEmptyInstance() => Message._();
  @$core.pragma('dart2js:noInline')
  static Message getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Message>(Message.$_createMessage);
  static Message? _defaultInstance;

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
  $core.String get clientMsgId => $_getSZ(3);
  @$pb.TagNumber(4)
  set clientMsgId($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasClientMsgId() => $_has(3);
  @$pb.TagNumber(4)
  void clearClientMsgId() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get senderUid => $_getSZ(4);
  @$pb.TagNumber(5)
  set senderUid($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasSenderUid() => $_has(4);
  @$pb.TagNumber(5)
  void clearSenderUid() => $_clearField(5);

  @$pb.TagNumber(6)
  MsgType get type => $_getN(5);
  @$pb.TagNumber(6)
  set type(MsgType value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasType() => $_has(5);
  @$pb.TagNumber(6)
  void clearType() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get content => $_getN(6);
  @$pb.TagNumber(7)
  set content($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasContent() => $_has(6);
  @$pb.TagNumber(7)
  void clearContent() => $_clearField(7);

  @$pb.TagNumber(8)
  MsgStatus get status => $_getN(7);
  @$pb.TagNumber(8)
  set status(MsgStatus value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasStatus() => $_has(7);
  @$pb.TagNumber(8)
  void clearStatus() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get version => $_getIZ(8);
  @$pb.TagNumber(9)
  set version($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasVersion() => $_has(8);
  @$pb.TagNumber(9)
  void clearVersion() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get editedAt => $_getI64(9);
  @$pb.TagNumber(10)
  set editedAt($fixnum.Int64 value) => $_setInt64(9, value);
  @$pb.TagNumber(10)
  $core.bool hasEditedAt() => $_has(9);
  @$pb.TagNumber(10)
  void clearEditedAt() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get msgIndex => $_getI64(10);
  @$pb.TagNumber(11)
  set msgIndex($fixnum.Int64 value) => $_setInt64(10, value);
  @$pb.TagNumber(11)
  $core.bool hasMsgIndex() => $_has(10);
  @$pb.TagNumber(11)
  void clearMsgIndex() => $_clearField(11);

  @$pb.TagNumber(12)
  $fixnum.Int64 get createdAt => $_getI64(11);
  @$pb.TagNumber(12)
  set createdAt($fixnum.Int64 value) => $_setInt64(11, value);
  @$pb.TagNumber(12)
  $core.bool hasCreatedAt() => $_has(11);
  @$pb.TagNumber(12)
  void clearCreatedAt() => $_clearField(12);
}

class TextContent extends $pb.GeneratedMessage {
  factory TextContent({
    $core.String? text,
    $core.List<$core.int>? extra,
  }) {
    final result = TextContent._();
    if (text != null) result.text = text;
    if (extra != null) result.extra = extra;
    return result;
  }

  TextContent._();

  factory TextContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TextContent()..mergeFromBuffer(data, registry);
  factory TextContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TextContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TextContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: TextContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'text')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TextContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TextContent copyWith(void Function(TextContent) updates) =>
      super.copyWith((message) => updates(message as TextContent))
          as TextContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TextContent() / TextContent.new instead')
  static TextContent create() => TextContent._();
  static $pb.GeneratedMessage $_createMessage() => TextContent._();
  @$core.override
  TextContent createEmptyInstance() => TextContent._();
  @$core.pragma('dart2js:noInline')
  static TextContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TextContent>(
          TextContent.$_createMessage);
  static TextContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get text => $_getSZ(0);
  @$pb.TagNumber(1)
  set text($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasText() => $_has(0);
  @$pb.TagNumber(1)
  void clearText() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get extra => $_getN(1);
  @$pb.TagNumber(2)
  set extra($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasExtra() => $_has(1);
  @$pb.TagNumber(2)
  void clearExtra() => $_clearField(2);
}

class ImageContent extends $pb.GeneratedMessage {
  factory ImageContent({
    $core.String? url,
    $core.String? thumbUrl,
    $core.int? width,
    $core.int? height,
    $fixnum.Int64? size,
    $core.String? format,
    $core.List<$core.int>? extra,
  }) {
    final result = ImageContent._();
    if (url != null) result.url = url;
    if (thumbUrl != null) result.thumbUrl = thumbUrl;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (size != null) result.size = size;
    if (format != null) result.format = format;
    if (extra != null) result.extra = extra;
    return result;
  }

  ImageContent._();

  factory ImageContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImageContent()..mergeFromBuffer(data, registry);
  factory ImageContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ImageContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ImageContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: ImageContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..aOS(2, _omitFieldNames ? '' : 'thumbUrl')
    ..aI(3, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(5, _omitFieldNames ? '' : 'size', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(6, _omitFieldNames ? '' : 'format')
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImageContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ImageContent copyWith(void Function(ImageContent) updates) =>
      super.copyWith((message) => updates(message as ImageContent))
          as ImageContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ImageContent() / ImageContent.new instead')
  static ImageContent create() => ImageContent._();
  static $pb.GeneratedMessage $_createMessage() => ImageContent._();
  @$core.override
  ImageContent createEmptyInstance() => ImageContent._();
  @$core.pragma('dart2js:noInline')
  static ImageContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ImageContent>(
          ImageContent.$_createMessage);
  static ImageContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get thumbUrl => $_getSZ(1);
  @$pb.TagNumber(2)
  set thumbUrl($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasThumbUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearThumbUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get width => $_getIZ(2);
  @$pb.TagNumber(3)
  set width($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasWidth() => $_has(2);
  @$pb.TagNumber(3)
  void clearWidth() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get height => $_getIZ(3);
  @$pb.TagNumber(4)
  set height($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasHeight() => $_has(3);
  @$pb.TagNumber(4)
  void clearHeight() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get size => $_getI64(4);
  @$pb.TagNumber(5)
  set size($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasSize() => $_has(4);
  @$pb.TagNumber(5)
  void clearSize() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get format => $_getSZ(5);
  @$pb.TagNumber(6)
  set format($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasFormat() => $_has(5);
  @$pb.TagNumber(6)
  void clearFormat() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get extra => $_getN(6);
  @$pb.TagNumber(7)
  set extra($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasExtra() => $_has(6);
  @$pb.TagNumber(7)
  void clearExtra() => $_clearField(7);
}

class VoiceContent extends $pb.GeneratedMessage {
  factory VoiceContent({
    $core.String? url,
    $core.int? durationMs,
    $fixnum.Int64? size,
    $core.String? format,
    $core.List<$core.int>? extra,
  }) {
    final result = VoiceContent._();
    if (url != null) result.url = url;
    if (durationMs != null) result.durationMs = durationMs;
    if (size != null) result.size = size;
    if (format != null) result.format = format;
    if (extra != null) result.extra = extra;
    return result;
  }

  VoiceContent._();

  factory VoiceContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      VoiceContent()..mergeFromBuffer(data, registry);
  factory VoiceContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      VoiceContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'VoiceContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: VoiceContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..aI(2, _omitFieldNames ? '' : 'durationMs', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'size', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'format')
    ..a<$core.List<$core.int>>(
        5, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VoiceContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VoiceContent copyWith(void Function(VoiceContent) updates) =>
      super.copyWith((message) => updates(message as VoiceContent))
          as VoiceContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use VoiceContent() / VoiceContent.new instead')
  static VoiceContent create() => VoiceContent._();
  static $pb.GeneratedMessage $_createMessage() => VoiceContent._();
  @$core.override
  VoiceContent createEmptyInstance() => VoiceContent._();
  @$core.pragma('dart2js:noInline')
  static VoiceContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<VoiceContent>(
          VoiceContent.$_createMessage);
  static VoiceContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get durationMs => $_getIZ(1);
  @$pb.TagNumber(2)
  set durationMs($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasDurationMs() => $_has(1);
  @$pb.TagNumber(2)
  void clearDurationMs() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get size => $_getI64(2);
  @$pb.TagNumber(3)
  set size($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSize() => $_has(2);
  @$pb.TagNumber(3)
  void clearSize() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get format => $_getSZ(3);
  @$pb.TagNumber(4)
  set format($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasFormat() => $_has(3);
  @$pb.TagNumber(4)
  void clearFormat() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.List<$core.int> get extra => $_getN(4);
  @$pb.TagNumber(5)
  set extra($core.List<$core.int> value) => $_setBytes(4, value);
  @$pb.TagNumber(5)
  $core.bool hasExtra() => $_has(4);
  @$pb.TagNumber(5)
  void clearExtra() => $_clearField(5);
}

class VideoContent extends $pb.GeneratedMessage {
  factory VideoContent({
    $core.String? url,
    $core.String? coverUrl,
    $core.int? durationMs,
    $core.int? width,
    $core.int? height,
    $fixnum.Int64? size,
    $core.List<$core.int>? extra,
  }) {
    final result = VideoContent._();
    if (url != null) result.url = url;
    if (coverUrl != null) result.coverUrl = coverUrl;
    if (durationMs != null) result.durationMs = durationMs;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (size != null) result.size = size;
    if (extra != null) result.extra = extra;
    return result;
  }

  VideoContent._();

  factory VideoContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      VideoContent()..mergeFromBuffer(data, registry);
  factory VideoContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      VideoContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'VideoContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: VideoContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..aOS(2, _omitFieldNames ? '' : 'coverUrl')
    ..aI(3, _omitFieldNames ? '' : 'durationMs', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(6, _omitFieldNames ? '' : 'size', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$core.List<$core.int>>(
        7, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VideoContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VideoContent copyWith(void Function(VideoContent) updates) =>
      super.copyWith((message) => updates(message as VideoContent))
          as VideoContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use VideoContent() / VideoContent.new instead')
  static VideoContent create() => VideoContent._();
  static $pb.GeneratedMessage $_createMessage() => VideoContent._();
  @$core.override
  VideoContent createEmptyInstance() => VideoContent._();
  @$core.pragma('dart2js:noInline')
  static VideoContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<VideoContent>(
          VideoContent.$_createMessage);
  static VideoContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get coverUrl => $_getSZ(1);
  @$pb.TagNumber(2)
  set coverUrl($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasCoverUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearCoverUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get durationMs => $_getIZ(2);
  @$pb.TagNumber(3)
  set durationMs($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDurationMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearDurationMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get width => $_getIZ(3);
  @$pb.TagNumber(4)
  set width($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasWidth() => $_has(3);
  @$pb.TagNumber(4)
  void clearWidth() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get height => $_getIZ(4);
  @$pb.TagNumber(5)
  set height($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasHeight() => $_has(4);
  @$pb.TagNumber(5)
  void clearHeight() => $_clearField(5);

  @$pb.TagNumber(6)
  $fixnum.Int64 get size => $_getI64(5);
  @$pb.TagNumber(6)
  set size($fixnum.Int64 value) => $_setInt64(5, value);
  @$pb.TagNumber(6)
  $core.bool hasSize() => $_has(5);
  @$pb.TagNumber(6)
  void clearSize() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.List<$core.int> get extra => $_getN(6);
  @$pb.TagNumber(7)
  set extra($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(7)
  $core.bool hasExtra() => $_has(6);
  @$pb.TagNumber(7)
  void clearExtra() => $_clearField(7);
}

class FileContent extends $pb.GeneratedMessage {
  factory FileContent({
    $core.String? url,
    $core.String? name,
    $fixnum.Int64? size,
    $core.String? mime,
    $core.List<$core.int>? extra,
  }) {
    final result = FileContent._();
    if (url != null) result.url = url;
    if (name != null) result.name = name;
    if (size != null) result.size = size;
    if (mime != null) result.mime = mime;
    if (extra != null) result.extra = extra;
    return result;
  }

  FileContent._();

  factory FileContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      FileContent()..mergeFromBuffer(data, registry);
  factory FileContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      FileContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FileContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: FileContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'url')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..a<$fixnum.Int64>(3, _omitFieldNames ? '' : 'size', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(4, _omitFieldNames ? '' : 'mime')
    ..a<$core.List<$core.int>>(
        5, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FileContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FileContent copyWith(void Function(FileContent) updates) =>
      super.copyWith((message) => updates(message as FileContent))
          as FileContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use FileContent() / FileContent.new instead')
  static FileContent create() => FileContent._();
  static $pb.GeneratedMessage $_createMessage() => FileContent._();
  @$core.override
  FileContent createEmptyInstance() => FileContent._();
  @$core.pragma('dart2js:noInline')
  static FileContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<FileContent>(
          FileContent.$_createMessage);
  static FileContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get url => $_getSZ(0);
  @$pb.TagNumber(1)
  set url($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get size => $_getI64(2);
  @$pb.TagNumber(3)
  set size($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSize() => $_has(2);
  @$pb.TagNumber(3)
  void clearSize() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get mime => $_getSZ(3);
  @$pb.TagNumber(4)
  set mime($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMime() => $_has(3);
  @$pb.TagNumber(4)
  void clearMime() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.List<$core.int> get extra => $_getN(4);
  @$pb.TagNumber(5)
  set extra($core.List<$core.int> value) => $_setBytes(4, value);
  @$pb.TagNumber(5)
  $core.bool hasExtra() => $_has(4);
  @$pb.TagNumber(5)
  void clearExtra() => $_clearField(5);
}

/// 命令消息：业务指令（如音视频信令），SDK 只透传。
class CommandContent extends $pb.GeneratedMessage {
  factory CommandContent({
    $core.String? text,
    $core.List<$core.int>? data,
    $core.List<$core.int>? extra,
  }) {
    final result = CommandContent._();
    if (text != null) result.text = text;
    if (data != null) result.data = data;
    if (extra != null) result.extra = extra;
    return result;
  }

  CommandContent._();

  factory CommandContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CommandContent()..mergeFromBuffer(data, registry);
  factory CommandContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CommandContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CommandContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: CommandContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'text')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CommandContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CommandContent copyWith(void Function(CommandContent) updates) =>
      super.copyWith((message) => updates(message as CommandContent))
          as CommandContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CommandContent() / CommandContent.new instead')
  static CommandContent create() => CommandContent._();
  static $pb.GeneratedMessage $_createMessage() => CommandContent._();
  @$core.override
  CommandContent createEmptyInstance() => CommandContent._();
  @$core.pragma('dart2js:noInline')
  static CommandContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CommandContent>(
          CommandContent.$_createMessage);
  static CommandContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get text => $_getSZ(0);
  @$pb.TagNumber(1)
  set text($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasText() => $_has(0);
  @$pb.TagNumber(1)
  void clearText() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get data => $_getN(1);
  @$pb.TagNumber(2)
  set data($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasData() => $_has(1);
  @$pb.TagNumber(2)
  void clearData() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get extra => $_getN(2);
  @$pb.TagNumber(3)
  set extra($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasExtra() => $_has(2);
  @$pb.TagNumber(3)
  void clearExtra() => $_clearField(3);
}

/// 自定义消息：业务自定义子类型，SDK 只透传。
class CustomContent extends $pb.GeneratedMessage {
  factory CustomContent({
    $core.String? customType,
    $core.List<$core.int>? data,
    $core.List<$core.int>? extra,
  }) {
    final result = CustomContent._();
    if (customType != null) result.customType = customType;
    if (data != null) result.data = data;
    if (extra != null) result.extra = extra;
    return result;
  }

  CustomContent._();

  factory CustomContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomContent()..mergeFromBuffer(data, registry);
  factory CustomContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      CustomContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'CustomContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: CustomContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'customType')
    ..a<$core.List<$core.int>>(
        2, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  CustomContent copyWith(void Function(CustomContent) updates) =>
      super.copyWith((message) => updates(message as CustomContent))
          as CustomContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use CustomContent() / CustomContent.new instead')
  static CustomContent create() => CustomContent._();
  static $pb.GeneratedMessage $_createMessage() => CustomContent._();
  @$core.override
  CustomContent createEmptyInstance() => CustomContent._();
  @$core.pragma('dart2js:noInline')
  static CustomContent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<CustomContent>(
          CustomContent.$_createMessage);
  static CustomContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get customType => $_getSZ(0);
  @$pb.TagNumber(1)
  set customType($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasCustomType() => $_has(0);
  @$pb.TagNumber(1)
  void clearCustomType() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.List<$core.int> get data => $_getN(1);
  @$pb.TagNumber(2)
  set data($core.List<$core.int> value) => $_setBytes(1, value);
  @$pb.TagNumber(2)
  $core.bool hasData() => $_has(1);
  @$pb.TagNumber(2)
  void clearData() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get extra => $_getN(2);
  @$pb.TagNumber(3)
  set extra($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasExtra() => $_has(2);
  @$pb.TagNumber(3)
  void clearExtra() => $_clearField(3);
}

/// 系统通知（只能由 admin 或 REST 发送）。
class SystemNoticeContent extends $pb.GeneratedMessage {
  factory SystemNoticeContent({
    $core.String? title,
    $core.String? text,
    $core.List<$core.int>? data,
    $core.List<$core.int>? extra,
  }) {
    final result = SystemNoticeContent._();
    if (title != null) result.title = title;
    if (text != null) result.text = text;
    if (data != null) result.data = data;
    if (extra != null) result.extra = extra;
    return result;
  }

  SystemNoticeContent._();

  factory SystemNoticeContent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SystemNoticeContent()..mergeFromBuffer(data, registry);
  factory SystemNoticeContent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SystemNoticeContent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SystemNoticeContent',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.message.v1'),
      createEmptyInstance: SystemNoticeContent.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'title')
    ..aOS(2, _omitFieldNames ? '' : 'text')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SystemNoticeContent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SystemNoticeContent copyWith(void Function(SystemNoticeContent) updates) =>
      super.copyWith((message) => updates(message as SystemNoticeContent))
          as SystemNoticeContent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SystemNoticeContent() / SystemNoticeContent.new instead')
  static SystemNoticeContent create() => SystemNoticeContent._();
  static $pb.GeneratedMessage $_createMessage() => SystemNoticeContent._();
  @$core.override
  SystemNoticeContent createEmptyInstance() => SystemNoticeContent._();
  @$core.pragma('dart2js:noInline')
  static SystemNoticeContent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SystemNoticeContent>(
          SystemNoticeContent.$_createMessage);
  static SystemNoticeContent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get title => $_getSZ(0);
  @$pb.TagNumber(1)
  set title($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasTitle() => $_has(0);
  @$pb.TagNumber(1)
  void clearTitle() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get text => $_getSZ(1);
  @$pb.TagNumber(2)
  set text($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasText() => $_has(1);
  @$pb.TagNumber(2)
  void clearText() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get data => $_getN(2);
  @$pb.TagNumber(3)
  set data($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasData() => $_has(2);
  @$pb.TagNumber(3)
  void clearData() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get extra => $_getN(3);
  @$pb.TagNumber(4)
  set extra($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExtra() => $_has(3);
  @$pb.TagNumber(4)
  void clearExtra() => $_clearField(4);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
