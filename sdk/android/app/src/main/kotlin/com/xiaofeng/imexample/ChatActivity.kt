package com.xiaofeng.imexample

import android.app.Activity
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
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
    private var messages: List<IMMessage> = emptyList()
    private lateinit var adapter: StreamMessageAdapter
    private lateinit var rv: RecyclerView
    private lateinit var statusText: TextView
    private lateinit var inputEt: EditText
    private lateinit var progressBar: ProgressBar
    private lateinit var subtitleTv: TextView
    private var cid: String = ""
    private var convType = 1
    private var currentUploadTaskID = ""

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        cid = intent.getStringExtra("cid") ?: ""
        val titleStr = intent.getStringExtra("title") ?: cid
        convType = intent.getIntExtra("type", if (cid.startsWith("g:")) 2 else 1)
        val memberCount = intent.getLongExtra("member_count", 0L)

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(StreamColors.BG_CHAT)
        }

        // 自定义会话头部（返回 + 头像 + 标题/在线副标题 + 群资料 + 更多）
        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.WHITE)
            elevation = dp(4).toFloat()
            setPadding(dp(4), dp(4), dp(8), dp(4))
        }
        val backIv = ImageView(this).apply {
            setImageResource(R.drawable.ic_back)
            setPadding(dp(10), dp(10), dp(10), dp(10))
            setOnClickListener { finish() }
        }
        val headerAvatar = StreamAvatarView(this).apply {
            configure(titleStr, group = convType == 2, online = convType == 1)
        }
        val titleCol = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        val titleTv = text(titleStr, 16f, true).apply {
            setTextColor(StreamColors.TEXT_MAIN)
            maxLines = 1
            ellipsize(this)
        }
        subtitleTv = text(if (convType == 2) (if (memberCount > 0) "$memberCount 名成员" else "群聊") else "● 在线", 11.5f, false).apply {
            setTextColor(if (convType == 2) StreamColors.TEXT_SUB else StreamColors.ONLINE)
        }
        titleCol.addView(titleTv)
        titleCol.addView(subtitleTv)

        header.addView(backIv, LinearLayout.LayoutParams(dp(40), dp(40)))
        header.addView(headerAvatar, LinearLayout.LayoutParams(dp(34), dp(34)).apply { marginStart = dp(2); marginEnd = dp(10) })
        header.addView(titleCol, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        if (convType == 2) {
            val groupBtn = text("群资料", 13f, true).apply {
                setTextColor(StreamColors.BLUE)
                setPadding(dp(8), dp(8), dp(8), dp(8))
                setOnClickListener {
                    startActivity(android.content.Intent(this@ChatActivity, GroupDetailActivity::class.java).putExtra("cid", cid))
                }
            }
            header.addView(groupBtn)
        }
        val moreIv = ImageView(this).apply {
            setImageResource(R.drawable.ic_more)
            setPadding(dp(8), dp(8), dp(8), dp(8))
            setOnClickListener { showFeatureMenu() }
        }
        header.addView(moreIv, LinearLayout.LayoutParams(dp(36), dp(36)))
        root.addView(header)

        progressBar = ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal).apply {
            max = 1000
            visibility = View.GONE
            progressTintList = android.content.res.ColorStateList.valueOf(StreamColors.BLUE)
        }
        root.addView(progressBar, lp(ViewGroup.LayoutParams.MATCH_PARENT, 2))

        statusText = text("", 11f).apply { setTextColor(StreamColors.TEXT_SUB); visibility = View.GONE }

        adapter = StreamMessageAdapter(this)
        rv = RecyclerView(this).apply {
            layoutManager = LinearLayoutManager(this@ChatActivity)
            adapter = this@ChatActivity.adapter
            clipToPadding = false
            setPadding(0, dp(6), 0, dp(6))
        }
        root.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        root.addView(statusText)

        // 底部 Stream 风输入区：圆形浅蓝 + + 胶囊输入框 + 蓝色圆形发送键
        val composerWrap = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.WHITE)
            elevation = dp(8).toFloat()
        }
        val hairline = View(this).apply { setBackgroundColor(StreamColors.BORDER) }
        composerWrap.addView(hairline, lp(ViewGroup.LayoutParams.MATCH_PARENT, 1))
        val row = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(10), dp(8), dp(10), dp(8))
        }
        val plusBox = FrameLayout(this).apply {
            background = streamPill(StreamColors.BLUE_SOFT, 19f, this@ChatActivity)
            setOnClickListener { showAttachmentMenu() }
        }
        val plusIv = ImageView(this).apply {
            setImageResource(R.drawable.ic_plus)
            setColorFilter(StreamColors.BLUE)
        }
        plusBox.addView(plusIv, FrameLayout.LayoutParams(dp(20), dp(20), Gravity.CENTER))

        inputEt = EditText(this).apply {
            hint = "写消息…"
            textSize = 15f
            setTextColor(StreamColors.TEXT_MAIN)
            setHintTextColor(StreamColors.TEXT_SUB)
            background = streamStrokePill(StreamColors.BG_CHAT, StreamColors.BORDER, 20, this@ChatActivity)
            setPadding(dp(14), 0, dp(14), 0)
            maxLines = 1
            imeOptions = EditorInfo.IME_ACTION_SEND
            setOnEditorActionListener { _, actionId, _ ->
                if (actionId == EditorInfo.IME_ACTION_SEND) { sendCurrentDraft(); true } else false
            }
        }
        val sendBox = ImageView(this).apply {
            setImageResource(R.drawable.ic_send)
            background = streamPill(StreamColors.BLUE, 19f, this@ChatActivity)
            setPadding(dp(9), dp(9), dp(9), dp(9))
            scaleType = ImageView.ScaleType.FIT_CENTER
            setOnClickListener { sendCurrentDraft() }
        }
        row.addView(plusBox, lp(dp(38), dp(38)))
        row.addView(inputEt, lp(0, dp(40), 1f).apply { marginStart = dp(10); marginEnd = dp(10) })
        row.addView(sendBox, lp(dp(38), dp(38)))
        composerWrap.addView(row)
        root.addView(composerWrap)

        setContentView(root)

        AppSession.client?.setUploadProgress { taskID, sent, total ->
            runOnUiThread {
                currentUploadTaskID = taskID
                progressBar.visibility = View.VISIBLE
                if (total > 0) progressBar.progress = ((sent * 1000 / total).toInt()).coerceIn(0, 1000)
            }
        }

        scope.launch {
            AppSession.liveEvents.collect { ev ->
                if (ev.cid == cid) loadMessages(remote = true)
            }
        }

        loadMessages(remote = true)
        if (convType == 2) loadGroupMemberCount()

        val autoSend = intent.getStringExtra("auto_send_text")
        if (!autoSend.isNullOrEmpty()) {
            inputEt.setText(autoSend)
            sendCurrentDraft()
        }
    }

    private fun loadGroupMemberCount() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val g = client.getGroup(cid)
                subtitleTv.text = "${g.memberCount} 名成员 · 点击查看群资料"
                titleTvClickGroup()
            } catch (_: Exception) {}
        }
    }

    private fun titleTvClickGroup() {}

    override fun onDestroy() {
        AppSession.client?.setUploadProgress(null)
        super.onDestroy()
    }

    private fun scrollBottom(smooth: Boolean) {
        rv.post {
            if (adapter.itemCount > 0) {
                if (smooth) rv.smoothScrollToPosition(adapter.itemCount - 1) else rv.scrollToPosition(adapter.itemCount - 1)
            }
        }
    }

    private fun loadMessages(remote: Boolean) {
        val client = AppSession.client ?: return
        scope.launch {
            if (remote) {
                try { client.getMessagesRemote(cid, direction = 1, limit = 100) } catch (_: Exception) {}
            }
            try {
                val local = client.getMessagesLocal(cid, direction = 1, limit = 200)
                val last = local.messages.lastOrNull()
                if (last != null) { try { client.markRead(cid, last.seq) } catch (_: Exception) {} }
                val oldCount = adapter.itemCount
                messages = local.messages
                adapter.submit(buildStreamRows(messages, AppSession.uid, convType == 2))
                if (local.expired) showHint("更早的消息已过期（startSeq=${local.startSeq}）")
                if (remote || oldCount != adapter.itemCount || messages.lastOrNull()?.seq != oldCount.toLong()) {
                    scrollBottom(false)
                }
            } catch (e: Exception) {
                showHint("加载失败：${e.message}")
            }
        }
    }

    private fun loadOlder() {
        val client = AppSession.client ?: return
        val anchor = messages.firstOrNull()?.seq ?: 0L
        scope.launch {
            try {
                val page = client.getMessagesRemote(cid, anchorSeq = anchor, direction = 1, limit = 20)
                val local = client.getMessagesLocal(cid, anchorSeq = 0, direction = 1, limit = 300)
                messages = local.messages
                adapter.submit(buildStreamRows(messages, AppSession.uid, convType == 2))
                showHint(if (page.expired) "更早的消息已过期（startSeq=${page.startSeq}）" else "向上翻页获取 ${page.messages.size} 条，hasMore=${page.hasMore}")
            } catch (e: Exception) { showHint("拉历史失败：${e.message}") }
        }
    }

    private fun sendCurrentDraft() {
        val text = inputEt.text.toString().trim()
        val client = AppSession.client ?: return
        if (text.isEmpty()) return
        inputEt.setText("")
        scope.launch {
            try {
                client.sendText(cid, text)
                loadMessages(remote = false)
                scrollBottom(true)
            } catch (e: IMException) {
                inputEt.setText(text)
                showHint("发送失败(${e.code})：${e.message}")
            } catch (e: Exception) {
                inputEt.setText(text)
                showHint("发送异常：${e.message}")
            }
        }
    }

    private fun showHint(msg: String) {
        Toast.makeText(this, msg, Toast.LENGTH_SHORT).show()
        statusText.visibility = View.VISIBLE
        statusText.text = msg
    }

    private fun showFeatureMenu() {
        val options = mutableListOf("向上加载更早历史", "搜索聊天记录", "刷新本地与远端消息")
        if (convType == 2) options.add("查看最新群消息已读回执")
        AlertDialog.Builder(this).setTitle("更多功能").setItems(options.toTypedArray()) { _, i ->
            when (i) {
                0 -> loadOlder()
                1 -> promptInput("搜索聊天记录", "") { kw ->
                    val client = AppSession.client ?: return@promptInput
                    scope.launch {
                        val list = client.searchLocal(kw, cid = cid, limit = 30)
                        AlertDialog.Builder(this@ChatActivity).setTitle("本会话命中 ${list.size} 条")
                            .setMessage(list.take(10).joinToString("\n") { "- ${it.text ?: "[附件]"}" }.ifEmpty { "无命中" })
                            .setPositiveButton("好", null).show()
                    }
                }
                2 -> loadMessages(true)
                3 -> messages.lastOrNull()?.let { showReceipt(it.seq) }
            }
        }.show()
    }

    private fun showAttachmentMenu() {
        val opts = arrayOf(
            "生成测试图片并发送",
            "发送文本文件附件",
            "仅上传文件（uploadFile）",
            "取消当前上传（cancelUpload）",
        )
        AlertDialog.Builder(this).setTitle("发送附件").setItems(opts) { _, which ->
            when (which) {
                0 -> sendAttachment(2, makeDemoPng(), "demo-${System.currentTimeMillis()}.png", "image/png")
                1 -> sendAttachment(5, "Android Stream 风测试附件\n时间：${Date()}\n".toByteArray(), "note-${System.currentTimeMillis()}.txt", "text/plain")
                2 -> uploadOnly()
                3 -> {
                    val client = AppSession.client ?: return@setItems
                    if (currentUploadTaskID.isNotEmpty()) {
                        client.cancelUpload(currentUploadTaskID)
                        progressBar.visibility = View.GONE
                        showHint("已取消上传")
                    } else showHint("当前无进行中的上传任务")
                }
            }
        }.show()
    }

    private fun makeDemoPng(): ByteArray {
        val bmp = Bitmap.createBitmap(360, 220, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        canvas.drawColor(Color.parseColor("#005FFF"))
        val p = Paint().apply { color = Color.WHITE; textSize = 28f; isAntiAlias = true; isFakeBoldText = true }
        canvas.drawText("IM Stream Style", 26f, 110f, p)
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        return out.toByteArray()
    }

    private fun sendAttachment(type: Int, data: ByteArray, name: String, mime: String) {
        val client = AppSession.client ?: return
        progressBar.visibility = View.VISIBLE
        progressBar.progress = 80
        scope.launch {
            try {
                client.sendMessageWithAttachment(cid, type, data = data, fileName = name, mimeType = mime)
                showHint("附件发送成功")
                loadMessages(remote = false)
                scrollBottom(true)
            } catch (e: Exception) { showHint("附件失败：${e.message}") }
            progressBar.visibility = View.GONE
        }
    }

    private fun uploadOnly() {
        val client = AppSession.client ?: return
        progressBar.visibility = View.VISIBLE
        scope.launch {
            try {
                val r = client.uploadFile("upload-only.txt", "text/plain", data = "uploadFile 演示".toByteArray(), messageType = 5)
                AlertDialog.Builder(this@ChatActivity).setTitle("uploadFile 完成")
                    .setMessage("objectKey: ${r.objectKey}\nsize: ${r.size}\nurl: ${r.url}")
                    .setPositiveButton("好", null).show()
            } catch (e: Exception) { showHint("上传失败：${e.message}") }
            progressBar.visibility = View.GONE
        }
    }

    private fun onMessageLongPress(msg: IMMessage) {
        val opts = mutableListOf<String>()
        val mineAndActive = msg.senderUID == AppSession.uid && msg.status != 2
        if (mineAndActive) {
            opts.add("编辑消息")
            opts.add("撤回消息")
        }
        opts.add("复制文本")
        opts.add("删除（仅自己）")
        opts.add("删除（双方）")
        opts.add("标记已读到这条")
        if (convType == 2) opts.add("查看已读回执")

        AlertDialog.Builder(this).setTitle("消息 · seq=${msg.seq}").setItems(opts.toTypedArray()) { _, i ->
            val label = opts[i]
            val client = AppSession.client ?: return@setItems
            scope.launch {
                try {
                    when {
                        label == "编辑消息" -> promptInput("编辑消息", msg.text ?: "") { t ->
                            if (t.isNotEmpty()) {
                                scope.launch {
                                    client.editMessage(cid, msg.seq, ProtoWriter().apply { putString(1, t) }.toByteArray())
                                    loadMessages(false)
                                }
                            }
                        }
                        label == "撤回消息" -> { client.recallMessage(cid, msg.seq); loadMessages(false) }
                        label == "复制文本" -> {
                            val cm = getSystemService(CLIPBOARD_SERVICE) as android.content.ClipboardManager
                            cm.setPrimaryClip(android.content.ClipData.newPlainText("msg", msg.text ?: ""))
                            showHint("已复制")
                        }
                        label.startsWith("删除（仅") -> { client.deleteMessage(cid, listOf(msg.seq), false); loadMessages(false) }
                        label.startsWith("删除（双") -> { client.deleteMessage(cid, listOf(msg.seq), true); loadMessages(true) }
                        label.startsWith("标记已读") -> { client.markRead(cid, msg.seq); loadMessages(false) }
                        label == "查看已读回执" -> showReceipt(msg.seq)
                    }
                } catch (e: Exception) { showHint("操作失败：${e.message}") }
            }
        }.show()
    }

    private fun showReceipt(seq: Long) {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val r = client.getReadReceipt(cid, seq)
                AlertDialog.Builder(this@ChatActivity).setTitle("已读回执")
                    .setMessage("已读 ${r.readCount} 人 / 未读 ${r.unreadCount} 人\n已读用户：${r.readUIDs.joinToString(", ")}")
                    .setPositiveButton("好", null).show()
            } catch (e: Exception) { showHint("回执查询失败：${e.message}") }
        }
    }

    private fun promptInput(title: String, initial: String, onOk: (String) -> Unit) {
        val et = EditText(this).apply { setText(initial); setSingleLine(true) }
        val box = FrameLayout(this).apply {
            setPadding(dp(20), dp(6), dp(20), 0)
            addView(et)
        }
        AlertDialog.Builder(this).setTitle(title).setView(box)
            .setPositiveButton("确定") { _, _ -> onOk(et.text.toString().trim()) }
            .setNegativeButton("取消", null).show()
    }

    class StreamMessageAdapter(private val activity: Activity) : RecyclerView.Adapter<RecyclerView.ViewHolder>() {
        private var rows: List<StreamRow> = emptyList()

        fun submit(newRows: List<StreamRow>) {
            rows = newRows
            notifyDataSetChanged()
        }

        companion object {
            private const val TYPE_DATE = 0
            private const val TYPE_MSG = 1
        }

        override fun getItemViewType(position: Int): Int = if (rows[position] is StreamRow.Date) TYPE_DATE else TYPE_MSG
        override fun getItemCount(): Int = rows.size

        override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): RecyclerView.ViewHolder {
            val ctx = parent.context
            if (viewType == TYPE_DATE) {
                val wrap = FrameLayout(ctx)
                val tv = ctx.text("", 11f, true).apply {
                    setTextColor(StreamColors.TEXT_SUB)
                    gravity = Gravity.CENTER
                    setPadding(ctx.dp(10), ctx.dp(3), ctx.dp(10), ctx.dp(3))
                    background = streamPill(Color.parseColor("#EEF0F5"), 11f, ctx)
                }
                wrap.addView(tv, FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER_HORIZONTAL))
                return DateVH(wrap, tv)
            }

            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.BOTTOM
                setPadding(ctx.dp(12), 0, ctx.dp(12), 0)
            }
            val avatar = StreamAvatarView(ctx)
            val bubbleCol = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
            val senderTv = ctx.text("", 11f).apply { setTextColor(StreamColors.TEXT_SUB) }
            val bubbleTv = ctx.text("", 15.5f).apply {
                setPadding(ctx.dp(12), ctx.dp(9), ctx.dp(12), ctx.dp(9))
                setLineSpacing(ctx.dp(2).toFloat(), 1.0f)
                maxWidth = (ctx.resources.displayMetrics.widthPixels * 0.72f).toInt()
            }
            val metaTv = ctx.text("", 10f).apply { setTextColor(StreamColors.TEXT_SUB) }
            bubbleCol.addView(senderTv)
            bubbleCol.addView(bubbleTv)
            bubbleCol.addView(metaTv)
            row.addView(avatar, LinearLayout.LayoutParams(ctx.dp(26), ctx.dp(26)))
            val bColLp = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT)
            row.addView(bubbleCol, bColLp)
            return MsgVH(row, avatar, bubbleCol, senderTv, bubbleTv, metaTv, bColLp)
        }

        override fun onBindViewHolder(holder: RecyclerView.ViewHolder, position: Int) {
            when (val r = rows[position]) {
                is StreamRow.Date -> (holder as DateVH).label.text = r.text
                is StreamRow.Msg -> {
                    val h = holder as MsgVH
                    val ctx = h.itemView.context
                    val mine = r.msg.senderUID == AppSession.uid
                    h.row.gravity = if (mine) Gravity.END else Gravity.START
                    h.row.setPadding(ctx.dp(12), 0, ctx.dp(12), if (r.isTail) ctx.dp(8) else ctx.dp(2))

                    if (mine) {
                        h.avatar.visibility = View.GONE
                    } else {
                        h.avatar.visibility = View.VISIBLE
                        h.avatar.configure(r.msg.senderUID)
                    }

                    if (r.showSender) {
                        h.senderTv.visibility = View.VISIBLE
                        h.senderTv.text = r.msg.senderUID
                    } else {
                        h.senderTv.visibility = View.GONE
                    }

                    h.bubbleTv.text = streamBubbleText(r.msg)
                    if (r.msg.status == 2) {
                        h.bubbleTv.setTextColor(StreamColors.TEXT_SUB)
                        h.bubbleTv.background = streamBubbleBg(Color.parseColor("#EEEFF2"), mine, r.isTail, ctx)
                    } else if (mine) {
                        h.bubbleTv.setTextColor(Color.WHITE)
                        h.bubbleTv.background = streamBubbleBg(StreamColors.BLUE, true, r.isTail, ctx)
                    } else {
                        h.bubbleTv.setTextColor(StreamColors.TEXT_MAIN)
                        h.bubbleTv.background = streamBubbleBg(StreamColors.BUBBLE_OTHER, false, r.isTail, ctx)
                    }
                    val ticks = if (mine) (if (r.isRead) " ✓✓" else " ✓") else ""
                    h.metaTv.text = streamTimeShort(r.msg.createdAt) + ticks
                    h.metaTv.gravity = if (mine) Gravity.END else Gravity.START
                    h.bubbleLp.marginStart = if (mine) 0 else ctx.dp(8)
                    h.bubbleCol.layoutParams = h.bubbleLp

                    h.bubbleTv.setOnLongClickListener {
                        (activity as? ChatActivity)?.let { act -> act.onLongForAdapter(r.msg) }
                        true
                    }
                }
            }
        }

        private class DateVH(v: View, val label: TextView) : RecyclerView.ViewHolder(v)
        private class MsgVH(
            val row: LinearLayout, val avatar: StreamAvatarView, val bubbleCol: LinearLayout,
            val senderTv: TextView, val bubbleTv: TextView, val metaTv: TextView, val bubbleLp: LinearLayout.LayoutParams,
        ) : RecyclerView.ViewHolder(row)
    }

    // 暴露给内部 Adapter 的长按回调
    fun onLongForAdapter(msg: IMMessage) = onMessageLongPress(msg)

}
