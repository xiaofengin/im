package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.Gravity
import android.view.ViewGroup
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

class LoginActivity : AppCompatActivity() {
    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private var loginInFlight = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        AppSession.initContext(applicationContext)

        val wsIn = input("WebSocket 地址", intent.getStringExtra("ws") ?: AppSession.wsUrl)
        val apiIn = input("REST API 地址", intent.getStringExtra("api") ?: AppSession.apiUrl)
        val demoIn = input("Demo Server 地址", intent.getStringExtra("demo_url") ?: AppSession.demoServerUrl)
        val uidIn = input("用户 UID", intent.getStringExtra("uid") ?: "demoalice")
        val tokenIn = input("用户 JWT（自动获取或手动填写）", intent.getStringExtra("token") ?: "")

        for (f in listOf(wsIn, apiIn, demoIn, uidIn, tokenIn)) {
            styleField(f)
        }
        val status = text("选择下方演示账号，一键从本机 Demo Server 获取 JWT 登录。", 12.5f).apply {
            setTextColor(StreamColors.TEXT_SUB)
            gravity = Gravity.CENTER
            setPadding(0, dp(12), 0, 0)
        }

        val pageBg = vBox().apply {
            setBackgroundColor(StreamColors.BG_CHAT)
            setPadding(dp(20), dp(24), dp(20), dp(24))
        }
        val logo = TextView(this).apply {
            text = "💬"
            textSize = 30f
            gravity = Gravity.CENTER
            background = streamPill(StreamColors.BLUE, 30f, this@LoginActivity)
        }
        pageBg.addView(logo, LinearLayout.LayoutParams(dp(64), dp(64)).apply {
            gravity = Gravity.CENTER_HORIZONTAL
            bottomMargin = dp(14)
        })
        val title = text("IM 聊天", 30f, true).apply {
            setTextColor(StreamColors.TEXT_MAIN)
            gravity = Gravity.CENTER
        }
        val sub = text("Kotlin View · Stream Chat 风格界面", 14f).apply {
            setTextColor(StreamColors.TEXT_SUB)
            gravity = Gravity.CENTER
            setPadding(0, dp(4), 0, dp(20))
        }
        pageBg.addView(title)
        pageBg.addView(sub)

        val card = vBox().apply {
            background = streamPill(Color.WHITE, 18f, this@LoginActivity)
            elevation = dp(3).toFloat()
            setPadding(dp(16), dp(14), dp(16), dp(14))
        }
        card.addView(sectionTitle("连接配置（本机模拟器默认 127.0.0.1）"))
        card.addView(wsIn); card.addView(apiIn); card.addView(demoIn)
        card.addView(sectionTitle("演示账号（也可任意输入自定义 UID）").apply { setPadding(0, dp(12), 0, dp(4)) })
        card.addView(uidIn)

        val chipRow = hBox().apply { setPadding(0, dp(6), 0, dp(6)) }
        for (u in listOf("demoalice", "demobob", "democarol", "demodave")) {
            val short = u.replace("demo", "").replaceFirstChar { it.uppercase() }
            val chip = streamChip(short, false, this).apply {
                layoutParams = LinearLayout.LayoutParams(0, dp(36), 1f).apply { marginEnd = dp(6) }
                setOnClickListener { uidIn.setText(u) }
            }
            chipRow.addView(chip)
        }
        card.addView(chipRow)
        card.addView(tokenIn)
        card.addView(streamSecondaryButton("使用已填写 JWT 登录") {
            doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                uidIn.text.toString(), tokenIn.text.toString(), false, status)
        }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(46)).apply { topMargin = dp(12) })

        pageBg.addView(card)
        pageBg.addView(streamPrimaryButton(this, "获取 Token 并登录") {
            doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                uidIn.text.toString(), tokenIn.text.toString(), true, status)
        }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(50)).apply { topMargin = dp(16) })
        pageBg.addView(status)

        setContentView(ScrollView(this).apply { addView(pageBg) })

        if (intent.getBooleanExtra("auto_login", false)) {
            val t = tokenIn.text.toString()
            doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                uidIn.text.toString(), t, t.isEmpty(), status)
        }
    }

    private fun sectionTitle(s: String): TextView = text(s, 12.5f, true).apply {
        setTextColor(StreamColors.TEXT_SUB)
        setPadding(0, 0, 0, dp(6))
    }

    private fun styleField(f: EditText) {
        f.background = streamStrokePill(StreamColors.BG_CHAT, StreamColors.BORDER, 10, this)
        f.textSize = 14f
        f.setTextColor(StreamColors.TEXT_MAIN)
        f.setPadding(dp(12), dp(8), dp(12), dp(8))
        f.layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(46)).apply { bottomMargin = dp(8) }
    }

    private fun streamSecondaryButton(label: String, onClick: () -> Unit): TextView = TextView(this).apply {
        text = label
        textSize = 14f
        gravity = Gravity.CENTER
        setTextColor(StreamColors.BLUE)
        background = streamStrokePill(Color.WHITE, StreamColors.BLUE, 23, this@LoginActivity)
        setOnClickListener { onClick() }
    }

    private fun doLogin(
        ws: String, api: String, demoUrl: String, uid: String, token: String,
        autoFetchToken: Boolean, status: TextView,
    ) {
        if (uid.isBlank() || ws.isBlank()) {
            status.text = "UID 与 WebSocket 地址不能为空"
            status.setTextColor(Color.RED)
            return
        }
        if (!autoFetchToken && token.isBlank()) {
            status.text = "手动模式需要填入 JWT，或改用下方“获取 Token 并登录”"
            status.setTextColor(Color.RED)
            return
        }
        if (loginInFlight) return
        loginInFlight = true
        status.text = "获取 Token 并登录中..."
        status.setTextColor(StreamColors.BLUE)

        scope.launch {
            var finalToken = token.trim()
            if (autoFetchToken) {
                AppSession.demoServerUrl = demoUrl.trim()
                try {
                    finalToken = AppSession.fetchTokenAsync(uid.trim())
                } catch (e: Exception) {
                    runOnUiThread {
                        loginInFlight = false
                        status.text = "从 imdemo 获取 Token 失败：${e.message}"
                        status.setTextColor(Color.RED)
                    }
                    return@launch
                }
            }
            AppSession.login(ws.trim(), api.trim(), demoUrl.trim(), uid.trim(), finalToken) { error ->
                runOnUiThread {
                    loginInFlight = false
                    if (error == null) {
                        status.text = "登录成功"
                        val next = Intent(this@LoginActivity, ConversationListActivity::class.java)
                        intent.getStringExtra("open_peer")?.let { next.putExtra("open_peer", it) }
                        if (intent.getStringExtra("open_tools") != null) next.putExtra("open_tools", "1")
                        if (intent.getBooleanExtra("run_selftest", false)) next.putExtra("run_selftest", true)
                        startActivity(next)
                        finish()
                    } else {
                        status.text = error
                        status.setTextColor(Color.RED)
                    }
                }
            }
        }
    }
}
