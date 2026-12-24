package com.xiaofeng.imexample

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.appcompat.app.AppCompatActivity

class LoginActivity : AppCompatActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        AppSession.initContext(applicationContext)

        val wsIn = input("WebSocket 地址", intent.getStringExtra("ws") ?: AppSession.wsUrl)
        val apiIn = input("REST API 地址", intent.getStringExtra("api") ?: AppSession.apiUrl)
        val uidIn = input("用户 UID", intent.getStringExtra("uid") ?: "demoalice")
        val tokenIn = input("用户 JWT", intent.getStringExtra("token") ?: "")
        val status = text("请登录（JWT 由业务方签发）", 13f).apply { setTextColor(Color.GRAY) }

        val root = vBox().apply {
            setBackgroundColor(Color.WHITE)
            addView(text("IM Android 示例登录", 22f, true))
            addView(wsIn)
            addView(apiIn)
            addView(uidIn)
            addView(tokenIn)
            addView(button("登录") { doLogin(wsIn.text.toString(), apiIn.text.toString(), uidIn.text.toString(), tokenIn.text.toString(), status) })
            addView(status)
        }
        setContentView(root)

        val autoLogin = intent.getBooleanExtra("auto_login", false)
        if (autoLogin && tokenIn.text.toString().isNotEmpty()) {
            doLogin(wsIn.text.toString(), apiIn.text.toString(), uidIn.text.toString(), tokenIn.text.toString(), status)
        }
    }

    private fun doLogin(ws: String, api: String, uid: String, token: String, status: android.widget.TextView) {
        if (uid.isBlank() || token.isBlank()) {
            status.text = "UID 与 JWT 不能为空"
            status.setTextColor(Color.RED)
            return
        }
        status.text = "登录中..."
        status.setTextColor(Color.DKGRAY)
        AppSession.login(ws.trim(), api.trim(), uid.trim(), token.trim()) { error ->
            runOnUiThread {
                if (error == null) {
                    status.text = "登录成功"
                    val next = Intent(this, ConversationListActivity::class.java)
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
