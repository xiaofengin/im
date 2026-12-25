package com.xiaofeng.imexample

import android.content.Context
import com.xiaofeng.imkit.IMClient
import com.xiaofeng.imkit.IMClientConfig
import com.xiaofeng.imkit.IMEvent
import com.xiaofeng.imkit.IMLifecycleCoordinator
import com.xiaofeng.imkit.IMNetworkMonitor
import com.xiaofeng.imkit.IMPushManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

/** 跨 Activity 共享的登录态、事件总线与原生能力组件。 */
object AppSession {
    var client: IMClient? = null
        private set
    var uid: String = ""
        private set
    var wsUrl: String = "ws://127.0.0.1:8080/ws"
    var apiUrl: String = "http://127.0.0.1:8081"
    var demoServerUrl: String = "http://127.0.0.1:18090"
    var token: String = ""

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var networkMonitor: IMNetworkMonitor? = null
    private var lifecycleCoordinator: IMLifecycleCoordinator? = null
    private var eventJob: Job? = null
    private val _liveEvents = MutableSharedFlow<IMEvent>(replay = 0, extraBufferCapacity = 256)
    val liveEvents: SharedFlow<IMEvent> = _liveEvents

    var connectionStateText: String = "未连接"

    var pushManager: IMPushManager? = null
        private set
    private var appContext: Context? = null

    fun initContext(ctx: Context) {
        if (appContext == null) appContext = ctx.applicationContext
    }

    suspend fun fetchTokenAsync(targetUid: String): String = withContext(Dispatchers.IO) {
        val base = demoServerUrl.trimEnd('/')
        val url = URL("$base/demo/token?uid=" + URLEncoder.encode(targetUid, "UTF-8"))
        val conn = (url.openConnection() as HttpURLConnection).apply {
            connectTimeout = 5000
            readTimeout = 8000
        }
        try {
            val code = conn.responseCode
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val text = stream.bufferedReader().use { it.readText() }
            if (code !in 200..299) throw Exception("imdemo HTTP $code: $text")
            JSONObject(text).getString("token")
        } finally {
            conn.disconnect()
        }
    }

    fun login(ws: String, api: String, demoServer: String, user: String, userToken: String, onDone: (String?) -> Unit) {
        wsUrl = ws
        apiUrl = api
        if (demoServer.isNotBlank()) demoServerUrl = demoServer
        uid = user
        token = userToken
        val ctx = appContext ?: return onDone("应用 Context 未初始化")
        scope.launch {
            try {
                if (token.isEmpty()) token = fetchTokenAsync(user)
                val dir = ctx.filesDir.absolutePath + "/im-demo-" + user
                val c = IMClient(IMClientConfig(listOf(wsUrl), apiUrl = apiUrl), dir)
                c.setTokenProvider { token }
                c.setDeviceInfo(2, "Android ChatDemo", "1.0.0", "demo-android")
                c.login(user)
                client = c

                val nm = IMNetworkMonitor(ctx, c)
                nm.start()
                networkMonitor = nm
                val lc = IMLifecycleCoordinator(c)
                lc.start()
                lifecycleCoordinator = lc
                pushManager = IMPushManager(ctx, c)

                eventJob?.cancel()
                eventJob = scope.launch {
                    c.events.collect { ev ->
                        _liveEvents.tryEmit(ev)
                    }
                }
                launch {
                    c.connectionStates.collect { st ->
                        connectionStateText = "state=${st.state} reason=${st.reason}"
                    }
                }
                onDone(null)
            } catch (e: Exception) {
                onDone("登录失败：${e.message}")
            }
        }
    }

    suspend fun logout() {
        eventJob?.cancel()
        eventJob = null
        try {
            client?.logout()
        } catch (_: Exception) {
        }
        networkMonitor?.stop()
        networkMonitor = null
        lifecycleCoordinator?.stop()
        lifecycleCoordinator = null
        pushManager?.clearListeners()
        pushManager = null
        client = null
    }
}
