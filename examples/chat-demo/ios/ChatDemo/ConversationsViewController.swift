import UIKit
import IMKit

final class ConversationsViewController: UIViewController {
    private let model: AppModel
    private let tableView = UITableView()
    private let refreshControl = UIRefreshControl()
    private let statusLabel = makeLabel("正在加载会话...", size: 12, color: .secondaryLabel)
    private let searchField = makeField("本地全文搜索关键字（searchLocal）")
    private var conversations: [IMConversation] = []
    private var observers: [NSObjectProtocol] = []

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit { observers.forEach { NotificationCenter.default.removeObserver($0) } }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "会话列表"
        navigationItem.largeTitleDisplayMode = .never
        view.backgroundColor = .systemBackground

        let searchBtn = makeButton("全文搜索") { [weak self] in self?.doSearch() }
        let headerStack = makeVStack(spacing: 6, views: [makeHStack(views: [searchField, searchBtn]), statusLabel])
        headerStack.layoutMargins = UIEdgeInsets(top: 8, left: 12, bottom: 6, right: 12)
        headerStack.isLayoutMarginsRelativeArrangement = true
        let header = UIView(frame: CGRect(x: 0, y: 0, width: view.bounds.width, height: 96))
        header.addSubview(headerStack)
        headerStack.pin(to: header)
        tableView.tableHeaderView = header

        tableView.dataSource = self
        tableView.delegate = self
        tableView.register(UITableViewCell.self, forCellReuseIdentifier: "conv")
        tableView.refreshControl = refreshControl
        refreshControl.addAction(UIAction { [weak self] _ in self?.reload() }, for: .valueChanged)
        let lp = UILongPressGestureRecognizer(target: self, action: #selector(onLongPress(_:)))
        tableView.addGestureRecognizer(lp)

        view.addSubview(tableView)
        tableView.pin(to: view)

        navigationItem.leftBarButtonItem = UIBarButtonItem(title: "退出", style: .plain, target: nil, action: nil)
        navigationItem.leftBarButtonItem = makeBarItem(title: "退出", action: #selector(confirmLogout))
        let addSingle = UIBarButtonItem(title: "单聊", style: .plain, target: nil, action: nil)
        addSingle.action = nil
        navigationItem.rightBarButtonItems = [
            makeBarItem(title: "建群", action: #selector(showNewGroup)),
            makeBarItem(title: "单聊", action: #selector(showNewSingleMenu)),
        ]

        observers.append(NotificationCenter.default.addObserver(forName: AppModel.conversationsChangedNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in await self?.reloadQuiet() }
        })
        observers.append(NotificationCenter.default.addObserver(forName: AppModel.connectionStateNotification, object: nil, queue: .main) { [weak self] note in
            let text = (note.object as? String) ?? ""
            self?.statusLabel.text = "\(self?.conversations.count ?? 0) 个会话 · \(text)"
        })

        reload()
    }

    private func makeBarItem(title: String, action: Selector) -> UIBarButtonItem {
        let b = UIButton(type: .system)
        b.setTitle(title, for: .normal)
        b.addTarget(self, action: action, for: .touchUpInside)
        b.sizeToFit()
        return UIBarButtonItem(customView: b)
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        reload()
    }

    @objc private func confirmLogout() {
        let alert = UIAlertController(title: "退出登录", message: "将调用 client.logout() 并清理推送 token", preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "退出", style: .destructive) { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                await self.model.logout()
                SceneDelegate.shared?.showLogin()
            }
        })
        present(alert, animated: true)
    }

    func reload() {
        let refresh = refreshControl
        Task { @MainActor in
            await reloadQuiet()
            refresh.endRefreshing()
        }
    }

    private func reloadQuiet() async {
        guard let client = model.client else { return }
        do {
            let page = try await client.getConversations(sinceTs: 0, cursor: "", limit: 200)
            let active = page.conversations.filter { !$0.left && $0.status == 1 }
            let closed = page.conversations.filter { $0.left || $0.status != 1 }
            conversations = active.sorted { lhs, rhs in
                if lhs.pinned != rhs.pinned { return lhs.pinned }
                return lhs.lastMsgAt > rhs.lastMsgAt
            } + closed
            tableView.reloadData()
            statusLabel.text = "\(conversations.count) 个会话 · \(model.connectionText)"
        } catch {
            statusLabel.text = "拉取会话失败：\(error.localizedDescription)"
        }
    }

    @objc private func showNewSingleMenu() {
        let sheet = UIAlertController(title: "创建单聊会话 createConversation", message: nil, preferredStyle: .actionSheet)
        for u in ["demoalice", "demobob", "democarol", "demodave"] where u != model.uid {
            sheet.addAction(UIAlertAction(title: u, style: .default) { [weak self] _ in self?.openSingle(peer: u) })
        }
        sheet.addAction(UIAlertAction(title: "手动输入对方 UID", style: .default) { [weak self] _ in self?.promptSingleInput() })
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        present(sheet, animated: true)
    }

