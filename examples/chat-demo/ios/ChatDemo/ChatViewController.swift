import UIKit
import PhotosUI
import IMKit

/// 参考 stream-chat-swift MessageList：自定义头像+副标题导航头、分组蓝/灰气泡、日期分隔胶囊、胶囊输入框与蓝色圆形发送键。
final class ChatViewController: UIViewController, PHPickerViewControllerDelegate {
    private let model: AppModel
    private let conversation: IMConversation
    private let tableView = UITableView(frame: .zero, style: .plain)
    private let statusLabel = makeLabel("", size: 11, color: StreamTheme.textSub, lines: 2)
    private let progressView = UIProgressView(progressViewStyle: .bar)
    private let draftField = makeField("输入消息")
    private var messages: [IMMessage] = []
    private var rows: [StreamChatRow] = []
    private var peerReadSeq: UInt64 = 0
    private var currentUploadTaskID = ""
    private var observers: [NSObjectProtocol] = []
    private var reloading = false
    private var bottomBarBottom: NSLayoutConstraint?
    private var sendButton = UIButton(type: .system)

    init(model: AppModel, conversation: IMConversation) {
        self.model = model
        self.conversation = conversation
        super.init(nibName: nil, bundle: nil)
        self.hidesBottomBarWhenPushed = true
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit {
        observers.forEach { NotificationCenter.default.removeObserver($0) }
        NotificationCenter.default.removeObserver(self)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = StreamTheme.bgChat
        navigationItem.largeTitleDisplayMode = .never

        // 自定义标题：头像 + 标题 + 在线/成员副标题
        let avatar = AvatarView()
        avatar.configure(title: conversation.displayName, size: 34, isGroup: conversation.type == 2, online: conversation.type == 1)
        let titleLabel = makeLabel(conversation.displayName, size: 16, bold: true, color: StreamTheme.textMain)
        let subLabel = makeLabel(conversation.type == 2 ? "\(conversation.memberCount > 0 ? Int(conversation.memberCount) : 3) 名成员" : "● 在线", size: 11,
                                 color: conversation.type == 2 ? StreamTheme.textSub : StreamTheme.online)
        let textCol = makeVStack(spacing: 1, views: [titleLabel, subLabel])
        let titleStack = makeHStack(spacing: 8, views: [avatar, textCol])
        let titleBtn = UIButton(type: .system)
        titleBtn.addSubview(titleStack)
        titleStack.pin(to: titleBtn)
        titleBtn.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            if self.conversation.type == 2 { self.navigationController?.pushViewController(GroupManageViewController(model: self.model, cid: self.conversation.cid), animated: true) }
        }, for: .touchUpInside)
        navigationItem.titleView = titleBtn

