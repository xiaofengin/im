#!/usr/bin/env ruby
# 使用 CocoaPods 自带的 xcodeproj gem 生成示例 App 的 .xcodeproj（无需 xcodegen）。
require 'xcodeproj'
require 'fileutils'

example_dir = __dir__
project_path = File.join(example_dir, 'IMExample.xcodeproj')
FileUtils.rm_rf(project_path)

project = Xcodeproj::Project.new(project_path)
target = project.new_target(:application, 'IMExample', :ios, '15.0')

group = project.main_group.find_subpath('IMExample', true)
group.set_source_tree('<group>')

sources_dir = File.join(example_dir, 'IMExample')
Dir.glob(File.join(sources_dir, '*.swift')).sort.each do |path|
  ref = group.new_file(path)
  target.source_build_phase.add_file_reference(ref)
end

# 本地 Swift Package（sdk/ios 目录，内含 IMKit 库与 IMCore binaryTarget）
package_ref = project.new(Xcodeproj::Project::Object::XCLocalSwiftPackageReference)
package_ref.relative_path = '..'
project.root_object.package_references << package_ref

product_dep = project.new(Xcodeproj::Project::Object::XCSwiftPackageProductDependency)
product_dep.product_name = 'IMKit'
product_dep.package = package_ref
target.package_product_dependencies << product_dep

build_file = project.new(Xcodeproj::Project::Object::PBXBuildFile)
build_file.product_ref = product_dep
target.frameworks_build_phase.files << build_file

target.build_configurations.each do |config|
  settings = config.build_settings
  settings['PRODUCT_BUNDLE_IDENTIFIER'] = 'com.xiaofeng.imexample'
  settings['PRODUCT_NAME'] = '$(TARGET_NAME)'
  settings['SWIFT_VERSION'] = '5.0'
  settings['TARGETED_DEVICE_FAMILY'] = '1'
  settings['GENERATE_INFOPLIST_FILE'] = 'YES'
  settings['INFOPLIST_KEY_UILaunchScreen_Generation'] = 'YES'
  settings['IPHONEOS_DEPLOYMENT_TARGET'] = '15.0'
  settings['CODE_SIGNING_ALLOWED'] = 'NO'
  settings['CODE_SIGNING_REQUIRED'] = 'NO'
end

project.save
puts "Generated #{project_path}"
