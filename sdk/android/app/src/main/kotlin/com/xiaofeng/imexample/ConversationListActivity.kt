package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.xiaofeng.imkit.IMConversation
import com.xiaofeng.imkit.IMMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

class ConversationListActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private val items = mutableListOf<IMConversation>()
    private lateinit var adapter: ConvAdapter
    private lateinit var statusText: TextView
    private lateinit var searchInput: EditText

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val root = vBox()

        val bar = hBox().apply {
            addView(text("会话", 20f, true).apply { layoutParams = lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) })
            addView(button("单聊") { showNewSingleDialog() })
            addView(button("建群") { showNewGroupDialog() })
            addView(button("退出") { doLogout() })
        }
        root.addView(bar)

        val searchRow = hBox()
        searchInput = input("搜索本地消息")
        searchRow.addView(searchInput, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        searchRow.addView(button("搜索") { doSearch() })
        root.addView(searchRow)

        statusText = text("加载会话中...", 12f).apply { setTextColor(Color.GRAY) }
        root.addView(statusText)

        adapter = ConvAdapter(items) { conv -> openChat(conv) }
        val rv = RecyclerView(this)
        rv.layoutManager = LinearLayoutManager(this)
        rv.adapter = adapter
        root.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        setContentView(root)
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val page = client.getConversations(limit = 100)
                items.clear()
                items.addAll(page.conversations)
                adapter.notifyDataSetChanged()
                statusText.text = "${items.size} 个会话"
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

    private fun showNewSingleDialog() {
        val et = input("对方 UID")
        AlertDialog.Builder(this).setTitle("新建单聊会话").setView(et)
            .setPositiveButton("创建") { _, _ ->
                val peer = et.text.toString().trim()
                val client = AppSession.client ?: return@setPositiveButton
                scope.launch {
                    try {
                        val conv = client.createConversation(peer)
                        refresh()
                        openChat(conv)
                    } catch (e: Exception) {
                        statusText.text = "创建单聊失败：${e.message}"
                    }
                }
            }.setNegativeButton("取消", null).show()
    }

    private fun showNewGroupDialog() {
        val container = vBox()
        val nameEt = input("群名")
        val membersEt = input("初始成员 UID（逗号分隔）")
        container.addView(nameEt)
        container.addView(membersEt)
        AlertDialog.Builder(this).setTitle("创建群聊").setView(container)
            .setPositiveButton("建群") { _, _ ->
                val client = AppSession.client ?: return@setPositiveButton
                val uids = membersEt.text.toString().split(",").map { it.trim() }.filter { it.isNotEmpty() }
                scope.launch {
                    try {
                        client.createGroup(nameEt.text.toString().trim(), uids)
                        refresh()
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
            val found: List<IMMessage> = try {
                client.searchLocal(kw, limit = 50)
            } catch (e: Exception) {
                statusText.text = "搜索失败：${e.message}"
                emptyList()
            }
            statusText.text = "本地搜索 '$kw' 命中 ${found.size} 条"
            if (found.isNotEmpty()) {
                val texts = found.map { "${it.text ?: "[" + it.type + "]"}  (${it.senderUID})" }.toTypedArray()
                AlertDialog.Builder(this@ConversationListActivity)
                    .setTitle("搜索结果")
                    .setItems(texts, null)
                    .setPositiveButton("关闭", null)
                    .show()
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

    class ConvAdapter(private val data: List<IMConversation>, private val onClick: (IMConversation) -> Unit) :
        RecyclerView.Adapter<ConvAdapter.VH>() {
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
            )
            row.addView(col, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            row.addView(badge)
            return VH(row, title, sub, badge)
        }

        override fun getItemCount(): Int = data.size

        override fun onBindViewHolder(holder: VH, position: Int) {
            val c = data[position]
            holder.title.text = c.displayName
            holder.sub.text = c.lastMsg?.text ?: if (c.type == 2) "群聊" else "开始聊天"
            holder.badge.text = if (c.unreadCount > 0) "${c.unreadCount}" else ""
            holder.row.setOnClickListener { onClick(c) }
        }
    }
}
