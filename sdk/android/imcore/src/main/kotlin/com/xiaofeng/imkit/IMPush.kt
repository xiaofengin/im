package com.xiaofeng.imkit

import android.content.Context
import android.content.Intent
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import java.lang.reflect.InvocationHandler
import java.lang.reflect.Method
import java.lang.reflect.Proxy
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** 各厂商推送 token 上传器：去重并发中的相同 token、失败自动指数间隔重试。 */
internal class PushTokenUploader(
    private val scope: CoroutineScope,
    private val maxRetries: Int = 2,
    private val uploader: suspend (token: String, provider: String) -> Unit,
    private val onResult: ((provider: String, token: String, error: String?) -> Unit)? = null,
) {
    private val inFlight = ConcurrentHashMap.newKeySet<String>()

    fun report(token: String, provider: String) {
        val cleanToken = token.trim()
        val cleanProvider = provider.trim().lowercase()
        if (cleanToken.isEmpty() || cleanProvider.isEmpty()) {
            onResult?.invoke(cleanProvider, cleanToken, "token 或 provider 为空")
            return
        }
        val key = "$cleanProvider|$cleanToken"
        if (!inFlight.add(key)) return
        scope.launch {
            var lastError: String? = null
            for (attempt in 0..maxRetries) {
                try {
                    uploader(cleanToken, cleanProvider)
                    lastError = null
                    break
                } catch (e: Exception) {
                    lastError = e.message ?: e.toString()
                    if (attempt < maxRetries) delay(100L * (attempt + 1))
                }
            }
            inFlight.remove(key)
            onResult?.invoke(cleanProvider, cleanToken, lastError)
        }
    }
}

/**
 * 统一推送管理：桥接 FCM（内置 SDK 适配）与国内厂商（反射桥 + 宿主显式注入桥），
 * token 统一走 Go Core `SetPushToken` -> WS CMD_SET_PUSH_TOKEN(704) 上报到服务端。
 */
class IMPushManager private constructor(
    private val context: Context,
    private val client: IMClient,
    scope: CoroutineScope,
) {
    constructor(context: Context, client: IMClient) : this(
        context.applicationContext ?: context, client, CoroutineScope(SupervisorJob() + Dispatchers.Default)
    )

    internal var uploader: PushTokenUploader? = null

    var onUploadResult: ((provider: String, token: String, error: String?) -> Unit)? = null
    var onForegroundMessage: ((Map<String, String>) -> Unit)? = null
    var onOpenConversation: ((String) -> Unit)? = null

    /** 处理宿主从 Intent extras 拿到的通知点击数据：解析 cid 并回调 onOpenConversation。 */
    fun handleNotificationExtras(extras: Map<String, Any?>): String? =
        dispatchConversationTap(extras, onOpenConversation)

    /** 处理 Activity 启动 Intent（FCM 后台点击 data 键会自动落到 Intent extras 顶层）。 */
    fun handleNotificationIntent(intent: Intent?): String? {
        val cid = conversationIdFromIntent(intent)
        if (!cid.isNullOrEmpty()) onOpenConversation?.invoke(cid)
        return cid
    }

    private val customBridges = mutableMapOf<String, (IMPushManager) -> Unit>()

    /** 注册自定义厂商桥（宿主 App 直接持有厂商 SDK 实例时通过桥接回调 token）。 */
    fun registerCustomBridge(provider: String, start: (IMPushManager) -> Unit) {
        customBridges[provider.trim().lowercase()] = start
    }

    fun startProviders(providers: Collection<String>) {
        uploader = PushTokenUploader(currentScope(), uploader = { token, provider ->
            client.setPushToken(token, provider)
        }, onResult = { provider, token, error ->
            onUploadResult?.invoke(provider, token, error)
        })
        // FCM token 获取走真实 FirebaseMessaging.getInstance().token
        if (providers.any { it.equals("fcm", ignoreCase = true) }) {
            startFCM()
        }
        providers.filter { !it.equals("fcm", ignoreCase = true) }.forEach { p ->
            val name = p.trim().lowercase()
            val custom = customBridges[name]
            if (custom != null) {
                custom(this)
            } else {
                scopeLaunchFetch(name)
            }
        }
    }

    private fun currentScope(): CoroutineScope = pushScope
    private val pushScope: CoroutineScope by lazy { CoroutineScope(SupervisorJob() + Dispatchers.Default) }

    private fun scopeLaunchFetch(provider: String) {
        pushScope.launch {
            try {
                val token = ReflectionPushBridge.fetchToken(context, provider)
                if (!token.isNullOrEmpty()) onToken(provider, token)
            } catch (_: Exception) {
                // 厂商 SDK 未集成时返回 ClassNotFound，忽略等待宿主自定义桥
            }
        }
    }

    fun onToken(provider: String, token: String) {
        val up = uploader ?: PushTokenUploader(pushScope, uploader = { t, p -> client.setPushToken(t, p) },
            onResult = { p, t, err -> onUploadResult?.invoke(p, t, err) }).also { uploader = it }
        up.report(token, provider)
    }

    private fun startFCM() {
        try {
            FirebaseMessaging.getInstance().token.addOnSuccessListener { t ->
                if (!t.isNullOrEmpty()) onToken("fcm", t)
            }
        } catch (_: Throwable) {
            // 宿主未初始化 FirebaseApp（如无 google-services.json）时由宿主手动调用 onToken("fcm", token)
        }
    }

    companion object {
        var sFcmTokenListener: ((String) -> Unit)? = null
        var sForegroundMessageListener: ((Map<String, String>) -> Unit)? = null

        /** 通知点击跳转：从 Intent 提取目标会话 cid。 */
        @Suppress("DEPRECATION")
        fun conversationIdFromIntent(intent: Intent?): String? {
            if (intent == null) return null
            intent.getStringExtra("cid")?.takeIf { it.isNotEmpty() }?.let { return it }
            intent.getStringExtra("conversation_id")?.takeIf { it.isNotEmpty() }?.let { return it }
            val extras = intent.extras
            if (extras != null) {
                val map = mutableMapOf<String, Any?>()
                for (key in extras.keySet()) map[key] = extras.get(key)
                parseConversationId(map)?.let { return it }
            }
            return null
        }
    }

    init {
        sFcmTokenListener = { token -> onToken("fcm", token) }
        sForegroundMessageListener = { data -> onForegroundMessage?.invoke(data) }
    }

    fun clearListeners() {
        sFcmTokenListener = null
        sForegroundMessageListener = null
    }

    /** 构造跳回宿主 App 并携带 cid 的启动 Intent（宿主在 manifest 中配置对应 launchMode）。 */
    fun buildConversationIntent(launchActivity: Class<*>, cid: String): Intent {
        val intent = Intent(context, launchActivity)
        intent.putExtra("cid", cid)
        intent.flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        return intent
    }
}

