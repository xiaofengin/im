import UIKit
import PhotosUI
import IMKit

private final class ChatMessageCell: UITableViewCell {
    private let bubble = UIView()
    private let metaLabel = makeLabel("", size: 11, color: .secondaryLabel)
    private let bodyLabel = makeLabel("", size: 16, lines: 0)
    private var leftOther: NSLayoutConstraint?
    private var rightMine: NSLayoutConstraint?

    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .none
        backgroundColor = .clear
        contentView.backgroundColor = .clear
        bubble.layer.cornerRadius = 14
        bubble.layer.masksToBounds = true
        bubble.translatesAutoresizingMaskIntoConstraints = false
        let stack = makeVStack(spacing: 3, views: [metaLabel, bodyLabel])
        bubble.addSubview(stack)
        stack.pin(to: bubble, top: 8, bottom: -8, leading: 10, trailing: -10)
        contentView.addSubview(bubble)

        leftOther = bubble.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: 14)
        rightMine = bubble.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -14)
        NSLayoutConstraint.activate([
            bubble.topAnchor.constraint(equalTo: contentView.topAnchor, constant: 4),
            bubble.bottomAnchor.constraint(equalTo: contentView.bottomAnchor, constant: -4),
            bubble.leadingAnchor.constraint(greaterThanOrEqualTo: contentView.leadingAnchor, constant: 56),
            bubble.trailingAnchor.constraint(lessThanOrEqualTo: contentView.trailingAnchor, constant: -56),
        ])
        leftOther?.isActive = true
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func configure(_ msg: IMMessage, selfUID: String) {
        let mine = msg.senderUID == selfUID
        leftOther?.isActive = !mine
        rightMine?.isActive = mine
        metaLabel.textAlignment = mine ? .right : .left
        bodyLabel.textAlignment = mine ? .right : .left
        metaLabel.text = "\(msg.senderUID) · seq=\(msg.seq)\(msg.version > 1 ? "（已编辑）" : "")"
        bubble.backgroundColor = mine ? UIColor.systemGreen.withAlphaComponent(0.22) : UIColor.secondarySystemFill
        if msg.status == 2 {
            bodyLabel.text = "[已撤回]"
            bodyLabel.textColor = .secondaryLabel
        } else if let t = msg.text {
            bodyLabel.text = t
            bodyLabel.textColor = .label
        } else {
            let label: String
            switch msg.type {
            case 2: label = "[图片附件]"
            case 3: label = "[语音附件]"
            case 4: label = "[视频附件]"
            case 5: label = "[文件附件]"
            case 1000: label = msg.text ?? "[系统通知]"
            default: label = "[自定义消息 type=\(msg.type)]"
            }
            bodyLabel.text = label
            bodyLabel.textColor = .label
        }
    }
}

final class ChatViewController: UIViewController, PHPickerViewControllerDelegate {
    private let model: AppModel
    private let conversation: IMConversation
    private let tableView = UITableView()
    private let loadOlderButton = makeButton("↑ 加载更早远端历史（getMessagesRemote direction=1）")
    private let statusLabel = makeLabel("", size: 12, color: .secondaryLabel, lines: 2)
    private let progressView = UIProgressView(progressViewStyle: .bar)
    private let draftField = makeField("输入消息...")
    private var messages: [IMMessage] = []
    private var bottomBar: UIView?
    private var bottomBarBottom: NSLayoutConstraint?
    private var currentUploadTaskID = ""
    private var observers: [NSObjectProtocol] = []
    private var reloading = false

