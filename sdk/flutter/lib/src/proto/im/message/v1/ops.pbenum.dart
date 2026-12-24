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

import 'package:protobuf/protobuf.dart' as $pb;

class DeleteScope extends $pb.ProtobufEnum {
  static const DeleteScope DELETE_SCOPE_UNSPECIFIED =
      DeleteScope._(0, _omitEnumNames ? '' : 'DELETE_SCOPE_UNSPECIFIED');
  static const DeleteScope DELETE_SCOPE_SELF =
      DeleteScope._(1, _omitEnumNames ? '' : 'DELETE_SCOPE_SELF');
  static const DeleteScope DELETE_SCOPE_ALL =
      DeleteScope._(2, _omitEnumNames ? '' : 'DELETE_SCOPE_ALL');

  static const $core.List<DeleteScope> values = <DeleteScope>[
    DELETE_SCOPE_UNSPECIFIED,
    DELETE_SCOPE_SELF,
    DELETE_SCOPE_ALL,
  ];

  static final $core.List<DeleteScope?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static DeleteScope? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const DeleteScope._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
