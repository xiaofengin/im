// This is a generated file - do not edit.
//
// Generated from im/sync/v1/sync.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

/// 按 seq 分页拉取消息的当前状态（历史漫游、补大空洞）。
/// 过滤「仅自己删除」（user_hidden_messages）；同步路径（cmd 301）不过滤。
class PageDirection extends $pb.ProtobufEnum {
  static const PageDirection PAGE_DIRECTION_UNSPECIFIED =
      PageDirection._(0, _omitEnumNames ? '' : 'PAGE_DIRECTION_UNSPECIFIED');
  static const PageDirection PAGE_BEFORE =
      PageDirection._(1, _omitEnumNames ? '' : 'PAGE_BEFORE');
  static const PageDirection PAGE_AFTER =
      PageDirection._(2, _omitEnumNames ? '' : 'PAGE_AFTER');

  static const $core.List<PageDirection> values = <PageDirection>[
    PAGE_DIRECTION_UNSPECIFIED,
    PAGE_BEFORE,
    PAGE_AFTER,
  ];

  static final $core.List<PageDirection?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static PageDirection? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const PageDirection._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
