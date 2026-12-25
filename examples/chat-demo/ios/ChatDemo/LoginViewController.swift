import UIKit
import IMKit

final class LoginViewController: UIViewController {
    private let model: AppModel
    private let wsField = makeField("WebSocket 地址")
    private let apiField = makeField("REST API 地址")
    private let demoField = makeField("Demo Server 地址")
    private let uidField = makeField("用户 UID")
    private let tokenField = makeField("用户 JWT（可自动获取）")
    private let statusLabel = makeLabel("从本机 Demo Server 自动签发真实 JWT，选择账号即可进入。", size: 12.5, color: StreamTheme.textSub, lines: 0)
    private var autoLoginStarted = false

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
        wsField.text = model.wsURL
        apiField.text = model.apiURL
        demoField.text = model.demoServerURL
        uidField.text = model.uid
        tokenField.text = model.token
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = nil
        view.backgroundColor = StreamTheme.bgChat

        let scroll = UIScrollView()
        let stack = makeVStack(spacing: 18)
        view.addSubview(scroll)
        scroll.pin(to: view, top: 0, bottom: 0, leading: 0, trailing: 0)
        scroll.addSubview(stack)
        stack.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 44),
            stack.leadingAnchor.constraint(equalTo: scroll.frameLayoutGuide.leadingAnchor, constant: 24),
            stack.trailingAnchor.constraint(equalTo: scroll.frameLayoutGuide.trailingAnchor, constant: -24),
            stack.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -30),
            stack.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor, constant: -48),
        ])

        // 顶部 Stream 风 Logo
        let logo = UIView()
        logo.backgroundColor = StreamTheme.blue
        logo.layer.cornerRadius = 34
        let logoIcon = UIImageView(image: UIImage(systemName: "bubble.left.and.bubble.right.fill"))
        logoIcon.tintColor = .white
        logoIcon.contentMode = .scaleAspectFit
        logo.addSubview(logoIcon)
        logoIcon.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            logoIcon.centerXAnchor.constraint(equalTo: logo.centerXAnchor),
            logoIcon.centerYAnchor.constraint(equalTo: logo.centerYAnchor),
            logoIcon.widthAnchor.constraint(equalToConstant: 34),
            logoIcon.heightAnchor.constraint(equalToConstant: 34),
        ])
        logo.widthAnchor.constraint(equalToConstant: 68).isActive = true
        logo.heightAnchor.constraint(equalToConstant: 68).isActive = true
        let logoWrap = UIView()
        logoWrap.addSubview(logo)
        logo.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            logo.centerXAnchor.constraint(equalTo: logoWrap.centerXAnchor),
            logo.topAnchor.constraint(equalTo: logoWrap.topAnchor),
            logo.bottomAnchor.constraint(equalTo: logoWrap.bottomAnchor),
        ])

        let titleLabel = makeLabel("IM 聊天", size: 30, bold: true, color: StreamTheme.textMain)
        titleLabel.textAlignment = .center
        let subLabel = makeLabel("Swift UIKit · Stream 风格界面演示", size: 14, color: StreamTheme.textSub)
        subLabel.textAlignment = .center

        // 账号胶囊选择
        let chips = UIStackView()
        chips.axis = .horizontal
        chips.spacing = 10
        chips.distribution = .fillEqually
        for user in ["demoalice", "demobob", "democarol", "demodave"] {
            let name = user.replacingOccurrences(of: "demo", with: "").capitalized
            let b = makeButton(name) { [weak self] in
                self?.uidField.text = user
            }
            var cfg = b.configuration
            cfg?.background.backgroundColor = StreamTheme.blueSoft
            cfg?.baseForegroundColor = StreamTheme.blue
            b.configuration = cfg ?? UIButton.Configuration.filled()
            chips.addArrangedSubview(b)
        }

        let serverCard = makeCard(title: "连接配置", rows: [
            styledRow("WS", wsField), styledRow("API", apiField), styledRow("Demo", demoField),
        ])
        let accountCard = makeCard(title: "选择演示账号（或输入任意 UID）", rows: [
            fieldRow("UID", uidField), chips, tokenField,
        ])

        let loginBtn = makeButton("获取 Token 并进入", filled: true) { [weak self] in self?.startLogin(autoFetch: true) }
        loginBtn.heightAnchor.constraint(equalToConstant: 52).isActive = true
        loginBtn.titleLabel?.font = UIFont.boldSystemFont(ofSize: 16)
        let manualBtn = makeButton("使用已填写 JWT 登录") { [weak self] in self?.startLogin(autoFetch: false) }
        manualBtn.heightAnchor.constraint(equalToConstant: 46).isActive = true

        statusLabel.textAlignment = .center

        for v in [logoWrap, titleLabel, subLabel, serverCard, accountCard, loginBtn, manualBtn, statusLabel] {
            stack.addArrangedSubview(v)
        }
        applyLaunchArguments()
    }

    private func styledRow(_ title: String, _ field: UITextField) -> UIView {
        styleInput(field)
        return fieldRow(title, field)
    }

    private func styleInput(_ f: UITextField) {
        f.backgroundColor = StreamTheme.bgChat
        f.layer.cornerRadius = 8
        f.borderStyle = .none
        f.leftView = UIView(frame: CGRect(x: 0, y: 0, width: 8, height: 1))
        f.leftViewMode = .always
        f.heightAnchor.constraint(greaterThanOrEqualToConstant: 38).isActive = true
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
        statusLabel.text = "连接中..."
        statusLabel.textColor = StreamTheme.blue

        Task { @MainActor in
            defer { autoLoginStarted = false }
            do {
                try await model.login(user: uidText, autoFetchToken: autoFetch)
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
