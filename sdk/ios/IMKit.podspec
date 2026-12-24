Pod::Spec.new do |s|
  s.name             = 'IMKit'
  s.version          = '0.1.0'
  s.summary          = 'IM Swift SDK：封装 Go Core（async/await + AsyncStream + 主线程回调）'
  s.description      = <<-DESC
    提供 IM 会话、消息、群组、搜索、文件上传与推送 token 上报的 Swift 接口，
    内嵌 Go Core gomobile 产物 IMCore.xcframework（iOS 13+）。
  DESC
  s.homepage         = 'https://github.com/xiaofengin/im'
  s.license          = { :type => 'Apache-2.0', :text => 'Apache License 2.0' }
  s.author           = { 'xiaofengin' => 'dev@xiaofengin.local' }
  s.source           = { :git => 'https://github.com/xiaofengin/im.git', :tag => "ios/v#{s.version}" }

  s.ios.deployment_target = '15.0' # Xcode 27 最低支持的部署目标为 15.0
  s.swift_version         = '5.9'
  s.source_files          = 'Sources/IMKit/**/*.swift'
  s.vendored_frameworks   = 'Frameworks/IMCore.xcframework'
  s.frameworks            = 'Foundation', 'Network', 'UserNotifications'
  s.pod_target_xcconfig   = {
    'DEFINES_MODULE' => 'YES',
    'OTHER_LDFLAGS' => '-lresolv'
  }
end