internal fun dispatchConversationTap(extras: Map<String, Any?>, onOpen: ((String) -> Unit)?): String? {
    val cid = parseConversationId(extras)
    if (!cid.isNullOrEmpty()) onOpen?.invoke(cid)
    return cid
}

fun parseConversationId(extras: Map<String, Any?>): String? {
    (extras["cid"] as? String)?.takeIf { it.isNotEmpty() }?.let { return it }
    (extras["conversation_id"] as? String)?.takeIf { it.isNotEmpty() }?.let { return it }
    val cidRegex = Regex("\"cid\"\\s*:\\s*\"([^\"]+)\"")
    for ((_, v) in extras) {
        if (v is String) {
            cidRegex.find(v)?.groupValues?.getOrNull(1)?.let { return it }
        }
    }
    return null
}

/** FCM 消息服务：集成真实 firebase-messaging SDK，转发新 token 与前台消息（manifest 由宿主声明）。 */
class IMFCMService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        super.onNewToken(token)
        IMPushManager.sFcmTokenListener?.invoke(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        super.onMessageReceived(message)
        IMPushManager.sForegroundMessageListener?.invoke(message.data)
    }
}

/** 国内厂商 SDK 反射桥（宿主 App 引入对应厂商 SDK AAR 并初始化后生效，SDK 不强制打包所有厂商包）。 */
object ReflectionPushBridge {
    suspend fun fetchToken(context: Context, provider: String): String? {
        return when (provider) {
            "xiaomi" -> callStaticStringMethod("com.xiaomi.mipush.sdk.MiPushClient", "getRegId", context)
            "huawei" -> fetchHuaweiToken(context)
            "honor" -> callHonorToken(context)
            else -> null
        }
    }

    private fun callStaticStringMethod(className: String, methodName: String, context: Context): String? {
        val cls = Class.forName(className)
        val method = cls.methods.firstOrNull { it.name == methodName && it.parameterTypes.size == 1 }
        return method?.invoke(null, context) as? String
    }

    private suspend fun fetchHuaweiToken(context: Context): String? {
        val cls = Class.forName("com.huawei.hms.push.HmsMessaging")
        val instance = cls.getMethod("getInstance", Context::class.java).invoke(null, context) ?: return null
        val task = cls.methods.firstOrNull { it.name == "getToken" && it.parameterTypes.size == 1 }?.invoke(instance, "")
            ?: return null
        return awaitTaskResult(task)
    }

    private fun callHonorToken(context: Context): String? {
        val cls = Class.forName("com.hihonor.push.sdk.HonorPushClient")
        val instance = cls.getMethod("getInstance").invoke(null) ?: return null
        val method = cls.methods.firstOrNull { it.name == "getPushToken" && it.parameterTypes.size == 1 }
        return method?.invoke(instance, context) as? String
    }
}

/**
 * 通过动态代理监听 GMS/HMS Task 的 addOnCompleteListener(OnCompleteListener)，把异步 Task 转为协程结果。
 * listenerInterfaceClassName 可注入测试接口名，JVM 单测无需 Google Play 服务即可验证代理与反射逻辑。
 */
internal suspend fun awaitTaskResult(
    task: Any,
    listenerInterfaceClassName: String = "com.google.android.gms.tasks.OnCompleteListener",
): String = suspendCancellableCoroutine { cont ->
    val taskClass = task.javaClass
    val listenerClass = Class.forName(listenerInterfaceClassName, true, taskClass.classLoader)
    val proxy = Proxy.newProxyInstance(taskClass.classLoader, arrayOf(listenerClass), object : InvocationHandler {
        override fun invoke(proxyInstance: Any?, method: Method?, args: Array<out Any?>?): Any? {
            if (method?.name == "onComplete") {
                try {
                    val isSuccess = taskClass.getMethod("isSuccessful").invoke(task) as? Boolean ?: false
                    if (isSuccess) {
                        val result = taskClass.getMethod("getResult").invoke(task)?.toString() ?: ""
                        if (cont.isActive) cont.resume(result)
                    } else {
                        val ex = taskClass.getMethod("getException").invoke(task) as? Throwable
                        if (cont.isActive) cont.resumeWithException(ex ?: IllegalStateException("push token task failed"))
                    }
                } catch (e: Exception) {
                    if (cont.isActive) cont.resumeWithException(e)
                }
            }
            return null
        }
    })
    val addMethod = taskClass.methods.firstOrNull {
        it.name == "addOnCompleteListener" && it.parameterTypes.size == 1
    } ?: throw IllegalArgumentException("Task 类缺少 addOnCompleteListener")
    addMethod.invoke(task, proxy)
}
