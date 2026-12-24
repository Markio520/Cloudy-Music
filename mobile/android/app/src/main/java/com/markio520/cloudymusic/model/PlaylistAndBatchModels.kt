package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.LyricLine
import java.time.Instant
import java.time.ZoneId
import org.json.JSONArray
import org.json.JSONObject

// ============================================================================
// B01: 批量操作核心模型（严格遵循筛选/分组可见范围规则）
// ============================================================================

/**
 * 批量选择状态：以完整曲目标识 [TrackItem.identityKey] 为键。
 *
 * 规则：
 * - [selectAll] 仅选中当前可见列表 [visibleTracks] 中的曲目；
 * - [pruneToVisible] 在搜索词、筛选条件或分组切换后自动剔除已不可见的选中项，并返回被剔除数量；
 * - [orderedSelected] 严格按 [visibleTracks] 当前展示顺序返回选中曲目。
 */
data class BatchSelectionState(
    val active: Boolean = false,
    val selectedKeys: Set<String> = emptySet(),
) {
    val count: Int get() = selectedKeys.size
    val isEmpty: Boolean get() = selectedKeys.isEmpty()

    fun isSelected(identityKey: String): Boolean = identityKey in selectedKeys

    fun enter(initialKey: String? = null): BatchSelectionState = copy(
        active = true,
        selectedKeys = if (initialKey.isNullOrBlank()) selectedKeys else selectedKeys + initialKey,
    )

    fun exit(): BatchSelectionState = BatchSelectionState(active = false, selectedKeys = emptySet())

    fun toggle(identityKey: String): BatchSelectionState {
        if (identityKey.isBlank()) return this
        val next = if (identityKey in selectedKeys) selectedKeys - identityKey else selectedKeys + identityKey
        return copy(active = true, selectedKeys = next)
    }

    fun selectAll(visibleTracks: List<TrackItem>): BatchSelectionState {
        val visibleKeys = visibleTracks.mapTo(linkedSetOf()) { it.identityKey }
        return copy(active = true, selectedKeys = visibleKeys)
    }

    fun clearSelection(): BatchSelectionState = copy(selectedKeys = emptySet())

    fun isAllVisibleSelected(visibleTracks: List<TrackItem>): Boolean =
        visibleTracks.isNotEmpty() && visibleTracks.all { it.identityKey in selectedKeys }

    fun toggleSelectAll(visibleTracks: List<TrackItem>): BatchSelectionState =
        if (isAllVisibleSelected(visibleTracks)) clearSelection() else selectAll(visibleTracks)

    fun pruneToVisible(visibleTracks: List<TrackItem>): BatchPruneResult {
        if (selectedKeys.isEmpty()) return BatchPruneResult(this, 0)
        val visibleSet = visibleTracks.mapTo(hashSetOf()) { it.identityKey }
        val retained = selectedKeys.filterTo(linkedSetOf()) { it in visibleSet }
        val pruned = selectedKeys.size - retained.size
        return if (pruned == 0) {
            BatchPruneResult(this, 0)
        } else {
            BatchPruneResult(copy(selectedKeys = retained), pruned)
        }
    }

    fun orderedSelected(visibleTracks: List<TrackItem>): List<TrackItem> {
        if (selectedKeys.isEmpty()) return emptyList()
        return visibleTracks.filter { it.identityKey in selectedKeys }
    }
}

data class BatchPruneResult(
    val state: BatchSelectionState,
    val prunedCount: Int,
) {
    val notice: String?
        get() = if (prunedCount > 0) "已自动取消 $prunedCount 首当前筛选外曲目的选中状态" else null
}

// ============================================================================
// B02: 歌单高级元数据、移除撤销邻近恢复、歌单去重与置顶排序
// ============================================================================

/**
 * 歌单扩展元数据，以 JSON 序列化存入 `kv_state`，不改动 `playlists` 表结构以兼容私人云同步。
 */