    private func promptSingleInput() {
        let alert = UIAlertController(title: "对方 UID", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.placeholder = "如 demobob" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "创建", style: .default) { [weak self] _ in
            if let text = alert.textFields?.first?.text { self?.openSingle(peer: text) }
        })
        present(alert, animated: true)
    }

    private func openSingle(peer: String) {
        let p = peer.trimmingCharacters(in: .whitespaces)
        guard !p.isEmpty, let client = model.client else { return }
        Task { @MainActor in
            do {
                let conv = try await client.createConversation(peerUID: p)
                await reloadQuiet()
                pushChat(conv)
            } catch {
                showMessage("创建单聊失败", error.localizedDescription)
            }
        }
    }

    @objc private func showNewGroup() {
        let alert = UIAlertController(title: "创建群聊 createGroup", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.text = "UIKit 演示群" }
        let defaultMembers = ["demoalice", "demobob", "democarol", "demodave"].filter { $0 != model.uid }.joined(separator: ",")
        alert.addTextField { $0.text = defaultMembers; $0.placeholder = "成员 UID，逗号分隔" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "创建", style: .default) { [weak self] _ in
            guard let self else { return }
            let name = alert.textFields?.first?.text ?? "Demo 群"
            let raw = alert.textFields?.last?.text ?? ""
            let uids = raw.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            Task { @MainActor in
                do {
                    let conv = try await self.model.client?.createGroup(name: name, memberUIDs: uids, avatar: "", notice: "欢迎来到演示群", createReqID: UUID().uuidString)
                    await self.reloadQuiet()
                    if let conv { self.pushChat(conv) }
                } catch {
                    self.showMessage("建群失败", error.localizedDescription)
                }
            }
        })
        present(alert, animated: true)
    }

    private func pushChat(_ conv: IMConversation) {
        navigationController?.pushViewController(ChatViewController(model: model, conversation: conv), animated: true)
    }

    private func doSearch() {
        let kw = (searchField.text ?? "").trimmingCharacters(in: .whitespaces)
        guard !kw.isEmpty, let client = model.client else { return }
        Task { @MainActor in
            do {
                let found = try await client.searchLocal(keyword: kw, cid: "", limit: 30)
                statusLabel.text = "searchLocal('\(kw)') 命中 \(found.count) 条"
                let sheet = UIAlertController(title: "本地搜索命中 \(found.count) 条", message: nil, preferredStyle: .actionSheet)
                for msg in found.prefix(20) {
                    let text = (msg.text ?? "[附件/类型 \(msg.type)]").replacingOccurrences(of: "\n", with: " ")
                    sheet.addAction(UIAlertAction(title: "\(msg.senderUID): \(String(text.prefix(24)))", style: .default) { [weak self] _ in
                        guard let self else { return }
                        let conv = self.conversations.first(where: { $0.cid == msg.cid }) ?? IMConversationPlaceholder.make(cid: msg.cid, type: msg.cid.hasPrefix("g:") ? 2 : 1)
                        self.pushChat(conv)
                    })
                }
                sheet.addAction(UIAlertAction(title: "关闭", style: .cancel))
                sheet.popoverPresentationController?.sourceView = view
                present(sheet, animated: true)
            } catch {
                showMessage("搜索失败", error.localizedDescription)
            }
        }
    }

    @objc private func onLongPress(_ gesture: UILongPressGestureRecognizer) {
        guard gesture.state == .began else { return }
        let pt = gesture.location(in: tableView)
        guard let indexPath = tableView.indexPathForRow(at: pt), indexPath.row < conversations.count else { return }
        let conv = conversations[indexPath.row]
        let sheet = UIAlertController(title: conv.displayName, message: "cid: \(conv.cid)", preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: conv.pinned ? "取消置顶" : "会话置顶 setConversationPinned", style: .default) { [weak self] _ in
            Task { @MainActor in
                try? await self?.model.client?.setConversationPinned(cid: conv.cid, pinned: !conv.pinned)
                self?.reload()
            }
        })
        sheet.addAction(UIAlertAction(title: conv.muted ? "关闭免打扰" : "会话免打扰 setConversationMuted", style: .default) { [weak self] _ in
            Task { @MainActor in
                try? await self?.model.client?.setConversationMuted(cid: conv.cid, muted: !conv.muted)
                self?.reload()
            }
        })
        sheet.addAction(UIAlertAction(title: "标记已读 markRead", style: .default) { [weak self] _ in
            Task { @MainActor in
                _ = try? await self?.model.client?.markRead(cid: conv.cid, seq: conv.maxSeq)
                self?.reload()
            }
        })
        sheet.addAction(UIAlertAction(title: "清空聊天记录 clearHistory", style: .destructive) { [weak self] _ in
            Task { @MainActor in
                do { try await self?.model.client?.clearHistory(cid: conv.cid) } catch {}
                self?.reload()
            }
        })
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        present(sheet, animated: true)
    }

    func showMessage(_ title: String, _ msg: String) {
        let alert = UIAlertController(title: title, message: msg, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "好", style: .default))
        present(alert, animated: true)
    }
}

private enum IMConversationPlaceholder {
    static func make(cid: String, type: Int) -> IMConversation {
        // 搜索结果跳转时使用会话列表里最新数据；若不在列表则创建轻量会话对象
        if let data = makePlaceholderWire(cid: cid, type: type) {
            return IMConversation(data: data)
        }
        fatalError("unreachable")
    }

    private static func makePlaceholderWire(cid: String, type: Int) -> Data? {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, UInt64(type))
        return w.data
    }
}

extension ConversationsViewController: UITableViewDataSource, UITableViewDelegate {
    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { conversations.count }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "conv", for: indexPath)
        let c = conversations[indexPath.row]
        let closedTag = (c.left || c.status != 1) ? "（已解散/退出）" : ""
        cell.textLabel?.text = (c.pinned ? "📌 " : "") + c.displayName + closedTag + (c.muted ? " 🔕" : "")
        let preview = c.lastMsg?.text ?? (c.type == 2 ? "[群聊]" : "点击开始聊天")
        cell.detailTextLabel?.text = c.unreadCount > 0 ? "[未读 \(c.unreadCount)] \(preview)" : preview
        cell.detailTextLabel?.numberOfLines = 1
        cell.accessoryType = .disclosureIndicator
        return cell
    }

    func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        tableView.deselectRow(at: indexPath, animated: true)
        pushChat(conversations[indexPath.row])
    }
}
