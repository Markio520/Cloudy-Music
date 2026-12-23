package com.markio520.cloudymusic.data.scene

import com.markio520.cloudymusic.data.local.KeyValueStore
import java.io.File
import java.util.UUID
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject

/** Where the home / player scene image comes from. */
enum class SceneKind { BUILTIN, COVER, USER }

/**
 * The one scene setting shared by 首页 and the 沉浸场景 player (design 08d).
 * [id] is a [BuiltinScenes] id for BUILTIN, the image uuid for USER and empty for COVER.
 * [dynamic] turns on the slow Ken Burns pan/zoom.
 */
data class SceneSelection(
    val kind: SceneKind,
    val id: String = "",
    val dynamic: Boolean = false,
) {
    fun toJson(): String = JSONObject()
        .put("kind", kind.name)
        .put("id", id)
        .put("dynamic", dynamic)
        .toString()

    companion object {
        /** Default per decisions.md item 7: built-in 晴空, good-looking without network or covers. */
        val DEFAULT = SceneSelection(SceneKind.BUILTIN, BuiltinScenes.DEFAULT_ID, dynamic = false)

        fun fromJson(raw: String?): SceneSelection? {
            if (raw.isNullOrBlank()) return null
            return runCatching {
                val o = JSONObject(raw)
                val kind = SceneKind.valueOf(o.getString("kind"))
                SceneSelection(kind, o.optString("id", ""), o.optBoolean("dynamic", false))
            }.getOrNull()
        }
    }
}

data class BuiltinScene(val id: String, val name: String)

/**
 * Built-in photo scenes. Each id ships as `assets/scenes/<id>.webp` (1080×2400 portrait crop) plus a
 * 360×480 `<id>_thumb.webp` for the picker. All photos are CC0 from Wikimedia Commons; sources and
 * authors are listed in `docs/credits.md`.
 */
object BuiltinScenes {
    const val DEFAULT_ID = "sunny"
    const val ASSET_DIR = "scenes"

    fun assetPath(id: String): String = "$ASSET_DIR/$id.webp"

    fun thumbAssetPath(id: String): String = "$ASSET_DIR/${id}_thumb.webp"

    val all = listOf(
        BuiltinScene("sunny", "晴空"),
        BuiltinScene("seaside", "海边"),
        BuiltinScene("sunset", "落日"),
        BuiltinScene("night", "夜空"),
        BuiltinScene("rain", "雨天"),
        BuiltinScene("meadow", "山野"),
    )

    fun byId(id: String): BuiltinScene? = all.firstOrNull { it.id == id }
}

/** A selection resolved against what is actually available right now. */
sealed interface SceneSource {
    /** Stable identity used for bitmap / blur caches. */
    val key: String

    data class Builtin(val id: String) : SceneSource {
        override val key get() = "builtin:$id"
    }

    data class Cover(val uri: String) : SceneSource {
        override val key get() = "cover:$uri"
    }

    data class User(val file: File) : SceneSource {
        override val key get() = "user:${file.name}"
    }
}

/**
 * Fallback chain: USER image missing → follow the cover → built-in; no cover → built-in;
 * unknown built-in id → [BuiltinScenes.DEFAULT_ID].
 */
fun resolveSceneSource(
    selection: SceneSelection,
    userImageFile: (String) -> File?,
    coverUri: String?,
): SceneSource {
    val builtin = SceneSource.Builtin(BuiltinScenes.byId(selection.id)?.id ?: BuiltinScenes.DEFAULT_ID)
    val defaultBuiltin = SceneSource.Builtin(BuiltinScenes.DEFAULT_ID)
    val cover = coverUri?.takeIf { it.isNotBlank() }?.let { SceneSource.Cover(it) }
    return when (selection.kind) {
        SceneKind.BUILTIN -> builtin
        SceneKind.COVER -> cover ?: defaultBuiltin
        SceneKind.USER -> userImageFile(selection.id)?.let { SceneSource.User(it) } ?: cover ?: defaultBuiltin
    }
}

/**
 * Persists the scene selection and the user's own scene images (history of at most [maxUserImages]).
 *
 * - Selection: JSON in `kv_state` under [KEY_SELECTION] (no schema change).
 * - User images: `filesDir/scenes/user/<uuid>.webp`, recency order in `kv_state` [KEY_HISTORY].
 * - Avatar: `filesDir/avatar.webp` (decisions.md item 4).
 *
 * All methods touch disk / database: call them off the main thread.
 */
