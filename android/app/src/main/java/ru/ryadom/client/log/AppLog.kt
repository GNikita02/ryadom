package ru.ryadom.client.log

import android.os.Handler
import android.os.Looper
import android.util.Log
import java.text.SimpleDateFormat
import java.util.ArrayDeque
import java.util.Date
import java.util.Locale
import java.util.concurrent.CopyOnWriteArrayList

object AppLog {
    const val TAG = "Ryadom"
    private const val MAX = 200
    private val lock = Any()
    private val lines = ArrayDeque<String>(MAX)
    private val listeners = CopyOnWriteArrayList<(List<String>) -> Unit>()
    private val main = Handler(Looper.getMainLooper())
    private val clock = SimpleDateFormat("HH:mm:ss", Locale.US)

    fun snapshot(): List<String> = synchronized(lock) { lines.toList() }

    fun watch(listener: (List<String>) -> Unit) {
        listeners.add(listener)
        listener(snapshot())
    }

    fun unwatch(listener: (List<String>) -> Unit) {
        listeners.remove(listener)
    }

    fun i(msg: String) = add("I", msg, null)

    fun w(msg: String) = add("W", msg, null)

    fun e(msg: String, err: Throwable? = null) = add("E", msg, err)

    private fun add(level: String, msg: String, err: Throwable?) {
        when (level) {
            "W" -> if (err != null) Log.w(TAG, msg, err) else Log.w(TAG, msg)
            "E" -> if (err != null) Log.e(TAG, msg, err) else Log.e(TAG, msg)
            else -> if (err != null) Log.i(TAG, msg, err) else Log.i(TAG, msg)
        }
        val extra = err?.let { " ${it.javaClass.simpleName}: ${it.message}" }.orEmpty()
        val line = "${clock.format(Date())} $level $msg$extra"
        synchronized(lock) {
            if (lines.size >= MAX) lines.removeFirst()
            lines.addLast(line)
            val copy = lines.toList()
            main.post {
                for (l in listeners) l(copy)
            }
        }
    }
}
