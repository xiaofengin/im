// This is a generated file - do not edit.
//
// Generated from im/user/v1/user.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

/// 用户公开资料（对外只返回这些字段）。
class User extends $pb.GeneratedMessage {
  factory User({
    $core.String? uid,
    $core.String? nickname,
    $core.String? avatar,
    $core.List<$core.int>? extra,
    $fixnum.Int64? updatedAt,
  }) {
    final result = User._();
    if (uid != null) result.uid = uid;
    if (nickname != null) result.nickname = nickname;
    if (avatar != null) result.avatar = avatar;
    if (extra != null) result.extra = extra;
    if (updatedAt != null) result.updatedAt = updatedAt;
    return result;
  }

  User._();

  factory User.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      User()..mergeFromBuffer(data, registry);
  factory User.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      User()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'User',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: User.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uid')
    ..aOS(2, _omitFieldNames ? '' : 'nickname')
    ..aOS(3, _omitFieldNames ? '' : 'avatar')
    ..a<$core.List<$core.int>>(
        4, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..aInt64(5, _omitFieldNames ? '' : 'updatedAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  User clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  User copyWith(void Function(User) updates) =>
      super.copyWith((message) => updates(message as User)) as User;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use User() / User.new instead')
  static User create() => User._();
  static $pb.GeneratedMessage $_createMessage() => User._();
  @$core.override
  User createEmptyInstance() => User._();
  @$core.pragma('dart2js:noInline')
  static User getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<User>(User.$_createMessage);
  static User? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uid => $_getSZ(0);
  @$pb.TagNumber(1)
  set uid($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUid() => $_has(0);
  @$pb.TagNumber(1)
  void clearUid() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get nickname => $_getSZ(1);
  @$pb.TagNumber(2)
  set nickname($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasNickname() => $_has(1);
  @$pb.TagNumber(2)
  void clearNickname() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get avatar => $_getSZ(2);
  @$pb.TagNumber(3)
  set avatar($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasAvatar() => $_has(2);
  @$pb.TagNumber(3)
  void clearAvatar() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.List<$core.int> get extra => $_getN(3);
  @$pb.TagNumber(4)
  set extra($core.List<$core.int> value) => $_setBytes(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExtra() => $_has(3);
  @$pb.TagNumber(4)
  void clearExtra() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get updatedAt => $_getI64(4);
  @$pb.TagNumber(5)
  set updatedAt($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasUpdatedAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearUpdatedAt() => $_clearField(5);
}

class GetUsersReq extends $pb.GeneratedMessage {
  factory GetUsersReq({
    $core.Iterable<$core.String>? uids,
  }) {
    final result = GetUsersReq._();
    if (uids != null) result.uids.addAll(uids);
    return result;
  }

  GetUsersReq._();

  factory GetUsersReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUsersReq()..mergeFromBuffer(data, registry);
  factory GetUsersReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUsersReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetUsersReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: GetUsersReq.$_createMessage)
    ..pPS(1, _omitFieldNames ? '' : 'uids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUsersReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUsersReq copyWith(void Function(GetUsersReq) updates) =>
      super.copyWith((message) => updates(message as GetUsersReq))
          as GetUsersReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetUsersReq() / GetUsersReq.new instead')
  static GetUsersReq create() => GetUsersReq._();
  static $pb.GeneratedMessage $_createMessage() => GetUsersReq._();
  @$core.override
  GetUsersReq createEmptyInstance() => GetUsersReq._();
  @$core.pragma('dart2js:noInline')
  static GetUsersReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetUsersReq>(
          GetUsersReq.$_createMessage);
  static GetUsersReq? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get uids => $_getList(0);
}

class GetUsersResp extends $pb.GeneratedMessage {
  factory GetUsersResp({
    $core.Iterable<User>? users,
    $core.Iterable<$core.String>? missingUids,
  }) {
    final result = GetUsersResp._();
    if (users != null) result.users.addAll(users);
    if (missingUids != null) result.missingUids.addAll(missingUids);
    return result;
  }

  GetUsersResp._();

  factory GetUsersResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUsersResp()..mergeFromBuffer(data, registry);
  factory GetUsersResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUsersResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetUsersResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: GetUsersResp.$_createMessage)
    ..pPM<User>(1, _omitFieldNames ? '' : 'users',
        subBuilder: User.$_createMessage)
    ..pPS(2, _omitFieldNames ? '' : 'missingUids')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUsersResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUsersResp copyWith(void Function(GetUsersResp) updates) =>
      super.copyWith((message) => updates(message as GetUsersResp))
          as GetUsersResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetUsersResp() / GetUsersResp.new instead')
  static GetUsersResp create() => GetUsersResp._();
  static $pb.GeneratedMessage $_createMessage() => GetUsersResp._();
  @$core.override
  GetUsersResp createEmptyInstance() => GetUsersResp._();
  @$core.pragma('dart2js:noInline')
  static GetUsersResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetUsersResp>(
          GetUsersResp.$_createMessage);
  static GetUsersResp? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<User> get users => $_getList(0);

  @$pb.TagNumber(2)
  $pb.PbList<$core.String> get missingUids => $_getList(1);
}

class UpdateProfileReq extends $pb.GeneratedMessage {
  factory UpdateProfileReq({
    $core.String? nickname,
    $core.String? avatar,
    $core.List<$core.int>? extra,
  }) {
    final result = UpdateProfileReq._();
    if (nickname != null) result.nickname = nickname;
    if (avatar != null) result.avatar = avatar;
    if (extra != null) result.extra = extra;
    return result;
  }

  UpdateProfileReq._();

  factory UpdateProfileReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateProfileReq()..mergeFromBuffer(data, registry);
  factory UpdateProfileReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UpdateProfileReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateProfileReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: UpdateProfileReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'nickname')
    ..aOS(2, _omitFieldNames ? '' : 'avatar')
    ..a<$core.List<$core.int>>(
        3, _omitFieldNames ? '' : 'extra', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateProfileReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateProfileReq copyWith(void Function(UpdateProfileReq) updates) =>
      super.copyWith((message) => updates(message as UpdateProfileReq))
          as UpdateProfileReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UpdateProfileReq() / UpdateProfileReq.new instead')
  static UpdateProfileReq create() => UpdateProfileReq._();
  static $pb.GeneratedMessage $_createMessage() => UpdateProfileReq._();
  @$core.override
  UpdateProfileReq createEmptyInstance() => UpdateProfileReq._();
  @$core.pragma('dart2js:noInline')
  static UpdateProfileReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UpdateProfileReq>(
          UpdateProfileReq.$_createMessage);
  static UpdateProfileReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get nickname => $_getSZ(0);
  @$pb.TagNumber(1)
  set nickname($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasNickname() => $_has(0);
  @$pb.TagNumber(1)
  void clearNickname() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get avatar => $_getSZ(1);
  @$pb.TagNumber(2)
  set avatar($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAvatar() => $_has(1);
  @$pb.TagNumber(2)
  void clearAvatar() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.List<$core.int> get extra => $_getN(2);
  @$pb.TagNumber(3)
  set extra($core.List<$core.int> value) => $_setBytes(2, value);
  @$pb.TagNumber(3)
  $core.bool hasExtra() => $_has(2);
  @$pb.TagNumber(3)
  void clearExtra() => $_clearField(3);
}

/// 由原生层获取系统推送 token 后上报；token 为空表示取消推送。
class SetPushTokenReq extends $pb.GeneratedMessage {
  factory SetPushTokenReq({
    $core.String? token,
    $core.String? provider,
  }) {
    final result = SetPushTokenReq._();
    if (token != null) result.token = token;
    if (provider != null) result.provider = provider;
    return result;
  }

  SetPushTokenReq._();

  factory SetPushTokenReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPushTokenReq()..mergeFromBuffer(data, registry);
  factory SetPushTokenReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPushTokenReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetPushTokenReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: SetPushTokenReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'token')
    ..aOS(2, _omitFieldNames ? '' : 'provider')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPushTokenReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPushTokenReq copyWith(void Function(SetPushTokenReq) updates) =>
      super.copyWith((message) => updates(message as SetPushTokenReq))
          as SetPushTokenReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetPushTokenReq() / SetPushTokenReq.new instead')
  static SetPushTokenReq create() => SetPushTokenReq._();
  static $pb.GeneratedMessage $_createMessage() => SetPushTokenReq._();
  @$core.override
  SetPushTokenReq createEmptyInstance() => SetPushTokenReq._();
  @$core.pragma('dart2js:noInline')
  static SetPushTokenReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SetPushTokenReq>(
          SetPushTokenReq.$_createMessage);
  static SetPushTokenReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get token => $_getSZ(0);
  @$pb.TagNumber(1)
  set token($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasToken() => $_has(0);
  @$pb.TagNumber(1)
  void clearToken() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get provider => $_getSZ(1);
  @$pb.TagNumber(2)
  set provider($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasProvider() => $_has(1);
  @$pb.TagNumber(2)
  void clearProvider() => $_clearField(2);
}

/// 获取对象存储的预签名上传地址，客户端直传，不经过 WebSocket。
class GetUploadUrlReq extends $pb.GeneratedMessage {
  factory GetUploadUrlReq({
    $core.String? fileName,
    $fixnum.Int64? fileSize,
    $core.String? mimeType,
    $core.int? messageType,
  }) {
    final result = GetUploadUrlReq._();
    if (fileName != null) result.fileName = fileName;
    if (fileSize != null) result.fileSize = fileSize;
    if (mimeType != null) result.mimeType = mimeType;
    if (messageType != null) result.messageType = messageType;
    return result;
  }

  GetUploadUrlReq._();

  factory GetUploadUrlReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUploadUrlReq()..mergeFromBuffer(data, registry);
  factory GetUploadUrlReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUploadUrlReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetUploadUrlReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: GetUploadUrlReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'fileName')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'fileSize', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'mimeType')
    ..aI(4, _omitFieldNames ? '' : 'messageType',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUploadUrlReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUploadUrlReq copyWith(void Function(GetUploadUrlReq) updates) =>
      super.copyWith((message) => updates(message as GetUploadUrlReq))
          as GetUploadUrlReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetUploadUrlReq() / GetUploadUrlReq.new instead')
  static GetUploadUrlReq create() => GetUploadUrlReq._();
  static $pb.GeneratedMessage $_createMessage() => GetUploadUrlReq._();
  @$core.override
  GetUploadUrlReq createEmptyInstance() => GetUploadUrlReq._();
  @$core.pragma('dart2js:noInline')
  static GetUploadUrlReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetUploadUrlReq>(
          GetUploadUrlReq.$_createMessage);
  static GetUploadUrlReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get fileName => $_getSZ(0);
  @$pb.TagNumber(1)
  set fileName($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFileName() => $_has(0);
  @$pb.TagNumber(1)
  void clearFileName() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get fileSize => $_getI64(1);
  @$pb.TagNumber(2)
  set fileSize($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFileSize() => $_has(1);
  @$pb.TagNumber(2)
  void clearFileSize() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get mimeType => $_getSZ(2);
  @$pb.TagNumber(3)
  set mimeType($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMimeType() => $_has(2);
  @$pb.TagNumber(3)
  void clearMimeType() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get messageType => $_getIZ(3);
  @$pb.TagNumber(4)
  set messageType($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMessageType() => $_has(3);
  @$pb.TagNumber(4)
  void clearMessageType() => $_clearField(4);
}

class GetUploadUrlResp extends $pb.GeneratedMessage {
  factory GetUploadUrlResp({
    $core.String? uploadUrl,
    $core.String? objectKey,
    $core.String? downloadUrl,
    $fixnum.Int64? expiresAt,
  }) {
    final result = GetUploadUrlResp._();
    if (uploadUrl != null) result.uploadUrl = uploadUrl;
    if (objectKey != null) result.objectKey = objectKey;
    if (downloadUrl != null) result.downloadUrl = downloadUrl;
    if (expiresAt != null) result.expiresAt = expiresAt;
    return result;
  }

  GetUploadUrlResp._();

  factory GetUploadUrlResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUploadUrlResp()..mergeFromBuffer(data, registry);
  factory GetUploadUrlResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetUploadUrlResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetUploadUrlResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: GetUploadUrlResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'uploadUrl')
    ..aOS(2, _omitFieldNames ? '' : 'objectKey')
    ..aOS(3, _omitFieldNames ? '' : 'downloadUrl')
    ..aInt64(4, _omitFieldNames ? '' : 'expiresAt')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUploadUrlResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetUploadUrlResp copyWith(void Function(GetUploadUrlResp) updates) =>
      super.copyWith((message) => updates(message as GetUploadUrlResp))
          as GetUploadUrlResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetUploadUrlResp() / GetUploadUrlResp.new instead')
  static GetUploadUrlResp create() => GetUploadUrlResp._();
  static $pb.GeneratedMessage $_createMessage() => GetUploadUrlResp._();
  @$core.override
  GetUploadUrlResp createEmptyInstance() => GetUploadUrlResp._();
  @$core.pragma('dart2js:noInline')
  static GetUploadUrlResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetUploadUrlResp>(
          GetUploadUrlResp.$_createMessage);
  static GetUploadUrlResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get uploadUrl => $_getSZ(0);
  @$pb.TagNumber(1)
  set uploadUrl($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUploadUrl() => $_has(0);
  @$pb.TagNumber(1)
  void clearUploadUrl() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get objectKey => $_getSZ(1);
  @$pb.TagNumber(2)
  set objectKey($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasObjectKey() => $_has(1);
  @$pb.TagNumber(2)
  void clearObjectKey() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get downloadUrl => $_getSZ(2);
  @$pb.TagNumber(3)
  set downloadUrl($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasDownloadUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearDownloadUrl() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get expiresAt => $_getI64(3);
  @$pb.TagNumber(4)
  set expiresAt($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasExpiresAt() => $_has(3);
  @$pb.TagNumber(4)
  void clearExpiresAt() => $_clearField(4);
}

class UploadFileReq extends $pb.GeneratedMessage {
  factory UploadFileReq({
    $core.String? fileName,
    $fixnum.Int64? fileSize,
    $core.String? mimeType,
    $core.int? messageType,
    $core.List<$core.int>? data,
    $core.String? filePath,
    $core.int? maxRetries,
    $fixnum.Int64? durationMs,
    $core.int? width,
    $core.int? height,
  }) {
    final result = UploadFileReq._();
    if (fileName != null) result.fileName = fileName;
    if (fileSize != null) result.fileSize = fileSize;
    if (mimeType != null) result.mimeType = mimeType;
    if (messageType != null) result.messageType = messageType;
    if (data != null) result.data = data;
    if (filePath != null) result.filePath = filePath;
    if (maxRetries != null) result.maxRetries = maxRetries;
    if (durationMs != null) result.durationMs = durationMs;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    return result;
  }

  UploadFileReq._();

  factory UploadFileReq.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UploadFileReq()..mergeFromBuffer(data, registry);
  factory UploadFileReq.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UploadFileReq()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UploadFileReq',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: UploadFileReq.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'fileName')
    ..a<$fixnum.Int64>(
        2, _omitFieldNames ? '' : 'fileSize', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(3, _omitFieldNames ? '' : 'mimeType')
    ..aI(4, _omitFieldNames ? '' : 'messageType',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        5, _omitFieldNames ? '' : 'data', $pb.PbFieldType.OY)
    ..aOS(6, _omitFieldNames ? '' : 'filePath')
    ..aI(7, _omitFieldNames ? '' : 'maxRetries')
    ..a<$fixnum.Int64>(
        8, _omitFieldNames ? '' : 'durationMs', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(9, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(10, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UploadFileReq clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UploadFileReq copyWith(void Function(UploadFileReq) updates) =>
      super.copyWith((message) => updates(message as UploadFileReq))
          as UploadFileReq;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UploadFileReq() / UploadFileReq.new instead')
  static UploadFileReq create() => UploadFileReq._();
  static $pb.GeneratedMessage $_createMessage() => UploadFileReq._();
  @$core.override
  UploadFileReq createEmptyInstance() => UploadFileReq._();
  @$core.pragma('dart2js:noInline')
  static UploadFileReq getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UploadFileReq>(
          UploadFileReq.$_createMessage);
  static UploadFileReq? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get fileName => $_getSZ(0);
  @$pb.TagNumber(1)
  set fileName($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasFileName() => $_has(0);
  @$pb.TagNumber(1)
  void clearFileName() => $_clearField(1);

  @$pb.TagNumber(2)
  $fixnum.Int64 get fileSize => $_getI64(1);
  @$pb.TagNumber(2)
  set fileSize($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasFileSize() => $_has(1);
  @$pb.TagNumber(2)
  void clearFileSize() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get mimeType => $_getSZ(2);
  @$pb.TagNumber(3)
  set mimeType($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasMimeType() => $_has(2);
  @$pb.TagNumber(3)
  void clearMimeType() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get messageType => $_getIZ(3);
  @$pb.TagNumber(4)
  set messageType($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMessageType() => $_has(3);
  @$pb.TagNumber(4)
  void clearMessageType() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.List<$core.int> get data => $_getN(4);
  @$pb.TagNumber(5)
  set data($core.List<$core.int> value) => $_setBytes(4, value);
  @$pb.TagNumber(5)
  $core.bool hasData() => $_has(4);
  @$pb.TagNumber(5)
  void clearData() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get filePath => $_getSZ(5);
  @$pb.TagNumber(6)
  set filePath($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasFilePath() => $_has(5);
  @$pb.TagNumber(6)
  void clearFilePath() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get maxRetries => $_getIZ(6);
  @$pb.TagNumber(7)
  set maxRetries($core.int value) => $_setSignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasMaxRetries() => $_has(6);
  @$pb.TagNumber(7)
  void clearMaxRetries() => $_clearField(7);

  @$pb.TagNumber(8)
  $fixnum.Int64 get durationMs => $_getI64(7);
  @$pb.TagNumber(8)
  set durationMs($fixnum.Int64 value) => $_setInt64(7, value);
  @$pb.TagNumber(8)
  $core.bool hasDurationMs() => $_has(7);
  @$pb.TagNumber(8)
  void clearDurationMs() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get width => $_getIZ(8);
  @$pb.TagNumber(9)
  set width($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasWidth() => $_has(8);
  @$pb.TagNumber(9)
  void clearWidth() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get height => $_getIZ(9);
  @$pb.TagNumber(10)
  set height($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasHeight() => $_has(9);
  @$pb.TagNumber(10)
  void clearHeight() => $_clearField(10);
}

class UploadFileResp extends $pb.GeneratedMessage {
  factory UploadFileResp({
    $core.String? objectKey,
    $core.String? url,
    $core.String? thumbUrl,
    $core.int? width,
    $core.int? height,
    $fixnum.Int64? size,
    $core.String? format,
    $core.List<$core.int>? imageContent,
    $core.List<$core.int>? fileContent,
    $core.List<$core.int>? voiceContent,
  }) {
    final result = UploadFileResp._();
    if (objectKey != null) result.objectKey = objectKey;
    if (url != null) result.url = url;
    if (thumbUrl != null) result.thumbUrl = thumbUrl;
    if (width != null) result.width = width;
    if (height != null) result.height = height;
    if (size != null) result.size = size;
    if (format != null) result.format = format;
    if (imageContent != null) result.imageContent = imageContent;
    if (fileContent != null) result.fileContent = fileContent;
    if (voiceContent != null) result.voiceContent = voiceContent;
    return result;
  }

  UploadFileResp._();

  factory UploadFileResp.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UploadFileResp()..mergeFromBuffer(data, registry);
  factory UploadFileResp.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      UploadFileResp()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UploadFileResp',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'im.user.v1'),
      createEmptyInstance: UploadFileResp.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'objectKey')
    ..aOS(2, _omitFieldNames ? '' : 'url')
    ..aOS(3, _omitFieldNames ? '' : 'thumbUrl')
    ..aI(4, _omitFieldNames ? '' : 'width', fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'height', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(6, _omitFieldNames ? '' : 'size', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(7, _omitFieldNames ? '' : 'format')
    ..a<$core.List<$core.int>>(
        8, _omitFieldNames ? '' : 'imageContent', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        9, _omitFieldNames ? '' : 'fileContent', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        10, _omitFieldNames ? '' : 'voiceContent', $pb.PbFieldType.OY)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UploadFileResp clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UploadFileResp copyWith(void Function(UploadFileResp) updates) =>
      super.copyWith((message) => updates(message as UploadFileResp))
          as UploadFileResp;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use UploadFileResp() / UploadFileResp.new instead')
  static UploadFileResp create() => UploadFileResp._();
  static $pb.GeneratedMessage $_createMessage() => UploadFileResp._();
  @$core.override
  UploadFileResp createEmptyInstance() => UploadFileResp._();
  @$core.pragma('dart2js:noInline')
  static UploadFileResp getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<UploadFileResp>(
          UploadFileResp.$_createMessage);
  static UploadFileResp? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get objectKey => $_getSZ(0);
  @$pb.TagNumber(1)
  set objectKey($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasObjectKey() => $_has(0);
  @$pb.TagNumber(1)
  void clearObjectKey() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get url => $_getSZ(1);
  @$pb.TagNumber(2)
  set url($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasUrl() => $_has(1);
  @$pb.TagNumber(2)
  void clearUrl() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get thumbUrl => $_getSZ(2);
  @$pb.TagNumber(3)
  set thumbUrl($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasThumbUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearThumbUrl() => $_clearField(3);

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
  $core.String get format => $_getSZ(6);
  @$pb.TagNumber(7)
  set format($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasFormat() => $_has(6);
  @$pb.TagNumber(7)
  void clearFormat() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.List<$core.int> get imageContent => $_getN(7);
  @$pb.TagNumber(8)
  set imageContent($core.List<$core.int> value) => $_setBytes(7, value);
  @$pb.TagNumber(8)
  $core.bool hasImageContent() => $_has(7);
  @$pb.TagNumber(8)
  void clearImageContent() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.List<$core.int> get fileContent => $_getN(8);
  @$pb.TagNumber(9)
  set fileContent($core.List<$core.int> value) => $_setBytes(8, value);
  @$pb.TagNumber(9)
  $core.bool hasFileContent() => $_has(8);
  @$pb.TagNumber(9)
  void clearFileContent() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.List<$core.int> get voiceContent => $_getN(9);
  @$pb.TagNumber(10)
  set voiceContent($core.List<$core.int> value) => $_setBytes(9, value);
  @$pb.TagNumber(10)
  $core.bool hasVoiceContent() => $_has(9);
  @$pb.TagNumber(10)
  void clearVoiceContent() => $_clearField(10);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
