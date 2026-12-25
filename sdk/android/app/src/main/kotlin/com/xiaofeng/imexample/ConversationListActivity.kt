package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.xiaofeng.imkit.IMConversation
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

class ConversationListActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private val items = mutableListOf<IMConversation>()
    private lateinit var adapter: ConvAdapter
    private lateinit var statusText: TextView
    private lateinit var searchInput: EditText
    private var lastRefreshMs = 0L

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val root = vBox().apply { setBackgroundColor(Color.WHITE) }

        val bar = hBox().apply {
            addView(text("会话", 20f, true).apply { layoutParams = lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) })
            addView(button("工具箱") { startActivity(Intent(this@ConversationListActivity, SdkToolsActivity::class.java)) })
            addView(button("单聊") { showNewSingleDialog() })
            addView(button("建群") { showNewGroupDialog() })
            addView(button("退出") { doLogout() })
        }
        root.addView(bar)

        val searchRow = hBox()
        searchInput = input("搜索本地消息（searchLocal）")
        searchRow.addView(searchInput, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        searchRow.addView(button("搜索") { doSearch() })
        root.addView(searchRow)

        statusText = text("加载会话中...", 12f).apply { setTextColor(Color.GRAY) }
        root.addView(statusText)

        adapter = ConvAdapter(items,
            onClick = { conv -> openChat(conv) },
            onLongClick = { conv -> showConvActions(conv) })
        val rv = RecyclerView(this)
        rv.layoutManager = LinearLayoutManager(this)
        rv.adapter = adapter
        root.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        setContentView(root)

        // 实时事件驱动会话列表刷新（收到新消息、群变更、已读同步都会触发）
        scope.launch {
            AppSession.liveEvents.collect {
                val now = System.currentTimeMillis()
                if (now - lastRefreshMs > 350) {
                    lastRefreshMs = now
                    refresh()
                }
            }
        }

        if (intent.getStringExtra("open_tools") != null) {
            val ti = Intent(this, SdkToolsActivity::class.java)
            if (intent.getBooleanExtra("run_selftest", false)) ti.putExtra("run_selftest", true)
            startActivity(ti)
        }
        val openPeer = intent.getStringExtra("open_peer")
        if (!openPeer.isNullOrEmpty()) {
            openSingleAndChat(openPeer)
        }
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val page = client.getConversations(limit = 200)
                val active = page.conversations.filter { !it.left && it.status == 1L }
                    .sortedWith(compareByDescending<IMConversation> { it.pinned }.thenByDescending { it.lastMsgAt })
                val closed = page.conversations.filter { it.left || it.status != 1L }
                items.clear()
                items.addAll(active + closed)
                adapter.notifyDataSetChanged()
                statusText.text = "${items.size} 个会话 · ${AppSession.connectionStateText}"
            } catch (e: Exception) {
                statusText.text = "刷新失败：${e.message}"
            }
        }
    }

    private fun openChat(conv: IMConversation) {
        val intent = Intent(this, ChatActivity::class.java)
        intent.putExtra("cid", conv.cid)
        intent.putExtra("title", conv.displayName)
        intent.putExtra("type", conv.type)
        intent.putExtra("peer_uid", conv.peerUID)
        startActivity(intent)
    }

    private fun showConvActions(conv: IMConversation) {
        val closedTag = if (conv.left || conv.status != 1L) "（已解散/退出）" else ""
        val pinTitle = if (conv.pinned) "取消置顶" else "会话置顶 setConversationPinned"
        val muteTitle = if (conv.muted) "关闭免打扰" else "会话免打扰 setConversationMuted"
        val options = arrayOf(pinTitle, muteTitle, "标记已读 markRead", "清空聊天记录 clearHistory", "取消")
        AlertDialog.Builder(this).setTitle(conv.displayName + closedTag)
            .setItems(options) { _, which ->
                val client = AppSession.client ?: return@setItems
                scope.launch {
                    try {
                        when (which) {
                            0 -> client.setConversationPinned(conv.cid, !conv.pinned)
                            1 -> client.setConversationMuted(conv.cid, !conv.muted)
                            2 -> client.markRead(conv.cid, conv.maxSeq)
                            3 -> client.clearHistory(conv.cid)
                        }
                        delay(100)
                        refresh()
                    } catch (e: Exception) {
                        statusText.text = "操作失败：${e.message}"
                    }
                }
            }.show()
    }

    private fun openSingleAndChat(peer: String) {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val conv = client.createConversation(peer)
                refresh()
                openChat(conv)
            } catch (e: Exception) {
                statusText.text = "创建单聊失败：${e.message}"
            }
        }
    }

    private fun showNewSingleDialog() {
        val et = input("对方 UID")
        AlertDialog.Builder(this).setTitle("新建单聊会话 createConversation").setView(et)
            .setPositiveButton("创建") { _, _ ->
                openSingleAndChat(et.text.toString().trim())
            }.setNegativeButton("取消", null).show()
    }

    private fun showNewGroupDialog() {
        val container = vBox()
        val defaultMembers = listOf("demoalice", "demobob", "democarol", "demodave").filter { it != AppSession.uid }.joinToString(",")
        val nameEt = input("群名", "Android 演示群")
        val membersEt = input("初始成员 UID（逗号分隔）", defaultMembers)
        container.addView(nameEt)
        container.addView(membersEt)
        AlertDialog.Builder(this).setTitle("创建群聊 createGroup").setView(container)
            .setPositiveButton("建群") { _, _ ->
                val client = AppSession.client ?: return@setPositiveButton
                val uids = membersEt.text.toString().split(",").map { it.trim() }.filter { it.isNotEmpty() }
                scope.launch {
                    try {
                        val conv = client.createGroup(nameEt.text.toString().trim(), uids, notice = "Android Demo 群")
                        refresh()
                        openChat(conv)
                    } catch (e: Exception) {
                        statusText.text = "建群失败：${e.message}"
                    }
                }
            }.setNegativeButton("取消", null).show()
    }

    private fun doSearch() {
        val kw = searchInput.text.toString().trim()
        if (kw.isEmpty()) return
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val found = client.searchLocal(kw, limit = 30)
                statusText.text = "searchLocal('$kw') 命中 ${found.size} 条"
                val texts = if (found.isEmpty()) arrayOf("无命中") else found.map {
                    "${it.text ?: "[附件/${it.type}]"}  (${it.senderUID})"
                }.toTypedArray()
                AlertDialog.Builder(this@ConversationListActivity)
                    .setTitle("本地搜索结果")
                    .setItems(texts, null)
                    .setPositiveButton("关闭", null)
                    .show()
            } catch (e: Exception) {
                statusText.text = "搜索失败：${e.message}"
            }
        }
    }

    private fun doLogout() {
        scope.launch {
            AppSession.logout()
            startActivity(Intent(this@ConversationListActivity, LoginActivity::class.java))
            finish()
        }
    }

    class ConvAdapter(
        private val data: List<IMConversation>,
        private val onClick: (IMConversation) -> Unit,
        private val onLongClick: (IMConversation) -> Unit,
    ) : RecyclerView.Adapter<ConvAdapter.VH>() {
        class VH(val row: LinearLayout, val title: TextView, val sub: TextView, val badge: TextView) : RecyclerView.ViewHolder(row)

        override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
            val ctx = parent.context
            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                setPadding(ctx.dp(12), ctx.dp(10), ctx.dp(12), ctx.dp(10))
                background = roundBg("#F4F5F7", 8, ctx)
            }
            val col = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
            val title = ctx.text("", 16f, true)
            val sub = ctx.text("", 13f).apply { setTextColor(Color.GRAY) }
            col.addView(title)
            col.addView(sub)
            val badge = ctx.text("", 12f, true).apply { setTextColor(Color.RED) }
            row.layoutParams = RecyclerView.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { bottomMargin = ctx.dp(6) }
            row.addView(col, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            row.addView(badge)
            return VH(row, title, sub, badge)
        }

        override fun getItemCount(): Int = data.size

        override fun onBindViewHolder(holder: VH, position: Int) {
            val c = data[position]
            val closedTag = if (c.left || c.status != 1L) "（已解散/退出）" else ""
            holder.title.text = (if (c.pinned) "📌 " else "") + c.displayName + closedTag + (if (c.muted) " 🔕" else "")
            val preview = c.lastMsg?.text ?: if (c.type == 2) "群聊" else "开始聊天"
            holder.sub.text = preview
            holder.badge.text = if (c.unreadCount > 0) "${c.unreadCount}" else ""
            holder.row.setOnClickListener { onClick(c) }
            holder.row.setOnLongClickListener { onLongClick(c); true }
        }
    }
}
