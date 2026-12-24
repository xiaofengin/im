package com.xiaofeng.imexample

import android.graphics.Color
import android.os.Bundle
import android.view.Gravity
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.xiaofeng.imkit.IMException
import com.xiaofeng.imkit.IMMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

class ChatActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private val messages = mutableListOf<IMMessage>()
    private lateinit var adapter: MsgAdapter
    private lateinit var statusText: TextView
    private lateinit var inputEt: EditText
    private var cid: String = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        cid = intent.getStringExtra("cid") ?: ""
        val title = intent.getStringExtra("title") ?: cid
        val type = intent.getIntExtra("type", if (cid.startsWith("g:")) 2 else 1)

        val root = vBox().apply { setBackgroundColor(Color.WHITE) }
        val bar = hBox().apply {
            addView(button("返回") { finish() })
            addView(text(title, 17f, true).apply {
                gravity = Gravity.CENTER_VERTICAL
                layoutParams = lp(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f)
            })
            if (type == 2 || cid.startsWith("g:")) {
                addView(button("群管理") { showGroupManage() })
            }
        }
        root.addView(bar)

        statusText = text("", 12f).apply { setTextColor(Color.parseColor("#D97706")) }
        root.addView(statusText)

        adapter = MsgAdapter(messages, AppSession.uid) { msg -> onMessageLongPress(msg) }
        val rv = RecyclerView(this)
        rv.layoutManager = LinearLayoutManager(this)
        rv.adapter = adapter
        root.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))

        val inputRow = hBox()
        inputEt = input("输入消息")
        inputRow.addView(inputEt, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        inputRow.addView(button("发送") { sendCurrentDraft() })
        root.addView(inputRow)

        setContentView(root)
        loadMessages()

        val autoSend = intent.getStringExtra("auto_send_text")
        if (!autoSend.isNullOrEmpty()) {
            inputEt.setText(autoSend)
            sendCurrentDraft()
        }
    }

    private fun loadMessages() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                client.getMessagesRemote(cid, direction = 1, limit = 100)
            } catch (_: Exception) {
            }
            try {
                val local = client.getMessagesLocal(cid, direction = 1, limit = 100)
                messages.clear()
                messages.addAll(local.messages.sortedBy { it.seq })
                adapter.notifyDataSetChanged()
            } catch (e: Exception) {
                statusText.text = "加载消息失败：${e.message}"
            }
        }
    }

    private fun sendCurrentDraft() {
        val text = inputEt.text.toString().trim()
        val client = AppSession.client ?: return
        if (text.isEmpty()) return
        inputEt.setText("")
        statusText.text = "发送中..."
        scope.launch {
            try {
                client.sendText(cid, text)
                statusText.text = "已发送"
                loadMessages()
            } catch (e: IMException) {
                statusText.text = "发送失败(${e.code})：${e.message}"
            } catch (e: Exception) {
                statusText.text = "发送异常：${e.message}"
            }
        }
    }

    private fun onMessageLongPress(msg: IMMessage) {
        if (msg.senderUID != AppSession.uid || msg.status == 2) return
        AlertDialog.Builder(this).setTitle("撤回消息").setMessage("撤回这条消息？")
            .setPositiveButton("撤回") { _, _ ->
                val client = AppSession.client ?: return@setPositiveButton
                scope.launch {
                    try {
                        client.recallMessage(cid, msg.seq)
                        loadMessages()
                    } catch (e: Exception) {
                        statusText.text = "撤回失败：${e.message}"
                    }
                }
            }.setNegativeButton("取消", null).show()
    }

    private fun showGroupManage() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val info = client.getGroup(cid)
                val members = client.getMembers(cid, limit = 100).members
                val summary = buildString {
                    appendLine("群名：${info.name}")
                    appendLine("人数：${info.memberCount}   群主：${info.ownerUID}")
                    appendLine("全员禁言：${info.muteAll}   公告：${info.notice}")
                    appendLine("成员：" + members.joinToString(", ") { "${it.uid}(role=${it.role})" })
                }
                val options = arrayOf("开关全员禁言", "添加成员", "移除成员", "解除全员禁言")
                AlertDialog.Builder(this@ChatActivity).setTitle("群管理")
                    .setMessage(summary)
                    .setItems(options) { _, which ->
                        when (which) {
                            0 -> groupAction { client.muteAll(cid, !info.muteAll) }
                            3 -> groupAction { client.muteAll(cid, false) }
                            1 -> promptUid("添加成员 UID") { uid -> groupAction { client.addMembers(cid, listOf(uid)) } }
                            2 -> promptUid("移除成员 UID") { uid -> groupAction { client.removeMembers(cid, listOf(uid)) } }
                        }
                    }
                    .setPositiveButton("关闭", null).show()
            } catch (e: Exception) {
                statusText.text = "读取群资料失败：${e.message}"
            }
        }
    }

    private fun promptUid(title: String, block: (String) -> Unit) {
        val et = input("UID")
        AlertDialog.Builder(this).setTitle(title).setView(et)
            .setPositiveButton("确定") { _, _ -> block(et.text.toString().trim()) }
            .setNegativeButton("取消", null).show()
    }

    private fun groupAction(block: suspend () -> Any?) {
        scope.launch {
            try {
                block()
                statusText.text = "群操作已完成"
            } catch (e: Exception) {
                statusText.text = "群操作失败：${e.message}"
            }
        }
    }

    class MsgAdapter(private val data: List<IMMessage>, private val selfUid: String, private val onLong: (IMMessage) -> Unit) :
        RecyclerView.Adapter<MsgAdapter.VH>() {
        class VH(val row: LinearLayout, val bubble: TextView, val meta: TextView) : RecyclerView.ViewHolder(row)

        override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
            val ctx = parent.context
            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                setPadding(ctx.dp(8), ctx.dp(4), ctx.dp(8), ctx.dp(4))
            }
            val meta = ctx.text("", 11f).apply { setTextColor(Color.GRAY) }
            val bubble = ctx.text("", 15f).apply { setPadding(ctx.dp(10), ctx.dp(8), ctx.dp(10), ctx.dp(8)) }
            row.addView(meta)
            row.addView(bubble)
            return VH(row, bubble, meta)
        }

        override fun getItemCount(): Int = data.size

        override fun onBindViewHolder(holder: VH, position: Int) {
            val m = data[position]
            val mine = m.senderUID == selfUid
            holder.meta.text = m.senderUID
            holder.row.gravity = if (mine) Gravity.END else Gravity.START
            holder.bubble.text = when {
                m.status == 2 -> "[已撤回]"
                m.text != null -> m.text
                m.type == 2 -> "[图片]"
                m.type == 5 -> "[文件]"
                else -> "[消息 ${m.type}]"
            }
            holder.bubble.background = roundBg(if (mine) "#C9F7D4" else "#F1F2F4", 10, holder.row.context)
            holder.bubble.setOnLongClickListener { onLong(m); true }
        }
    }
}
