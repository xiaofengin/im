import UIKit
import IMKit

/// SDK 工具箱：连接/网络状态模拟、推送 token、HTTPDNS 注入，以及一键顺序调用大部分 SDK API 的自检。
final class PlaygroundViewController: UIViewController {
    private let model: AppModel
    private let logView = UITextView()
    private let statusLabel = makeLabel("", size: 12, color: .secondaryLabel)
    private var runningTest = false

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "SDK 工具箱"
        view.backgroundColor = .systemBackground

        logView.isEditable = false
        logView.font = UIFont.monospacedSystemFont(ofSize: 11.5, weight: .regular)
        logView.backgroundColor = UIColor.secondarySystemBackground
        logView.layer.cornerRadius = 8
        logView.text = "工具箱日志：可点击“一键运行 SDK API 自检”查看各接口真实返回。\n自检在临时创建的测试会话与临时测试群里执行，不修改你已有会话（会解散临时群）。\n"

        let buttons: [UIButton] = [
            makeButton("模拟断网 setNetworkState(false)") { [weak self] in self?.doState("断网") { self?.model.client?.setNetworkState(available: false, networkType: 2) } },
            makeButton("恢复网络 setNetworkState(true)") { [weak self] in self?.doState("恢复网络") { self?.model.client?.setNetworkState(available: true, networkType: 1) } },
            makeButton("切后台 setAppState(false)") { [weak self] in self?.doState("切后台") { self?.model.client?.setAppState(foreground: false) } },
            makeButton("切前台 setAppState(true)") { [weak self] in self?.doState("切前台") { self?.model.client?.setAppState(foreground: true) } },
            makeButton("上报测试 pushToken (fcm)") { [weak self] in self?.reportTestPushToken() },
            makeButton("清除 pushToken (fcm)") { [weak self] in self?.clearTestPushToken() },
            makeButton("注入 HTTPDNS 解析器") { [weak self] in self?.setHTTPDNS(true) },
            makeButton("清除 HTTPDNS 解析器") { [weak self] in self?.setHTTPDNS(false) },
        ]
        var pairs: [UIView] = []
        var i = 0
        while i < buttons.count {
            if i + 1 < buttons.count {
                pairs.append(makeHStack(views: [buttons[i], buttons[i + 1]]))
            } else {
                pairs.append(buttons[i])
            }
            i += 2
        }

        let header = makeVStack(spacing: 10, views: [
            makeCard(title: "网络 / 生命周期 / 推送 / HTTPDNS", rows: pairs + [statusLabel]),
            makeButton(runningTest ? "自检运行中..." : "一键运行 SDK API 自检", filled: true) { [weak self] in self?.startSelfTest() },
            makeButton("清空日志") { [weak self] in self?.logView.text = "" },
        ])