data class PlaylistExtraMeta(
    val playlistId: String,
    val description: String = "",
    val customCoverUri: String = "",
    val pinned: Boolean = false,
    val pinnedAt: Long = 0L,
) {
    fun toJson(): JSONObject = JSONObject().apply {
        put("playlistId", playlistId)
        put("description", description)
        put("customCoverUri", customCoverUri)
        put("pinned", pinned)
        put("pinnedAt", pinnedAt)
    }

    fun toJsonString(): String = toJson().toString()

    companion object {
        const val KV_KEY = "playlist_extra_meta_v1"

        fun fromJson(obj: JSONObject): PlaylistExtraMeta = PlaylistExtraMeta(
            playlistId = obj.optString("playlistId", ""),
            description = obj.optString("description", ""),
            customCoverUri = obj.optString("customCoverUri", ""),
            pinned = obj.optBoolean("pinned", false),
            pinnedAt = obj.optLong("pinnedAt", 0L),
        )

        fun mapToJson(metaMap: Map<String, PlaylistExtraMeta>): String {
            val arr = JSONArray()
            metaMap.values
                .filter { it.playlistId.isNotBlank() }
                .forEach { arr.put(it.toJson()) }
            return arr.toString()
        }

        fun mapFromJson(raw: String): Map<String, PlaylistExtraMeta> {
            if (raw.isBlank()) return emptyMap()
            return runCatching {
                val arr = JSONArray(raw)
                buildMap {
                    for (i in 0 until arr.length()) {
                        val meta = fromJson(arr.getJSONObject(i))
                        if (meta.playlistId.isNotBlank()) put(meta.playlistId, meta)
                    }
                }
            }.getOrDefault(emptyMap())
        }
    }
}

/**
 * 歌单移除单曲撤销快照：记录原索引及前后邻近曲目标识，以便撤销时精确恢复原位而非追加末尾。
 */
data class PlaylistRemoveUndo(
    val playlistId: String,
    val removedTrack: TrackItem,
    val previousIndex: Int,
    val prevNeighborKey: String?,
    val nextNeighborKey: String?,
)

fun createPlaylistRemoveUndo(
    playlistId: String,
    tracks: List<TrackItem>,
    removedIndex: Int,
): PlaylistRemoveUndo? {
    if (removedIndex !in tracks.indices) return null
    return PlaylistRemoveUndo(
        playlistId = playlistId,
        removedTrack = tracks[removedIndex],
        previousIndex = removedIndex,
        prevNeighborKey = tracks.getOrNull(removedIndex - 1)?.identityKey,
        nextNeighborKey = tracks.getOrNull(removedIndex + 1)?.identityKey,
    )
}

/**
 * 纯函数：将已移除的曲目按原邻近位置精确恢复到 [currentKeys] 中。
 * 优先级：紧随原前驱之后 -> 紧贴原后继之前 -> 原索引边界夹紧。
 */
fun restoreRemovedTrackOrder(
    currentKeys: List<String>,
    undo: PlaylistRemoveUndo,
): List<String> {
    val targetKey = undo.removedTrack.identityKey
    if (targetKey in currentKeys) return currentKeys
    val result = currentKeys.toMutableList()
    val insertIndex = when {
        !undo.prevNeighborKey.isNullOrBlank() && undo.prevNeighborKey in result ->
            result.indexOf(undo.prevNeighborKey) + 1
        !undo.nextNeighborKey.isNullOrBlank() && undo.nextNeighborKey in result ->
            result.indexOf(undo.nextNeighborKey)
        else -> undo.previousIndex.coerceIn(0, result.size)
    }
    result.add(insertIndex.coerceIn(0, result.size), targetKey)
    return result
}

/** Undo of a batch removal: puts [removed] back behind the song that preceded each of them in [before]. */
fun restoreRemovedOrder(currentKeys: List<String>, before: List<String>, removed: Collection<String>): List<String> {
    val result = currentKeys.toMutableList()
    val present = result.toHashSet()
    val missing = removed.toHashSet()
    var previous: String? = null
    for (key in before) {
        if (key in missing && present.add(key)) result.add(previous?.let { result.indexOf(it) + 1 } ?: 0, key)
        if (key in present) previous = key
    }
    return result
}

data class DeduplicateResult(
    val kept: List<TrackItem>,
    val removed: List<TrackItem>,
)

internal fun normalizeTrackKeyPart(raw: String): String =
    raw.trim().lowercase().replace(Regex("\\s+"), " ")

/**
 * 规范化曲目去重键：优先匹配相同来源键，否则按规范化标题 + 艺术家 + 专辑判定。
 */
internal fun TrackItem.normalizedDedupKey(): String? {
    val normTitle = normalizeTrackKeyPart(title)
    if (normTitle.isBlank()) return null
    val normArtist = normalizeTrackKeyPart(artist)
    val normAlbum = normalizeTrackKeyPart(album)
    return "$normTitle\u001f$normArtist\u001f$normAlbum"
}

