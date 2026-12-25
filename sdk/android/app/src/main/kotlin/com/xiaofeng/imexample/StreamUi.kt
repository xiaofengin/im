package com.xiaofeng.imexample

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.TextView
import com.xiaofeng.imkit.IMMessage
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/** 参考 GetStream stream-chat-android 的品牌色板、头像 View 与气泡背景工具。 */
object StreamColors {
    val BLUE = Color.parseColor("#005FFF")
    val BLUE_SOFT = Color.parseColor("#1A005FFF")
    val BUBBLE_OTHER = Color.parseColor("#F2F3F5")
    val BG_CHAT = Color.parseColor("#FAFAFC")
    val TEXT_MAIN = Color.parseColor("#101418")
    val TEXT_SUB = Color.parseColor("#757A85")
    val ONLINE = Color.parseColor("#20C95C")
    val BORDER = Color.parseColor("#E2E5EA")
    val DIVIDER = Color.parseColor("#EEF0F3")

    val avatarPalette = intArrayOf(
        Color.parseColor("#005FFF"), Color.parseColor("#7C3AED"), Color.parseColor("#0EA5E9"),
        Color.parseColor("#10B981"), Color.parseColor("#F59E0B"), Color.parseColor("#EC4899"),
        Color.parseColor("#6366F1"), Color.parseColor("#149B9B"),
    )

    fun avatarColor(key: String): Int {
        var h = 0L
        for (c in key) h = h * 31 + c.code.toLong()
        return avatarPalette[(kotlin.math.abs(h) % avatarPalette.size).toInt()]
    }
}

/** 圆形首字母头像（或群双人图标文字）+ 可选在线绿点（Stream AvatarView 风格）。 */
class StreamAvatarView(ctx: Context) : View(ctx) {
    private val circlePaint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val textPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        textAlign = Paint.Align.CENTER
        typeface = Typeface.DEFAULT_BOLD
    }
    private val whitePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE }
    private val greenPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = StreamColors.ONLINE }

    private var label = "A"
    private var isGroup = false
    private var showOnline = false

    fun configure(title: String, group: Boolean = false, online: Boolean = false) {
        val clean = title.trim()
        label = when {
            clean.isEmpty() -> "?"
            clean[0].code < 128 -> clean[0].uppercaseChar().toString()
            else -> clean[0].toString()
        }
        isGroup = group
        showOnline = online
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val w = width.toFloat()
        val h = height.toFloat()
        val r = minOf(w, h) / 2f - 2f
        val cx = w / 2f
        val cy = h / 2f
        circlePaint.color = StreamColors.avatarColor(label + isGroup)
        canvas.drawCircle(cx, cy, r, circlePaint)
        if (isGroup) {
            // 简洁画两个小人形圆头+肩形表示群聊
            textPaint.color = Color.WHITE
            textPaint.textSize = r * 0.72f
            textPaint.textAlign = Paint.Align.CENTER
            canvas.drawText("群", cx, cy + textPaint.textSize * 0.36f, textPaint)
        } else {
            textPaint.color = Color.WHITE
            textPaint.textSize = r * 0.88f
            canvas.drawText(label, cx, cy - (textPaint.descent() + textPaint.ascent()) / 2f, textPaint)
        }
        if (showOnline) {
            val dr = r * 0.30f
            val dx = cx + r * 0.72f
            val dy = cy + r * 0.72f
            canvas.drawCircle(dx, dy, dr + context.dp(2), whitePaint)
            canvas.drawCircle(dx, dy, dr, greenPaint)
        }
    }
}

fun streamPill(color: Int, radiusDp: Float, ctx: Context): GradientDrawable = GradientDrawable().apply {
    shape = GradientDrawable.RECTANGLE
    setColor(color)
    cornerRadius = ctx.dp(radiusDp.toInt()).toFloat()
}

fun streamStrokePill(fill: Int, stroke: Int, radiusDp: Int, ctx: Context): GradientDrawable = GradientDrawable().apply {
    shape = GradientDrawable.RECTANGLE
    setColor(fill)
    setStroke(ctx.dp(1), stroke)
    cornerRadius = ctx.dp(radiusDp).toFloat()
}

/** Stream 风格不对称圆角气泡（尾部保留小尖角半径）。 */
fun streamBubbleBg(color: Int, mine: Boolean, isTail: Boolean, ctx: Context): GradientDrawable {
    val r18 = ctx.dp(18).toFloat()
    val r4 = ctx.dp(4).toFloat()
    val radii = if (mine) {
        floatArrayOf(r18, r18, r18, r18, r18, r18, if (isTail) r4 else r18, if (isTail) r4 else r18)
    } else {
        floatArrayOf(r18, r18, r18, r18, if (isTail) r4 else r18, if (isTail) r4 else r18, r18, r18)
    }
    return GradientDrawable().apply {
        shape = GradientDrawable.RECTANGLE
        setColor(color)
        cornerRadii = radii
    }
}