        view.addSubview(header)
        view.addSubview(logView)
        header.translatesAutoresizingMaskIntoConstraints = false
        logView.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            header.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
            header.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 12),
            header.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -12),
            logView.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 8),
            logView.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 12),
            logView.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -12),
            logView.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor, constant: -8),
        ])
    }

    private func doState(_ name: String, _ work: () -> Void) {
        work()
        statusLabel.text = "已调用：\(name)（观察连接状态流与自动重连）"
        appendLog("[\(name)] 当前 connectionState=\(model.client?.connectionState ?? -1)")
    }

    private func reportTestPushToken() {
        guard let client = model.client else { return }
        let token = "demo-fcm-\(Int(Date().timeIntervalSince1970) % 100000)"
        Task { @MainActor in
            do {
                try await client.setPushToken(token: token, provider: "fcm")
                appendLog("[setPushToken] 上报成功 provider=fcm token=\(token)")
            } catch { appendLog("[setPushToken] 失败：\(error.localizedDescription)") }
        }
    }

    private func clearTestPushToken() {
        guard let client = model.client else { return }
        Task { @MainActor in
            do {
                try await client.clearPushToken(provider: "fcm")
                appendLog("[clearPushToken] 清除成功 provider=fcm")
            } catch { appendLog("[clearPushToken] 失败：\(error.localizedDescription)") }
        }
    }

    private func setHTTPDNS(_ enable: Bool) {
        guard let client = model.client else { return }
        if enable {
            client.setHTTPDNSResolver { seeds in
                return seeds // 演示桥接接口调用；返回原种子不干预真实连接
            }
            appendLog("[setHTTPDNSResolver] 已注入自定义解析器（回传种子）")
        } else {
            client.setHTTPDNSResolver(nil)
            appendLog("[setHTTPDNSResolver] 已清除")
        }
    }

    private var autoTestStarted = false
    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        if !autoTestStarted && ProcessInfo.processInfo.arguments.contains("-demo-run-selftest") {
            autoTestStarted = true
            DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) { [weak self] in self?.startSelfTest() }
        }
    }

    private func appendLog(_ line: String) {
        print("[SDKSelfTest] \(line)")
        fflush(stdout)
        logView.text += "\n\(line)"
        if !logView.text.isEmpty {
            logView.scrollRangeToVisible(NSRange(location: logView.text.count - 1, length: 0))
        }
    }

    private func startSelfTest() {
        guard !runningTest else { return }
        runningTest = true
        appendLog("\n===== 开始 SDK API 自检 =====")
        Task { @MainActor in
            defer { runningTest = false }
            guard let client = model.client else { appendLog("未登录"); return }
            var okCount = 0
            var failCount = 0
            let t0 = Date()

            func check(_ name: String, _ work: () async throws -> String) async -> Bool {
                do {
                    let summary = try await work()
                    okCount += 1
                    self.appendLog("✅ \(name) — \(summary)")
                    return true
                } catch {
                    failCount += 1
                    self.appendLog("❌ \(name) — \(error.localizedDescription)")
                    return false
                }
            }

            _ = await check("setDeviceInfo", {
                client.setDeviceInfo(platform: 1, deviceName: "ChatDemo-UIKit", appVersion: "1.0", sdkVersion: "demo")
                return "平台/设备信息已设置"
            })

            // 1) 在临时单聊会话上测试消息 API（对 demobob 发几条带测试标记的消息）
            // 专用自检机器人账号（imdemo 的 token 接口会自动 INSERT IGNORE 创建该用户），避免清空或编辑真实好友会话
            let botUID = "st_bot_" + model.uid
            _ = try? await model.fetchTokenAsync(for: botUID)
            let peer = botUID
            var testCID = ""
            _ = await check("createConversation 创建单聊", {
                let conv = try await client.createConversation(peerUID: peer)
                testCID = conv.cid
                return "cid=\(conv.cid) displayName=\(conv.displayName)"
            })

            var firstSeq: UInt64 = 0
            _ = await check("sendText 发送文本", {
                let r = try await client.sendText(cid: testCID, text: "自检文本-\(Int(Date().timeIntervalSince1970))")
                firstSeq = r.seq
                return "seq=\(r.seq) clientMsgID=\(r.clientMsgID)"
            })
            let idemID = "idem-\(UUID().uuidString.prefix(8))"
            _ = await check("sendText 幂等 clientMsgID 重发返回同 seq", {
                let r1 = try await client.sendText(cid: testCID, text: "幂等测试内容", clientMsgID: idemID)
                let r2 = try await client.sendText(cid: testCID, text: "幂等测试内容", clientMsgID: idemID)
                guard r1.seq == r2.seq else { throw NSError(domain: "selftest", code: 1, userInfo: [NSLocalizedDescriptionKey: "幂等 seq 不同 \(r1.seq) vs \(r2.seq)"]) }
                return "两次相同 clientMsgID 返回相同 seq=\(r1.seq)"
            })

            _ = await check("sendMessage 底层消息接口", {
                let r = try await client.sendMessage(cid: testCID, type: 1, content: encodeTextContent("底层 sendMessage 发送"))
                return "seq=\(r.seq)"
            })

            if firstSeq > 0 {
                _ = await check("editMessage 编辑消息并验证内容", {
                    try await client.editMessage(cid: testCID, seq: firstSeq, content: encodeTextContent("已被 editMessage 修改 ✅"))
                    let remote = try await client.getMessagesRemote(cid: testCID, anchorSeq: 0, direction: 1, limit: 50)
                    guard remote.messages.contains(where: { $0.seq == firstSeq && $0.text == "已被 editMessage 修改 ✅" }) else {
                        throw NSError(domain: "selftest", code: 2, userInfo: [NSLocalizedDescriptionKey: "远端未查到修改后文本"])
                    }
                    return "编辑后远端读取文本一致"
                })
                _ = await check("getMessagesLocal 本地读取", {
                    let page = try await client.getMessagesLocal(cid: testCID, anchorSeq: 0, direction: 1, limit: 20)
                    return "本地消息数=\(page.messages.count) hasMore=\(page.hasMore) expired=\(page.expired)"
                })
                _ = await check("markRead 标记已读", {
                    let seq = try await client.markRead(cid: testCID, seq: firstSeq)
                    return "已读推进到 seq=\(seq)"
                })

            }

            _ = await check("searchLocal 本地全文检索", {
                let list = try await client.searchLocal(keyword: "已被 editMessage 修改", cid: testCID, limit: 20)
                return "命中 \(list.count) 条"
            })
            _ = await check("setConversationPinned 置顶会话", {
                try await client.setConversationPinned(cid: testCID, pinned: true)
                try await client.setConversationPinned(cid: testCID, pinned: false)
                return "先置顶再取消置顶成功"
            })
            _ = await check("setConversationMuted 免打扰", {
                try await client.setConversationMuted(cid: testCID, muted: true)
                try await client.setConversationMuted(cid: testCID, muted: false)
                return "免打扰开关切换成功"
            })

            // 附件上传与发送（依赖 MinIO）
            _ = await check("uploadFile 上传文件", {
                let data = Data("Hello IM uploadFile 附件内容 \(Date())".utf8)
                let r = try await client.uploadFile(fileName: "selftest.txt", mimeType: "text/plain", data: data, messageType: 5)
                return "objectKey=\(r.objectKey) size=\(r.size)"
            })
            _ = await check("sendMessageWithAttachment 附件消息", {
                let data = Data("附件消息正文内容".utf8)
                let r = try await client.sendMessageWithAttachment(cid: testCID, messageType: 5, data: data, fileName: "attach.txt", mimeType: "text/plain")
                return "附件消息 seq=\(r.seq)"
            })

            _ = await check("recallMessage 撤回消息", {
                let r = try await client.sendText(cid: testCID, text: "这条消息将被撤回")
                try await client.recallMessage(cid: testCID, seq: r.seq)
                return "已撤回 seq=\(r.seq)"
            })
            _ = await check("deleteMessage 删除消息（自己）", {
                let r = try await client.sendText(cid: testCID, text: "这条消息将被删除")
                try await client.deleteMessage(cid: testCID, seqs: [r.seq], forAll: false)
                return "已删除 seq=\(r.seq)"
            })
            _ = await check("clearHistory 清空聊天记录（临时会话）", {
                try await client.clearHistory(cid: testCID)
                return "clearHistory 成功"
            })

            // 群聊 API 测试
            let allOthers = ["demoalice", "demobob", "democarol", "demodave"].filter { $0 != model.uid }
            let members = Array(allOthers.prefix(2))
            let newMemberToAdd = allOthers.dropFirst(2).first ?? "demodave"
            var groupCID = ""
            _ = await check("createGroup 创建群聊", {
                let g = try await client.createGroup(name: "SDK自检临时群-\(Int(Date().timeIntervalSince1970) % 10000)", memberUIDs: members, notice: "初始公告", createReqID: UUID().uuidString)
                groupCID = g.cid
                return "cid=\(groupCID)"
            })
            if !groupCID.isEmpty {
                _ = await check("getGroup / getMembers", {
                    let g = try await client.getGroup(cid: groupCID)
                    let ms = try await client.getMembers(cid: groupCID, limit: 50)
                    return "人数 \(g.memberCount)，拉取成员 \(ms.members.count) 人 nextCursor=\(ms.nextCursor.isEmpty ? "无" : "有")"
                })
                _ = await check("updateGroup 更新群名与公告", {
                    try await client.updateGroup(cid: groupCID, name: "自检改名后群", notice: "新公告内容", inviteMode: 0)
                    let g = try await client.getGroup(cid: groupCID)
                    return "新群名=\(g.name)"
                })
                _ = await check("addMembers 添加新成员并校验 added 非空", {
                    let r = try await client.addMembers(cid: groupCID, uids: [newMemberToAdd])
                    guard r.addedUIDs.contains(where: { $0 == newMemberToAdd }) else {
                        throw NSError(domain: "selftest", code: 9, userInfo: [NSLocalizedDescriptionKey: "未添加到 addedUIDs：\(r.addedUIDs) failed=\(r.failedUIDs)"])
                    }
                    return "added=\(r.addedUIDs)"
                })
                let target = members.first ?? "demobob"
                _ = await check("setMemberRole 设置管理员", {
                    try await client.setMemberRole(cid: groupCID, uid: target, role: 2)
                    return "已将 \(target) 设为管理员"
                })
                _ = await check("muteMember 禁言与解除", {
                    try await client.muteMember(cid: groupCID, uid: target, durationSec: 60)
                    try await client.muteMember(cid: groupCID, uid: target, durationSec: 0)
                    return "禁言 60s 后立即解除"
                })
                _ = await check("muteAll 全员禁言与解除", {
                    try await client.muteAll(cid: groupCID, muteAll: true)
                    try await client.muteAll(cid: groupCID, muteAll: false)
                    return "开关切换成功"
                })
                var groupSeq: UInt64 = 0
                _ = await check("sendText 群消息发送", {
                    let r = try await client.sendText(cid: groupCID, text: "自检群消息")
                    groupSeq = r.seq
                    return "群消息 seq=\(r.seq)"
                })
                _ = await check("getReadReceipt 群消息已读回执（群聊支持）", {
                    let r = try await client.getReadReceipt(cid: groupCID, seq: groupSeq)
                    return "已读 \(r.readCount) 人 / 未读 \(r.unreadCount) 人 readUIDs=\(r.readUIDs)"
                })
                // 单独建群测 transferGroup + quitGroup，原测试群主群用于 dismissGroup
                _ = await check("transferGroup 转让群主 + quitGroup 退群", {
                    let g = try await client.createGroup(name: "转让测试群", memberUIDs: [target])
                    try await client.transferGroup(cid: g.cid, newOwnerUID: target)
                    try await client.quitGroup(cid: g.cid)
                    return "群主已转给 \(target)，当前账号已退出该群"
                })
                _ = await check("dismissGroup 解散群", {
                    try await client.dismissGroup(cid: groupCID)
                    return "已解散测试群"
                })
            }

            _ = await check("getConversations 会话分页拉取", {
                let page = try await client.getConversations(limit: 50)
                return "会话数 \(page.conversations.count) syncTs=\(page.syncTs)"
            })
            _ = await check("connectionStates / connectionState", {
                return "当前 connectionState=\(client.connectionState)"
            })

            let cost = Date().timeIntervalSince(t0)
            appendLog("\n===== 自检完成：通过 \(okCount)，失败 \(failCount)，耗时 \(String(format: "%.1f", cost))s =====")
            if let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first {
                let result: [String: Any] = ["okCount": okCount, "failCount": failCount, "elapsedSec": cost, "log": self.logView.text ?? ""]
                if let data = try? JSONSerialization.data(withJSONObject: result) {
                    try? data.write(to: docs.appendingPathComponent("selftest_result.json"))
                }
            }
            statusLabel.text = "自检完成：✅\(okCount) ❌\(failCount)"
            await model.refreshConversations()
        }
    }
}