/**
 * 纯函数：基于完整曲目标识 [TrackItem.identityKey]、来源键与规范化曲目键对歌单曲目去重，
 * 保留首次出现的曲目，返回保留列表与移除列表。
 */
fun deduplicateTracks(tracks: List<TrackItem>): DeduplicateResult {
    val seenIdentity = hashSetOf<String>()
    val seenSource = hashSetOf<String>()
    val seenNormalized = hashSetOf<String>()
    val kept = mutableListOf<TrackItem>()
    val removed = mutableListOf<TrackItem>()
    for (track in tracks) {
        val identityDup = !seenIdentity.add(track.identityKey)
        val sourceComposite = if (track.sourceId.isNotBlank() && track.sourceKey.isNotBlank()) {
            "${track.sourceId.trim().lowercase()}\u001f${track.sourceKey.trim()}"
        } else null
        val sourceDup = sourceComposite != null && sourceComposite in seenSource
        val normKey = track.normalizedDedupKey()
        val normDup = normKey != null && normKey in seenNormalized

        if (identityDup || sourceDup || normDup) {
            removed.add(track)
        } else {
            if (sourceComposite != null) seenSource.add(sourceComposite)
            if (normKey != null) seenNormalized.add(normKey)
            kept.add(track)
        }
    }
    return DeduplicateResult(kept = kept, removed = removed)
}

/**
 * 纯函数：置顶歌单优先（按 [PlaylistExtraMeta.pinnedAt] 降序），非置顶歌单保持原有相对顺序。
 */
fun sortPlaylistsWithPinned(
    playlists: List<PlaylistItem>,
    metaMap: Map<String, PlaylistExtraMeta>,
): List<PlaylistItem> {
    if (playlists.size <= 1 || metaMap.isEmpty()) return playlists
    val pinned = mutableListOf<Pair<PlaylistItem, Long>>()
    val unpinned = mutableListOf<PlaylistItem>()
    for (pl in playlists) {
        val meta = metaMap[pl.id]
        if (meta?.pinned == true) {
            pinned.add(pl to meta.pinnedAt)
        } else {
            unpinned.add(pl)
        }
    }
    pinned.sortByDescending { it.second }
    return pinned.map { it.first } + unpinned
}

// ============================================================================
// B03: 歌单导入管理与重新导入保护模型
// ============================================================================

enum class ImportTrackStatus(val label: String) {
    MATCHED("匹配成功"),
    PENDING("待匹配"),
    DUPLICATE("重复"),
    FAILED("失败"),
    ;

    companion object {
        fun fromStorage(raw: String): ImportTrackStatus =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: PENDING
    }
}

data class ImportTrackRecord(
    val id: String,
    val rawTitle: String,
    val rawArtist: String = "",
    val rawAlbum: String = "",
    val durationMs: Long = 0L,
    val status: ImportTrackStatus = ImportTrackStatus.PENDING,
    val matchedIdentityKey: String? = null,
    val locked: Boolean = false,
    val manuallyAdded: Boolean = false,
) {
    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("rawTitle", rawTitle)
        put("rawArtist", rawArtist)
        put("rawAlbum", rawAlbum)
        put("durationMs", durationMs)
        put("status", status.name)
        if (!matchedIdentityKey.isNullOrBlank()) put("matchedIdentityKey", matchedIdentityKey)
        put("locked", locked)
        put("manuallyAdded", manuallyAdded)
    }

    companion object {
        fun fromJson(obj: JSONObject): ImportTrackRecord = ImportTrackRecord(
            id = obj.optString("id", ""),
            rawTitle = obj.optString("rawTitle", ""),
            rawArtist = obj.optString("rawArtist", ""),
            rawAlbum = obj.optString("rawAlbum", ""),
            durationMs = obj.optLong("durationMs", 0L),
            status = ImportTrackStatus.fromStorage(obj.optString("status", "")),
            matchedIdentityKey = obj.optString("matchedIdentityKey", "").ifBlank { null },
            locked = obj.optBoolean("locked", false),
            manuallyAdded = obj.optBoolean("manuallyAdded", false),
        )
    }
}

