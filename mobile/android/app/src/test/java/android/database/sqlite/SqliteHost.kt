package android.database.sqlite

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import java.io.File
import java.lang.reflect.Proxy
import org.json.JSONArray
import org.json.JSONObject

/*
 * 供本机单元测试使用的最小 SQLite 实现：Android 桩类在 JVM 上不能执行 SQL，这里用同名类接到
 * Android SDK 自带的 sqlite3 命令行（platform-tools），让真实的建表、迁移和仓库代码跑在真实 SQLite 上。
 * 单行超过 2 MB 时与真机一样读取失败，用来覆盖超大记录。
 */

private const val CURSOR_WINDOW_BYTES = 2 * 1024 * 1024

open class SQLiteException(message: String? = null) : RuntimeException(message)
class SQLiteBlobTooBigException(message: String) : SQLiteException(message)

class SQLiteStatement internal constructor(
    private val db: SQLiteDatabase,
    private val sql: String,
) : java.io.Closeable {
    private val args = LinkedHashMap<Int, Any?>()

    fun clearBindings() { args.clear() }
    fun bindNull(index: Int) { args[index] = null }
    fun bindLong(index: Int, value: Long) { args[index] = value }
    fun bindDouble(index: Int, value: Double) { args[index] = value }
    fun bindString(index: Int, value: String) { args[index] = value }

    private fun orderedArgs(): Array<Any?> {
        val count = args.keys.maxOrNull() ?: 0
        return Array(count) { i -> args[i + 1] }
    }

    fun execute() { db.execSQL(sql, orderedArgs()) }
    fun executeInsert(): Long { db.execSQL(sql, orderedArgs()); return 1L }
    fun executeUpdateDelete(): Int { db.execSQL(sql, orderedArgs()); return 1 }
    override fun close() { args.clear() }
}

private fun sqliteBinary(): String {
    val name = if (System.getProperty("os.name").orEmpty().startsWith("Windows")) "sqlite3.exe" else "sqlite3"
    val fromProperties = File("../local.properties").takeIf { it.exists() }?.readLines()
        ?.firstOrNull { it.startsWith("sdk.dir=") }?.substringAfter('=')?.replace("\\\\", "\\")?.replace("\\:", ":")
    return listOfNotNull(System.getenv("ANDROID_HOME"), System.getenv("ANDROID_SDK_ROOT"), fromProperties)
        .map { File(it, "platform-tools/$name") }.firstOrNull { it.exists() }?.path ?: name
}

class SQLiteDatabase internal constructor(file: File) {
    private val process = ProcessBuilder(sqliteBinary(), "-batch", "-json", file.path).redirectErrorStream(true).start()
    private val input = process.outputStream.bufferedWriter()
    private val output = process.inputStream.bufferedReader()
    private var depth = 0
    private var failed = false
    private var successful = false

    /** 每次写入前调用，测试可在其中抛出异常模拟存储写满。 */
    var beforeWrite: ((String) -> Unit)? = null
    val statements = mutableListOf<String>()

    @Synchronized
    internal fun run(sql: String): List<JSONObject> {
        val raw = raw(sql)
        if (raw.isEmpty()) return emptyList()
        if (!raw.startsWith("[")) throw SQLiteException(raw)
        val rows = JSONArray(raw)
        return List(rows.length()) { rows.getJSONObject(it) }
    }

    internal fun queryPlan(sql: String): String = raw("EXPLAIN QUERY PLAN $sql")

    @Synchronized
    private fun raw(sql: String): String {
        statements += sql
        input.write(sql.trim().trimEnd(';'))
        input.write(";\n.print <<end>>\n")
        input.flush()
        val text = StringBuilder()
        while (true) {
            val line = output.readLine() ?: throw SQLiteException("sqlite3 已退出：$text")
            if (line == "<<end>>") break
            text.append(line).append('\n')
        }
        return text.trim().toString()
    }

    private fun bind(sql: String, args: Array<out Any?>?): String {
        if (args.isNullOrEmpty()) return sql
        var next = 0
        var quoted = false
        return buildString {
            for (c in sql) {
                if (c == '\'') quoted = !quoted
                if (c == '?' && !quoted) append(literal(args[next++])) else append(c)
            }
            check(next == args.size)
        }
    }

    private fun literal(value: Any?): String = when (value) {
        null -> "NULL"
        is Number -> value.toString()
        is Boolean -> if (value) "1" else "0"
        else -> "'" + value.toString().replace("'", "''") + "'"
    }

    private fun write(sql: String): Int {
        beforeWrite?.invoke(sql)
        return run("$sql; SELECT changes() AS n").single().getInt("n")
    }

    fun enableWriteAheadLogging(): Boolean = true
    fun isReadOnly(): Boolean = false

    fun compileStatement(sql: String): SQLiteStatement = SQLiteStatement(this, sql)

    fun execSQL(sql: String) { beforeWrite?.invoke(sql); run(sql) }
    fun execSQL(sql: String, args: Array<out Any?>) { beforeWrite?.invoke(sql); run(bind(sql, args)) }