fun streamPrimaryButton(ctx: Context, label: String, onClick: () -> Unit): TextView = TextView(ctx).apply {
    text = label
    textSize = 15f
    setTypeface(Typeface.DEFAULT_BOLD)
    setTextColor(Color.WHITE)
    gravity = Gravity.CENTER
    background = streamPill(StreamColors.BLUE, 24f, ctx)
    setPadding(ctx.dp(12), ctx.dp(10), ctx.dp(12), ctx.dp(10))
    setOnClickListener { onClick() }
}

fun streamChip(label: String, selected: Boolean, ctx: Context): TextView = TextView(ctx).apply {
    text = label
    textSize = 13f
    gravity = Gravity.CENTER
    setTextColor(if (selected) Color.WHITE else StreamColors.TEXT_MAIN)
    background = streamPill(if (selected) StreamColors.BLUE else StreamColors.BUBBLE_OTHER, 16f, ctx)
    setPadding(ctx.dp(16), 0, ctx.dp(16), 0)
}

sealed class StreamRow {
    data class Date(val text: String) : StreamRow()
    data class Msg(
        val msg: IMMessage,
        val showAvatar: Boolean,
        val showSender: Boolean,
        val isTail: Boolean,
        val isRead: Boolean,
    ) : StreamRow()
}

fun buildStreamRows(messages: List<IMMessage>, selfUid: String, isGroup: Boolean): List<StreamRow> {
    val sorted = messages.sortedBy { it.seq }
    val out = mutableListOf<StreamRow>()
    var lastDay = -1L
    val dayFmt = SimpleDateFormat("yyyyMMdd", Locale.getDefault())
    val labelFmt = SimpleDateFormat("yyyy年M月d日", Locale.getDefault())
    for ((i, m) in sorted.withIndex()) {
        val t = if (m.createdAt > 100_000_000_000L) m.createdAt else m.createdAt * 1000
        val dayKey = dayFmt.format(Date(t)).toLong()
        val cal = Calendar.getInstance().apply { timeInMillis = t }
        val today = Calendar.getInstance()
        val dayLabel = when {
            dayKey == dayFmt.format(today.time).toLong() -> "今天"
            else -> labelFmt.format(Date(t))
        }
        if (dayKey != lastDay) {
            out.add(StreamRow.Date(dayLabel))
            lastDay = dayKey
        }
        val prev = sorted.getOrNull(i - 1)
        val next = sorted.getOrNull(i + 1)
        val samePrev = prev != null && prev.senderUID == m.senderUID && prev.status != 2 &&
            kotlin.math.abs(t - prev.createdAt) < 5 * 60 * 1000
        val sameNext = next != null && next.senderUID == m.senderUID && next.status != 2 &&
            kotlin.math.abs(next.createdAt - t) < 5 * 60 * 1000
        val mine = m.senderUID == selfUid
        val showSender = isGroup && !mine && !samePrev
        val isTail = !sameNext
        out.add(StreamRow.Msg(m, showAvatar = !mine && isTail, showSender = showSender, isTail = isTail, isRead = true))
    }
    return out
}

fun streamTimeShort(ms: Long): String {
    if (ms <= 0) return ""
    val t = if (ms > 100_000_000_000L) ms else ms * 1000
    return SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(t))
}

fun streamListTime(ms: Long): String {
    if (ms <= 0) return ""
    val t = if (ms > 100_000_000_000L) ms else ms * 1000
    val cal = Calendar.getInstance().apply { timeInMillis = t }
    val today = Calendar.getInstance()
    val fmt = if (cal.get(Calendar.DAY_OF_YEAR) == today.get(Calendar.DAY_OF_YEAR) && cal.get(Calendar.YEAR) == today.get(Calendar.YEAR)) {
        "HH:mm"
    } else "MM/dd"
    return SimpleDateFormat(fmt, Locale.getDefault()).format(Date(t))
}

fun streamPreview(m: IMMessage?): String = when {
    m == null -> "发消息开始聊天吧"
    m.status == 2 -> "[已撤回]"
    m.text != null -> m.text!!
    m.type == 2 -> "[图片]"
    m.type == 5 -> "[文件]"
    else -> "[消息]"
}

fun streamBubbleText(m: IMMessage): String = when {
    m.status == 2 -> "[已撤回]"
    m.text != null -> m.text!!
    m.type == 2 -> "📷 图片附件（长按查看操作）"
    m.type == 5 -> "📄 文件附件（长按查看操作）"
    else -> "[消息类型 ${m.type}]"
}

fun ellipsize(tv: TextView) {
    tv.maxLines = 1
    tv.ellipsize = TextUtils.TruncateAt.END
}

fun ViewGroup.lpWrap(w: Int = ViewGroup.LayoutParams.WRAP_CONTENT, h: Int = ViewGroup.LayoutParams.WRAP_CONTENT): LinearLayout.LayoutParams =
    LinearLayout.LayoutParams(w, h)

fun Context.spDim(sp: Int): Int = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_SP, sp.toFloat(), resources.displayMetrics).toInt()
