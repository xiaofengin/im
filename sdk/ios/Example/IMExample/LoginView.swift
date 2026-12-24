import SwiftUI
import IMKit

struct LoginView: View {
    @ObservedObject var model: AppViewModel

    var body: some View {
        Form {
            Section(header: Text("连接与服务")) {
                TextField("WebSocket 地址", text: $model.wsURL)
                    .keyboardType(.URL)
                    .autocapitalization(.none)
                TextField("REST API 地址（上传用）", text: $model.apiURL)
                    .keyboardType(.URL)
                    .autocapitalization(.none)
            }
            Section(header: Text("账号")) {
                TextField("用户 UID", text: $model.uid)
                    .autocapitalization(.none)
                SecureField("用户 JWT（TokenProvider 提供）", text: $model.token)
                Button("填入演示 Token 文件内容") {
                    if let path = Bundle.main.path(forResource: "demo_token", ofType: "txt"),
                       let content = try? String(contentsOfFile: path, encoding: .utf8) {
                        model.token = content.trimmingCharacters(in: .whitespacesAndNewlines)
                    }
                }
            }
            if let error = model.errorText {
                Section {
                    Text(error).foregroundColor(.red)
                }
            }
            Section {
                Button("登录") {
                    Task { await model.login() }
                }
                Text(model.connectionStateText).font(.footnote).foregroundColor(.gray)
            }
        }
        .navigationTitle("IM 示例登录")
    }
}
