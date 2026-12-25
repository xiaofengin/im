import UIKit
import IMKit

/// 参考 stream-chat-swift ChatChannelListVC：大标题、圆角搜索框、筛选胶囊、头像+在线点、未读蓝标、右下悬浮 + 按钮与左滑操作。
final class ConversationsViewController: UIViewController {
    private let model: AppModel
    private let tableView = UITableView(frame: .zero, style: .plain)
    private let refreshControl = UIRefreshControl()
    private let searchField = makeField("搜索会话或消息")
    private let statusLabel = makeLabel("加载中...", size: 11.5, color: StreamTheme.textSub)
    private var pills: [UIButton] = []
    private var filterIndex = 0 // 0 全部, 1 单聊, 2 群聊
    private var conversations: [IMConversation] = []
    private var observers: [NSObjectProtocol] = []
    private var autoOpenedPeer = false

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit { observers.forEach { NotificationCenter.default.removeObserver($0) } }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = StreamTheme.bgList

        // 自定义顶部大标题区（纯显式约束，避免 StackView 压缩错位）
        let header = UIView()
        header.backgroundColor = .white
        let titleLabel = makeLabel("聊天", size: 30, bold: true, color: StreamTheme.textMain)
        let onlineDot = UIView()
        onlineDot.backgroundColor = StreamTheme.online
        onlineDot.layer.cornerRadius = 4
        statusLabel.font = UIFont.systemFont(ofSize: 12)
        statusLabel.text = "在线"
        statusLabel.textColor = StreamTheme.textSub
        let composeBtn = UIButton(type: .system)
        composeBtn.setImage(UIImage(systemName: "square.and.pencil", withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .medium)), for: .normal)
        composeBtn.tintColor = StreamTheme.blue
        composeBtn.addAction(UIAction { [weak self] _ in self?.presentNewChat() }, for: .touchUpInside)

        // 搜索框（圆角灰底 + 放大镜图标）
        let searchBox = UIView()
        searchBox.backgroundColor = StreamTheme.bubbleOther
        searchBox.layer.cornerRadius = 10
        let icon = UIImageView(image: UIImage(systemName: "magnifyingglass"))
        icon.tintColor = StreamTheme.textSub
        searchField.borderStyle = .none
        searchField.backgroundColor = .clear
        searchField.font = UIFont.systemFont(ofSize: 15)
        searchField.delegate = self
        searchField.addTarget(self, action: #selector(searchTextChanged), for: .editingChanged)

        let pillsRow = UIView()
        pillsRow.backgroundColor = .white
        for (idx, title) in ["全部", "单聊", "群聊"].enumerated() {
            var cfg = UIButton.Configuration.filled()
            cfg.title = title
            cfg.cornerStyle = .capsule
            cfg.contentInsets = NSDirectionalEdgeInsets(top: 4, leading: 14, bottom: 4, trailing: 14)
            let b = UIButton(configuration: cfg)
            b.titleLabel?.font = UIFont.systemFont(ofSize: 13, weight: .medium)
            b.addAction(UIAction { [weak self] _ in
                self?.filterIndex = idx
                self?.updatePills()
                self?.tableView.reloadData()
            }, for: .touchUpInside)
            pills.append(b)
            pillsRow.addSubview(b)
        }

        for v in [titleLabel, onlineDot, statusLabel, composeBtn] { header.addSubview(v) }
        for v in [icon, searchField] { searchBox.addSubview(v) }
        [header, searchBox, pillsRow].forEach { v in view.addSubview(v); v.translatesAutoresizingMaskIntoConstraints = false }
        [titleLabel, onlineDot, statusLabel, composeBtn, icon, searchField].forEach { $0.translatesAutoresizingMaskIntoConstraints = false }
        pills.forEach { $0.translatesAutoresizingMaskIntoConstraints = false }

        NSLayoutConstraint.activate([
            header.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            header.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            header.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            header.heightAnchor.constraint(equalToConstant: 48),
            titleLabel.leadingAnchor.constraint(equalTo: header.leadingAnchor, constant: 20),
            titleLabel.centerYAnchor.constraint(equalTo: header.centerYAnchor),
            onlineDot.leadingAnchor.constraint(equalTo: titleLabel.trailingAnchor, constant: 12),
            onlineDot.centerYAnchor.constraint(equalTo: titleLabel.centerYAnchor),
            onlineDot.widthAnchor.constraint(equalToConstant: 8),
            onlineDot.heightAnchor.constraint(equalToConstant: 8),
            statusLabel.leadingAnchor.constraint(equalTo: onlineDot.trailingAnchor, constant: 5),
            statusLabel.centerYAnchor.constraint(equalTo: titleLabel.centerYAnchor),
            composeBtn.trailingAnchor.constraint(equalTo: header.trailingAnchor, constant: -20),
            composeBtn.centerYAnchor.constraint(equalTo: titleLabel.centerYAnchor),
            composeBtn.widthAnchor.constraint(equalToConstant: 34),
            composeBtn.heightAnchor.constraint(equalToConstant: 34),

            searchBox.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 2),
            searchBox.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
            searchBox.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            searchBox.heightAnchor.constraint(equalToConstant: 38),
            icon.leadingAnchor.constraint(equalTo: searchBox.leadingAnchor, constant: 10),
            icon.centerYAnchor.constraint(equalTo: searchBox.centerYAnchor),
            icon.widthAnchor.constraint(equalToConstant: 18),
            searchField.leadingAnchor.constraint(equalTo: icon.trailingAnchor, constant: 8),
            searchField.trailingAnchor.constraint(equalTo: searchBox.trailingAnchor, constant: -10),
            searchField.topAnchor.constraint(equalTo: searchBox.topAnchor, constant: 4),
            searchField.bottomAnchor.constraint(equalTo: searchBox.bottomAnchor, constant: -4),

            pillsRow.topAnchor.constraint(equalTo: searchBox.bottomAnchor, constant: 10),
            pillsRow.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            pillsRow.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            pillsRow.heightAnchor.constraint(equalToConstant: 32),
        ])
        if pills.count == 3 {
            NSLayoutConstraint.activate([
                pills[0].leadingAnchor.constraint(equalTo: pillsRow.leadingAnchor, constant: 16),
                pills[0].topAnchor.constraint(equalTo: pillsRow.topAnchor),
                pills[0].bottomAnchor.constraint(equalTo: pillsRow.bottomAnchor),
                pills[1].leadingAnchor.constraint(equalTo: pills[0].trailingAnchor, constant: 8),
                pills[1].topAnchor.constraint(equalTo: pillsRow.topAnchor),
                pills[1].bottomAnchor.constraint(equalTo: pillsRow.bottomAnchor),
                pills[2].leadingAnchor.constraint(equalTo: pills[1].trailingAnchor, constant: 8),
                pills[2].topAnchor.constraint(equalTo: pillsRow.topAnchor),
                pills[2].bottomAnchor.constraint(equalTo: pillsRow.bottomAnchor),
            ])
        }

        view.addSubview(tableView)
        tableView.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            tableView.topAnchor.constraint(equalTo: pillsRow.bottomAnchor, constant: 8),
            tableView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            tableView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            tableView.bottomAnchor.constraint(equalTo: view.bottomAnchor),
        ])

        // 悬浮 + 按钮
        let fab = UIButton(type: .system)
        fab.backgroundColor = StreamTheme.blue
        fab.setImage(UIImage(systemName: "plus", withConfiguration: UIImage.SymbolConfiguration(pointSize: 22, weight: .semibold)), for: .normal)
        fab.tintColor = .white
        fab.layer.cornerRadius = 28
        fab.layer.shadowColor = StreamTheme.blue.cgColor
        fab.layer.shadowOpacity = 0.35
        fab.layer.shadowRadius = 10
        fab.layer.shadowOffset = CGSize(width: 0, height: 5)
        fab.addAction(UIAction { [weak self] _ in self?.presentNewChat() }, for: .touchUpInside)
        view.addSubview(fab)
        fab.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            fab.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -22),
            fab.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor, constant: -24),
            fab.widthAnchor.constraint(equalToConstant: 56),
            fab.heightAnchor.constraint(equalToConstant: 56),
        ])

        tableView.dataSource = self
        tableView.delegate = self
        tableView.separatorInset = UIEdgeInsets(top: 0, left: 80, bottom: 0, right: 0)
        tableView.rowHeight = 78
        tableView.register(StreamChannelCell.self, forCellReuseIdentifier: "channel")
        tableView.refreshControl = refreshControl
        refreshControl.addAction(UIAction { [weak self] _ in self?.reload() }, for: .valueChanged)
        let lp = UILongPressGestureRecognizer(target: self, action: #selector(onLongPress(_:)))
        tableView.addGestureRecognizer(lp)

        updatePills()
        observers.append(NotificationCenter.default.addObserver(forName: AppModel.conversationsChangedNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in await self?.reloadQuiet() }
        })
        observers.append(NotificationCenter.default.addObserver(forName: AppModel.connectionStateNotification, object: nil, queue: .main) { [weak self] note in
            let text = (note.object as? String) ?? ""
            self?.statusLabel.text = text.contains("state=4") ? "在线" : text
            self?.statusLabel.textColor = text.contains("state=4") ? StreamTheme.online : StreamTheme.textSub
        })

        reload()
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        navigationController?.setNavigationBarHidden(true, animated: animated)
        reload()
        openLaunchPeerIfNeeded()
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        navigationController?.setNavigationBarHidden(false, animated: animated)
    }

    private func openLaunchPeerIfNeeded() {
        let args = ProcessInfo.processInfo.arguments
        guard !autoOpenedPeer, let i = args.firstIndex(of: "-demo-open-peer"), i + 1 < args.count else { return }
        autoOpenedPeer = true
        let peer = args[i + 1]
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { [weak self] in self?.openSingle(peer: peer) }
    }

    private func updatePills() {
        for (idx, b) in pills.enumerated() {
            var cfg = b.configuration
            cfg?.background.backgroundColor = idx == filterIndex ? StreamTheme.blue : StreamTheme.bubbleOther
            cfg?.baseForegroundColor = idx == filterIndex ? .white : StreamTheme.textMain
            b.configuration = cfg ?? UIButton.Configuration.filled()
        }
    }

    func visibleConversations() -> [IMConversation] {
        let q = (searchField.text ?? "").trimmingCharacters(in: .whitespaces).lowercased()
        return conversations.filter { c in
            if filterIndex == 1 && c.type != 1 { return false }
            if filterIndex == 2 && c.type != 2 { return false }
            if q.isEmpty { return true }
            return c.displayName.lowercased().contains(q) || (c.lastMsg?.text?.lowercased().contains(q) ?? false)
        }
    }

    func reload() {
        let r = refreshControl
        Task { @MainActor in
            await reloadQuiet()
            r.endRefreshing()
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
            statusLabel.text = "在线"
            statusLabel.textColor = StreamTheme.online
        } catch {
            statusLabel.text = "连接重试中"
            statusLabel.textColor = StreamTheme.textSub
        }
    }

    private func presentNewChat() {
        let vc = NewChatViewController(model: model) { [weak self] conv in
            guard let self else { return }
            Task { @MainActor in await self.reloadQuiet() }
            self.pushChat(conv)
        }
        let nav = UINavigationController(rootViewController: vc)
        present(nav, animated: true)
    }

    private func pushChat(_ conv: IMConversation) {
        navigationController?.pushViewController(ChatViewController(model: model, conversation: conv), animated: true)
    }

    private func openSingle(peer: String) {
        let p = peer.trimmingCharacters(in: .whitespaces)
        guard !p.isEmpty, let client = model.client else { return }
        Task { @MainActor in
            if let conv = try? await client.createConversation(peerUID: p) {
                await reloadQuiet()
                pushChat(conv)
            }
        }
    }

    @objc private func searchTextChanged() {
        tableView.reloadData()
    }

    private func runFTSSearch() {
        let kw = (searchField.text ?? "").trimmingCharacters(in: .whitespaces)
        guard !kw.isEmpty, let client = model.client else { return }
        Task { @MainActor in
            let found = (try? await client.searchLocal(keyword: kw, limit: 40)) ?? []
            let alert = UIAlertController(title: "消息搜索「\(kw)」", message: "命中 \(found.count) 条（searchLocal）", preferredStyle: .actionSheet)
            for msg in found.prefix(12) {
                let text = (msg.text ?? "[附件]").replacingOccurrences(of: "\n", with: " ")
                alert.addAction(UIAlertAction(title: "\(msg.senderUID): \(String(text.prefix(20)))", style: .default) { [weak self] _ in
                    guard let self, let conv = self.conversations.first(where: { $0.cid == msg.cid }) else { return }
                    self.pushChat(conv)
                })
            }
            alert.addAction(UIAlertAction(title: "关闭", style: .cancel))
            alert.popoverPresentationController?.sourceView = view
            present(alert, animated: true)
        }
    }

    @objc private func onLongPress(_ gesture: UILongPressGestureRecognizer) {
        guard gesture.state == .began else { return }
        let list = visibleConversations()
        let idx = tableView.indexPathForRow(at: gesture.location(in: tableView))?.row ?? -1
        guard idx >= 0 && idx < list.count else { return }
        let conv = list[idx]
        let sheet = UIAlertController(title: conv.displayName, message: nil, preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: conv.pinned ? "取消置顶" : "置顶会话", style: .default) { [weak self] _ in
            Task { try? await self?.model.client?.setConversationPinned(cid: conv.cid, pinned: !conv.pinned); self?.reload() }
        })
        sheet.addAction(UIAlertAction(title: conv.muted ? "取消免打扰" : "免打扰", style: .default) { [weak self] _ in
            Task { try? await self?.model.client?.setConversationMuted(cid: conv.cid, muted: !conv.muted); self?.reload() }
        })
        sheet.addAction(UIAlertAction(title: "标记已读", style: .default) { [weak self] _ in
            Task { _ = try? await self?.model.client?.markRead(cid: conv.cid, seq: conv.maxSeq); self?.reload() }
        })
        sheet.addAction(UIAlertAction(title: "清空记录", style: .destructive) { [weak self] _ in
            Task { try? await self?.model.client?.clearHistory(cid: conv.cid); self?.reload() }
        })
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        present(sheet, animated: true)
    }

    func runFTSFromKeyboard() {
        runFTSSearch()
    }
}