    fun rawQuery(sql: String, args: Array<String>?): Cursor {
        // sqlite3 的 JSON 输出会合并重名列，测试里的查询都没有重名列。
        val rows = run(bind(sql, args))
        var at = -1
        var checked = -1
        fun cell(index: Int): Any? {
            val row = rows[at]
            if (checked != at) {
                val size = row.keySet().sumOf { row.get(it).toString().toByteArray().size }
                if (size > CURSOR_WINDOW_BYTES) throw SQLiteBlobTooBigException("Row too big to fit into CursorWindow")
                checked = at
            }
            return row.get(order(sql, row)[index]).takeUnless { it == JSONObject.NULL }
        }
        return Proxy.newProxyInstance(javaClass.classLoader, arrayOf(Cursor::class.java)) { _, method, params ->
            when (method.name) {
                "moveToFirst" -> { at = 0; rows.isNotEmpty() }
                "moveToNext" -> { at++; at < rows.size }
                "getCount" -> rows.size
                "getString" -> cell(params[0] as Int)?.toString()
                "getLong" -> (cell(params[0] as Int) as? Number)?.toLong() ?: cell(params[0] as Int)?.toString()?.toLongOrNull() ?: 0L
                "getInt" -> (cell(params[0] as Int) as? Number)?.toInt() ?: cell(params[0] as Int)?.toString()?.toIntOrNull() ?: 0
                "isNull" -> cell(params[0] as Int) == null
                "close" -> Unit
                else -> error("未实现 Cursor.${method.name}")
            }
        } as Cursor
    }

    private val columns = HashMap<String, List<String>>()

    // org.json 不保留键的顺序，这里按 SELECT 的列顺序取值。
    private fun order(sql: String, row: JSONObject): List<String> = columns.getOrPut(sql) {
        val table = Regex("""^\s*SELECT\s+(?:t\.)?\*\s+FROM\s+(\w+)""", RegexOption.IGNORE_CASE).find(sql)
        if (table != null) run("SELECT name FROM pragma_table_info('${table.groupValues[1]}')").map { it.getString("name") }
        else {
            val list = mutableListOf<String>()
            var level = 0
            var start = Regex("""^\s*SELECT\s+(?:DISTINCT\s+)?""", RegexOption.IGNORE_CASE).find(sql)!!.range.last + 1
            var i = start
            while (i < sql.length) {
                when {
                    sql[i] == '(' -> level++
                    sql[i] == ')' -> level--
                    level == 0 && sql[i] == ',' -> { list += sql.substring(start, i); start = i + 1 }
                    level == 0 && sql.regionMatches(i, "FROM ", 0, 5, ignoreCase = true) && sql[i - 1].isWhitespace() -> break
                }
                i++
            }
            list += sql.substring(start, i)
            list.map { part ->
                val text = part.trim()
                val alias = Regex("""\sAS\s+(\w+)$""", RegexOption.IGNORE_CASE).find(text)?.groupValues?.get(1)
                alias ?: row.keySet().firstOrNull { it == text } ?: text.substringAfterLast('.')
            }
        }
    }

    fun insertWithOnConflict(table: String, nullColumnHack: String?, values: ContentValues, conflict: Int): Long {
        val verb = when (conflict) {
            CONFLICT_REPLACE -> "INSERT OR REPLACE"
            CONFLICT_IGNORE -> "INSERT OR IGNORE"
            else -> "INSERT"
        }
        val map = values.map
        val changed = write("$verb INTO $table (${map.keys.joinToString()}) VALUES (${map.values.joinToString { literal(it) }})")
        return if (changed == 0) -1L else 1L
    }

    fun insert(table: String, hack: String?, values: ContentValues): Long = insertWithOnConflict(table, hack, values, 0)
    fun insertOrThrow(table: String, hack: String?, values: ContentValues): Long = insertWithOnConflict(table, hack, values, 0)

    fun update(table: String, values: ContentValues, where: String?, args: Array<String>?): Int = write(
        "UPDATE $table SET ${values.map.entries.joinToString { "${it.key}=${literal(it.value)}" }}" +
            if (where == null) "" else " WHERE " + bind(where, args),
    )

    fun delete(table: String, where: String?, args: Array<String>?): Int =
        write("DELETE FROM $table" + if (where == null) "" else " WHERE " + bind(where, args))

    fun beginTransaction() {
        if (depth++ == 0) { failed = false; run("BEGIN") }
        successful = false
    }

    fun beginTransactionNonExclusive() = beginTransaction()
    fun setTransactionSuccessful() { successful = true }

    fun endTransaction() {
        if (!successful) failed = true
        successful = false
        if (--depth == 0) run(if (failed) "ROLLBACK" else "COMMIT")
    }

    fun inTransaction(): Boolean = depth > 0

    internal fun close() {
        input.close()
        process.waitFor()
    }

    interface CursorFactory

    companion object {
        const val CONFLICT_IGNORE = 4
        const val CONFLICT_REPLACE = 5
    }
}

abstract class SQLiteOpenHelper(
    private val context: Context?,
    private val name: String?,
    @Suppress("UNUSED_PARAMETER") factory: SQLiteDatabase.CursorFactory?,
    private val version: Int,
) {
    private var db: SQLiteDatabase? = null

    abstract fun onCreate(db: SQLiteDatabase)
    abstract fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int)
    open fun onOpen(db: SQLiteDatabase) {}
    open fun onConfigure(db: SQLiteDatabase) = Unit

    open val writableDatabase: SQLiteDatabase
        @Synchronized get() = db ?: SQLiteDatabase(context!!.getDatabasePath(name)).also { opened ->
            onConfigure(opened)
            val current = opened.run("PRAGMA user_version").single().getInt("user_version")
            if (current != version) {
                opened.beginTransaction()
                try {
                    if (current == 0) onCreate(opened) else onUpgrade(opened, current, version)
                    opened.run("PRAGMA user_version = $version")
                    opened.setTransactionSuccessful()
                } finally {
                    opened.endTransaction()
                }
            }
            db = opened
            onOpen(opened)
        }

    open val readableDatabase: SQLiteDatabase get() = writableDatabase

    @Synchronized
    open fun close() {
        db?.close()
        db = null
    }
}