        navigationItem.rightBarButtonItem = UIBarButtonItem(image: UIImage(systemName: "ellipsis"), style: .plain, target: self, action: #selector(showMoreMenu))
        navigationItem.rightBarButtonItem?.tintColor = StreamTheme.blue

        tableView.dataSource = self
        tableView.delegate = self
        tableView.separatorStyle = .none
        tableView.backgroundColor = .clear
        tableView.keyboardDismissMode = .interactive
        tableView.allowsSelection = false
        tableView.register(StreamMessageCell.self, forCellReuseIdentifier: "stream-msg")
        tableView.register(StreamDateCell.self, forCellReuseIdentifier: "stream-date")
        tableView.contentInset = UIEdgeInsets(top: 8, left: 0, bottom: 6, right: 0)
        let lp = UILongPressGestureRecognizer(target: self, action: #selector(onLongPress(_:)))
        tableView.addGestureRecognizer(lp)

        // 输入栏：白底卡片容器 + 圆形 + 按钮 + 胶囊输入框 + 蓝色圆形发送键
        let composer = UIView()
        composer.backgroundColor = .white
        let border = UIView()
        border.backgroundColor = StreamTheme.border
        composer.addSubview(border)
        border.translatesAutoresizingMaskIntoConstraints = false

        let plusBtn = UIButton(type: .system)
        plusBtn.backgroundColor = StreamTheme.blueSoft
        plusBtn.layer.cornerRadius = 19
        plusBtn.tintColor = StreamTheme.blue
        plusBtn.setImage(UIImage(systemName: "plus", withConfiguration: UIImage.SymbolConfiguration(pointSize: 18, weight: .semibold)), for: .normal)
        plusBtn.addAction(UIAction { [weak self] _ in self?.showAttachmentMenu() }, for: .touchUpInside)

        let pillBox = UIView()
        pillBox.backgroundColor = StreamTheme.bgChat
        pillBox.layer.cornerRadius = 20
        pillBox.layer.borderWidth = 1
        pillBox.layer.borderColor = StreamTheme.border.cgColor
        pillBox.addSubview(draftField)
        draftField.borderStyle = .none
        draftField.backgroundColor = .clear
        draftField.font = UIFont.systemFont(ofSize: 15)
        draftField.delegate = self
        draftField.placeholder = "写消息…"

        sendButton = UIButton(type: .system)
        sendButton.backgroundColor = StreamTheme.blue
        sendButton.layer.cornerRadius = 19
        sendButton.tintColor = .white
        sendButton.setImage(UIImage(systemName: "arrow.up", withConfiguration: UIImage.SymbolConfiguration(pointSize: 17, weight: .bold)), for: .normal)
        sendButton.addAction(UIAction { [weak self] _ in Task { await self?.sendDraft() } }, for: .touchUpInside)

        pillBox.translatesAutoresizingMaskIntoConstraints = false
        plusBtn.translatesAutoresizingMaskIntoConstraints = false
        sendButton.translatesAutoresizingMaskIntoConstraints = false
        draftField.translatesAutoresizingMaskIntoConstraints = false

        composer.addSubview(plusBtn)
        composer.addSubview(pillBox)
        composer.addSubview(sendButton)

        statusLabel.text = ""
        progressView.translatesAutoresizingMaskIntoConstraints = false
        progressView.tintColor = StreamTheme.blue
        progressView.isHidden = true

        NSLayoutConstraint.activate([
            border.topAnchor.constraint(equalTo: composer.topAnchor),
            border.leadingAnchor.constraint(equalTo: composer.leadingAnchor),
            border.trailingAnchor.constraint(equalTo: composer.trailingAnchor),
            border.heightAnchor.constraint(equalToConstant: 0.5),
            plusBtn.leadingAnchor.constraint(equalTo: composer.leadingAnchor, constant: 12),
            plusBtn.bottomAnchor.constraint(equalTo: composer.safeAreaLayoutGuide.bottomAnchor, constant: -10),
            plusBtn.widthAnchor.constraint(equalToConstant: 38),
            plusBtn.heightAnchor.constraint(equalToConstant: 38),
            pillBox.leadingAnchor.constraint(equalTo: plusBtn.trailingAnchor, constant: 10),
            pillBox.centerYAnchor.constraint(equalTo: plusBtn.centerYAnchor),
            pillBox.heightAnchor.constraint(equalToConstant: 40),
            sendButton.leadingAnchor.constraint(equalTo: pillBox.trailingAnchor, constant: 10),
            sendButton.trailingAnchor.constraint(equalTo: composer.trailingAnchor, constant: -12),
            sendButton.centerYAnchor.constraint(equalTo: plusBtn.centerYAnchor),
            sendButton.widthAnchor.constraint(equalToConstant: 38),
            sendButton.heightAnchor.constraint(equalToConstant: 38),
            draftField.leadingAnchor.constraint(equalTo: pillBox.leadingAnchor, constant: 14),
            draftField.trailingAnchor.constraint(equalTo: pillBox.trailingAnchor, constant: -12),
            draftField.centerYAnchor.constraint(equalTo: pillBox.centerYAnchor),
        ])

        let toastBox = UIView()
        toastBox.backgroundColor = UIColor.black.withAlphaComponent(0.78)
        toastBox.layer.cornerRadius = 12
        toastBox.layer.masksToBounds = true
        toastBox.isHidden = true
        toastBox.addSubview(statusLabel)
        statusLabel.textColor = .white
        statusLabel.textAlignment = .center
        view.addSubview(tableView)
        tableView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(composer)
        view.addSubview(toastBox)
        view.addSubview(progressView)
        composer.translatesAutoresizingMaskIntoConstraints = false
        toastBox.translatesAutoresizingMaskIntoConstraints = false
        statusLabel.translatesAutoresizingMaskIntoConstraints = false
        self.toastBox = toastBox
        NSLayoutConstraint.activate([
            toastBox.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            toastBox.bottomAnchor.constraint(equalTo: composer.topAnchor, constant: -12),
            toastBox.widthAnchor.constraint(lessThanOrEqualTo: view.widthAnchor, constant: -40),
            toastBox.heightAnchor.constraint(greaterThanOrEqualToConstant: 32),
            statusLabel.centerXAnchor.constraint(equalTo: toastBox.centerXAnchor),
            statusLabel.topAnchor.constraint(equalTo: toastBox.topAnchor, constant: 8),
            statusLabel.bottomAnchor.constraint(equalTo: toastBox.bottomAnchor, constant: -8),
            statusLabel.leadingAnchor.constraint(greaterThanOrEqualTo: toastBox.leadingAnchor, constant: 14),
            statusLabel.trailingAnchor.constraint(lessThanOrEqualTo: toastBox.trailingAnchor, constant: -14),
        ])
        progressView.translatesAutoresizingMaskIntoConstraints = false

        // 状态与进度悬浮在列表上方底部（不挡气泡）
        statusLabel.isHidden = true
        bottomBarBottom = composer.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor)
        NSLayoutConstraint.activate([
            composer.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            composer.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            bottomBarBottom!,
            composer.heightAnchor.constraint(equalToConstant: 60),
            tableView.topAnchor.constraint(equalTo: view.topAnchor),
            tableView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            tableView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            tableView.bottomAnchor.constraint(equalTo: composer.topAnchor),
            progressView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            progressView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            progressView.bottomAnchor.constraint(equalTo: composer.topAnchor, constant: 0),
        ])
        progressView.heightAnchor.constraint(equalToConstant: 2.5).isActive = true

        NotificationCenter.default.addObserver(self, selector: #selector(keyboardWillChange(_:)), name: UIResponder.keyboardWillChangeFrameNotification, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(keyboardWillHide(_:)), name: UIResponder.keyboardWillHideNotification, object: nil)
        observers.append(NotificationCenter.default.addObserver(forName: AppModel.newEventNotification, object: conversation.cid, queue: .main) { [weak self] note in
            if (note.userInfo?["pushOpen"] as? Bool) == true { return }
            Task { @MainActor in await self?.reload(fromRemote: true) }
        })

        model.client?.setUploadProgress { [weak self] taskID, sent, total in
            Task { @MainActor in
                guard let self else { return }
                self.currentUploadTaskID = taskID
                self.progressView.isHidden = false
                if total > 0 { self.progressView.setProgress(Float(sent) / Float(total), animated: true) }
            }
        }

        Task { await reload(fromRemote: true) }
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        model.client?.setUploadProgress { _, _, _ in }
    }

    private var toastBox: UIView?
    private func toast(_ text: String) {
        statusLabel.isHidden = false
        toastBox?.isHidden = false
        statusLabel.text = text
        DispatchQueue.main.asyncAfter(deadline: .now() + 3.0) { [weak self] in
            self?.toastBox?.isHidden = true
            self?.statusLabel.isHidden = true
        }
    }

    @objc private func keyboardWillChange(_ note: Notification) {
        guard let userInfo = note.userInfo, let frame = userInfo[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect else { return }
        let overlap = max(0, view.bounds.height - view.convert(frame, from: nil).origin.y - view.safeAreaInsets.bottom)
        bottomBarBottom?.constant = -overlap
        UIView.animate(withDuration: 0.25) { self.view.layoutIfNeeded() }
        scrollToBottom(animated: false)
    }

    @objc private func keyboardWillHide(_ note: Notification) {
        bottomBarBottom?.constant = 0
        UIView.animate(withDuration: 0.25) { self.view.layoutIfNeeded() }
    }

    private func buildRows() {
        let sorted = messages.sorted { $0.seq < $1.seq }
        var out: [StreamChatRow] = []
        let cal = Calendar.current
        var prevDay: Date?
        for (i, msg) in sorted.enumerated() {
            let date = Date(timeIntervalSince1970: TimeInterval(msg.createdAt) / 1000.0)
            let day = cal.startOfDay(for: date)
            if prevDay != day {
                out.append(.date(Self.dayLabel(day)))
                prevDay = day
            }
            let prevMsg = i > 0 ? sorted[i - 1] : nil
            let nextMsg = i + 1 < sorted.count ? sorted[i + 1] : nil
            let samePrev: Bool = {
                guard let p = prevMsg, p.senderUID == msg.senderUID, p.status != 2 else { return false }
                let pd = Date(timeIntervalSince1970: TimeInterval(p.createdAt) / 1000.0)
                return abs(msg.createdAt - p.createdAt) < 5 * 60 * 1000 && cal.isDate(pd, inSameDayAs: date)
            }()
            let sameNext: Bool = {
                guard let n = nextMsg, n.senderUID == msg.senderUID, n.status != 2 else { return false }
                let nd = Date(timeIntervalSince1970: TimeInterval(n.createdAt) / 1000.0)
                return abs(n.createdAt - msg.createdAt) < 5 * 60 * 1000 && cal.isDate(nd, inSameDayAs: date)
            }()
            let mine = msg.senderUID == model.uid
            let showSender = conversation.type == 2 && !mine && !samePrev
            let isTail = !sameNext
            let showAvatar = !mine && isTail
            out.append(.message(msg, showAvatar: showAvatar, showSender: showSender, isTail: isTail, isRead: msg.seq <= peerReadSeq))
        }
        rows = out
    }

    private static func dayLabel(_ day: Date) -> String {
        let cal = Calendar.current
        if cal.isDateInToday(day) { return "今天" }
        if cal.isDateInYesterday(day) { return "昨天" }
        let f = DateFormatter()
        f.dateFormat = "yyyy年M月d日"
        return f.string(from: day)
    }

    private func reload(fromRemote: Bool) async {
        guard let client = model.client, !reloading else { return }
        reloading = true
        defer { reloading = false }
        let wasNearBottom = tableView.contentOffset.y + tableView.bounds.height >= tableView.contentSize.height - 120
        if fromRemote {
            _ = try? await client.getMessagesRemote(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 100)
        }
        do {
            if let convs = try? await client.getConversations(limit: 100),
               let c = convs.conversations.first(where: { $0.cid == conversation.cid }) {
                peerReadSeq = c.peerReadSeq
            }
            let page = try await client.getMessagesLocal(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 200)
            messages = page.messages
            buildRows()
            tableView.reloadData()
            let last = messages.last
            if let last { _ = try? await client.markRead(cid: conversation.cid, seq: last.seq) }
            if page.expired { toast("更早的消息已过期（startSeq=\(page.startSeq)）") }
            if wasNearBottom || fromRemote { scrollToBottom(animated: false) }
        } catch {
            // 忽略单次刷新错误保持界面
        }
    }

    private func scrollToBottom(animated: Bool) {
        guard !rows.isEmpty else { return }
        let idx = IndexPath(row: rows.count - 1, section: 0)
        tableView.scrollToRow(at: idx, at: .bottom, animated: animated)
    }

    private func loadOlder() async {
        guard let client = model.client else { return }
        let anchor = messages.first?.seq ?? 0
        do {
            let page = try await client.getMessagesRemote(cid: conversation.cid, anchorSeq: anchor, direction: 1, limit: 20)
            let local = try await client.getMessagesLocal(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 300)
            messages = local.messages
            buildRows()
            tableView.reloadData()
            toast(page.expired ? "更早的消息已过期（startSeq=\(page.startSeq)）" : "拉取到 \(page.messages.count) 条历史，hasMore=\(page.hasMore)")
        } catch {
            toast("拉历史失败：\(error.localizedDescription)")
        }
    }

    private func sendDraft() async {
        let text = (draftField.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, let client = model.client else { return }
        draftField.text = ""
        do {
            _ = try await client.sendText(cid: conversation.cid, text: text)
            await reload(fromRemote: false)
        } catch let err as IMError {
            draftField.text = text
            toast("发送失败（\(err.code)）：\(err.message)")
        } catch {
            draftField.text = text
            toast("发送异常：\(error.localizedDescription)")
        }
    }

    @objc private func showMoreMenu() {
        let sheet = UIAlertController(title: conversation.displayName, message: nil, preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: "加载更早消息", style: .default) { [weak self] _ in Task { await self?.loadOlder() } })
        sheet.addAction(UIAlertAction(title: "搜索聊天记录", style: .default) { [weak self] _ in self?.searchInConversation() })
        if conversation.type == 2 {
            sheet.addAction(UIAlertAction(title: "群管理 / 群资料", style: .default) { [weak self] _ in
                guard let self else { return }
                self.navigationController?.pushViewController(GroupManageViewController(model: self.model, cid: self.conversation.cid), animated: true)
            })
            sheet.addAction(UIAlertAction(title: "查看最新群消息已读回执", style: .default) { [weak self] _ in
                guard let seq = self?.messages.last?.seq, let self else { return }
                Task { await self.showReceipt(seq: seq) }
            })
        }
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = navigationController?.navigationBar ?? view
        present(sheet, animated: true)
    }

    private func searchInConversation() {
        let alert = UIAlertController(title: "搜索聊天记录", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.placeholder = "关键字" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "搜索", style: .default) { [weak self] _ in
            guard let self, let kw = alert.textFields?.first?.text, !kw.isEmpty else { return }
            Task { @MainActor in
                let res = (try? await self.model.client?.searchLocal(keyword: kw, cid: self.conversation.cid, limit: 30)) ?? []
                self.toast("搜索「\(kw)」命中 \(res.count) 条")
            }
        })
        present(alert, animated: true)
    }

    @objc private func showAttachmentMenu() {
        let sheet = UIAlertController(title: "发送附件", message: nil, preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: "拍照风格测试图（生成图片）", style: .default) { [weak self] _ in Task { await self?.sendGeneratedImage() } })
        sheet.addAction(UIAlertAction(title: "相册选择图片", style: .default) { [weak self] _ in self?.pickPhoto() })
        sheet.addAction(UIAlertAction(title: "发送文本文件附件", style: .default) { [weak self] _ in Task { await self?.sendTextFile() } })
        sheet.addAction(UIAlertAction(title: "仅测试上传（uploadFile）", style: .default) { [weak self] _ in Task { await self?.uploadOnly() } })
        if !currentUploadTaskID.isEmpty {
            sheet.addAction(UIAlertAction(title: "取消当前上传", style: .destructive) { [weak self] _ in
                guard let self else { return }
                self.model.client?.cancelUpload(taskID: self.currentUploadTaskID)
                self.progressView.isHidden = true
                self.toast("已调用 cancelUpload")
            })
        }
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        sheet.popoverPresentationController?.sourceRect = CGRect(x: 30, y: view.bounds.height - 80, width: 40, height: 40)
        present(sheet, animated: true)
    }