extension ConversationsViewController: UISearchBarDelegate, UITextFieldDelegate {
    func textFieldShouldReturn(_ textField: UITextField) -> Bool {
        textField.resignFirstResponder()
        runFTSFromKeyboard()
        return true
    }
}

extension ConversationsViewController: UITableViewDataSource, UITableViewDelegate {
    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { visibleConversations().count }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "channel", for: indexPath) as! StreamChannelCell
        cell.configure(conversation: visibleConversations()[indexPath.row], selfUID: model.uid)
        return cell
    }

    func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        tableView.deselectRow(at: indexPath, animated: true)
        pushChat(visibleConversations()[indexPath.row])
    }

    func tableView(_ tableView: UITableView, trailingSwipeActionsConfigurationForRowAt indexPath: IndexPath) -> UISwipeActionsConfiguration? {
        let conv = visibleConversations()[indexPath.row]
        let clear = UIContextualAction(style: .destructive, title: "清空") { [weak self] _, _, done in
            Task { try? await self?.model.client?.clearHistory(cid: conv.cid); self?.reload(); done(true) }
        }
        let pin = UIContextualAction(style: .normal, title: conv.pinned ? "取消置顶" : "置顶") { [weak self] _, _, done in
            Task { try? await self?.model.client?.setConversationPinned(cid: conv.cid, pinned: !conv.pinned); self?.reload(); done(true) }
        }
        pin.backgroundColor = StreamTheme.blue
        let mute = UIContextualAction(style: .normal, title: conv.muted ? "取消免打扰" : "免打扰") { [weak self] _, _, done in
            Task { try? await self?.model.client?.setConversationMuted(cid: conv.cid, muted: !conv.muted); self?.reload(); done(true) }
        }
        mute.backgroundColor = UIColor.systemOrange
        let cfg = UISwipeActionsConfiguration(actions: [clear, mute, pin])
        return cfg
    }
}

