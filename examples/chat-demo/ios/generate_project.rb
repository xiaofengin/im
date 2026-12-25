#!/usr/bin/env ruby
# 生成纯 UIKit ChatDemo 的 .xcodeproj（不依赖 Storyboard，引用本地 sdk/ios 的 IMKit 包）。
require 'xcodeproj'
require 'fileutils'

example_dir = __dir__
project_path = File.join(example_dir, 'ChatDemo.xcodeproj')
FileUtils.rm_rf(project_path)

project = Xcodeproj::Project.new(project_path)
target = project.new_target(:application, 'ChatDemo', :ios, '15.0')

group = project.main_group.find_subpath('ChatDemo', true)
group.set_source_tree('<group>')

sources_dir = File.join(example_dir, 'ChatDemo')
Dir.glob(File.join(sources_dir, '*.swift')).sort.each do |path|
  ref = group.new_file(path)
  target.source_build_phase.add_file_reference(ref)
end
group.new_file(File.join(sources_dir, 'Info.plist'))

package_ref = project.new(Xcodeproj::Project::Object::XCLocalSwiftPackageReference)
package_ref.relative_path = '../../../sdk/ios'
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
  settings['PRODUCT_BUNDLE_IDENTIFIER'] = 'com.xiaofeng.chatdemo'
  settings['PRODUCT_NAME'] = '$(TARGET_NAME)'
  settings['SWIFT_VERSION'] = '5.0'
  settings['INFOPLIST_FILE'] = 'ChatDemo/Info.plist'
  settings['TARGETED_DEVICE_FAMILY'] = '1,2'
  settings['IPHONEOS_DEPLOYMENT_TARGET'] = '15.0'
  settings['CODE_SIGN_STYLE'] = 'Automatic'
end

project.save
puts "Generated #{project_path}"
