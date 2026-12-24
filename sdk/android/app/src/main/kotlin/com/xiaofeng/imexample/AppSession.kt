package com.xiaofeng.imexample

import android.content.Context
import com.xiaofeng.imkit.IMClient
import com.xiaofeng.imkit.IMClientConfig
import com.xiaofeng.imkit.IMLifecycleCoordinator
import com.xiaofeng.imkit.IMNetworkMonitor
import com.xiaofeng.imkit.IMPushManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/** 跨 Activity 共享的登录态与原生能力组件。 */
object AppSession {
    var client: IMClient? = null
        private set
    var uid: String = ""
        private set
    var wsUrl: String = "ws://10.0.2.2:18082/ws"
    var apiUrl: String = "http://10.0.2.2:18094"
    var token: String = ""

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var networkMonitor: IMNetworkMonitor? = null
    private var lifecycleCoordinator: IMLifecycleCoordinator? = null
    var pushManager: IMPushManager? = null
        private set
    private var appContext: Context? = null

    fun initContext(ctx: Context) {
        if (appContext == null) appContext = ctx.applicationContext
    }

    fun login(ws: String, api: String, user: String, userToken: String, onDone: (String?) -> Unit) {
        wsUrl = ws
        apiUrl = api
        uid = user
        token = userToken
        try {
            val dir = appContext!!.filesDir.absolutePath + "/im-data"
            val c = IMClient(IMClientConfig(listOf(ws), apiUrl = api), dir)
            c.setTokenProvider { token }
            c.setDeviceInfo(2, "AndroidExample", "0.1.0", "0.1.0")
            scope.launch {
                try {
                    c.login(user)
                    client = c
                    val nm = IMNetworkMonitor(appContext!!, c)
                    nm.start()
                    networkMonitor = nm
                    val lc = IMLifecycleCoordinator(c)
                    lc.start()
                    lifecycleCoordinator = lc
                    pushManager = IMPushManager(appContext!!, c)
                    onDone(null)
                } catch (e: Exception) {
                    onDone("登录失败：${e.message}")
                }
            }
        } catch (e: Exception) {
            onDone("初始化异常：${e.message}")
        }
    }

    suspend fun logout() {
        try {
            client?.logout()
        } catch (_: Exception) {
        }
        networkMonitor?.stop()
        lifecycleCoordinator?.stop()
        pushManager?.clearListeners()
        client = null
    }
}