/// Stream 频道列表 Cell：52 圆形头像 + 标题/摘要 + 右侧时间/未读胶囊徽标。
final class StreamChannelCell: UITableViewCell {
    private let avatar = AvatarView()
    private let titleLabel = makeLabel("", size: 16, bold: true, color: StreamTheme.textMain)
    private let previewLabel = makeLabel("", size: 13.5, color: StreamTheme.textSub)
    private let timeLabel = makeLabel("", size: 12, color: StreamTheme.textSub)
    private let badgeLabel = makeLabel("", size: 11, bold: true, color: .white)

    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .default
        backgroundColor = .white
        badgeLabel.textAlignment = .center
        badgeLabel.backgroundColor = StreamTheme.blue
        badgeLabel.layer.cornerRadius = 10
        badgeLabel.layer.masksToBounds = true

        let textCol = makeVStack(spacing: 5, views: [titleLabel, previewLabel])
        let rightCol = makeVStack(spacing: 6)
        rightCol.alignment = .trailing
        rightCol.addArrangedSubview(timeLabel)
        rightCol.addArrangedSubview(badgeLabel)
        badgeLabel.widthAnchor.constraint(greaterThanOrEqualToConstant: 20).isActive = true
        badgeLabel.heightAnchor.constraint(equalToConstant: 20).isActive = true