data class PlaylistImportRecord(
    val playlistId: String,
    val sourceName: String,
    val format: String,
    val importedAt: Long,
    val totalRawRows: Int,
    val matchedCount: Int,
    val pendingCount: Int,
    val duplicateCount: Int,
    val failedCount: Int,
    val items: List<ImportTrackRecord>,
) {
    fun recalculateCounts(): PlaylistImportRecord = copy(
        matchedCount = items.count { it.status == ImportTrackStatus.MATCHED },
        pendingCount = items.count { it.status == ImportTrackStatus.PENDING },
        duplicateCount = items.count { it.status == ImportTrackStatus.DUPLICATE },
        failedCount = items.count { it.status == ImportTrackStatus.FAILED },
    )

    fun toJson(): JSONObject = JSONObject().apply {
        put("playlistId", playlistId)
        put("sourceName", sourceName)
        put("format", format)
        put("importedAt", importedAt)
        put("totalRawRows", totalRawRows)
        put("matchedCount", matchedCount)
        put("pendingCount", pendingCount)
        put("duplicateCount", duplicateCount)
        put("failedCount", failedCount)
        put("items", JSONArray().apply { items.forEach { put(it.toJson()) } })
    }

    companion object {
        const val KV_KEY = "playlist_import_records_v1"

        fun fromJson(obj: JSONObject): PlaylistImportRecord {
            val arr = obj.optJSONArray("items") ?: JSONArray()
            val items = List(arr.length()) { i -> ImportTrackRecord.fromJson(arr.getJSONObject(i)) }
            return PlaylistImportRecord(
                playlistId = obj.optString("playlistId", ""),
                sourceName = obj.optString("sourceName", ""),
                format = obj.optString("format", ""),
                importedAt = obj.optLong("importedAt", 0L),
                totalRawRows = obj.optInt("totalRawRows", items.size),
                matchedCount = obj.optInt("matchedCount", items.count { it.status == ImportTrackStatus.MATCHED }),
                pendingCount = obj.optInt("pendingCount", items.count { it.status == ImportTrackStatus.PENDING }),
                duplicateCount = obj.optInt("duplicateCount", items.count { it.status == ImportTrackStatus.DUPLICATE }),
                failedCount = obj.optInt("failedCount", items.count { it.status == ImportTrackStatus.FAILED }),
                items = items,
            )
        }

        fun mapToJson(records: Map<String, PlaylistImportRecord>): String {
            val arr = JSONArray()
            records.values
                .filter { it.playlistId.isNotBlank() }
                .forEach { arr.put(it.toJson()) }
            return arr.toString()
        }

        fun mapFromJson(raw: String): Map<String, PlaylistImportRecord> {
            if (raw.isBlank()) return emptyMap()
            return runCatching {
                val arr = JSONArray(raw)
                buildMap {
                    for (i in 0 until arr.length()) {
                        val rec = fromJson(arr.getJSONObject(i))
                        if (rec.playlistId.isNotBlank()) put(rec.playlistId, rec)
                    }
                }
            }.getOrDefault(emptyMap())
        }
    }
}

/** Pending rows have no match yet. Their placeholder song is named in the row id: `playlist:row:song`. */
internal fun ImportTrackRecord.placeholderKey(playlistId: String): String? =
    if (id.startsWith("$playlistId:")) id.removePrefix("$playlistId:").substringAfter(':', "").ifBlank { null } else null

private fun importSlotSignature(title: String, artist: String): String =
    "${normalizeTrackKeyPart(title)}\u001f${normalizeTrackKeyPart(artist)}"

/** The song this row put into the playlist: its match, or the placeholder while there is none. */
internal fun ImportTrackRecord.songKey(playlistId: String): String? =
    matchedIdentityKey?.ifBlank { null } ?: placeholderKey(playlistId)

/** Imported rows whose song the user has since taken out of the playlist. [existingTrackKeys] includes hidden songs. */
internal fun PlaylistImportRecord.removedItems(existingTrackKeys: Collection<String>): List<ImportTrackRecord> {
    val here = existingTrackKeys.toHashSet()
    return items.filter { item ->
        val key = item.songKey(playlistId)
        key != null && key !in here
    }
}

/** Drops the songs of [removed] rows from a new import, unless the playlist still has them. */
internal fun List<TrackItem>.withoutRemoved(
    removed: List<ImportTrackRecord>,
    playlistId: String,
    existingTrackKeys: Collection<String>,
): List<TrackItem> {
    if (removed.isEmpty()) return this
    val here = existingTrackKeys.toHashSet()
    val keys = removed.mapNotNullTo(hashSetOf()) { it.songKey(playlistId) }
    val slots = removed.mapTo(hashSetOf()) { importSlotSignature(it.rawTitle, it.rawArtist) }
    return filter { it.identityKey in here || it.identityKey !in keys && importSlotSignature(it.title, it.artist) !in slots }
}