    init(model: AppModel, conversation: IMConversation) {
        self.model = model
        self.conversation = conversation
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    deinit {
        observers.forEach { NotificationCenter.default.removeObserver($0) }
        NotificationCenter.default.removeObserver(self)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = conversation.displayName
        view.backgroundColor = .systemBackground

        loadOlderButton.addAction(UIAction { [weak self] _ in Task { await self?.loadOlder() } }, for: .touchUpInside)
        let headerWrap = UIView(frame: CGRect(x: 0, y: 0, width: view.bounds.width, height: 48))
        headerWrap.addSubview(loadOlderButton)
        loadOlderButton.pin(to: headerWrap, top: 4, bottom: -4, leading: 16, trailing: -16)
        loadOlderButton.backgroundColor = UIColor.systemBackground
        tableView.tableHeaderView = headerWrap

        tableView.dataSource = self
        tableView.delegate = self
        tableView.keyboardDismissMode = .interactive
        tableView.register(ChatMessageCell.self, forCellReuseIdentifier: "msg")
        let lp = UILongPressGestureRecognizer(target: self, action: #selector(onLongPress(_:)))
        tableView.addGestureRecognizer(lp)

        statusLabel.numberOfLines = 2
        statusLabel.text = "cid: \(conversation.cid)"

        let sendBtn = makeButton("发送", filled: true) { [weak self] in Task { await self?.sendDraft() } }
        let attachBtn = makeButton("附件") { [weak self] in self?.showAttachmentMenu() }
        let bar = makeHStack(views: [attachBtn, draftField, sendBtn])
        let inputStack = makeVStack(spacing: 4, views: [statusLabel, progressView, bar])
        inputStack.layoutMargins = UIEdgeInsets(top: 6, left: 10, bottom: 6, right: 10)
        inputStack.isLayoutMarginsRelativeArrangement = true
        inputStack.backgroundColor = UIColor.secondarySystemBackground

        view.addSubview(tableView)
        view.addSubview(inputStack)
        inputStack.translatesAutoresizingMaskIntoConstraints = false
        bottomBar = inputStack
        bottomBarBottom = inputStack.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor)
        NSLayoutConstraint.activate([
            inputStack.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            inputStack.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            bottomBarBottom!,
            tableView.topAnchor.constraint(equalTo: view.topAnchor),
            tableView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            tableView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            tableView.bottomAnchor.constraint(equalTo: inputStack.topAnchor),
        ])
        progressView.isHidden = true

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
                self.statusLabel.text = "上传中 \(sent)/\(total) bytes（taskID=\(taskID.prefix(8))…）"
            }
        }

