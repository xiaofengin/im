Pod::Spec.new do |s|
  s.name             = 'im_flutter_sdk'
  s.version          = '0.1.0'
  s.summary          = 'IM Flutter plugin over Go Core via Pigeon protobuf channels'
  s.description      = 'Pigeon Host/Flutter API bridge calling IMCore Go bindings on iOS.'
  s.homepage         = 'https://github.com/xiaofengin/im'
  s.license          = { :type => 'Apache-2.0' }
  s.author           = { 'xiaofengin' => 'dev@xiaofengin.local' }
  s.source           = { :path => '.' }

  s.source_files     = 'Classes/**/*.swift'
  s.ios.deployment_target = '15.0'
  s.swift_version    = '5.9'
  s.dependency 'Flutter'
  s.dependency 'IMKit'
  s.pod_target_xcconfig = { 'DEFINES_MODULE' => 'YES', 'ENABLE_BITCODE' => 'NO' }
end
