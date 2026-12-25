package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageView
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
    private val allConversations = mutableListOf<IMConversation>()
    private val items = mutableListOf<IMConversation>()
    private lateinit var adapter: StreamChannelAdapter
    private lateinit var searchInput: EditText
    private val chips = mutableListOf<TextView>()
    private var filterMode = 0 // 0 全部 1 单聊 2 群聊
    private lateinit var statusLabel: TextView
    private var lastRefreshMs = 0L

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val rootFrame = FrameLayout(this).apply { setBackgroundColor(Color.WHITE) }
        val content = vBox().apply { setBackgroundColor(Color.WHITE) }

        // 顶部大标题栏：聊天 + 在线状态 + 右侧蓝色 compose 按钮
        val header = hBox().apply {
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(16), dp(10), dp(16), dp(4))
        }
        val title = text("聊天", 28f, true).apply { setTextColor(StreamColors.TEXT_MAIN) }
        statusLabel = text("● 在线", 12f, true).apply {
            setTextColor(StreamColors.ONLINE)
            setPadding(dp(10), 0, 0, 0)
            layoutParams = lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            (layoutParams as LinearLayout.LayoutParams).gravity = Gravity.BOTTOM
        }
        val composeBtn = ImageView(this).apply {
            setImageResource(R.drawable.ic_plus)
            background = streamPill(StreamColors.BLUE_SOFT, 19f, this@ConversationListActivity)
            setPadding(dp(7), dp(7), dp(7), dp(7))
            setOnClickListener { showNewChatSheet() }
        }
        val toolsBtn = text("工具", 14f, true).apply {
            setTextColor(StreamColors.BLUE)
            setPadding(dp(10), dp(8), dp(8), dp(8))
            setOnClickListener { startActivity(Intent(this@ConversationListActivity, SdkToolsActivity::class.java)) }
        }
        val logoutBtn = text("退出", 13f, false).apply {
            setTextColor(StreamColors.TEXT_SUB)
            setPadding(dp(8), dp(8), dp(10), dp(8))
            setOnClickListener {
                scope.launch {
                    AppSession.logout()
                    startActivity(Intent(this@ConversationListActivity, LoginActivity::class.java))
                    finish()
                }
            }
        }
        statusLabel.setPadding(dp(8), 0, 0, 0)
        header.addView(title)
        header.addView(statusLabel)
        header.addView(toolsBtn)
        header.addView(logoutBtn)
        header.addView(composeBtn, LinearLayout.LayoutParams(dp(36), dp(36)))
        content.addView(header)

        // 圆角灰底搜索框
        val searchBox = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background = streamPill(StreamColors.BUBBLE_OTHER, 10f, this@ConversationListActivity)
            val m = lp(ViewGroup.LayoutParams.MATCH_PARENT, dp(38)).apply {
                setMargins(dp(16), dp(4), dp(16), dp(4))
            }
            layoutParams = m
            setPadding(dp(4), 0, dp(4), 0)
        }
        val searchIcon = ImageView(this).apply {
            setImageResource(R.drawable.ic_search)
            layoutParams = LinearLayout.LayoutParams(dp(22), dp(22))
        }
        searchInput = EditText(this).apply {
            background = null
            hint = "搜索会话或消息"
            textSize = 14f
            setTextColor(StreamColors.TEXT_MAIN)
            setHintTextColor(StreamColors.TEXT_SUB)
            maxLines = 1
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            setPadding(dp(4), 0, dp(4), 0)
            layoutParams = lp(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f)
            setOnEditorActionListener { _, actionId, _ ->
                if (actionId == EditorInfo.IME_ACTION_SEARCH) { doSearch(); true } else false
            }
        }
        searchBox.addView(searchIcon)
        searchBox.addView(searchInput)
        content.addView(searchBox)

        // 筛选胶囊行
        val chipRow = hBox().apply {
            setPadding(dp(16), dp(8), dp(16), dp(8))
            gravity = Gravity.CENTER_VERTICAL
        }
        for ((idx, label) in listOf("全部", "单聊", "群聊").withIndex()) {
            val chip = streamChip(label, idx == 0, this).apply {
                val m = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(32))
                m.marginEnd = dp(8)
                layoutParams = m
                setOnClickListener {
                    filterMode = idx
                    refreshChips()
                    applyFilter()
                }
            }
            chips.add(chip)
            chipRow.addView(chip)
        }
        content.addView(chipRow)

        adapter = StreamChannelAdapter(items,
            onClick = { openChat(it) },
            onLongClick = { showConvActions(it) })
        val rv = RecyclerView(this).apply {
            layoutManager = LinearLayoutManager(this@ConversationListActivity)
            adapter = this@ConversationListActivity.adapter
            clipToPadding = false
        }
        content.addView(rv, lp(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        rootFrame.addView(content, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))

        // 右下角悬浮蓝色 + 按钮（Stream FAB）
        val fab = ImageView(this).apply {
            setImageResource(R.drawable.ic_plus)
            setColorFilter(Color.WHITE)
            setPadding(dp(14), dp(14), dp(14), dp(14))
            background = GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(StreamColors.BLUE)
            }
            elevation = dp(8).toFloat()
            setOnClickListener { showNewChatSheet() }
        }
        val fabLp = FrameLayout.LayoutParams(dp(56), dp(56), Gravity.END or Gravity.BOTTOM).apply {
            marginEnd = dp(20)
            bottomMargin = dp(24)
        }
        rootFrame.addView(fab, fabLp)
        setContentView(rootFrame)

        scope.launch {
            AppSession.liveEvents.collect {
                val now = System.currentTimeMillis()
                if (now - lastRefreshMs > 300) {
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
        if (!openPeer.isNullOrEmpty()) openSingleAndChat(openPeer)
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refreshChips() {
        for ((idx, c) in chips.withIndex()) {
            c.background = streamPill(if (idx == filterMode) StreamColors.BLUE else StreamColors.BUBBLE_OTHER, 16f, this)
            c.setTextColor(if (idx == filterMode) Color.WHITE else StreamColors.TEXT_MAIN)
        }
    }

    private fun applyFilter() {
        val q = searchInput.text.toString().trim().lowercase()
        val active = allConversations.filter { !it.left && it.status == 1L }
            .sortedWith(compareByDescending<IMConversation> { it.pinned }.thenByDescending { it.lastMsgAt })
        val closed = allConversations.filter { it.left || it.status != 1L }
        val sorted = active + closed
        items.clear()
        items.addAll(sorted.filter { c ->
            val typeOk = when (filterMode) {
                1 -> c.type == 1
                2 -> c.type == 2
                else -> true
            }
            val qOk = q.isEmpty() || c.displayName.lowercase().contains(q) || (c.lastMsg?.text?.lowercase()?.contains(q) == true)
            typeOk && qOk
        })
        adapter.notifyDataSetChanged()
    }

    private fun refresh() {
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val page = client.getConversations(limit = 200)
                allConversations.clear()
                allConversations.addAll(page.conversations)
                applyFilter()
                statusLabel.text = "● 在线"
                statusLabel.setTextColor(StreamColors.ONLINE)
            } catch (e: Exception) {
                statusLabel.text = "重连中"
                statusLabel.setTextColor(StreamColors.TEXT_SUB)
            }
        }
    }

    private fun openChat(conv: IMConversation) {
        startActivity(Intent(this, ChatActivity::class.java)
            .putExtra("cid", conv.cid)
            .putExtra("title", conv.displayName)
            .putExtra("type", conv.type)
            .putExtra("member_count", conv.memberCount)
            .putExtra("peer_uid", conv.peerUID))
    }

    private fun showNewChatSheet() {
        val peers = listOf("demoalice", "demobob", "democarol", "demodave").filter { it != AppSession.uid }
        val labels = peers.map { "${it}（单聊）" } + listOf("新建群聊…", "输入自定义 UID…", "取消")
        AlertDialog.Builder(this).setTitle("发起聊天")
            .setItems(labels.toTypedArray()) { _, i ->
                when {
                    i < peers.size -> openSingleAndChat(peers[i])
                    i == peers.size -> showNewGroupDialog()
                    i == peers.size + 1 -> {
                        val et = input("对方 UID")
                        AlertDialog.Builder(this).setTitle("单聊 UID").setView(et)
                            .setPositiveButton("开始") { _, _ -> openSingleAndChat(et.text.toString().trim()) }
                            .setNegativeButton("取消", null).show()
                    }
                }
            }.show()
    }

    private fun showConvActions(conv: IMConversation) {
        val options = arrayOf(
            if (conv.pinned) "取消置顶" else "会话置顶",
            if (conv.muted) "关闭免打扰" else "消息免打扰",
            "标记已读", "清空记录", "取消",
        )
        AlertDialog.Builder(this).setTitle(conv.displayName)
            .setItems(options) { _, i ->
                val client = AppSession.client ?: return@setItems
                scope.launch {
                    try {
                        when (i) {
                            0 -> client.setConversationPinned(conv.cid, !conv.pinned)
                            1 -> client.setConversationMuted(conv.cid, !conv.muted)
                            2 -> client.markRead(conv.cid, conv.maxSeq)
                            3 -> client.clearHistory(conv.cid)
                        }
                        delay(80)
                        refresh()
                    } catch (e: Exception) { statusLabel.text = "操作失败" }
                }
            }.show()
    }

    private fun openSingleAndChat(peer: String) {
        val client = AppSession.client ?: return
        if (peer.isBlank()) return
        scope.launch {
            try {
                val conv = client.createConversation(peer)
                refresh()
                openChat(conv)
            } catch (e: Exception) {
                AlertDialog.Builder(this@ConversationListActivity).setTitle("创建单聊失败")
                    .setMessage(e.message).setPositiveButton("好", null).show()
            }
        }
    }

    private fun showNewGroupDialog() {
        val container = vBox()
        val defaultMembers = listOf("demoalice", "demobob", "democarol", "demodave").filter { it != AppSession.uid }.joinToString(",")
        val nameEt = input("群名", "Stream 风演示群")
        val membersEt = input("初始成员 UID（逗号分隔）", defaultMembers)
        container.addView(nameEt)
        container.addView(membersEt)
        AlertDialog.Builder(this).setTitle("创建群聊").setView(container)
            .setPositiveButton("创建") { _, _ ->
                val client = AppSession.client ?: return@setPositiveButton
                val uids = membersEt.text.toString().split(",").map { it.trim() }.filter { it.isNotEmpty() }
                scope.launch {
                    try {
                        val conv = client.createGroup(nameEt.text.toString().trim(), uids, notice = "欢迎大家加入")
                        refresh()
                        openChat(conv)
                    } catch (e: Exception) { statusLabel.text = "建群失败：${e.message}" }
                }
            }.setNegativeButton("取消", null).show()
    }

    private fun doSearch() {
        val kw = searchInput.text.toString().trim()
        if (kw.isEmpty()) { applyFilter(); return }
        val client = AppSession.client ?: return
        scope.launch {
            try {
                val found = client.searchLocal(kw, limit = 30)
                val texts = if (found.isEmpty()) arrayOf("无本地消息命中") else found.map {
                    "${it.text ?: "[附件]"}  (${it.senderUID})"
                }.toTypedArray()
                AlertDialog.Builder(this@ConversationListActivity)
                    .setTitle("本地消息搜索「$kw」命中 ${found.size} 条")
                    .setItems(texts, null).setPositiveButton("关闭", null).show()
            } catch (e: Exception) { statusLabel.text = "搜索失败：${e.message}" }
        }
    }

    class StreamChannelAdapter(
        private val data: List<IMConversation>,
        private val onClick: (IMConversation) -> Unit,
        private val onLongClick: (IMConversation) -> Unit,
    ) : RecyclerView.Adapter<StreamChannelAdapter.VH>() {

        class VH(val root: LinearLayout, val avatar: StreamAvatarView, val title: TextView, val preview: TextView,
                 val time: TextView, val badge: TextView) : RecyclerView.ViewHolder(root)

        override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
            val ctx = parent.context
            val root = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(ctx.dp(16), ctx.dp(9), ctx.dp(16), ctx.dp(9))
            }
            val avatar = StreamAvatarView(ctx)
            val textCol = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
            val title = ctx.text("", 15.5f, true).apply {
                setTextColor(StreamColors.TEXT_MAIN)
                ellipsize(this)
            }
            val preview = ctx.text("", 13f).apply {
                setTextColor(StreamColors.TEXT_SUB)
                ellipsize(this)
                setPadding(0, ctx.dp(3), 0, 0)
            }
            textCol.addView(title)
            textCol.addView(preview)

            val rightCol = LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.END
            }
            val time = ctx.text("", 11.5f).apply {
                setTextColor(StreamColors.TEXT_SUB)
                setSingleLine(true)
                gravity = Gravity.END
            }
            val badge = ctx.text("", 10.5f, true).apply {
                setTextColor(Color.WHITE)
                gravity = Gravity.CENTER
                minWidth = ctx.dp(20)
            }
            rightCol.addView(time, LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT))
            val bLp = LinearLayout.LayoutParams(ctx.dp(22), ctx.dp(20)).apply {
                topMargin = ctx.dp(4)
                gravity = Gravity.END
            }
            rightCol.addView(badge, bLp)

            row.addView(avatar, LinearLayout.LayoutParams(ctx.dp(50), ctx.dp(50)).apply { marginEnd = ctx.dp(12) })
            row.addView(textCol, lp(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            row.addView(rightCol, lp(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginStart = ctx.dp(8) })

            val divider = View(ctx).apply { setBackgroundColor(StreamColors.DIVIDER) }
            root.addView(row)
            root.addView(divider, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 1).apply { marginStart = ctx.dp(78) })
            return VH(root, avatar, title, preview, time, badge)
        }

        override fun getItemCount(): Int = data.size

        override fun onBindViewHolder(h: VH, position: Int) {
            val c = data[position]
            val closed = c.left || c.status != 1L
            h.avatar.configure(c.displayName, group = c.type == 2, online = !closed && c.type == 1)
            h.title.text = (if (c.pinned) "置顶 · " else "") + c.displayName + (if (closed) "（已解散）" else "")
            h.title.setTextColor(if (closed) StreamColors.TEXT_SUB else StreamColors.TEXT_MAIN)
            h.preview.text = streamPreview(c.lastMsg)
            h.time.text = streamListTime(c.lastMsgAt)
            if (c.unreadCount > 0 && !closed) {
                h.badge.visibility = View.VISIBLE
                h.badge.text = if (c.unreadCount > 99) "99+" else "${c.unreadCount}"
                h.badge.background = streamPill(StreamColors.BLUE, 10f, h.root.context)
            } else {
                h.badge.visibility = View.INVISIBLE
            }
            h.root.setOnClickListener { onClick(c) }
            h.root.setOnLongClickListener { onLongClick(c); true }
        }
    }
}