        let row = makeHStack(spacing: 12, views: [avatar, textCol, rightCol])
        contentView.addSubview(row)
        row.pin(to: contentView, top: 10, bottom: -10, leading: 16, trailing: -16)
        avatar.widthAnchor.constraint(equalToConstant: 52).isActive = true
        avatar.heightAnchor.constraint(equalToConstant: 52).isActive = true
        titleLabel.lineBreakMode = .byTruncatingTail
        previewLabel.lineBreakMode = .byTruncatingTail
        titleLabel.numberOfLines = 1
        previewLabel.numberOfLines = 1
        titleLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        previewLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        textCol.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        rightCol.setContentHuggingPriority(.required, for: .horizontal)
        rightCol.setContentCompressionResistancePriority(.required, for: .horizontal)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func configure(conversation c: IMConversation, selfUID: String) {
        let closed = c.left || c.status != 1
        avatar.configure(title: c.displayName, size: 52, isGroup: c.type == 2, online: !closed && c.type == 1)
        titleLabel.text = (c.pinned ? "📌 " : "") + c.displayName + (c.muted ? " 静音" : "") + (closed ? "（已解散）" : "")
        titleLabel.textColor = closed ? StreamTheme.textSub : StreamTheme.textMain
        let preview = c.lastMsg?.text ?? (c.type == 2 ? "群聊会话，点击开始聊天" : "发消息开始聊天吧")
        previewLabel.text = preview
        timeLabel.text = StreamTheme.relativeTime(ms: c.lastMsgAt)
        badgeLabel.isHidden = c.unreadCount == 0 || closed
        badgeLabel.text = c.unreadCount > 99 ? "99+" : "\(c.unreadCount)"
    }
}
