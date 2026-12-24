package android.content

/** 本机单元测试用的 ContentValues，见 SqliteHost。 */
class ContentValues {
    internal val map = linkedMapOf<String, Any?>()

    fun put(key: String, value: String?) { map[key] = value }
    fun put(key: String, value: Int?) { map[key] = value }
    fun put(key: String, value: Long?) { map[key] = value }
}
