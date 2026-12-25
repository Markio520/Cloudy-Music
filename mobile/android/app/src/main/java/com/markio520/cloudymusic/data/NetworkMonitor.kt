package com.markio520.cloudymusic.data

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** The network apps use by default. [proxy] is its HTTP proxy as host:port, empty without one. */
data class NetworkState(
    val online: Boolean = false,
    /** The system reached its check address over it. Some phones can never do that. */
    val validated: Boolean = false,
    /** Wi-Fi or a cable. */
    val wifi: Boolean = false,
    /** Which network it is, to notice a change from one to another. */
    val network: Long = 0L,
    val proxy: String = "",
    val proxyBypass: List<String> = emptyList(),
)

/**
 * The one place that watches the network. Some Android 11 phones throw when a callback is registered:
 * then [state] only moves when somebody asks with [now].
 */
class NetworkMonitor internal constructor(
    private val query: () -> NetworkState,
    private val register: (changed: () -> Unit) -> Unit,
) {
    constructor(context: Context) : this(ConnectivityReader(context))
    private constructor(reader: ConnectivityReader) : this(reader::read, reader::watch)

    private val current by lazy {
        MutableStateFlow(read()).also { runCatching { register { now() } } }
    }

    val state: StateFlow<NetworkState> get() = current

    fun now(): NetworkState = read().also { current.value = it }

    private fun read() = runCatching(query).getOrDefault(NetworkState())
}

private class ConnectivityReader(private val context: Context) {
    private val cm get() = context.getSystemService(ConnectivityManager::class.java)

    fun read(): NetworkState {
        val network = cm.activeNetwork
        val caps = cm.getNetworkCapabilities(network) ?: return NetworkState()
        val proxy = cm.getLinkProperties(network)?.httpProxy?.takeIf { it.port > 0 }
        return NetworkState(
            online = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET),
            validated = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED),
            wifi = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET),
            network = network?.networkHandle ?: 0L,
            // For a PAC file the system gives the address of its own local proxy.
            proxy = proxy?.let { "${it.host?.ifBlank { null } ?: "127.0.0.1"}:${it.port}" }.orEmpty(),
            proxyBypass = proxy?.exclusionList?.filter { it.isNotBlank() }.orEmpty(),
        )
    }

    fun watch(changed: () -> Unit) = cm.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) = changed()
        override fun onLost(network: Network) = changed()
        override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) = changed()
        override fun onLinkPropertiesChanged(network: Network, props: android.net.LinkProperties) = changed()
    })
}
