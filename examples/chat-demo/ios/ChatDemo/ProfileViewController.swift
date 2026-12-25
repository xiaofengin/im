import UIKit
import IMKit

final class ProfileViewController: UIViewController {
    private let model: AppModel
    private let infoLabel = makeLabel("", size: 14, lines: 0)
    private let stateLabel = makeLabel("", size: 13, color: .secondaryLabel, lines: 0)
    private var observers: [NSObjectProtocol] = []

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit { observers.forEach { NotificationCenter.default.removeObserver($0) } }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "我的"
        view.backgroundColor = .systemGroupedBackground

        let refreshBtn = makeButton("重新从 imdemo 获取 Token") { [weak self] in self?.refreshToken() }
        let reloginBtn = makeButton("模拟 token 过期后重新连接（login）") { [weak self] in
            Task {
                guard let self else { return }
                do {
                    self.model.token = try await self.model.fetchTokenAsync(for: self.model.uid)
                    try await self.model.client?.login(uid: self.model.uid)
                    self.stateLabel.text = "重新调用 login() 成功"
                } catch { self.stateLabel.text = "重登失败：\(error.localizedDescription)" }
            }
        }
        let pushPermBtn = makeButton("请求系统通知权限并注册 APNs") { [weak self] in
            self?.model.requestPushPermission()
            self?.stateLabel.text = "已触发系统通知权限请求与 APNs 注册"
        }
        let pushClearBtn = makeButton("清除 APNs 推送绑定 clearPushToken") { [weak self] in
            guard let self else { return }
            Task {
                try? await self.model.client?.clearPushToken(provider: "apns")
                self.stateLabel.text = "已清除 APNs 推送绑定"
            }
        }
        let logoutBtn = makeButton("退出登录（logout）") { [weak self] in
            guard let self else { return }
            Task {
                await self.model.logout()
                SceneDelegate.shared?.showLogin()
            }
        }

        let card = makeCard(title: "当前账号与 SDK 状态", rows: [
            infoLabel, stateLabel, refreshBtn, pushPermBtn, reloginBtn, pushClearBtn,
            makeLabel("断网恢复、多端登录互踢、离线同步等能力可在“SDK 工具箱”里模拟断网/恢复体验。", size: 12, color: .secondaryLabel),
        ])
        let outer = makeVStack(spacing: 16, views: [card, logoutBtn])
        view.addSubview(outer)
        NSLayoutConstraint.activate([
            outer.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 16),
            outer.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
            outer.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
        ])

        observers.append(NotificationCenter.default.addObserver(forName: AppModel.connectionStateNotification, object: nil, queue: .main) { [weak self] note in
            self?.stateLabel.text = (note.object as? String) ?? ""
        })
        refreshLabels()
    }

    private func refreshLabels() {
        infoLabel.text = "UID: \(model.uid)\nToken 长度: \(model.token.count) 字符（24h 有效）\nWS: \(model.wsURL)\nREST: \(model.apiURL)"
        stateLabel.text = model.connectionText
    }

    private func refreshToken() {
        Task { @MainActor in
            do {
                model.token = try await model.fetchTokenAsync(for: model.uid)
                refreshLabels()
                stateLabel.text = "已重新获取 JWT（TokenProvider 下次读取即生效）"
            } catch {
                stateLabel.text = "获取 Token 失败：\(error.localizedDescription)"
            }
        }
    }
}
