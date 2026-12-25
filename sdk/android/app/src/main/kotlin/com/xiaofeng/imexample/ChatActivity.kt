package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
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
import com.xiaofeng.imkit.ProtoWriter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import java.io.ByteArrayOutputStream
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class ChatActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private val messages = mutableListOf<IMMessage>()
    private lateinit var adapter: MsgAdapter
    private lateinit var statusText: TextView
    private lateinit var inputEt: EditText
    private lateinit var progressLabel: TextView
    private var cid: String = ""
    private var convType = 1
    private var peerUid = ""
    private var currentUploadTaskID = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        cid = intent.getStringExtra("cid") ?: ""
        val title = intent.getStringExtra("title") ?: cid
        convType = intent.getIntExtra("type", if (cid.startsWith("g:")) 2 else 1)
        peerUid = intent.getStringExtra("peer_uid") ?: ""

        val root = vBox().apply { setBackgroundColor(Color.WHITE) }
        val bar = hBox().apply {
            addView(button("返回") { finish() })
            addView(text(title, 17f, true).apply {
                gravity = Gravity.CENTER_VERTICAL
                layoutParams = lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            })
            addView(button("功能") { showFeatureMenu() })
            if (convType == 2 || cid.startsWith("g:")) {
                addView(button("群管理") {
                    startActivity(Intent(this@ChatActivity, GroupDetailActivity::class.java)
                        .putExtra("cid", cid))
                })
            }
        }
        root.addView(bar)

        statusText = text("", 12f).apply { setTextColor(Color.parseColor("#D97706")) }
        root.addView(statusText)
        progressLabel = text("", 11f).apply { setTextColor(Color.parseColor("#2563EB")) }
        root.addView(progressLabel)

        adapter = MsgAdapter(messages, AppSession.uid) { msg -> onMessageLongPress(msg) }
        val rv = RecyclerView(this)
        rv.layoutManager = LinearLayoutManager(this).apply { stackFromEnd = true }
        rv.adapter = adapter
        root.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))

        val inputRow = hBox()
        inputEt = input("输入消息")
        inputRow.addView(inputEt, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        inputRow.addView(button("附件") { showAttachmentMenu() })
        inputRow.addView(button("发送") { sendCurrentDraft() })
        root.addView(inputRow)

        setContentView(root)

        val client = AppSession.client
        client?.setUploadProgress { taskID, sent, total ->
            runOnUiThread {
                currentUploadTaskID = taskID
                val pct = if (total > 0) (sent * 100 / total).toInt() else 0
                progressLabel.text = "附件上传进度：$sent/$total bytes ($pct%) · taskID=${taskID.take(8)}"
            }
        }

        scope.launch {
            AppSession.liveEvents.collect { ev ->
                if (ev.cid == cid) loadMessages(remote = true)
            }
        }

        loadMessages(remote = true)

        val autoSend = intent.getStringExtra("auto_send_text")
        if (!autoSend.isNullOrEmpty()) {
            inputEt.setText(autoSend)
            sendCurrentDraft()
        }
    }

    override fun onDestroy() {
        AppSession.client?.setUploadProgress(null)
        super.onDestroy()
    }

    private fun loadMessages(remote: Boolean) {
        val client = AppSession.client ?: return
        scope.launch {
            if (remote) {
                try {
                    client.getMessagesRemote(cid, direction = 1, limit = 100)
                } catch (e: Exception) {
                    statusText.text = "拉远端失败（稍后重试）：${e.message}"
                }
            }
            try {
                val local = client.getMessagesLocal(cid, direction = 1, limit = 200)
                messages.clear()
                messages.addAll(local.messages.sortedBy { it.seq })
                adapter.notifyDataSetChanged()
                val last = messages.lastOrNull()
                if (last != null) {
                    try { client.markRead(cid, last.seq) } catch (_: Exception) {}
                }
                if (local.expired) {
                    statusText.text = "更早的消息已过期（startSeq=${local.startSeq}）"
                } else if (messages.isNotEmpty()) {
                    statusText.text = "本地缓存 ${messages.size} 条 · 长按消息可编辑/撤回/删除/查回执"
                }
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
                val r = client.sendText(cid, text)
                statusText.text = "已发送 seq=${r.seq}"
                loadMessages(remote = false)
            } catch (e: IMException) {
                inputEt.setText(text)
                statusText.text = "发送失败(${e.code})：${e.message}"
            } catch (e: Exception) {
                inputEt.setText(text)
                statusText.text = "发送异常：${e.message}"
            }
        }
    }

    private fun showFeatureMenu() {
        val options = mutableListOf("加载更早远端历史 getMessagesRemote", "仅本地刷新 getMessagesLocal", "搜索本会话 searchLocal")
        if (convType == 2) options.add("查最新一条群消息已读回执 getReadReceipt")
        AlertDialog.Builder(this).setTitle("聊天功能")
            .setItems(options.toTypedArray()) { _, which ->
                val title = options[which]
                when {
                    title.startsWith("加载更早") -> loadOlder()
                    title.startsWith("仅本地") -> loadMessages(remote = false)
                    title.startsWith("搜索") -> promptInput("搜索本会话（本地）", "") { kw ->
                        val client = AppSession.client ?: return@promptInput
                        scope.launch {
                            val list = client.searchLocal(kw, cid = cid, limit = 30)
                            statusText.text = "searchLocal('$kw') 命中 ${list.size} 条"
                        }
                    }
                    title.startsWith("查最新") -> {
                        val last = messages.lastOrNull() ?: return@setItems
                        // label 已选中项

                        showReceipt(last.seq)
                    }
                }
            }.show()
    }

    private fun loadOlder() {
        val client = AppSession.client ?: return
        val anchor = messages.firstOrNull()?.seq ?: 0L
        scope.launch {
            try {
                val page = client.getMessagesRemote(cid, anchorSeq = anchor, direction = 1, limit = 20)
                val local = client.getMessagesLocal(cid, anchorSeq = 0, direction = 1, limit = 300)
                messages.clear()
                messages.addAll(local.messages.sortedBy { it.seq })
                adapter.notifyDataSetChanged()
                statusText.text = if (page.expired) "更早的消息已过期 expired=true（startSeq=${page.startSeq}）"
                    else "向上翻页拉取 ${page.messages.size} 条 hasMore=${page.hasMore}"
            } catch (e: Exception) {
                statusText.text = "拉取历史失败：${e.message}"
            }
        }
    }

    private fun showAttachmentMenu() {
        val opts = arrayOf(
            "生成测试 PNG 图片并发送（sendMessageWithAttachment）",
            "生成文本文件并发送附件消息",
            "仅上传文件 uploadFile（查看返回 URL）",
            "取消当前上传 cancelUpload",
        )
        AlertDialog.Builder(this).setTitle("附件与文件上传（MinIO S3）")
            .setItems(opts) { _, which ->
                when (which) {
                    0 -> sendGeneratedImage()
                    1 -> sendTextFile()
                    2 -> uploadOnly()
                    3 -> {
                        val client = AppSession.client ?: return@setItems
                        if (currentUploadTaskID.isNotEmpty()) {
                            client.cancelUpload(currentUploadTaskID)
                            progressLabel.text = "已调用 cancelUpload($currentUploadTaskID)"
                        } else {
                            progressLabel.text = "当前没有进行中的上传 taskID"
                        }
                    }
                }
            }.show()
    }

    private fun makeDemoPng(): ByteArray {
        val bmp = Bitmap.createBitmap(320, 180, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        canvas.drawColor(Color.parseColor("#0D9488"))
        val p = Paint().apply { color = Color.WHITE; textSize = 26f; isAntiAlias = true }
        canvas.drawText("Android ChatDemo", 24f, 88f, p)
        canvas.drawText(SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date()), 24f, 130f, p)
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        return out.toByteArray()
    }

    private fun sendGeneratedImage() {
        val data = makeDemoPng()
        sendAttachment(2, data, "demo-${System.currentTimeMillis()}.png", "image/png")
    }

    private fun sendTextFile() {
        val data = "这是 Android Demo 生成的测试文本附件\n时间：${Date()}\n".toByteArray(Charsets.UTF_8)
        sendAttachment(5, data, "note-${System.currentTimeMillis()}.txt", "text/plain")
    }

    private fun sendAttachment(type: Int, data: ByteArray, name: String, mime: String) {
        val client = AppSession.client ?: return
        statusText.text = "附件上传发送中（${data.size} bytes）..."
        scope.launch {
            try {
                val r = client.sendMessageWithAttachment(cid, type, data = data, fileName = name, mimeType = mime)
                statusText.text = "附件消息已发送 seq=${r.seq}"
                loadMessages(remote = false)
            } catch (e: Exception) {
                statusText.text = "附件发送失败：${e.message}"
            }
        }
    }

    private fun uploadOnly() {
        val client = AppSession.client ?: return
        val data = "uploadFile-only 测试内容".toByteArray()
        statusText.text = "uploadFile 上传中..."
        scope.launch {
            try {
                val r = client.uploadFile("upload-only.txt", "text/plain", data = data, messageType = 5)
                statusText.text = "uploadFile 完成 size=${r.size}"
                AlertDialog.Builder(this@ChatActivity).setTitle("uploadFile 结果")
                    .setMessage("objectKey: ${r.objectKey}\nurl: ${r.url}\nthumbURL: ${r.thumbURL}\nformat: ${r.format}\nsize: ${r.size}")
                    .setPositiveButton("好", null).show()
            } catch (e: Exception) {
                statusText.text = "uploadFile 失败：${e.message}"
            }
        }
    }

    private fun onMessageLongPress(msg: IMMessage) {
        val opts = mutableListOf<String>()
        val mineAndActive = msg.senderUID == AppSession.uid && msg.status != 2
        if (mineAndActive) {
            opts.add("编辑消息 editMessage")
            opts.add("撤回 recallMessage")
        }
        opts.add("删除（仅自己）deleteMessage")
        opts.add("删除（双方）deleteMessage(forAll=true)")
        opts.add("标记已读到这条 markRead")
        if (convType == 2) opts.add("查已读回执 getReadReceipt（群聊）")
        else opts.add("单聊已读位置 readSeq / peerReadSeq")

        AlertDialog.Builder(this).setTitle("seq=${msg.seq} · ${msg.senderUID}")
            .setItems(opts.toTypedArray()) { _, which ->
                val client = AppSession.client ?: return@setItems
                val label = opts[which]
                scope.launch {
                    try {
                        when {
                            label.startsWith("编辑") -> {
                                promptInput("编辑消息内容", msg.text ?: "") { newText ->
                                    if (newText.isNotEmpty()) {
                                        scope.launch {
                                            val content = ProtoWriter().apply { putString(1, newText) }.toByteArray()
                                            client.editMessage(cid, msg.seq, content)
                                            loadMessages(remote = false)
                                        }
                                    }
                                }
                            }
                            label.startsWith("撤回") -> {
                                client.recallMessage(cid, msg.seq)
                                loadMessages(remote = false)
                            }
                            label.startsWith("删除（仅") -> {
                                client.deleteMessage(cid, listOf(msg.seq), false)
                                loadMessages(remote = false)
                            }
                            label.startsWith("删除（双方") -> {
                                client.deleteMessage(cid, listOf(msg.seq), true)
                                loadMessages(remote = true)
                            }
                            label.startsWith("标记已读") -> {
                                val seq = client.markRead(cid, msg.seq)
                                statusText.text = "markRead 返回 seq=$seq"
                            }
                            label.startsWith("查已读") -> showReceipt(msg.seq)
                            else -> {
                                val conv = client.getConversations(limit = 100).conversations.firstOrNull { it.cid == cid }
                                statusText.text = "单聊已读：我=${conv?.readSeq ?: 0}，对方=${conv?.peerReadSeq ?: 0}（群聊才支持 getReadReceipt）"
                            }
                        }
                    } catch (e: Exception) {
                        statusText.text = "操作失败：${e.message}"
                    }
                }
            }.show()
    }

    private fun showReceipt(seq: Long) {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val r = client.getReadReceipt(cid, seq)
                AlertDialog.Builder(this@ChatActivity).setTitle("群消息已读回执")
                    .setMessage("已读 ${r.readCount} 人 / 未读 ${r.unreadCount} 人\n已读用户：${if (r.readUIDs.isEmpty()) "（无）" else r.readUIDs.joinToString(", ")}")
                    .setPositiveButton("好", null).show()
            } catch (e: Exception) {
                statusText.text = "getReadReceipt 失败：${e.message}"
            }
        }
    }

    private fun promptInput(title: String, initial: String, onOk: (String) -> Unit) {
        val et = input("输入内容", initial)
        AlertDialog.Builder(this).setTitle(title).setView(et)
            .setPositiveButton("确定") { _, _ -> onOk(et.text.toString().trim()) }
            .setNegativeButton("取消", null).show()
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
            holder.meta.text = "${m.senderUID} · seq=${m.seq}" + (if (m.version > 1) "（已编辑）" else "")
            holder.meta.gravity = if (mine) Gravity.END else Gravity.START
            holder.row.gravity = if (mine) Gravity.END else Gravity.START
            holder.bubble.text = when {
                m.status == 2 -> "[已撤回]"
                m.text != null -> m.text
                m.type == 2 -> "[图片附件]"
                m.type == 5 -> "[文件附件]"
                else -> "[消息 ${m.type}]"
            }
            holder.bubble.background = roundBg(if (mine) "#C9F7D4" else "#F1F2F4", 10, holder.row.context)
            holder.bubble.setOnLongClickListener { onLong(m); true }
        }
    }
}
