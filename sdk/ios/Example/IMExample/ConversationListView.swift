import SwiftUI
import IMKit

struct ConversationListView: View {
    @ObservedObject var model: AppViewModel
    @State private var showNewSingle = false
    @State private var showNewGroup = false
    @State private var peerUID = ""
    @State private var groupName = ""
    @State private var groupMembers = ""
    @State private var searchKeyword = ""
    @State private var searchResults: [IMMessage] = []

    var body: some View {
        VStack(spacing: 0) {
            if !model.statusBanner.isEmpty {
                Text(model.statusBanner)
                    .font(.caption)
                    .padding(6)
                    .frame(maxWidth: .infinity)
                    .background(Color.blue.opacity(0.1))
            }
            List {
                Section(header: HStack { Text("会话"); Spacer(); Text(model.connectionStateText).font(.caption2) }) {
                    ForEach(model.conversations, id: \.cid) { conv in
                        NavigationLink(destination: ChatView(model: model, conversation: conv)) {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack {
                                    Text(conv.displayName).font(.headline)
                                    Spacer()
                                    if conv.unreadCount > 0 {
                                        Text("\(conv.unreadCount)")
                                            .font(.caption2)
                                            .padding(.horizontal, 6).padding(.vertical, 2)
                                            .background(Color.red).foregroundColor(.white)
                                            .clipShape(Capsule())
                                    }
                                }
                                Text(conv.lastMsg?.text ?? (conv.type == 2 ? "群聊" : "点击开始聊天"))
                                    .font(.subheadline).foregroundColor(.gray).lineLimit(1)
                            }
                        }
                    }
                }
                if !searchResults.isEmpty {
                    Section(header: Text("本地搜索结果（\(searchResults.count)）")) {
                        ForEach(searchResults, id: \.msgID) { msg in
                            VStack(alignment: .leading) {
                                Text(msg.text ?? "[消息]").font(.body)
                                Text(msg.cid).font(.caption2).foregroundColor(.gray)
                            }
                        }
                    }
                }
            }
            .searchable(text: $searchKeyword)
            .onChange(of: searchKeyword) { keyword in
                Task { searchResults = await model.searchMessages(keyword: keyword) }
            }
        }
        .navigationTitle("会话列表")
        .toolbar {
            ToolbarItem(placement: .navigationBarLeading) {
                Button("退出") { Task { await model.logout() } }
            }
            ToolbarItem(placement: .navigationBarTrailing) {
                HStack {
                    Button("单聊") { showNewSingle = true }
                    Button("建群") { showNewGroup = true }
                }
            }
        }
        .sheet(isPresented: $showNewSingle) {
            NavigationView {
                Form {
                    Section(header: Text("对方 UID")) {
                        TextField("如 bob", text: $peerUID)
                    }
                    Button("创建单聊会话") {
                        Task {
                            if let conv = await model.createSingleConversation(peerUID: peerUID) {
                                model.statusBanner = "已创建会话 \(conv.cid)"
                            }
                            showNewSingle = false
                        }
                    }
                }
                .navigationTitle("新建单聊")
            }
        }
        .sheet(isPresented: Binding(
            get: { model.demoOpenCID != nil },
            set: { isOpen in if !isOpen { model.demoOpenCID = nil } }
        )) {
            if let cid = model.demoOpenCID {
                if cid.hasPrefix("g:") {
                    NavigationView { GroupManageView(model: model, cid: cid) }
                } else if let conv = model.conversations.first(where: { $0.cid == cid }) {
                    NavigationView { ChatView(model: model, conversation: conv) }
                }
            }
        }
        .sheet(isPresented: $showNewGroup) {
            NavigationView {
                Form {
                    Section(header: Text("群名称")) {
                        TextField("群名", text: $groupName)
                    }
                    Section(header: Text("初始成员 UID（逗号分隔）")) {
                        TextField("bob,carol", text: $groupMembers)
                    }
                    Button("创建群聊") {
                        Task {
                            _ = await model.createGroup(name: groupName, membersText: groupMembers)
                            showNewGroup = false
                        }
                    }
                }
                .navigationTitle("新建群聊")
            }
        }
        .onAppear {
            Task { await model.refreshConversations() }
        }
    }
}
