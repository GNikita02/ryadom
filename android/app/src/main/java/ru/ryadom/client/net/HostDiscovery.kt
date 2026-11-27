package ru.ryadom.client.net

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Handler
import android.os.Looper

class HostDiscovery(
    context: Context,
    private val onHosts: (List<DiscoveredHost>) -> Unit
) {
    data class DiscoveredHost(val name: String, val host: String, val port: Int)

    private val nsd = context.getSystemService(Context.NSD_SERVICE) as NsdManager
    private val main = Handler(Looper.getMainLooper())
    private val found = LinkedHashMap<String, DiscoveredHost>()
    private var discovering = false

    private val listener = object : NsdManager.DiscoveryListener {
        override fun onStartDiscoveryFailed(serviceType: String?, errorCode: Int) {}
        override fun onStopDiscoveryFailed(serviceType: String?, errorCode: Int) {}
        override fun onDiscoveryStarted(serviceType: String?) {}
        override fun onDiscoveryStopped(serviceType: String?) {}

        override fun onServiceFound(serviceInfo: NsdServiceInfo) {
            nsd.resolveService(serviceInfo, object : NsdManager.ResolveListener {
                override fun onResolveFailed(serviceInfo: NsdServiceInfo?, errorCode: Int) {}

                override fun onServiceResolved(resolved: NsdServiceInfo) {
                    val addr = resolved.host?.hostAddress ?: return
                    val item = DiscoveredHost(resolved.serviceName, addr, resolved.port)
                    main.post {
                        found[resolved.serviceName] = item
                        onHosts(found.values.toList())
                    }
                }
            })
        }

        override fun onServiceLost(serviceInfo: NsdServiceInfo) {
            main.post {
                found.remove(serviceInfo.serviceName)
                onHosts(found.values.toList())
            }
        }
    }

    fun start() {
        if (discovering) return
        discovering = true
        try {
            nsd.discoverServices("_ryadom._tcp.", NsdManager.PROTOCOL_DNS_SD, listener)
        } catch (_: Exception) {
            discovering = false
        }
    }

    fun stop() {
        if (!discovering) return
        discovering = false
        try {
            nsd.stopServiceDiscovery(listener)
        } catch (_: Exception) {
        }
    }
}