        if conversation.type == 2 {
            navigationItem.rightBarButtonItems = [
                makeNavButton("功能", action: #selector(showMoreMenu)),
                makeNavButton("群管理", action: #selector(openGroupManage)),
            ]
        } else {
            navigationItem.rightBarButtonItem = makeNavButton("功能", action: #selector(showMoreMenu))
        }

        Task { await reload(fromRemote: true) }
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        model.client?.setUploadProgress { _, _, _ in }
    }

    private func makeNavButton(_ title: String, action: Selector) -> UIBarButtonItem {
        let b = UIButton(type: .system)
        b.setTitle(title, for: .normal)
        b.titleLabel?.font = UIFont.systemFont(ofSize: 14)
        b.addTarget(self, action: action, for: .touchUpInside)
        b.sizeToFit()
        return UIBarButtonItem(customView: b)
    }

    @objc private func keyboardWillChange(_ note: Notification) {
        guard let userInfo = note.userInfo,
              let frame = userInfo[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect else { return }
        let converted = view.convert(frame, from: nil)
        let overlap = max(0, view.bounds.height - converted.origin.y - view.safeAreaInsets.bottom)
        bottomBarBottom?.constant = -overlap
        view.layoutIfNeeded()
    }

    @objc private func keyboardWillHide(_ note: Notification) {
        bottomBarBottom?.constant = 0
        view.layoutIfNeeded()
    }

    private func reload(fromRemote: Bool) async {
        guard let client = model.client, !reloading else { return }
        reloading = true
        defer { reloading = false }
        if fromRemote {
            _ = try? await client.getMessagesRemote(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 100)
        }
        do {
            let page = try await client.getMessagesLocal(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 200)
            messages = page.messages.sorted { $0.seq < $1.seq }
            tableView.reloadData()
            if let last = messages.last {
                _ = try? await client.markRead(cid: conversation.cid, seq: last.seq)
            }
            if page.expired {
                statusLabel.text = "更早的消息已过期（startSeq=\(page.startSeq)）"
            }
        } catch {
            statusLabel.text = "读取本地消息失败：\(error.localizedDescription)"
        }
    }

    private func loadOlder() async {
        guard let client = model.client else { return }
        let anchor = messages.first?.seq ?? 0
        do {
            let page = try await client.getMessagesRemote(cid: conversation.cid, anchorSeq: anchor, direction: 1, limit: 20)
            let local = try await client.getMessagesLocal(cid: conversation.cid, anchorSeq: 0, direction: 1, limit: 300)
            messages = local.messages.sorted { $0.seq < $1.seq }
            tableView.reloadData()
            if page.expired {
                statusLabel.text = "更早的消息已过期（expired=true, startSeq=\(page.startSeq)）"
            } else {
                statusLabel.text = "拉取完成：返回 \(page.messages.count) 条，hasMore=\(page.hasMore)"
            }
        } catch {
            statusLabel.text = "拉历史失败：\(error.localizedDescription)"
        }
    }

    private func sendDraft() async {
        let text = (draftField.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, let client = model.client else { return }
        draftField.text = ""
        do {
            let res = try await client.sendText(cid: conversation.cid, text: text)
            statusLabel.text = "sendText 成功 seq=\(res.seq) clientMsgID=\(res.clientMsgID)"
            await reload(fromRemote: false)
        } catch let err as IMError {
            draftField.text = text
            statusLabel.text = "发送失败（\(err.code)）：\(err.message)"
            if err.isConversationNotFound {
                _ = try? await model.client?.createConversation(peerUID: conversation.peerUID)
            }
        } catch {
            draftField.text = text
            statusLabel.text = "发送异常：\(error.localizedDescription)"
        }
    }

    @objc private func showMoreMenu() {
        let sheet = UIAlertController(title: "聊天功能", message: nil, preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: "加载更早远端历史 getMessagesRemote", style: .default) { [weak self] _ in Task { await self?.loadOlder() } })
        sheet.addAction(UIAlertAction(title: "仅查本地数据库 getMessagesLocal", style: .default) { [weak self] _ in Task { await self?.reload(fromRemote: false) } })
        sheet.addAction(UIAlertAction(title: "搜索本会话 searchLocal(cid:...)", style: .default) { [weak self] _ in self?.searchInConversation() })
        if conversation.type == 2 {
            sheet.addAction(UIAlertAction(title: "查最新一条已读回执 getReadReceipt", style: .default) { [weak self] _ in
                guard let seq = self?.messages.last?.seq, let self else { return }
                Task { await self.showReceipt(seq: seq) }
            })
        }
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = navigationController?.navigationBar ?? view
        present(sheet, animated: true)
    }

    @objc private func openGroupManage() {
        navigationController?.pushViewController(GroupManageViewController(model: model, cid: conversation.cid), animated: true)
    }

    private func searchInConversation() {
        let alert = UIAlertController(title: "搜索本会话（本地）", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.placeholder = "关键字" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "搜索", style: .default) { [weak self] _ in
            guard let self, let kw = alert.textFields?.first?.text, !kw.isEmpty else { return }
            Task { @MainActor in
                let res = (try? await self.model.client?.searchLocal(keyword: kw, cid: self.conversation.cid, limit: 30)) ?? []
                self.statusLabel.text = "searchLocal('\(kw)') 命中 \(res.count) 条"
            }
        })
        present(alert, animated: true)
    }

    @objc private func showAttachmentMenu() {
        let sheet = UIAlertController(title: "附件消息（S3 / MinIO）", message: "上传接口使用 Bearer JWT（TokenProvider），支持进度回调", preferredStyle: .actionSheet)
        sheet.addAction(UIAlertAction(title: "生成测试图片并发送 sendMessageWithAttachment", style: .default) { [weak self] _ in
            Task { await self?.sendGeneratedImage() }
        })
        sheet.addAction(UIAlertAction(title: "从相册选图发送（PHPicker）", style: .default) { [weak self] _ in self?.pickPhoto() })
        sheet.addAction(UIAlertAction(title: "生成文本文件并发送附件消息", style: .default) { [weak self] _ in
            Task { await self?.sendTextFile() }
        })
        sheet.addAction(UIAlertAction(title: "仅上传文件 uploadFile（查看返回 URL）", style: .default) { [weak self] _ in
            Task { await self?.uploadOnly() }
        })
        sheet.addAction(UIAlertAction(title: "取消当前上传 cancelUpload", style: .destructive) { [weak self] _ in
            guard let self else { return }
            guard !self.currentUploadTaskID.isEmpty else { self.statusLabel.text = "暂无进行中的上传 taskID"; return }
            self.model.client?.cancelUpload(taskID: self.currentUploadTaskID)
            self.statusLabel.text = "已调用 cancelUpload(\(self.currentUploadTaskID))"
        })
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = bottomBar ?? view
        present(sheet, animated: true)
    }

    private func sendGeneratedImage() async {
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: 240, height: 140))
        let img = renderer.image { ctx in
            UIColor.systemTeal.setFill()
            ctx.fill(CGRect(x: 0, y: 0, width: 240, height: 140))
            let text = "UIKit Demo \(Int(Date().timeIntervalSince1970) % 1000)" as NSString
            text.draw(at: CGPoint(x: 16, y: 56), withAttributes: [.font: UIFont.boldSystemFont(ofSize: 16), .foregroundColor: UIColor.white])
        }
        guard let data = img.pngData() else { return }
        await sendAttachment(type: 2, data: data, name: "demo-\(Int(Date().timeIntervalSince1970)).png", mime: "image/png")
    }

