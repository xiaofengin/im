package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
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
        val tokenIn = input("用户 JWT（可自动获取）", intent.getStringExtra("token") ?: "")
        val status = text("提示：推荐直接点“获取 Token 并登录”，从本机 imdemo 自动签发真实 JWT。", 13f).apply { setTextColor(Color.GRAY) }

        val quickRow = hBox().apply {
            for (u in listOf("demoalice", "demobob", "democarol", "demodave")) {
                addView(button(u.replace("demo", "")) { uidIn.setText(u) }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            }
        }

        val column = vBox().apply {
            setBackgroundColor(Color.WHITE)
            addView(text("IM Android 聊天 Demo", 24f, true))
            addView(text("Kotlin View · IMKit SDK 全功能演示", 14f).apply { setTextColor(Color.GRAY) })
            addView(space(10))
            addView(text("连接地址（配好 adb reverse 时默认 127.0.0.1 即可）", 13f, true))
            addView(wsIn); addView(apiIn); addView(demoIn)
            addView(space(10))
            addView(text("演示账号（也可任意输入自定义 UID）", 13f, true))
            addView(uidIn); addView(quickRow); addView(tokenIn)
            addView(button("获取 Token 并登录（推荐）") {
                doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                    uidIn.text.toString(), tokenIn.text.toString(), true, status)
            })
            addView(button("使用当前 JWT 登录") {
                doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                    uidIn.text.toString(), tokenIn.text.toString(), false, status)
            })
            addView(status)
        }

        val scroll = ScrollView(this).apply { addView(column) }
        setContentView(scroll)

        if (intent.getBooleanExtra("auto_login", false)) {
            val t = tokenIn.text.toString()
            doLogin(wsIn.text.toString(), apiIn.text.toString(), demoIn.text.toString(),
                uidIn.text.toString(), t, t.isEmpty(), status)
        }
    }

    private fun space(dpVal: Int): android.view.View = android.view.View(this).apply {
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(dpVal))
    }

    private fun doLogin(
        ws: String, api: String, demoUrl: String, uid: String, token: String,
        autoFetchToken: Boolean, status: android.widget.TextView,
    ) {
        if (uid.isBlank() || ws.isBlank()) {
            status.text = "UID 与 WebSocket 地址不能为空"
            status.setTextColor(Color.RED)
            return
        }
        if (!autoFetchToken && token.isBlank()) {
            status.text = "手动模式需要填入 JWT，或改用上方“获取 Token 并登录”"
            status.setTextColor(Color.RED)
            return
        }
        if (loginInFlight) return
        loginInFlight = true
        status.text = "获取 Token 并登录中..."
        status.setTextColor(Color.DKGRAY)

        scope.launch {
            var finalToken = token.trim()
            if (autoFetchToken) {
                AppSession.demoServerUrl = demoUrl.trim()
                try {
                    finalToken = AppSession.fetchTokenAsync(uid.trim())
                    tokenUpdateHint = finalToken.length
                } catch (e: Exception) {
                    runOnUiThread {
                        loginInFlight = false
                        status.text = "从 imdemo 获取 Token 失败（请确认服务端脚本已启动且 adb reverse 已配）：${e.message}"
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

    companion object {
        @Volatile var tokenUpdateHint: Int = 0
    }
}
