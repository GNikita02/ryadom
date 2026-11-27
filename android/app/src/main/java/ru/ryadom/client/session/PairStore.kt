package ru.ryadom.client.session

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import org.json.JSONArray

data class SavedHost(
    val name: String,
    val host: String,
    val port: Int,
    val hostId: String,
    val pairKey: String,
    val maxW: Int = 960,
    val fps: Int = 45
)

class PairStore(context: Context) {
    private val app = context.applicationContext
    private val db = HostDatabase(app)

    init {
        migratePrefs()
    }

    fun all(): List<SavedHost> {
        val out = ArrayList<SavedHost>()
        db.readableDatabase.query(
            TABLE,
            null,
            null,
            null,
            null,
            null,
            "last_seen DESC"
        ).use { c ->
            val name = c.getColumnIndexOrThrow("name")
            val host = c.getColumnIndexOrThrow("host")
            val port = c.getColumnIndexOrThrow("port")
            val hostId = c.getColumnIndexOrThrow("host_id")
            val pairKey = c.getColumnIndexOrThrow("pair_key")
            val maxW = c.getColumnIndexOrThrow("max_w")
            val fps = c.getColumnIndexOrThrow("fps")
            while (c.moveToNext()) {
                out.add(
                    SavedHost(
                        name = c.getString(name),
                        host = c.getString(host),
                        port = c.getInt(port),
                        hostId = c.getString(hostId),
                        pairKey = c.getString(pairKey),
                        maxW = c.getInt(maxW),
                        fps = c.getInt(fps)
                    )
                )
            }
        }
        return out
    }

    fun save(item: SavedHost) {
        val values = ContentValues().apply {
            put("host_id", item.hostId)
            put("name", item.name)
            put("host", item.host)
            put("port", item.port)
            put("pair_key", item.pairKey)
            put("max_w", item.maxW)
            put("fps", item.fps)
            put("last_seen", System.currentTimeMillis())
        }
        db.writableDatabase.insertWithOnConflict(TABLE, null, values, SQLiteDatabase.CONFLICT_REPLACE)
    }

    fun savePicture(hostId: String, maxW: Int, fps: Int) {
        if (hostId.isEmpty()) return
        db.writableDatabase.execSQL(
            "UPDATE $TABLE SET max_w = ?, fps = ? WHERE host_id = ?",
            arrayOf<Any>(maxW, fps, hostId)
        )
    }

    private fun migratePrefs() {
        val prefs = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (prefs.getBoolean(MIGRATED, false)) return
        val raw = prefs.getString(PREFS_KEY, null)
        if (!raw.isNullOrEmpty()) {
            val arr = JSONArray(raw)
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val hostId = o.optString("hostId")
                val pairKey = o.optString("pairKey")
                val host = o.optString("host")
                if (hostId.isEmpty() || pairKey.isEmpty() || host.isEmpty()) continue
                save(
                    SavedHost(
                        name = o.optString("name").ifEmpty { host },
                        host = host,
                        port = o.optInt("port", 49500),
                        hostId = hostId,
                        pairKey = pairKey,
                        maxW = o.optInt("maxW", 960),
                        fps = o.optInt("fps", 45)
                    )
                )
            }
        }
        prefs.edit().putBoolean(MIGRATED, true).apply()
    }

    private class HostDatabase(context: Context) : SQLiteOpenHelper(context, "ryadom.db", null, 1) {
        override fun onCreate(db: SQLiteDatabase) {
            db.execSQL(
                """
                CREATE TABLE $TABLE (
                    host_id TEXT PRIMARY KEY,
                    name TEXT NOT NULL,
                    host TEXT NOT NULL,
                    port INTEGER NOT NULL,
                    pair_key TEXT NOT NULL,
                    max_w INTEGER NOT NULL,
                    fps INTEGER NOT NULL,
                    last_seen INTEGER NOT NULL
                )
                """.trimIndent()
            )
        }

        override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {}
    }

    companion object {
        private const val TABLE = "connections"
        private const val PREFS = "ryadom_pairs"
        private const val PREFS_KEY = "hosts"
        private const val MIGRATED = "migrated"
    }
}
