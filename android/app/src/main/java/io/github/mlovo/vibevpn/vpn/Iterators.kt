package io.github.mlovo.vibevpn.vpn

import io.github.mlovo.vibevpn.core.libbox.NetworkInterface
import io.github.mlovo.vibevpn.core.libbox.NetworkInterfaceIterator
import io.github.mlovo.vibevpn.core.libbox.RoutePrefix
import io.github.mlovo.vibevpn.core.libbox.RoutePrefixIterator
import io.github.mlovo.vibevpn.core.libbox.StringIterator

class StringListIterator(private val items: List<String>) : StringIterator {
    private var index = 0
    override fun len(): Int = items.size
    override fun hasNext(): Boolean = index < items.size
    override fun next(): String = items[index++]
}

class InterfaceListIterator(private val items: List<NetworkInterface>) : NetworkInterfaceIterator {
    private var index = 0
    override fun hasNext(): Boolean = index < items.size
    override fun next(): NetworkInterface = items[index++]
}

fun StringIterator.toList(): List<String> = buildList { while (hasNext()) add(next()) }

fun RoutePrefixIterator.toList(): List<RoutePrefix> = buildList { while (hasNext()) add(next()) }
