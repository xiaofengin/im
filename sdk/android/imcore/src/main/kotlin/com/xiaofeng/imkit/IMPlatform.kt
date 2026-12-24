package com.xiaofeng.imkit

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.ProcessLifecycleOwner

/** 基于 ConnectivityManager.NetworkCallback 的网络监听（API 24+ registerDefaultNetworkCallback）。 */
class IMNetworkMonitor(private val context: Context, private val client: IMClient) {
    private val cm: ConnectivityManager? = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
    private var started = false

    @Volatile var lastAvailable: Boolean = true
        private set
    @Volatile var lastNetworkType: Int = 0
        private set

    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) = reportCurrent()

        override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
            reportCapabilities(networkCapabilities)
        }

        override fun onLost(network: Network) {
            reportCurrent()
        }
    }

    @Synchronized
    fun start() {
        if (started) return
        started = true
        cm?.let {
            it.registerDefaultNetworkCallback(callback)
            val active = it.activeNetwork?.let { n -> it.getNetworkCapabilities(n) }
            reportCapabilities(active)
        }
    }

    @Synchronized
    fun stop() {
        if (!started) return
        started = false
        try {
            cm?.unregisterNetworkCallback(callback)
        } catch (_: Exception) {
            // 某些 ROM 注销已失效回调会抛 IllegalArgumentException，幂等忽略
        }
    }

    private fun reportCurrent() {
        val active = cm?.activeNetwork?.let { cm.getNetworkCapabilities(it) }
        reportCapabilities(active)
    }

    private fun reportCapabilities(caps: NetworkCapabilities?) {
        val info = if (caps == null) {
            Pair(false, 0)
        } else {
            mapState(
                internet = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET),
                wifi = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI),
                cellular = caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR),
                ethernet = caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET),
            )
        }
        lastAvailable = info.first
        lastNetworkType = info.second
        client.setNetworkState(info.first, info.second)
    }

    companion object {
        fun mapState(internet: Boolean, wifi: Boolean, cellular: Boolean, ethernet: Boolean): Pair<Boolean, Int> {
            val type = when {
                wifi -> 1
                cellular -> 2
                ethernet -> 3
                else -> 0
            }
            return Pair(internet, type)
        }
    }
}

/** 基于 ProcessLifecycleOwner 的进程前后台状态转发（默认生命周期库，宿主也可挂自有 Lifecycle）。 */
class IMLifecycleCoordinator(private val client: IMClient) {
    private var attachedLifecycle: Lifecycle? = null
    private val observer = LifecycleEventObserver { _, event -> onLifecycleEvent(event) }

    @Volatile var isForeground: Boolean = true
        private set

    fun start() = attach(ProcessLifecycleOwner.get().lifecycle)

    fun attach(lifecycle: Lifecycle) {
        if (attachedLifecycle != null) return
        attachedLifecycle = lifecycle
        lifecycle.addObserver(observer)
    }

    fun stop() {
        attachedLifecycle?.removeObserver(observer)
        attachedLifecycle = null
    }

    internal fun onLifecycleEvent(event: Lifecycle.Event) {
        when (event) {
            Lifecycle.Event.ON_START -> {
                isForeground = true
                client.setAppState(foreground = true)
            }
            Lifecycle.Event.ON_STOP -> {
                isForeground = false
                client.setAppState(foreground = false)
            }
            else -> Unit
        }
    }
}
