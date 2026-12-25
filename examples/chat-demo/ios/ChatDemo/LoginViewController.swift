import UIKit
import IMKit

final class LoginViewController: UIViewController {
    private let model: AppModel
    private let wsField: UITextField
    private let apiField: UITextField
    private let demoField: UITextField
    private let uidField: UITextField
    private let tokenField: UITextField
    private let statusLabel = makeLabel("演示提示：点击“获取 Token 并登录”可从本地 imdemo 自动签发 JWT；也可手动粘贴业务方 JWT。", size: 13, color: .secondaryLabel, lines: 0)
    private var autoLoginStarted = false

    init(model: AppModel) {
        self.model = model
        self.wsField = makeField("WebSocket 地址", text: model.wsURL)
        self.apiField = makeField("REST API 地址", text: model.apiURL)
        self.demoField = makeField("Demo Server 地址", text: model.demoServerURL)
        self.uidField = makeField("用户 UID", text: model.uid)
        self.tokenField = makeField("用户 JWT（自动获取或手动填写）", text: model.token)
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "IM 登录（UIKit）"
        view.backgroundColor = .systemGroupedBackground

        let scroll = UIScrollView()
        let stack = makeVStack(spacing: 16)
        view.addSubview(scroll)
        scroll.pin(to: view)
        scroll.addSubview(stack)
        stack.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 20),
            stack.leadingAnchor.constraint(equalTo: scroll.frameLayoutGuide.leadingAnchor, constant: 16),
            stack.trailingAnchor.constraint(equalTo: scroll.frameLayoutGuide.trailingAnchor, constant: -16),
            stack.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -20),
        ])

        let serverCard = makeCard(title: "连接地址（本机模拟器用 127.0.0.1）", rows: [
            fieldRow("WebSocket", wsField),
            fieldRow("REST API", apiField),
            fieldRow("Demo Server", demoField),
        ])
        let quickRow = makeHStack(spacing: 6)
        for user in ["demoalice", "demobob", "democarol", "demodave"] {
            let short = user.replacingOccurrences(of: "demo", with: "")
            quickRow.addArrangedSubview(makeButton(short) { [weak self] in
                self?.uidField.text = user
            })
        }
        let accountCard = makeCard(title: "演示账号（也可输入任意自定义 UID）", rows: [
            fieldRow("用户 UID", uidField),
            quickRow,
            fieldRow("JWT", tokenField),
        ])

        let loginAutoBtn = makeButton("获取 Token 并登录（推荐）", filled: true) { [weak self] in
            self?.startLogin(autoFetch: true)
        }
        let loginManualBtn = makeButton("使用当前 JWT 登录") { [weak self] in
            self?.startLogin(autoFetch: false)
        }
        stack.addArrangedSubview(makeLabel("IM 聊天 Demo", size: 26, bold: true))
        stack.addArrangedSubview(makeLabel("Swift UIKit · IMKit SDK 全功能演示", size: 14, color: .secondaryLabel))
        stack.addArrangedSubview(serverCard)
        stack.addArrangedSubview(accountCard)
        stack.addArrangedSubview(loginAutoBtn)
        stack.addArrangedSubview(loginManualBtn)
        stack.addArrangedSubview(statusLabel)

        applyLaunchArguments()
        stack.layoutIfNeeded()
    }

    private func applyLaunchArguments() {
        let args = ProcessInfo.processInfo.arguments
        func arg(_ flag: String) -> String? {
            guard let i = args.firstIndex(of: flag), i + 1 < args.count else { return nil }
            return args[i + 1]
        }
        if let v = arg("-demo-ws") { wsField.text = v }
        if let v = arg("-demo-api") { apiField.text = v }
        if let v = arg("-demo-demo-server") { demoField.text = v }
        if let v = arg("-demo-uid") { uidField.text = v }
        if let v = arg("-demo-token") { tokenField.text = v }
        if args.contains("-demo-autologin") {
            DispatchQueue.main.async { [weak self] in self?.startLogin(autoFetch: self?.tokenField.text?.isEmpty ?? true) }
        }
    }

    private func startLogin(autoFetch: Bool) {
        guard !autoLoginStarted else { return }
        autoLoginStarted = true
        model.wsURL = (wsField.text ?? "").trimmingCharacters(in: .whitespaces)
        model.apiURL = (apiField.text ?? "").trimmingCharacters(in: .whitespaces)
        model.demoServerURL = (demoField.text ?? "").trimmingCharacters(in: .whitespaces)
        model.token = (tokenField.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let uidText = (uidField.text ?? "").trimmingCharacters(in: .whitespaces)
        statusLabel.text = "登录中..."
        statusLabel.textColor = .systemBlue

        Task { @MainActor in
            defer { autoLoginStarted = false }
            do {
                try await model.login(user: uidText, autoFetchToken: autoFetch)
                statusLabel.text = "登录成功"
                statusLabel.textColor = .systemGreen
                SceneDelegate.shared?.showMainTabs()
            } catch let err as IMError {
                statusLabel.text = "登录失败（\(err.code)）：\(err.message)"
                statusLabel.textColor = .systemRed
            } catch {
                statusLabel.text = "登录失败：\(error.localizedDescription)"
                statusLabel.textColor = .systemRed
            }
        }
    }
}
