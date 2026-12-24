import SwiftUI
import IMKit

struct GroupManageView: View {
    @ObservedObject var model: AppViewModel
    let cid: String

    @State private var group: IMGroupInfo?
    @State private var members: [IMGroupMember] = []
    @State private var newUID = ""
    @State private var noticeDraft = ""
    @State private var message = ""

    var body: some View {
        Form {
            if let group {
                Section(header: Text("群资料")) {
                    Text("群 ID：\(group.cid)")
                    Text("群名：\(group.name)")
                    Text("人数：\(group.memberCount)")
                    Text("群主：\(group.ownerUID)")
                    Toggle("全员禁言", isOn: Binding(
                        get: { group.muteAll },
                        set: { value in
                            Task {
                                try? await model.client?.muteAll(cid: cid, muteAll: value)
                                await load()
                            }
                        }
                    ))
                    TextField("公告", text: $noticeDraft)
                    Button("保存群名/公告") {
                        Task {
                            _ = try? await model.client?.updateGroup(cid: cid, name: group.name, notice: noticeDraft)
                            await load()
                        }
                    }
                }
            }
            Section(header: Text("添加成员")) {
                HStack {
                    TextField("成员 UID", text: $newUID)
                    Button("添加") {
                        guard let uid = Optional(newUID.trimmingCharacters(in: .whitespaces)), !uid.isEmpty else { return }
                        Task {
                            _ = try? await model.client?.addMembers(cid: cid, uids: [uid])
                            newUID = ""
                            await load()
                        }
                    }
                }
            }
            Section(header: Text("群成员（\(members.count)）")) {
                ForEach(members, id: \.uid) { m in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Text(m.uid).font(.body)
                            Spacer()
                            Text(roleLabel(m.role)).font(.caption).foregroundColor(.blue)
                        }
                        if Double(m.mutedUntil) > Date().timeIntervalSince1970 * 1000 {
                            Text("禁言至 \(Date(timeIntervalSince1970: TimeInterval(m.mutedUntil) / 1000))")
                                .font(.caption).foregroundColor(.red)
                        }
                        HStack(spacing: 16) {
                            Button("禁言60秒") {
                                Task {
                                    try? await model.client?.muteMember(cid: cid, uid: m.uid, durationSec: 60)
                                    await load()
                                }
                            }
                            Button("解除禁言") {
                                Task {
                                    try? await model.client?.muteMember(cid: cid, uid: m.uid, durationSec: 0)
                                    await load()
                                }
                            }
                            Button("设为管理员") {
                                Task {
                                    try? await model.client?.setMemberRole(cid: cid, uid: m.uid, role: 2)
                                    await load()
                                }
                            }
                            Button("移除") {
                                Task {
                                    try? await model.client?.removeMembers(cid: cid, uids: [m.uid])
                                    await load()
                                }
                            }
                        }
                        .font(.caption)
                    }
                }
            }
            if !message.isEmpty {
                Text(message).foregroundColor(.gray)
            }
        }
        .navigationTitle("群管理")
        .onAppear {
            noticeDraft = group?.notice ?? ""
            Task { await load() }
        }
    }

    private func roleLabel(_ role: UInt32) -> String {
        switch role {
        case 3: return "群主"
        case 2: return "管理员"
        default: return "成员"
        }
    }

    private func load() async {
        guard let client = model.client else { return }
        group = try? await client.getGroup(cid: cid)
        noticeDraft = group?.notice ?? noticeDraft
        members = (try? await client.getMembers(cid: cid))?.members ?? []
    }
}
