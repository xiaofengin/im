import SwiftUI
import IMKit

struct ChatView: View {
    @ObservedObject var model: AppViewModel
    let conversation: IMConversation

    @State private var messages: [IMMessage] = []
    @State private var draft = ""
    @State private var statusText = ""
    @State private var showGroupManage = false

    var body: some View {
        VStack(spacing: 0) {
            if !statusText.isEmpty {
                Text(statusText).font(.caption).padding(4).foregroundColor(.orange)
            }
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 8) {
                    ForEach(messages, id: \.msgID) { msg in
                        HStack {
                            if msg.senderUID == model.uid { Spacer() }
                            VStack(alignment: msg.senderUID == model.uid ? .trailing : .leading, spacing: 2) {
                                Text(msg.senderUID).font(.caption2).foregroundColor(.gray)
                                Text(displayBody(msg))
                                    .padding(10)
                                    .background(msg.senderUID == model.uid ? Color.green.opacity(0.25) : Color.gray.opacity(0.15))
                                    .cornerRadius(10)
                            }
                            .contextMenu {
                                if msg.senderUID == model.uid && msg.status != 2 {
                                    Button("撤回") {
                                        _ = Task {
                                            do {
                                                try await model.client?.recallMessage(cid: conversation.cid, seq: msg.seq)
                                                await reload()
                                            } catch let err as IMError {
                                                statusText = "撤回失败：\(err.message)"
                                            }
                                        }
                                    }
                                }
                            }
                            if msg.senderUID != model.uid { Spacer() }
                        }
                        .padding(.horizontal, 12)
                    }
                }
                .padding(.vertical, 8)
            }
            Divider()
            HStack(spacing: 8) {
                TextField("输入消息", text: $draft)
                    .textFieldStyle(RoundedBorderTextFieldStyle())
                Button("发送") { Task { await sendDraft() } }
                    .disabled(draft.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            .padding(10)
        }
        .navigationTitle(conversation.displayName)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if conversation.type == 2 {
                Button("群管理") { showGroupManage = true }
            }
        }
        .sheet(isPresented: $showGroupManage) {
            NavigationView {
                GroupManageView(model: model, cid: conversation.cid)
            }
        }
        .onAppear {
            Task {
                await reload()
                if conversation.type == 1 {
                    _ = await model.createSingleConversation(peerUID: conversation.peerUID)
                }
            }
        }
    }

    private func displayBody(_ msg: IMMessage) -> String {
        if msg.status == 2 { return "[已撤回]" }
        if let text = msg.text { return text }
        switch msg.type {
        case 2: return "[图片]"
        case 3: return "[语音]"
        case 4: return "[视频]"
        case 5: return "[文件]"
        default: return "[消息类型 \(msg.type)]"
        }
    }

    private func reload() async {
        guard let client = model.client else { return }
        if let remote = try? await client.getMessagesRemote(cid: conversation.cid, direction: 1, limit: 100) {
            _ = remote
        }
        if let local = try? await client.getMessagesLocal(cid: conversation.cid, direction: 1, limit: 100) {
            messages = local.messages.sorted { $0.seq < $1.seq }
        }
    }

    private func sendDraft() async {
        let text = draft.trimmingCharacters(in: .whitespaces)
        guard !text.isEmpty, let client = model.client else { return }
        draft = ""
        do {
            _ = try await client.sendText(cid: conversation.cid, text: text)
            await reload()
        } catch let err as IMError {
            statusText = "发送失败（\(err.code)）：\(err.message)"
            if err.isConversationNotFound {
                _ = await model.createSingleConversation(peerUID: conversation.peerUID)
            }
            draft = text
        } catch {
            statusText = "发送异常：\(error.localizedDescription)"
            draft = text
        }
    }
}
