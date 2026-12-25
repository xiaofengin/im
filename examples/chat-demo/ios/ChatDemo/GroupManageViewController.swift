import UIKit
import IMKit

final class GroupManageViewController: UIViewController {
    private let model: AppModel
    private let cid: String
    private let infoLabel = makeLabel("加载群资料...", size: 13, lines: 0)
    private let nameField = makeField("群名称")
    private let noticeField = makeField("群公告")
    private let inviteModeField = makeField("inviteMode（默认 0）", text: "0")
    private let addMemberField = makeField("要添加的 UID，逗号分隔")
    private let membersStack = makeVStack(spacing: 8)
    private let membersTitle = makeLabel("群成员", size: 14, bold: true, color: .secondaryLabel)
    private let statusLabel = makeLabel("", size: 12, color: .systemBlue, lines: 0)
    private let muteAllSwitch = UISwitch()

    init(model: AppModel, cid: String) {
        self.model = model
        self.cid = cid
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "群管理"
        view.backgroundColor = .systemGroupedBackground

        let scroll = UIScrollView()
        let stack = makeVStack(spacing: 14)
        view.addSubview(scroll)
        scroll.pin(to: view)
        scroll.addSubview(stack)
        stack.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: scroll.contentLayoutGuide.topAnchor, constant: 16),
            stack.leadingAnchor.constraint(equalTo: scroll.frameLayoutGuide.leadingAnchor, constant: 14),
            stack.trailingAnchor.constraint(equalTo: scroll.frameLayoutGuide.trailingAnchor, constant: -14),
            stack.bottomAnchor.constraint(equalTo: scroll.contentLayoutGuide.bottomAnchor, constant: -24),
        ])

        let muteRow = makeHStack(views: [makeLabel("全员禁言 muteAll（Switch）", size: 14), muteAllSwitch])
        muteAllSwitch.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            let value = self.muteAllSwitch.isOn
            self.runAction("muteAll") { try await self.model.client?.muteAll(cid: self.cid, muteAll: value) }
        }, for: .valueChanged)

        let profileCard = makeCard(title: "群资料（getGroup / getMembers / updateGroup）", rows: [
            infoLabel, muteRow,
            fieldRow("群名称", nameField),
            fieldRow("群公告", noticeField),
            fieldRow("inviteMode", inviteModeField),
            makeButton("保存群资料 updateGroup", filled: true) { [weak self] in self?.saveGroupInfo() },
        ])

        let addCard = makeCard(title: "添加成员 addMembers", rows: [
            addMemberField,
            makeButton("批量添加") { [weak self] in self?.addMembersAction() },
        ])

        let membersContainer = makeVStack(spacing: 10)
        for v in [membersTitle, membersStack] { membersContainer.addArrangedSubview(v) }
        let membersCard = UIView()
        membersCard.backgroundColor = UIColor.secondarySystemGroupedBackground
        membersCard.layer.cornerRadius = 12
        membersCard.addSubview(membersContainer)
        membersContainer.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            membersContainer.topAnchor.constraint(equalTo: membersCard.topAnchor, constant: 14),
            membersContainer.leadingAnchor.constraint(equalTo: membersCard.leadingAnchor, constant: 14),
            membersContainer.trailingAnchor.constraint(equalTo: membersCard.trailingAnchor, constant: -14),
            membersContainer.bottomAnchor.constraint(equalTo: membersCard.bottomAnchor, constant: -14),
        ])

        let dangerCard = makeCard(title: "成员权限操作（需群主/管理员权限）", rows: [
            makeButton("转让群主 transferGroup", action: { [weak self] in self?.promptTransfer() }),
            makeHStack(spacing: 10, views: [
                makeButton("退出群聊 quitGroup") { [weak self] in self?.confirmQuit() },
                makeButton("解散群聊 dismissGroup") { [weak self] in self?.confirmDismiss() },
            ]),
        ])

        for v in [profileCard, addCard, membersCard, dangerCard, statusLabel] { stack.addArrangedSubview(v) }
        load()
    }

    private func load() {
        Task { @MainActor in
            guard let client = model.client else { return }
            do {
                let g = try await client.getGroup(cid: cid)
                nameField.text = g.name
                noticeField.text = g.notice
                inviteModeField.text = String(g.inviteMode)
                muteAllSwitch.isOn = g.muteAll
                infoLabel.text = "cid: \(g.cid)\n群主: \(g.ownerUID)   人数: \(g.memberCount) / \(g.maxMembers)\n成员版本号 memberVersion: \(g.memberVersion)   status: \(g.status)"

                let page = try await client.getMembers(cid: cid, limit: 200)
                membersTitle.text = "群成员（\(page.members.count) 人）"
                membersStack.arrangedSubviews.forEach { $0.removeFromSuperview() }
                for m in page.members {
                    let roleText = m.role == 3 ? "群主" : (m.role == 2 ? "管理员" : "成员")
                    let muted = m.mutedUntil > Int64(Date().timeIntervalSince1970 * 1000) ? "（禁言中）" : ""
                    let label = makeLabel("\(m.uid) [\(roleText)]\(muted)", size: 14, lines: 1)
                    let btn = makeButton("操作") { [weak self] in self?.showMemberActions(m, isOwner: m.role == 3) }
                    let row = makeHStack(views: [label, btn])
                    membersStack.addArrangedSubview(row)
                }
            } catch {
                statusLabel.text = "读取群资料失败：\(error.localizedDescription)"
                infoLabel.text = "读取失败：\(error.localizedDescription)"
            }
        }
    }

    private func saveGroupInfo() {
        let name = (nameField.text ?? "").trimmingCharacters(in: .whitespaces)
        let notice = noticeField.text ?? ""
        let invite = UInt32((inviteModeField.text ?? "0").trimmingCharacters(in: .whitespaces)) ?? 0
        runAction("updateGroup") {
            try await self.model.client?.updateGroup(cid: self.cid, name: name, notice: notice, inviteMode: invite)
        }
    }

    private func addMembersAction() {
        let raw = (addMemberField.text ?? "")
        let uids = raw.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        guard !uids.isEmpty else { statusLabel.text = "请输入要添加的 UID"; return }
        Task { @MainActor in
            do {
                let res = try await model.client?.addMembers(cid: cid, uids: uids)
                statusLabel.text = "addMembers 成功 added=\(res?.addedUIDs ?? []) failed=\(res?.failedUIDs ?? [])"
                load()
            } catch {
                statusLabel.text = "addMembers 失败：\(error.localizedDescription)"
            }
        }
    }

    private func showMemberActions(_ m: IMGroupMember, isOwner: Bool) {
        let sheet = UIAlertController(title: m.uid, message: nil, preferredStyle: .actionSheet)
        if !isOwner {
            sheet.addAction(UIAlertAction(title: "设为管理员 setMemberRole(2)", style: .default) { [weak self] _ in
                self?.runAction("setMemberRole") { try await self?.model.client?.setMemberRole(cid: self?.cid ?? "", uid: m.uid, role: 2) }
            })
            sheet.addAction(UIAlertAction(title: "设为普通成员 setMemberRole(1)", style: .default) { [weak self] _ in
                self?.runAction("setMemberRole") { try await self?.model.client?.setMemberRole(cid: self?.cid ?? "", uid: m.uid, role: 1) }
            })
            sheet.addAction(UIAlertAction(title: "禁言 60 秒 muteMember", style: .default) { [weak self] _ in
                self?.runAction("muteMember") { try await self?.model.client?.muteMember(cid: self?.cid ?? "", uid: m.uid, durationSec: 60) }
            })
            sheet.addAction(UIAlertAction(title: "解除禁言 muteMember(0)", style: .default) { [weak self] _ in
                self?.runAction("解除禁言") { try await self?.model.client?.muteMember(cid: self?.cid ?? "", uid: m.uid, durationSec: 0) }
            })
            sheet.addAction(UIAlertAction(title: "移出群聊 removeMembers", style: .destructive) { [weak self] _ in
                self?.runAction("removeMembers") { try await self?.model.client?.removeMembers(cid: self?.cid ?? "", uids: [m.uid]) }
            })
        }
        sheet.addAction(UIAlertAction(title: "把群主转让给 TA（transferGroup）", style: .default) { [weak self] _ in
            self?.runAction("transferGroup") { try await self?.model.client?.transferGroup(cid: self?.cid ?? "", newOwnerUID: m.uid) }
        })
        sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
        sheet.popoverPresentationController?.sourceView = view
        present(sheet, animated: true)
    }

    private func promptTransfer() {
        let alert = UIAlertController(title: "转让群主（transferGroup）", message: "输入新群主 UID", preferredStyle: .alert)
        alert.addTextField { $0.placeholder = "新群主 UID" }
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "转让", style: .default) { [weak self] _ in
            guard let self, let uid = alert.textFields?.first?.text, !uid.isEmpty else { return }
            self.runAction("transferGroup") { try await self.model.client?.transferGroup(cid: self.cid, newOwnerUID: uid) }
        })
        present(alert, animated: true)
    }

    private func confirmQuit() {
        let alert = UIAlertController(title: "退出群聊（quitGroup）", message: "退出后将不再接收该群新消息", preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "退群", style: .destructive) { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                do {
                    try await self.model.client?.quitGroup(cid: self.cid)
                    await self.model.refreshConversations()
                    self.navigationController?.popViewController(animated: true)
                } catch {
                    self.statusLabel.text = "退群失败：\(error.localizedDescription)"
                }
            }
        })
        present(alert, animated: true)
    }

    private func confirmDismiss() {
        let alert = UIAlertController(title: "解散群聊（dismissGroup）", message: "解散后群将不可恢复，确认解散？", preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "取消", style: .cancel))
        alert.addAction(UIAlertAction(title: "解散", style: .destructive) { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                do {
                    try await self.model.client?.dismissGroup(cid: self.cid)
                    await self.model.refreshConversations()
                    self.navigationController?.popViewController(animated: true)
                } catch {
                    self.statusLabel.text = "解散失败：\(error.localizedDescription)"
                }
            }
        })
        present(alert, animated: true)
    }

    private func runAction(_ name: String, _ work: @escaping () async throws -> Void) {
        Task { @MainActor in
            do {
                try await work()
                statusLabel.text = "\(name) 执行成功"
                load()
            } catch {
                statusLabel.text = "\(name) 失败：\(error.localizedDescription)"
            }
        }
    }
}