/**
 * 纯函数：重新导入歌单时合并曲目标识，严格保护：
 * 1. 用户后续手动加入的歌曲（不在旧导入记录中，或标记为 `manuallyAdded == true`）绝不被移除；
 * 2. 已锁定（`locked == true`）的匹配项绝不被新导入结果覆盖或删除；
 * 3. 未锁定的旧导入项可被 [newPlanTracks] 的新匹配结果更新，新歌单中的新增曲目也会纳入。
 */
fun mergeReimportKeepingManual(
    existingTrackKeys: List<String>,
    importRecord: PlaylistImportRecord,
    newPlanTracks: List<TrackItem>,
): List<String> {
    val lockedItems = importRecord.items.filter { it.locked && !it.matchedIdentityKey.isNullOrBlank() }
    val lockedKeySet = lockedItems.mapNotNullTo(linkedSetOf()) { it.matchedIdentityKey }
    val lockedByTitleArtist = mutableMapOf<String, String>()
    val lockedByTitleOnly = mutableMapOf<String, String>()
    for (item in lockedItems) {
        val key = item.matchedIdentityKey ?: continue
        val titleNorm = normalizeTrackKeyPart(item.rawTitle)
        if (titleNorm.isNotBlank()) {
            lockedByTitleArtist.putIfAbsent(importSlotSignature(item.rawTitle, item.rawArtist), key)
            if (item.rawArtist.isBlank()) {
                lockedByTitleOnly.putIfAbsent(titleNorm, key)
            }
        }
    }

    val autoImportedKeys = importRecord.items
        .filter { !it.manuallyAdded && !it.locked }
        .mapNotNullTo(hashSetOf()) { it.songKey(importRecord.playlistId) }

    // 现有歌单中所有非“未锁定自动导入”的曲目（含用户手动加入与已锁定项）均须保留
    val protectedManualKeys = existingTrackKeys.filter { key ->
        key !in autoImportedKeys && key !in lockedKeySet
    }
    val explicitlyManualKeys = importRecord.items
        .filter { it.manuallyAdded && !it.matchedIdentityKey.isNullOrBlank() }
        .mapNotNull { it.matchedIdentityKey }

    val merged = linkedSetOf<String>()

    // 先处理新导入计划：若对应槽位已锁定，则保持原锁定曲目标识而不被覆盖
    for (track in newPlanTracks) {
        val sig = importSlotSignature(track.title, track.artist)
        val titleNorm = normalizeTrackKeyPart(track.title)
        val lockedReplacement = lockedByTitleArtist[sig] ?: lockedByTitleOnly[titleNorm]
        if (lockedReplacement != null) {
            merged.add(lockedReplacement)
        } else {
            merged.add(track.identityKey)
        }
    }

    // 兜底保留所有已锁定项（即使本次新导入文件里不包含它们）
    for (lockedKey in lockedKeySet) {
        merged.add(lockedKey)
    }

    // 保留所有用户手动加入的曲目
    for (manualKey in protectedManualKeys) {
        merged.add(manualKey)
    }
    for (manualKey in explicitlyManualKeys) {
        if (manualKey in existingTrackKeys) merged.add(manualKey)
    }

    return merged.toList()
}

// ============================================================================
// B05: 最近播放按日期分组与清空撤销
// ============================================================================

data class RecentPlayGroup(
    val dateLabel: String,
    val items: List<Pair<TrackItem, Long>>,
)

/**
 * 纯函数：按本地日期将最近播放分组为「今天」「昨天」「yyyy年M月d日」。
 * 仅使用真实 `playedAt` 时间戳，不伪造播放次数或累计听歌时长。
 */