class SceneStore(
    private val kv: KeyValueStore,
    filesDir: File,
    private val maxUserImages: Int = MAX_USER_IMAGES,
) {
    val userDir = File(filesDir, "scenes/user")
    val avatarFile = File(filesDir, "avatar.webp")

    private val _selection = MutableStateFlow(SceneSelection.DEFAULT)
    val selection: StateFlow<SceneSelection> = _selection.asStateFlow()

    private val _userImages = MutableStateFlow<List<String>>(emptyList())
    /** Existing user image ids, most recently used first. */
    val userImages: StateFlow<List<String>> = _userImages.asStateFlow()

    /** Reads persisted state and applies the USER-missing fallback. */
    fun load(): SceneSelection {
        _userImages.value = readHistory().filter { userFile(it).isFile }
        val stored = SceneSelection.fromJson(kv.get(KEY_SELECTION, "")) ?: SceneSelection.DEFAULT
        val resolved = normalize(stored)
        _selection.value = resolved
        return resolved
    }

    fun userFile(id: String): File = File(userDir, "$id.webp")

    fun existingUserFile(id: String): File? = userFile(id).takeIf { id.isNotBlank() && it.isFile }

    fun select(selection: SceneSelection) {
        val next = normalize(selection)
        if (next.kind == SceneKind.USER) writeHistory(listOf(next.id) + readHistory().filter { it != next.id })
        kv.put(KEY_SELECTION, next.toJson())
        _selection.value = next
        _userImages.value = readHistory().filter { userFile(it).isFile }
    }

    fun setDynamic(enabled: Boolean) = select(_selection.value.copy(dynamic = enabled))

    /**
     * Stores a new user image: [write] receives a temp file to fill (e.g. WebP bytes); it is then
     * moved into place, selected, and older images beyond the cap are deleted. Returns the new id.
     */
    fun addUserImage(write: (File) -> Unit): String {
        userDir.mkdirs()
        val id = UUID.randomUUID().toString()
        val tmp = File(userDir, "$id.tmp")
        try {
            write(tmp)
            check(tmp.isFile && tmp.length() > 0) { "empty scene image" }
            check(tmp.renameTo(userFile(id))) { "cannot store scene image" }
        } finally {
            tmp.delete()
        }
        writeHistory(listOf(id) + readHistory())
        select(SceneSelection(SceneKind.USER, id, _selection.value.dynamic))
        pruneUserImages()
        return id
    }

    fun deleteUserImage(id: String) {
        userFile(id).delete()
        writeHistory(readHistory().filter { it != id })
        _userImages.value = readHistory().filter { userFile(it).isFile }
        if (_selection.value.kind == SceneKind.USER && _selection.value.id == id) {
            select(_selection.value)
        }
    }

    /** Keeps the [maxUserImages] most recent images; deletes the rest and any stray files. Returns deleted ids. */
    fun pruneUserImages(): List<String> {
        val existing = readHistory().filter { userFile(it).isFile }
        val keep = existing.take(maxUserImages)
        val deleted = mutableListOf<String>()
        userDir.listFiles()?.forEach { f ->
            val id = f.name.substringBeforeLast('.')
            if (f.isFile && (f.extension != "webp" || id !in keep)) {
                if (f.delete() && f.extension == "webp") deleted += id
            }
        }
        writeHistory(keep)
        _userImages.value = keep
        if (_selection.value.kind == SceneKind.USER && _selection.value.id !in keep) {
            _selection.value = normalize(_selection.value)
        }
        return deleted
    }

    fun hasAvatar(): Boolean = avatarFile.isFile && avatarFile.length() > 0

    /** Replaces the avatar atomically via a temp file. */
    fun saveAvatar(write: (File) -> Unit) {
        avatarFile.parentFile?.mkdirs()
        val tmp = File(avatarFile.parentFile, "avatar.tmp")
        try {
            write(tmp)
            check(tmp.isFile && tmp.length() > 0) { "empty avatar image" }
            avatarFile.delete()
            check(tmp.renameTo(avatarFile)) { "cannot store avatar" }
        } finally {
            tmp.delete()
        }
    }

    fun clearAvatar() {
        avatarFile.delete()
    }

    private fun normalize(selection: SceneSelection): SceneSelection = when (selection.kind) {
        SceneKind.BUILTIN -> if (BuiltinScenes.byId(selection.id) != null) selection
        else selection.copy(id = BuiltinScenes.DEFAULT_ID)
        SceneKind.COVER -> selection.copy(id = "")
        // A missing user image falls back to following the cover (and, without a cover, to built-in at render time).
        SceneKind.USER -> if (existingUserFile(selection.id) != null) selection
        else SceneSelection(SceneKind.COVER, "", selection.dynamic)
    }

    private fun readHistory(): List<String> = runCatching {
        val arr = JSONArray(kv.get(KEY_HISTORY, "[]"))
        (0 until arr.length()).map { arr.getString(it) }.filter { it.isNotBlank() }.distinct()
    }.getOrDefault(emptyList())

    private fun writeHistory(ids: List<String>) {
        kv.put(KEY_HISTORY, JSONArray(ids.distinct()).toString())
    }

    companion object {
        const val KEY_SELECTION = "scene_selection_v1"
        const val KEY_HISTORY = "scene_user_history_v1"
        const val MAX_USER_IMAGES = 6
        const val MAX_IMAGE_EDGE = 2400
    }
}