    private func sendGeneratedImage() async {
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: 320, height: 200))
        let img = renderer.image { ctx in
            UIColor(red: 0.0, green: 0.37, blue: 1.0, alpha: 1.0).setFill()
            ctx.fill(CGRect(x: 0, y: 0, width: 320, height: 200))
            ("IM Stream UI · \(Int(Date().timeIntervalSince1970) % 1000)" as NSString).draw(
                at: CGPoint(x: 20, y: 84),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 17), .foregroundColor: UIColor.white])
        }
        guard let data = img.pngData() else { return }
        await sendAttachment(type: 2, data: data, name: "photo.png", mime: "image/png")
    }

    private func sendTextFile() async {
        let data = Data("IM Demo 附件文件内容 \(Date())\n".utf8)
        await sendAttachment(type: 5, data: data, name: "note.txt", mime: "text/plain")
    }

    private func sendAttachment(type: Int, data: Data, name: String, mime: String) async {
        guard let client = model.client else { return }
        progressView.isHidden = false
        do {
            _ = try await client.sendMessageWithAttachment(cid: conversation.cid, messageType: type, data: data, fileName: name, mimeType: mime)
            toast("附件发送成功")
            await reload(fromRemote: false)
        } catch {
            toast("附件失败：\(error.localizedDescription)")
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in self?.progressView.isHidden = true }
    }

    private func uploadOnly() async {
        guard let client = model.client else { return }
        progressView.isHidden = false
        do {
            let r = try await client.uploadFile(fileName: "demo.txt", mimeType: "text/plain", data: Data("uploadFile 测试内容".utf8), messageType: 5)
            toast("uploadFile 成功 size=\(r.size)")
            let alert = UIAlertController(title: "uploadFile 返回", message: "key: \(r.objectKey)\nurl: \(r.url)", preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "好", style: .default))
            present(alert, animated: true)
        } catch { toast("上传失败：\(error.localizedDescription)") }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in self?.progressView.isHidden = true }
    }

    private func pickPhoto() {
        var config = PHPickerConfiguration()
        config.filter = .images
        let picker = PHPickerViewController(configuration: config)
        picker.delegate = self
        present(picker, animated: true)
    }

    func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
        picker.dismiss(animated: true)
        guard let provider = results.first?.itemProvider, provider.canLoadObject(ofClass: UIImage.self) else { return }
        provider.loadObject(ofClass: UIImage.self) { [weak self] obj, _ in
            guard let img = obj as? UIImage, let data = img.pngData() else { return }
            Task { @MainActor in await self?.sendAttachment(type: 2, data: data, name: "album.png", mime: "image/png") }
        }
    }

    @objc private func onLongPress(_ gesture: UILongPressGestureRecognizer) {
        guard gesture.state == .began else { return }
        let pt = gesture.location(in: tableView)
        guard let indexPath = tableView.indexPathForRow(at: pt), indexPath.row < rows.count else { return }
        guard case .message(let msg, _, _, _, _) = rows[indexPath.row] else { return }
        let sheet = UIAlertController(title: nil, message: nil, preferredStyle: .actionSheet)
        if msg.senderUID == model.uid && msg.status != 2 {
            sheet.addAction(UIAlertAction(title: "编辑", style: .default) { [weak self] _ in self?.promptEdit(msg) })
            sheet.addAction(UIAlertAction(title: "撤回", style: .destructive) { [weak self] _ in
                Task {
                    try? await self?.model.client?.recallMessage(cid: msg.cid, seq: msg.seq)
                    await self?.reload(fromRemote: false)
                }
            })
        }
        sheet.addAction(UIAlertAction(title: "复制", style: .default) { _ in UIPasteboard.general.string = msg.text ?? "" })
        sheet.addAction(UIAlertAction(title: "删除（仅自己）", style: .destructive) { [weak self] _ in
            Task {
                try? await self?.model.client?.deleteMessage(cid: msg.cid, seqs: [msg.seq], forAll: false)
                await self?.reload(fromRemote: false)
            }
        })
        sheet.addAction(UIAlertAction(title: "删除（双方）", style: .destructive) { [weak self] _ in
            Task {
                try? await self?.model.client?.deleteMessage(cid: msg.cid, seqs: [msg.seq], forAll: true)
                await self?.reload(fromRemote: true)
            }
        })
        sheet.addAction(UIAlertAction(title: "标记已读到这条", style: .default) { [weak self] _ in
            Task { _ = try? await self?.model.client?.markRead(cid: msg.cid, seq: msg.seq); await self?.reload(fromRemote: false) }
        })
        if conversation.type == 2 {
            sheet.addAction(UIAlertAction(title: "查看已读回执", style: .default) { [weak self] _ in Task { await self?.showReceipt(seq: msg.seq) } })
        }
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        sheet.popoverPresentationController?.sourceRect = CGRect(x: indexPath.row % 2 == 0 ? 60 : view.bounds.width - 100, y: 200, width: 40, height: 40)
        present(sheet, animated: true)
    }

    private func promptEdit(_ msg: IMMessage) {
        let alert = UIAlertController(title: "编辑消息", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.text = msg.text ?? "" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "保存", style: .default) { [weak self] _ in
            guard let self, let t = alert.textFields?.first?.text, !t.isEmpty else { return }
            Task { @MainActor in
                do {
                    try await self.model.client?.editMessage(cid: msg.cid, seq: msg.seq, content: encodeTextContent(t))
                    await self.reload(fromRemote: false)
                } catch { self.toast("编辑失败：\(error.localizedDescription)") }
            }
        })
        present(alert, animated: true)
    }

    private func showReceipt(seq: UInt64) async {
        guard let client = model.client else { return }
        do {
            let r = try await client.getReadReceipt(cid: conversation.cid, seq: seq)
            let alert = UIAlertController(title: "消息已读回执", message: "已读 \(r.readCount) 人 / 未读 \(r.unreadCount) 人\n\(r.readUIDs.joined(separator: ", "))", preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "好", style: .default))
            present(alert, animated: true)
        } catch { toast("回执查询失败：\(error.localizedDescription)") }
    }
}

extension ChatViewController: UITextFieldDelegate {
    func textFieldShouldReturn(_ textField: UITextField) -> Bool {
        Task { await sendDraft() }
        return false
    }
}

extension ChatViewController: UITableViewDataSource, UITableViewDelegate {
    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { rows.count }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        switch rows[indexPath.row] {
        case .date(let text):
            let cell = tableView.dequeueReusableCell(withIdentifier: "stream-date", for: indexPath) as! StreamDateCell
            cell.configure(text)
            return cell
        case .message:
            let cell = tableView.dequeueReusableCell(withIdentifier: "stream-msg", for: indexPath) as! StreamMessageCell
            cell.configure(item: rows[indexPath.row], selfUID: model.uid, width: tableView.bounds.width > 0 ? tableView.bounds.width : UIScreen.main.bounds.width)
            return cell
        }
    }

    func tableView(_ tableView: UITableView, heightForRowAt indexPath: IndexPath) -> CGFloat {
        switch rows[indexPath.row] {
        case .date: return 38
        case .message:
            return StreamMessageCell.layout(for: rows[indexPath.row], width: tableView.bounds.width > 0 ? tableView.bounds.width : UIScreen.main.bounds.width, selfUID: model.uid).height
        }
    }
}