fun groupRecentPlaysByDate(
    items: List<Pair<TrackItem, Long>>,
    nowMillis: Long = System.currentTimeMillis(),
    zoneId: ZoneId = ZoneId.systemDefault(),
): List<RecentPlayGroup> {
    if (items.isEmpty()) return emptyList()
    val today = Instant.ofEpochMilli(nowMillis).atZone(zoneId).toLocalDate()
    val yesterday = today.minusDays(1)
    val sorted = items.sortedByDescending { it.second }
    val grouped = linkedMapOf<String, MutableList<Pair<TrackItem, Long>>>()
    for (entry in sorted) {
        val date = Instant.ofEpochMilli(entry.second).atZone(zoneId).toLocalDate()
        val label = when (date) {
            today -> "今天"
            yesterday -> "昨天"
            else -> "${date.year}年${date.monthValue}月${date.dayOfMonth}日"
        }
        grouped.getOrPut(label) { mutableListOf() }.add(entry)
    }
    return grouped.map { (label, list) -> RecentPlayGroup(dateLabel = label, items = list) }
}

data class RecentClearUndo(
    val clearedItems: List<Pair<TrackItem, Long>>,
    val clearedAt: Long = System.currentTimeMillis(),
)

/**
 * 纯函数：撤销清空最近播放记录，同时保留清空之后新产生的播放记录。
 */
fun restoreClearedRecentPlays(
    currentItems: List<Pair<TrackItem, Long>>,
    undo: RecentClearUndo,
): List<Pair<TrackItem, Long>> {
    val merged = linkedMapOf<String, Pair<TrackItem, Long>>()
    for (entry in currentItems + undo.clearedItems) {
        val key = entry.first.identityKey
        val existing = merged[key]
        if (existing == null || entry.second > existing.second) {
            merged[key] = entry
        }
    }
    return merged.values.sortedByDescending { it.second }
}

// ============================================================================
// E01: 歌词管理偏好、偏移调节与复制格式化
// ============================================================================

enum class LyricDisplayMode(val label: String) {
    ORIGINAL("原文"),
    TRANSLATION("翻译"),
    ROMAN("音译"),
    BILINGUAL("双语"),
    ;

    companion object {
        fun fromStorage(raw: String): LyricDisplayMode =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: BILINGUAL
    }
}

/**
 * 逐字歌词动效档位：关闭，或按「小 / 中 / 大」控制弹入缩放、字号错落与倾斜的幅度。
 */
enum class KaraokeStyle(val label: String, val intensity: Float) {
    OFF("关闭", 0f),
    SMALL("小", 0.2f),
    MEDIUM("中", 0.5f),
    LARGE("大", 1f),
    ;

    companion object {
        fun fromStorage(raw: String): KaraokeStyle =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: LARGE
    }
}

/**
 * 歌词用户偏好配置，以 JSON 序列化持久化至 `kv_state`。
 */