    private func sendTextFile() async {
        let content = "这是 UIKit Demo 生成的测试附件。\n时间：\(Date())\n"
        guard let data = content.data(using: .utf8) else { return }
        await sendAttachment(type: 5, data: data, name: "note-\(Int(Date().timeIntervalSince1970)).txt", mime: "text/plain")
    }

    private func uploadOnly() async {
        guard let client = model.client else { return }
        let data = Data("uploadFile-only 测试内容 \(Date())".utf8)
        progressView.isHidden = false
        do {
            let res = try await client.uploadFile(fileName: "upload-only.txt", mimeType: "text/plain", data: data, messageType: 5)
            statusLabel.text = "uploadFile 成功 key=\(res.objectKey) size=\(res.size)"
            let alert = UIAlertController(title: "uploadFile 结果", message: "objectKey: \(res.objectKey)\nurl: \(res.url)\nthumbURL: \(res.thumbURL)\nsize: \(res.size)", preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "好", style: .default))
            present(alert, animated: true)
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in self?.progressView.isHidden = true }
        } catch {
            progressView.isHidden = true
            statusLabel.text = "uploadFile 失败：\(error.localizedDescription)"
        }
    }

    private func sendAttachment(type: Int, data: Data, name: String, mime: String) async {
        guard let client = model.client else { return }
        progressView.isHidden = false
        statusLabel.text = "附件上传并发送中（\(data.count) bytes）..."
        do {
            let res = try await client.sendMessageWithAttachment(cid: conversation.cid, messageType: type, data: data, fileName: name, mimeType: mime)
            statusLabel.text = "附件消息已发送 seq=\(res.seq)"
            await reload(fromRemote: false)
        } catch {
            statusLabel.text = "附件发送失败：\(error.localizedDescription)"
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { [weak self] in self?.progressView.isHidden = true }
    }

    private func pickPhoto() {
        var config = PHPickerConfiguration()
        config.filter = .images
        config.selectionLimit = 1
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
        let idx = tableView.indexPathForRow(at: gesture.location(in: tableView))?.row ?? -1
        guard idx >= 0 && idx < messages.count else { return }
        let msg = messages[idx]
        let sheet = UIAlertController(title: "消息 seq=\(msg.seq)", message: msg.text ?? "type=\(msg.type)", preferredStyle: .actionSheet)
        if msg.senderUID == model.uid && msg.status != 2 {
            sheet.addAction(UIAlertAction(title: "编辑消息 editMessage", style: .default) { [weak self] _ in self?.promptEdit(msg) })
            sheet.addAction(UIAlertAction(title: "撤回 recallMessage", style: .destructive) { [weak self] _ in
                Task {
                    do { try await self?.model.client?.recallMessage(cid: msg.cid, seq: msg.seq) } catch { self?.statusLabel.text = "撤回失败：\(error.localizedDescription)" }
                    await self?.reload(fromRemote: false)
                }
            })
        }
        sheet.addAction(UIAlertAction(title: "删除（仅自己可见）deleteMessage", style: .destructive) { [weak self] _ in
            Task {
                do { try await self?.model.client?.deleteMessage(cid: msg.cid, seqs: [msg.seq], forAll: false) } catch { self?.statusLabel.text = "删除失败：\(error.localizedDescription)" }
                await self?.reload(fromRemote: false)
            }
        })
        sheet.addAction(UIAlertAction(title: "删除（双方删除）deleteMessage(forAll:true)", style: .destructive) { [weak self] _ in
            Task {
                do { try await self?.model.client?.deleteMessage(cid: msg.cid, seqs: [msg.seq], forAll: true) } catch { self?.statusLabel.text = "双方删除失败：\(error.localizedDescription)" }
                await self?.reload(fromRemote: true)
            }
        })
        sheet.addAction(UIAlertAction(title: "标记已读到这条 markRead", style: .default) { [weak self] _ in
            Task {
                let seq = (try? await self?.model.client?.markRead(cid: msg.cid, seq: msg.seq)) ?? 0
                self?.statusLabel.text = "markRead 返回 seq=\(seq)"
            }
        })
        if conversation.type == 2 {
            sheet.addAction(UIAlertAction(title: "已读回执 getReadReceipt（群聊）", style: .default) { [weak self] _ in
                Task { await self?.showReceipt(seq: msg.seq) }
            })
        } else {
            sheet.addAction(UIAlertAction(title: "单聊已读位置说明（看会话 readSeq/peerReadSeq）", style: .default) { [weak self] _ in
                Task { @MainActor in
                    let convs = (try? await self?.model.client?.getConversations())?.conversations ?? []
                    let c = convs.first { $0.cid == self?.conversation.cid }
                    self?.statusLabel.text = "单聊：我读到 seq=\(c?.readSeq ?? 0)，对方读到 seq=\(c?.peerReadSeq ?? 0)"
                }
            })
        }
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        present(sheet, animated: true)
    }

    private func promptEdit(_ msg: IMMessage) {
        let alert = UIAlertController(title: "编辑消息（editMessage）", message: nil, preferredStyle: .alert)
        alert.addTextField { $0.text = msg.text ?? "" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "保存", style: .default) { [weak self] _ in
            guard let self, let newText = alert.textFields?.first?.text, !newText.isEmpty else { return }
            Task { @MainActor in
                do {
                    try await self.model.client?.editMessage(cid: msg.cid, seq: msg.seq, content: encodeTextContent(newText))
                    self.statusLabel.text = "editMessage 成功 seq=\(msg.seq)"
                    await self.reload(fromRemote: false)
                } catch {
                    self.statusLabel.text = "编辑失败：\(error.localizedDescription)"
                }
            }
        })
        present(alert, animated: true)
    }

    private func showReceipt(seq: UInt64) async {
        guard let client = model.client else { return }
        do {
            let r = try await client.getReadReceipt(cid: conversation.cid, seq: seq)
            let msg = "已读 \(r.readCount) 人 / 未读 \(r.unreadCount) 人\n已读用户: \(r.readUIDs.isEmpty ? "（无）" : r.readUIDs.joined(separator: ", "))"
            statusLabel.text = "getReadReceipt(seq=\(seq)): read=\(r.readCount) unread=\(r.unreadCount)"
            let alert = UIAlertController(title: "已读回执", message: msg, preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "好", style: .default))
            present(alert, animated: true)
        } catch {
            statusLabel.text = "getReadReceipt 失败：\(error.localizedDescription)"
        }
    }
}

extension ChatViewController: UITableViewDataSource, UITableViewDelegate {
    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int { messages.count }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: "msg", for: indexPath) as! ChatMessageCell
        cell.configure(messages[indexPath.row], selfUID: model.uid)
        return cell
    }
}