data class LyricsUserPrefs(
    val fontScale: Float = 1.0f,
    val displayMode: LyricDisplayMode = LyricDisplayMode.BILINGUAL,
    val trackOffsetsMs: Map<String, Long> = emptyMap(),
    val boundLocalLyricsUri: Map<String, String> = emptyMap(),
    val karaokeStyle: KaraokeStyle = KaraokeStyle.LARGE,
) {
    fun offsetFor(identityKey: String): Long = trackOffsetsMs[identityKey] ?: 0L

    fun adjustOffset(identityKey: String, deltaMs: Long): LyricsUserPrefs {
        if (identityKey.isBlank()) return this
        val next = (offsetFor(identityKey) + deltaMs).coerceIn(MIN_OFFSET_MS, MAX_OFFSET_MS)
        val updated = trackOffsetsMs.toMutableMap()
        if (next == 0L) updated.remove(identityKey) else updated[identityKey] = next
        return copy(trackOffsetsMs = updated)
    }

    fun stepOffsetEarlier(identityKey: String): LyricsUserPrefs = adjustOffset(identityKey, -OFFSET_STEP_MS)

    fun stepOffsetLater(identityKey: String): LyricsUserPrefs = adjustOffset(identityKey, OFFSET_STEP_MS)

    fun resetOffset(identityKey: String): LyricsUserPrefs {
        if (identityKey !in trackOffsetsMs) return this
        return copy(trackOffsetsMs = trackOffsetsMs - identityKey)
    }

    fun withFontScale(scale: Float): LyricsUserPrefs =
        copy(fontScale = scale.coerceIn(MIN_FONT_SCALE, MAX_FONT_SCALE))

    fun withDisplayMode(mode: LyricDisplayMode): LyricsUserPrefs =
        copy(displayMode = mode)

    fun withKaraokeStyle(style: KaraokeStyle): LyricsUserPrefs =
        copy(karaokeStyle = style)

    fun bindLocalLyrics(identityKey: String, uri: String): LyricsUserPrefs {
        if (identityKey.isBlank() || uri.isBlank()) return this
        return copy(boundLocalLyricsUri = boundLocalLyricsUri + (identityKey to uri))
    }

    fun unbindLocalLyrics(identityKey: String): LyricsUserPrefs {
        if (identityKey !in boundLocalLyricsUri) return this
        return copy(boundLocalLyricsUri = boundLocalLyricsUri - identityKey)
    }

    fun toJson(): String = JSONObject().apply {
        put("fontScale", fontScale.toDouble())
        put("displayMode", displayMode.name)
        put("karaokeStyle", karaokeStyle.name)
        put("trackOffsetsMs", JSONObject().apply {
            trackOffsetsMs.forEach { (k, v) -> if (k.isNotBlank() && v != 0L) put(k, v) }
        })
        put("boundLocalLyricsUri", JSONObject().apply {
            boundLocalLyricsUri.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) put(k, v) }
        })
    }.toString()

    companion object {
        const val KV_KEY = "lyrics_user_prefs_v1"
        const val OFFSET_STEP_MS = 500L
        const val MIN_OFFSET_MS = -30_000L
        const val MAX_OFFSET_MS = 30_000L
        const val MIN_FONT_SCALE = 0.75f
        const val MAX_FONT_SCALE = 1.6f

        fun fromJson(raw: String): LyricsUserPrefs {
            if (raw.isBlank()) return LyricsUserPrefs()
            return runCatching {
                val obj = JSONObject(raw)
                val fontScale = obj.optDouble("fontScale", 1.0).toFloat()
                    .coerceIn(MIN_FONT_SCALE, MAX_FONT_SCALE)
                val displayMode = LyricDisplayMode.fromStorage(obj.optString("displayMode", ""))
                val karaokeStyle = KaraokeStyle.fromStorage(obj.optString("karaokeStyle", ""))
                val offsetsObj = obj.optJSONObject("trackOffsetsMs")
                val offsets = buildMap {
                    if (offsetsObj != null) {
                        val keys = offsetsObj.keys()
                        while (keys.hasNext()) {
                            val k = keys.next()
                            val v = offsetsObj.optLong(k, 0L).coerceIn(MIN_OFFSET_MS, MAX_OFFSET_MS)
                            if (k.isNotBlank() && v != 0L) put(k, v)
                        }
                    }
                }
                val boundObj = obj.optJSONObject("boundLocalLyricsUri")
                val bound = buildMap {
                    if (boundObj != null) {
                        val keys = boundObj.keys()
                        while (keys.hasNext()) {
                            val k = keys.next()
                            val v = boundObj.optString(k, "")
                            if (k.isNotBlank() && v.isNotBlank()) put(k, v)
                        }
                    }
                }
                LyricsUserPrefs(
                    fontScale = fontScale,
                    displayMode = displayMode,
                    trackOffsetsMs = offsets,
                    boundLocalLyricsUri = bound,
                    karaokeStyle = karaokeStyle,
                )
            }.getOrDefault(LyricsUserPrefs())
        }
    }
}

/**
 * 计算应用歌词偏移后的有效匹配时间（毫秒）。
 */
fun effectiveLyricPositionMs(playbackPositionMs: Long, offsetMs: Long): Long =
    (playbackPositionMs + offsetMs).coerceAtLeast(0L)

/**
 * 纯函数：将解析后的歌词行按指定显示模式格式化为可复制纯文本。
 */
fun formatLyricsForCopy(
    lines: List<LyricLine>,
    displayMode: LyricDisplayMode,
): String {
    if (lines.isEmpty()) return ""
    val out = mutableListOf<String>()
    for (line in lines) {
        val orig = line.text.trim()
        val trans = line.translation.trim()
        val roman = line.roman.trim()
        when (displayMode) {
            LyricDisplayMode.ORIGINAL -> {
                if (orig.isNotEmpty()) out.add(orig)
            }
            LyricDisplayMode.TRANSLATION -> {
                val text = trans.ifEmpty { orig }
                if (text.isNotEmpty()) out.add(text)
            }
            LyricDisplayMode.ROMAN -> {
                val text = roman.ifEmpty { orig }
                if (text.isNotEmpty()) out.add(text)
            }
            LyricDisplayMode.BILINGUAL -> {
                if (orig.isNotEmpty()) out.add(orig)
                if (trans.isNotEmpty()) out.add(trans)
            }
        }
    }
    return out.joinToString("\n")
}
