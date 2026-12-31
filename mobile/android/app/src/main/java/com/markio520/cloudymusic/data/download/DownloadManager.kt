package com.markio520.cloudymusic.data.download

import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.sqlite.SQLiteException
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.core.database.sqlite.transaction
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.StatFs
import android.provider.DocumentsContract
import android.provider.MediaStore
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.NetworkState
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.io.IOException
import java.net.URL
import java.util.Locale
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

internal const val SPACE_BUFFER_BYTES = 50L * 1024L * 1024L
internal const val MAX_CONCURRENT_DOWNLOADS = 2

/** Keep the on-disk artwork usable by both Coil and the JPEG/PNG tag writer. */
internal fun convertWebpForTags(input: File, jpeg: File): Boolean {
    val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeFile(input.path, options)
    if (options.outMimeType != "image/webp") return false
    options.inJustDecodeBounds = false
    options.inSampleSize = 1
    while (maxOf(options.outWidth, options.outHeight) / options.inSampleSize > 1536) options.inSampleSize *= 2
    val bitmap = BitmapFactory.decodeFile(input.path, options) ?: return false
    val pending = File(jpeg.parentFile, jpeg.name + ".converting")
    return try {
        if (!pending.outputStream().use { bitmap.compress(Bitmap.CompressFormat.JPEG, 92, it) }) return false
        pending.renameTo(jpeg)
    } finally {
        bitmap.recycle()
        pending.delete()
    }
}

/** Caller serializes scheduling with user controls. Publish a slot before its worker can run. */
internal fun reserveDownloadJobs(
    scope: CoroutineScope, active: ConcurrentHashMap<String, Job>, queued: List<DownloadTask>,
    onFinished: () -> Unit, work: suspend (String) -> Unit,
) {
    synchronized(active) {
        for (task in queued) {
            if (active.size >= MAX_CONCURRENT_DOWNLOADS) break
            if (task.status != DownloadStatus.QUEUED || active.containsKey(task.id)) continue
            val job = scope.launch(start = CoroutineStart.LAZY) { work(task.id) }
            active[task.id] = job
            job.invokeOnCompletion {
                if (active.remove(task.id, job) && scope.isActive) onFinished()
            }
            job.start()
        }
    }
}

internal fun DownloadTask.waitForNetwork(bytes: Long): DownloadTask = copy(
    status = DownloadStatus.QUEUED, speedBytesPerSec = 0L,
    downloadedBytes = bytes, resolvedUrl = "", errorMessage = "",
    progress = if (totalBytes > 0) (bytes.toFloat() / totalBytes).coerceIn(0f, 1f) else 0f,
    updatedAt = System.currentTimeMillis(),
)

internal inline fun <T : Any> requireSelectedDirectory(save: () -> T?): T {
    try {
        return save() ?: throw IOException("无法写入")
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        throw IOException("所选下载目录不可写，请重新授权或更换目录后重试", e)
    }
}

internal fun reserveNewDownload(dir: File, name: String): File {
    require(File(name).name == name && '/' !in name && '\\' !in name)
    repeat(32) {
        val candidate = DownloadFileNameHelper.resolveConflictName(name, dir.list()?.toSet().orEmpty())
        val file = File(dir, candidate)
        if (file.createNewFile()) return file
    }
    throw IOException("无法创建不重名的下载文件")
}

internal fun validResumeTotal(header: String?, offset: Long, length: Long): Long? {
    val match = Regex("""bytes (\d+)-(\d+)/(\d+)""", RegexOption.IGNORE_CASE).matchEntire(header?.trim().orEmpty()) ?: return null
    val start = match.groupValues[1].toLongOrNull() ?: return null
    val end = match.groupValues[2].toLongOrNull() ?: return null
    val total = match.groupValues[3].toLongOrNull() ?: return null
    return total.takeIf { start == offset && end >= start && end < total && (length < 0 || end - start + 1 == length) }
}

/** Value for `If-Range`. A weak ETag is not allowed there. */
internal fun resumeValidator(etag: String?, lastModified: String?): String =
    etag?.trim()?.takeIf { it.isNotEmpty() && !it.startsWith("W/") } ?: lastModified?.trim().orEmpty()

/** Whether a 206 response continues the file the saved part belongs to. Unknown values do not object. */
internal fun DownloadTask.continuesSameFile(total: Long, validator: String): Boolean =
    (partTotalBytes <= 0L || partTotalBytes == total) &&
        (partValidator.isEmpty() || validator.isEmpty() || partValidator == validator)

/** Everything was received earlier and only saving failed. */
internal fun DownloadTask.hasWholeFile(partBytes: Long): Boolean = partTotalBytes > 0L && partBytes == partTotalBytes

/**
 * Bytes needed and available when space is short, else null. Saving copies the finished part, so for
 * a moment both files exist. [targetFree] is null when both are on the same storage.
 */
internal fun spaceShortage(remaining: Long, total: Long, buffer: Long, cacheFree: Long, targetFree: Long?): Pair<Long, Long>? {
    val left = remaining.coerceAtLeast(0L)
    val copy = total.coerceAtLeast(0L)
    val needed = left + buffer + if (targetFree == null) copy else 0L
    if (cacheFree < needed) return needed to cacheFree
    if (targetFree != null && targetFree < copy + buffer) return copy + buffer to targetFree
    return null
}

internal data class EnqueueDecision(
    val outcome: EnqueueOutcome,
    val message: String,
    val resolved: ResolvedStream? = null,
)

internal fun downloadedKeys(tasks: List<DownloadTask>, missingIds: Set<String>): Set<String> = tasks
    .filter { it.hasCompletedFile && it.id !in missingIds }
    .mapTo(HashSet()) { it.trackIdentityKey }

/**
 * Pure, JVM-testable permission and deduplication decision for single-track download requests.
 */
internal suspend fun evaluateEnqueueCandidate(
    track: TrackItem,
    existingTasks: List<DownloadTask>,
    isCompletedFilePresent: (DownloadTask) -> Boolean,
    resolveStream: (suspend (TrackItem) -> ResolvedStream?)?,
): EnqueueDecision {
    if (track.isLocal && track.uri.isNotBlank()) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.ALREADY_LOCAL,
            message = "《${track.title}》已是本地文件，无需重复下载",
        )
    }

    val existingActive = existingTasks.firstOrNull {
        it.trackIdentityKey == track.identityKey && it.isActive
    }
    if (existingActive != null) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.ALREADY_IN_QUEUE,
            message = "《${track.title}》已在下载队列中",
        )
    }

    val existingCompleted = existingTasks.firstOrNull {
        it.trackIdentityKey == track.identityKey && it.hasCompletedFile
    }
    if (existingCompleted != null && isCompletedFilePresent(existingCompleted)) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.ALREADY_DOWNLOADED,
            message = "《${track.title}》已下载到本地",
        )
    }

    if (track.rawSourceJson.isBlank()) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.NO_SOURCE,
            message = "《${track.title}》缺少在线音源信息，无法下载",
        )
    }

    // Batch requests are queued at once. Address and permission are checked when the download starts.
    if (resolveStream == null) {
        return EnqueueDecision(outcome = EnqueueOutcome.ENQUEUED, message = "已将《${track.title}》加入下载队列")
    }

    val resolved = resolveStream(track)
        ?: return EnqueueDecision(
            outcome = EnqueueOutcome.NO_SOURCE,
            message = "未能解析《${track.title}》的可用音源",
        )

    if (!resolved.downloadable) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.NOT_DOWNLOADABLE,
            message = "当前音源未开放《${track.title}》的下载许可",
        )
    }

    if (resolved.url.isBlank()) {
        return EnqueueDecision(
            outcome = EnqueueOutcome.NO_SOURCE,
            message = "《${track.title}》未返回有效下载地址",
        )
    }

    return EnqueueDecision(
        outcome = EnqueueOutcome.ENQUEUED,
        message = "已将《${track.title}》加入下载队列",
        resolved = resolved,
    )
}

/**
 * Pure, JVM-testable batch enqueue planner that enforces permission boundaries and deduplication counts.
 * Uses pre-built HashSet / HashMap indexes so batch dedup runs in O(M + N) instead of O(M * N).
 */
internal suspend fun evaluateBatchEnqueue(
    tracks: List<TrackItem>,
    existingTasks: List<DownloadTask>,
    quality: DownloadQuality,
    isCompletedFilePresent: (DownloadTask) -> Boolean,
    resolveStream: (suspend (TrackItem) -> ResolvedStream?)?,
): Pair<List<DownloadTask>, BatchEnqueueSummary> {
    val activeKeys = HashSet<String>(existingTasks.size)
    val completedByKey = HashMap<String, DownloadTask>()
    for (task in existingTasks) {
        if (task.isActive) {
            activeKeys.add(task.trackIdentityKey)
        }
        if (task.hasCompletedFile && task.trackIdentityKey !in completedByKey) {
            completedByKey[task.trackIdentityKey] = task
        }
    }
    val completedPresenceCache = HashMap<String, Boolean>()
    val createdTasks = mutableListOf<DownloadTask>()
    var enqueued = 0
    var skippedDownloaded = 0
    var skippedQueued = 0
    var skippedLocal = 0
    var skippedNotDownloadable = 0

    for (track in tracks) {
        if (track.isLocal && track.uri.isNotBlank()) {
            skippedLocal++
            continue
        }
        if (track.identityKey in activeKeys) {
            skippedQueued++
            continue
        }
        val existingCompleted = completedByKey[track.identityKey]
        if (existingCompleted != null) {
            val present = completedPresenceCache.getOrPut(existingCompleted.id) {
                isCompletedFilePresent(existingCompleted)
            }
            if (present) {
                skippedDownloaded++
                continue
            }
        }
        if (track.rawSourceJson.isBlank()) {
            skippedNotDownloadable++
            continue
        }
        val resolved = if (resolveStream == null) {
            null
        } else {
            val r = resolveStream(track)
            if (r == null || !r.downloadable || r.url.isBlank()) {
                skippedNotDownloadable++
                continue
            }
            r
        }
        val task = buildDownloadTask(track, resolved, quality)
        createdTasks.add(task)
        activeKeys.add(track.identityKey)
        enqueued++
    }

    val summary = BatchEnqueueSummary(
        enqueuedCount = enqueued,
        skippedDownloadedCount = skippedDownloaded,
        skippedQueuedCount = skippedQueued,
        skippedLocalCount = skippedLocal,
        skippedNotDownloadableCount = skippedNotDownloadable,
        totalRequested = tracks.size,
    )
    return createdTasks to summary
}

/** Coalesces rapid bursts of library-change notifications (e.g. batch download completions) into one callback. */
internal class LibraryChangeCoalescer(
    private val scope: CoroutineScope,
    private val debounceMs: Long = 350L,
    private val onNotify: () -> Unit,
) {
    private val lock = Any()
    private var pendingJob: Job? = null

    fun trigger() {
        synchronized(lock) {
            pendingJob?.cancel()
            pendingJob = scope.launch {
                delay(debounceMs)
                onNotify()
            }
        }
    }

    fun cancel() {
        synchronized(lock) {
            pendingJob?.cancel()
            pendingJob = null
        }
    }
}

internal fun buildDownloadTask(
    track: TrackItem,
    resolved: ResolvedStream?,
    quality: DownloadQuality,
): DownloadTask {
    val now = System.currentTimeMillis()
    val format = resolved?.format.orEmpty().ifBlank { track.format }.uppercase(Locale.ROOT)
    return DownloadTask(
        id = UUID.randomUUID().toString().replace("-", "").take(16),
        trackIdentityKey = track.identityKey,
        title = track.title.ifBlank { "未知曲目" },
        artist = track.artist.ifBlank { com.markio520.cloudymusic.model.UNKNOWN_ARTIST },
        album = track.album,
        coverUri = track.coverUri,
        durationMs = resolved?.durationMs?.takeIf { it > 0L } ?: track.durationMs,
        sourceId = track.sourceId,
        sourceKey = track.sourceKey,
        rawSourceJson = track.rawSourceJson,
        quality = quality,
        format = format,
        status = DownloadStatus.QUEUED,
        downloadedBytes = 0L,
        totalBytes = resolved?.size?.coerceAtLeast(0L) ?: 0L,
        progress = 0f,
        speedBytesPerSec = 0L,
        resumable = true,
        resolvedUrl = resolved?.url.orEmpty(),
        sourceName = resolved?.sourceName.orEmpty(),
        createdAt = now,
        updatedAt = now,
    )
}

/**
 * Download engine & cache manager for Cloudy Music Android (D01-D05).
 *
 * Responsibilities:
 * - Strict declarative source license enforcement (`resolved.downloadable == true`)
 * - Resumable HTTP Range downloads with explicit 200 OK fallback
 * - SAF / MediaStore / external fallback storage with StatFs space guard & conflict numbering
 * - Audio header validation (local magic bytes + Go core), lyrics sidecar export & library upsert
 * - Isolated cache management that never touches user downloads or local music
 */
class DownloadManager(
    private val context: Context,
    private val repository: CloudyRepository,
    private val covers: CoverCache,
    onLocalLibraryChanged: (() -> Unit)? = null,
    /** Defers restoring / resuming downloads and the network callback until first-run consent is given. */
    startGate: (start: () -> Unit) -> Unit = { it() },
    /** Replaced in tests, which have neither a network service nor the shared core. */
    private val resolver: (suspend (TrackItem, DownloadQuality) -> ResolvedStream?)? = null,
    private val online: (() -> Boolean)? = null,
    /** Installed before restoration. Called under stateMutex on IO, only to retire a cached URL. */
    private val onFileDownloaded: (String) -> Unit = {},
    /** How long a download removed with [removeUndoable] keeps its partial data. */
    private val undoWindowMs: Long = 30_000L,
) {
    private val appContext = context.applicationContext
    private val externalAudio = (appContext as? com.markio520.cloudymusic.CloudyApp)?.externalAudioCopies
        ?: com.markio520.cloudymusic.data.ExternalAudioCopies.of(appContext)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val stateMutex = Mutex()
    private val controlMutex = Mutex()
    private val restoredState = CompletableDeferred<Unit>()
    private val networkLosses = NetworkLosses()
    private val activeJobs = ConcurrentHashMap<String, Job>()
    private val activeConnections = ConcurrentHashMap<String, HttpURLConnection>()
    private val activePartStreams = ConcurrentHashMap<String, java.io.Closeable>()
    /** Tasks out of the list that can still come back, by id; their files must stay. */
    private val heldForUndo = ConcurrentHashMap<String, Removed>()

    @Volatile
    private var localLibraryChangedListener: (() -> Unit)? = onLocalLibraryChanged

    private val libraryChangeCoalescer = LibraryChangeCoalescer(scope) {
        localLibraryChangedListener?.invoke()
    }

    private val allowedOnce = MutableStateFlow(false)
    private var mobileDataAllowedOnce: Boolean by allowedOnce::value

    /** Whether waiting downloads could run now, as of the last look. */
    private val _networkUsable = MutableStateFlow(true)
    internal val networkUsable: StateFlow<Boolean> = _networkUsable.asStateFlow()

    private fun onNetwork(now: NetworkState) {
        if (online?.invoke() ?: now.online) {
            networkLosses.onAvailable(now.network)
            scheduleDownloads()
        } else {
            networkLosses.onLost()
            _networkUsable.value = false
            activeConnections.values.forEach { runCatching { it.disconnect() } }
        }
    }

    private val persistenceFile: File
        get() = File(appContext.filesDir, PERSISTENCE_FILE_NAME)

    private val downloadTmpDir: File
        get() = File(appContext.cacheDir, CacheDirectoryPolicy.DOWNLOAD_TMP_DIR).apply { mkdirs() }

    private val playbackCacheDir: File
        get() = File(appContext.cacheDir, CacheDirectoryPolicy.PLAYBACK_TMP_DIR)

    private val downloadedLyricsDir: File
        get() = File(appContext.filesDir, DOWNLOADED_LYRICS_DIR).apply { mkdirs() }

    private val downloadedCoversDir: File
        get() = File(appContext.filesDir, DOWNLOADED_COVERS_DIR).apply { mkdirs() }

    private val _tasks = MutableStateFlow<List<DownloadTask>>(emptyList())
    val tasks: StateFlow<List<DownloadTask>> = _tasks.asStateFlow()

    private val _settings = MutableStateFlow(DownloadSettings())
    val settings: StateFlow<DownloadSettings> = _settings.asStateFlow()
    private val _notices = MutableSharedFlow<String>(extraBufferCapacity = 2)
    internal val notices = _notices.asSharedFlow()

    internal val meteredAllowed: Flow<Boolean> = combine(_settings, allowedOnce) { settings, once -> !settings.wifiOnly || once }

    private val _downloadedTrackKeys = MutableStateFlow<Set<String>>(emptySet())
    val downloadedTrackKeys: StateFlow<Set<String>> = _downloadedTrackKeys.asStateFlow()

    /** Completed downloads whose file was not there at the last check. Guarded by [stateMutex]. */
    @Volatile
    private var missingIds: Set<String> = emptySet()
    private var fileCheck: Job? = null

    internal val playbackCache = PlaybackCache(
        appContext,
        readLimit = { repository.db.getState("stream_cache_limit_mb").toIntOrNull() ?: 512 },
        saveLimit = { repository.db.putState("stream_cache_limit_mb", it.toString()) },
    )
    private val _cacheStats = MutableStateFlow(CacheStats(maxCacheMb = covers.limitMb))
    val cacheStats: StateFlow<CacheStats> = _cacheStats.asStateFlow()

    private val _mobileDataPrompt = MutableStateFlow(MobileDataPromptState())
    val mobileDataPrompt: StateFlow<MobileDataPromptState> = _mobileDataPrompt.asStateFlow()

    init {
        startGate { start() }
    }

    private fun start() {
        scope.launch { repository.network.state.collect(::onNetwork) }
        scope.launch {
            val loadedSettings = loadSettings()
            _settings.value = loadedSettings
            val loaded = loadAndRestoreTasks()
            val restored = loaded?.tasks.orEmpty()
            stateMutex.withLock {
                _tasks.value = restored
                refreshDownloadedKeys(restored)
            }
            // Parts held for an 撤销 when the app ended belong to no task any more. Before anything new starts.
            if (loaded?.complete == true) deleteOrphanParts(restored)
            restoredState.complete(Unit)
            // A corrupt task list proves nothing about which covers are orphaned.
            if (loaded?.complete == true) runCatching { deleteOrphanCovers() }
            checkDownloadedFiles()
            scanCacheStats()
            if (restored.any { it.status == DownloadStatus.QUEUED }) {
                scheduleDownloads()
            }
        }
    }

    internal suspend fun awaitRestored() = restoredState.await()

    /** Files of finished downloads are gone: the keys that played them, and the online song by library key. */
    var onFilesDeleted: ((Set<String>, Map<String, TrackItem>) -> Unit)? = null

    private fun filesDeleted(tasks: List<DownloadTask>) {
        if (tasks.isEmpty()) return
        onFilesDeleted?.invoke(
            tasks.flatMapTo(hashSetOf()) { listOf("local:dl:${it.id}", it.trackIdentityKey) },
            tasks.associate { "local:dl:${it.id}" to it.toMinimalTrack() },
        )
    }

    fun setOnLocalLibraryChangedListener(listener: (() -> Unit)?) {
        localLibraryChangedListener = listener
    }

    // --- D01: Enqueue & License Boundary ---

    fun isDownloaded(identityKey: String): Boolean = identityKey in _downloadedTrackKeys.value

    /** Address of the downloaded file of an online song, null when there is none or it cannot be read. */
    suspend fun downloadedFile(identityKey: String): String? = withContext(Dispatchers.IO) {
        withTimeoutOrNull(RESTORE_WAIT_MS) { restoredState.await() } ?: return@withContext null
        val task = _tasks.value.firstOrNull {
            it.trackIdentityKey == identityKey && it.hasCompletedFile
        } ?: return@withContext null
        val present = isTargetAccessible(task)
        if (present == (task.id in missingIds)) checkDownloadedFiles()
        task.targetUri.takeIf { present }
    }

    /** Files can be deleted or come back outside the app. Updates which songs show as downloaded. */
    @Synchronized
    fun checkDownloadedFiles() {
        if (fileCheck?.isActive == true) return
        fileCheck = scope.launch {
            restoredState.await()
            val missing = _tasks.value
                .filter { it.hasCompletedFile && !isTargetAccessible(it) }
                .mapTo(HashSet()) { it.id }
            val lost = stateMutex.withLock {
                val newly = missing - missingIds
                missingIds = missing
                refreshDownloadedKeys(_tasks.value)
                _tasks.value.filter { it.id in newly }
            }
            filesDeleted(lost)
        }
    }

    suspend fun enqueueTrack(
        track: TrackItem,
        quality: DownloadQuality = _settings.value.quality,
    ): EnqueueSingleResult = withContext(Dispatchers.IO) {
        restoredState.await()
        val existingSnapshot = stateMutex.withLock { _tasks.value }
        val decision = evaluateEnqueueCandidate(
            track = track,
            existingTasks = existingSnapshot,
            isCompletedFilePresent = { isTargetAccessible(it) },
            resolveStream = { resolveForDownload(it, quality) },
        )

        if (decision.outcome != EnqueueOutcome.ENQUEUED || decision.resolved == null) {
            return@withContext EnqueueSingleResult(
                accepted = false,
                task = null,
                outcome = decision.outcome,
                message = decision.message,
            )
        }

        val task = buildDownloadTask(track, decision.resolved, quality)
        val duplicateOutcome: EnqueueSingleResult? = stateMutex.withLock {
            val current = _tasks.value
            if (current.any { it.trackIdentityKey == track.identityKey && it.isActive }) {
                return@withLock EnqueueSingleResult(
                    accepted = false,
                    task = null,
                    outcome = EnqueueOutcome.ALREADY_IN_QUEUE,
                    message = "《${track.title}》已在下载队列中",
                )
            }
            val completed = current.firstOrNull {
                it.trackIdentityKey == track.identityKey && it.hasCompletedFile
            }
            if (completed != null && isTargetAccessible(completed)) {
                return@withLock EnqueueSingleResult(
                    accepted = false,
                    task = null,
                    outcome = EnqueueOutcome.ALREADY_DOWNLOADED,
                    message = "《${track.title}》已下载到本地",
                )
            }
            // Remove stale completed/failed records for the same track before re-queuing.
            val cleaned = current.filterNot {
                it.trackIdentityKey == track.identityKey && !it.isActive && !it.fileRemoved
            }
            val updated = listOf(task) + cleaned
            updateTasksLocked(updated, persist = true)
            null
        }
        if (duplicateOutcome != null) return@withContext duplicateOutcome
        scheduleDownloads()
        EnqueueSingleResult(
            accepted = true,
            task = task,
            outcome = EnqueueOutcome.ENQUEUED,
            message = decision.message,
        )
    }

    suspend fun enqueueTracks(
        tracks: List<TrackItem>,
        quality: DownloadQuality = _settings.value.quality,
    ): BatchEnqueueSummary = withContext(Dispatchers.IO) {
        if (tracks.isEmpty()) return@withContext BatchEnqueueSummary()
        restoredState.await()
        val existingSnapshot = stateMutex.withLock { _tasks.value }
        val (created, summary) = evaluateBatchEnqueue(
            tracks = tracks,
            existingTasks = existingSnapshot,
            quality = quality,
            isCompletedFilePresent = { isTargetAccessible(it) },
            resolveStream = null,
        )
        if (created.isNotEmpty()) {
            var extraQueued = 0
            var extraDownloaded = 0
            var acceptedCount = 0
            var acceptedIds = emptySet<String>()
            stateMutex.withLock {
                val current = _tasks.value
                val activeKeys = current.filter { it.isActive }.mapTo(HashSet()) { it.trackIdentityKey }
                val completedAccessibleKeys = current
                    .filter { it.hasCompletedFile && isTargetAccessible(it) }
                    .mapTo(HashSet()) { it.trackIdentityKey }
                val accepted = mutableListOf<DownloadTask>()
                for (task in created) {
                    when {
                        task.trackIdentityKey in activeKeys -> extraQueued++
                        task.trackIdentityKey in completedAccessibleKeys -> extraDownloaded++
                        else -> {
                            activeKeys.add(task.trackIdentityKey)
                            accepted.add(task)
                        }
                    }
                }
                acceptedCount = accepted.size
                acceptedIds = accepted.mapTo(HashSet()) { it.id }
                if (accepted.isNotEmpty()) {
                    val acceptedKeys = accepted.mapTo(HashSet()) { it.trackIdentityKey }
                    val retained = current.filterNot {
                        it.trackIdentityKey in acceptedKeys && !it.isActive && !it.fileRemoved
                    }
                    updateTasksLocked(accepted + retained, persist = true)
                }
            }
            if (acceptedCount > 0) {
                scheduleDownloads()
            }
            if (extraQueued > 0 || extraDownloaded > 0) {
                return@withContext summary.copy(
                    enqueuedCount = acceptedCount,
                    skippedQueuedCount = summary.skippedQueuedCount + extraQueued,
                    skippedDownloadedCount = summary.skippedDownloadedCount + extraDownloaded,
                    enqueuedIds = acceptedIds,
                )
            }
            return@withContext summary.copy(enqueuedIds = acceptedIds)
        }
        summary
    }

    private suspend fun resolveForDownload(track: TrackItem, quality: DownloadQuality): ResolvedStream? =
        if (resolver != null) resolver.invoke(track, quality) else repository.resolveForDownload(track, quality.coreQuality)

    // --- D02: Task Lifecycle & Controls ---

    private fun control(action: suspend () -> Unit) {
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            restoredState.await()
            controlMutex.withLock { withContext(Dispatchers.IO) { action() } }
        }
    }

    fun pauseTask(taskId: String) = pauseTasks(listOf(taskId))
    fun resumeTask(taskId: String) = resumeTasks(listOf(taskId))
    fun retryTask(taskId: String) = retryTasks(listOf(taskId))
    fun cancelTask(taskId: String) = cancelTasks(listOf(taskId))

    /**
     * Pausing and cancelling change the list right away. A running job is told to stop and cleans up
     * after itself: until it has ended, [reserveDownloadJobs] does not start the same task again.
     */
    fun pauseTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            idSet.forEach(::stopJob)
            stateMutex.withLock {
                val now = System.currentTimeMillis()
                val updated = _tasks.value.map { task ->
                    if (task.id in idSet && (task.status == DownloadStatus.DOWNLOADING || task.status == DownloadStatus.QUEUED)) {
                        task.copy(status = DownloadStatus.PAUSED, speedBytesPerSec = 0L, updatedAt = now)
                    } else {
                        task
                    }
                }
                updateTasksLocked(updated, persist = true)
            }
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    fun resumeTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            stateMutex.withLock {
                val now = System.currentTimeMillis()
                val updated = _tasks.value.map { task ->
                    if (task.id in idSet && task.status == DownloadStatus.PAUSED) {
                        task.copy(status = DownloadStatus.QUEUED, resolvedUrl = "", errorMessage = "", updatedAt = now)
                    } else {
                        task
                    }
                }
                updateTasksLocked(updated, persist = true)
            }
            scheduleDownloads()
        }
    }

    fun retryTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            stateMutex.withLock {
                val now = System.currentTimeMillis()
                val updated = _tasks.value.map { task ->
                    if (task.id in idSet && task.status == DownloadStatus.FAILED) {
                        task.copy(status = DownloadStatus.QUEUED, resolvedUrl = "", errorMessage = "", speedBytesPerSec = 0L, updatedAt = now)
                    } else {
                        task
                    }
                }
                updateTasksLocked(updated, persist = true)
            }
            scheduleDownloads()
        }
    }

    fun cancelTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            idSet.forEach(::stopJob)
            stateMutex.withLock {
                val (gone, kept) = _tasks.value.partition { it.id in idSet }
                updateTasksLocked(kept, persist = true)
                // The library song of a finished download still uses its saved cover and lyrics.
                gone.filter { it.status != DownloadStatus.COMPLETED }.forEach { deleteLeftovers(it.id) }
            }
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    private class Removed(val task: DownloadTask, val index: Int)

    /**
     * [cancelTask] with a way back: the task leaves the list at once, its partial data only when
     * [undoWindowMs] has passed. The returned action puts it back where it was.
     */
    fun removeUndoable(taskId: String): () -> Unit {
        var removed: Removed? = null
        control {
            val taken = stateMutex.withLock {
                val current = _tasks.value
                val index = current.indexOfFirst { it.id == taskId }
                if (index < 0) return@withLock null
                val entry = Removed(current[index], index)
                // Held before the job is stopped: its own cleanup looks here.
                heldForUndo[taskId] = entry
                stopJob(taskId)
                updateTasksLocked(current.filterNot { it.id == taskId }, persist = true)
                entry
            } ?: return@control
            removed = taken
            scope.launch {
                delay(undoWindowMs)
                control { stateMutex.withLock { dropHeld(taken) } }
            }
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
        // Controls run in the order they were asked for, so [removed] is set by the time this one runs.
        return { control { restore(removed) } }
    }

    /** Under [stateMutex]. The time to undo this removal is over. */
    private fun dropHeld(removed: Removed) {
        val id = removed.task.id
        if (!heldForUndo.remove(id, removed)) return
        // A finished download's library song still uses its cover and lyrics.
        if (removed.task.status != DownloadStatus.COMPLETED && _tasks.value.none { it.id == id }) deleteLeftovers(id)
    }

    private suspend fun restore(removed: Removed?) {
        if (removed == null) return
        val old = removed.task
        val restored = stateMutex.withLock {
            if (heldForUndo[old.id] !== removed) return@withLock false
            val current = _tasks.value
            // The same song was asked for again meanwhile: that task stands.
            if (current.any { it.trackIdentityKey == old.trackIdentityKey && (it.isActive || it.hasCompletedFile) }) {
                dropHeld(removed)
                return@withLock true
            }
            val part = File(downloadTmpDir, "${old.id}.part")
            val back = if (old.status == DownloadStatus.DOWNLOADING) {
                old.waitForNetwork(if (part.exists()) part.length() else 0L)
            } else {
                old
            }
            heldForUndo.remove(old.id)
            updateTasksLocked(current.toMutableList().apply { add(removed.index.coerceAtMost(size), back) }, persist = true)
            true
        }
        if (!restored) {
            _notices.emit("撤销时间已过")
            return
        }
        refreshMobileDataPromptLocked()
        scheduleDownloads()
    }

    private fun deleteOrphanParts(tasks: List<DownloadTask>) {
        val wanted = tasks.mapTo(HashSet()) { "${it.id}.part" }
        downloadTmpDir.listFiles { file -> file.name.endsWith(".part") && file.name !in wanted }
            ?.forEach { it.delete() }
    }

    /** Does not wait: the job may be inside a request that takes seconds to give up. */
    private fun stopJob(taskId: String) {
        activeJobs[taskId]?.cancel()
        runCatching { activePartStreams.remove(taskId)?.close() }
        activeConnections.remove(taskId)?.let { conn ->
            // Closing a TLS connection can wait for the reader.
            scope.launch { runCatching { conn.disconnect() } }
        }
    }

    private fun deleteLeftovers(taskId: String) {
        deletePartFile(taskId)
        deletePrivateSidecars(taskId)
    }

    fun pauseAllActive() {
        val ids = _tasks.value
            .filter { it.status == DownloadStatus.DOWNLOADING || it.status == DownloadStatus.QUEUED }
            .map { it.id }
        pauseTasks(ids)
    }

    fun resumeAllPaused() {
        val ids = _tasks.value
            .filter { it.status == DownloadStatus.PAUSED }
            .map { it.id }
        resumeTasks(ids)
    }

    fun retryAllFailed() {
        val ids = _tasks.value
            .filter { it.status == DownloadStatus.FAILED }
            .map { it.id }
        retryTasks(ids)
    }

    fun cancelAllActive() {
        val ids = _tasks.value
            .filter { it.status == DownloadStatus.DOWNLOADING || it.status == DownloadStatus.QUEUED }
            .map { it.id }
        cancelTasks(ids)
    }

    // --- D04: Record-Only vs Record+File Deletion ---

    fun deleteRecordOnly(taskId: String) = deleteRecordsOnly(listOf(taskId))

    fun deleteRecordsOnly(taskIds: Collection<String>) = cancelTasks(taskIds)

    fun deleteRecordAndFile(taskId: String) = deleteRecordsAndFiles(listOf(taskId))

    // A stale JSON copy must not turn a database retry into a second physical deletion.
    // Reserve a private marker before touching the file, even if storage is nearly full.
    private fun removalMarker(id: String) =
        File(appContext.filesDir, "download-removal-${UUID.nameUUIDFromBytes(id.toByteArray())}")

    private fun removeFileOnce(task: DownloadTask): String? {
        if (task.fileRemoved) return null
        val marker = removalMarker(task.id)
        if (!runCatching { marker.createNewFile() }.getOrDefault(false)) {
            return "无法确认删除状态，请检查可用空间后重试"
        }
        val failure = deleteDownloadedTarget(task)
        if (failure != null) marker.delete()
        return failure
    }

    fun deleteRecordsAndFiles(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            idSet.forEach(::stopJob)
            val targets = stateMutex.withLock {
                _tasks.value.filter { it.id in idSet }
            }
            val removedTaskIds = HashSet<String>()
            val failedDeleteErrors = HashMap<String, String>()
            val deletedFiles = mutableListOf<DownloadTask>()
            for (task in targets) {
                if (task.status == DownloadStatus.COMPLETED) {
                    val deleteError = removeFileOnce(task)
                    if (deleteError == null) {
                        deletedFiles.add(task)
                    } else {
                        failedDeleteErrors[task.id] = deleteError
                    }
                } else {
                    deleteLeftovers(task.id)
                    removedTaskIds.add(task.id)
                }
            }
            // Also remove any taskIds that were not in targets snapshot (already gone).
            val targetIds = targets.mapTo(HashSet()) { it.id }
            idSet.forEach { id -> if (id !in targetIds) removedTaskIds.add(id) }

            if (deletedFiles.isNotEmpty()) {
                try {
                    repository.db.removeTracks(deletedFiles.map { "local:dl:${it.id}" })
                    deletedFiles.forEach { task ->
                        deletePrivateSidecars(task.id)
                        removedTaskIds.add(task.id)
                    }
                } catch (_: SQLiteException) {
                    // The files are gone, but the transaction failed. Keep the records for retry.
                    deletedFiles.forEach { task ->
                        failedDeleteErrors[task.id] = "文件已移除，曲库记录未能更新，请检查可用空间后重试"
                    }
                }
            }
            val cleanupOnly = deletedFiles.filter { it.id in failedDeleteErrors }.mapTo(hashSetOf()) { it.id }
            stateMutex.withLock {
                val now = System.currentTimeMillis()
                val updated = _tasks.value.mapNotNull { task ->
                    when {
                        task.id in removedTaskIds -> null
                        task.id in failedDeleteErrors -> task.copy(
                            errorMessage = failedDeleteErrors[task.id].orEmpty(),
                            fileRemoved = task.id in cleanupOnly,
                            updatedAt = now,
                        )
                        else -> task
                    }
                }
                val saved = persistTasks(updated)
                updateTasksLocked(updated, persist = false, refreshKeys = true)
                if (saved) deletedFiles.filter { it.id in removedTaskIds }.forEach { removalMarker(it.id).delete() }
            }
            filesDeleted(deletedFiles.filterNot { it.fileRemoved })
            if (deletedFiles.isNotEmpty()) {
                localLibraryChangedListener?.invoke()
            }
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    // --- D03: Storage & Network Settings ---

    fun setWifiOnly(enabled: Boolean) = control {
        if (enabled) {
            mobileDataAllowedOnce = false
        }
        if (persistSetting { repository.db.putState(KEY_WIFI_ONLY, enabled.toString()) }) {
            _settings.value = _settings.value.copy(wifiOnly = enabled)
            if (!enabled) {
                _mobileDataPrompt.value = MobileDataPromptState(visible = false, pendingTaskCount = 0)
                scheduleDownloads()
            } else {
                refreshMobileDataPromptLocked()
            }
        }
    }

    fun setDownloadQuality(quality: DownloadQuality) = control {
        if (persistSetting { repository.db.putState(KEY_DOWNLOAD_QUALITY, quality.name) }) {
            _settings.value = _settings.value.copy(quality = quality)
        }
    }

    private suspend fun persistSetting(save: () -> Unit): Boolean = try {
        save()
        true
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        _notices.emit("下载设置未保存，请检查存储空间后重试")
        false
    }

    fun setDownloadTreeUri(treeUri: Uri?, displayLabel: String = "") = control {
        if (treeUri != null) {
            try {
                appContext.contentResolver.takePersistableUriPermission(
                    treeUri,
                    Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
                )
            } catch (_: SecurityException) {
                _notices.emit("未获得目录读写权限，仍使用原下载目录")
                return@control
            } catch (_: IllegalArgumentException) {
                _notices.emit("目录不可用，请重新选择下载目录")
                return@control
            }
        }
        val label = if (treeUri == null) DEFAULT_DIR_LABEL else displayLabel.ifBlank { deriveTreeLabel(treeUri) }
        val uri = treeUri?.toString().orEmpty()
        val saved = persistSetting {
            repository.db.writableDatabase.transaction {
                repository.db.putState(KEY_DOWNLOAD_TREE_URI, uri)
                repository.db.putState(KEY_DOWNLOAD_DIR_LABEL, label)
            }
        }
        if (saved) {
            _settings.value = _settings.value.copy(downloadTreeUri = uri, downloadDirLabel = label)
            _notices.emit(if (treeUri == null) "已恢复默认下载目录" else "已设置下载目录：$label")
        }
    }

    fun clearDownloadTreeUri() = setDownloadTreeUri(null)

    fun allowMobileDataOnce() {
        mobileDataAllowedOnce = true
        _mobileDataPrompt.value = MobileDataPromptState(visible = false, pendingTaskCount = 0)
        scheduleDownloads()
    }

    fun dismissMobileDataPrompt() {
        _mobileDataPrompt.value = _mobileDataPrompt.value.copy(visible = false)
    }

    fun isOnWifi(): Boolean = repository.network.now().wifi

    fun hasNetworkConnection(): Boolean = online?.invoke() ?: repository.network.now().online

    // --- D05: Cache Management (Strictly Isolated from User Downloads & Local Music) ---

    suspend fun scanCacheStats(): CacheStats = withContext(Dispatchers.IO) {
        val coverBytes = covers.size
        val playbackBytes = CacheDirectoryPolicy.calculateDirectorySize(playbackCacheDir)
        val tmpBytes = CacheDirectoryPolicy.calculateDirectorySize(downloadTmpDir)
        val streamBytes = playbackCache.size
        val externalBytes = externalAudio.size()
        val combinedTemp = playbackBytes + tmpBytes + streamBytes + externalBytes
        val stats = CacheStats(
            streamCacheBytes = streamBytes,
            externalAudioBytes = externalBytes,
            maxStreamCacheMb = playbackCache.limitMb,
            coverCacheBytes = coverBytes,
            playbackTempCacheBytes = combinedTemp,
            totalCacheBytes = coverBytes + combinedTemp,
            maxCacheMb = covers.limitMb,
            offlineCoverBytes = CacheDirectoryPolicy.calculateDirectorySize(downloadedCoversDir),
            backgroundBytes = CacheDirectoryPolicy.calculateDirectorySize(File(appContext.filesDir, "scenes/user")),
            backupBytes = CacheDirectoryPolicy.calculateDirectorySize(
                File(appContext.filesDir, com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator.BACKUPS_DIR_NAME),
            ),
        )
        _cacheStats.value = stats
        stats
    }

    fun setMaxCacheMb(mb: Int) {
        scope.launch {
            covers.setLimitMb(mb)
            scanCacheStats()
        }
    }

    fun setMaxStreamCacheMb(mb: Int) {
        scope.launch {
            if (persistSetting { playbackCache.setLimitMb(mb) }) scanCacheStats()
        }
    }

    suspend fun clearCoverCache(): CacheStats = withContext(Dispatchers.IO) {
        covers.clear()
        scanCacheStats()
    }

    suspend fun clearPlaybackTempCache(): CacheStats = withContext(Dispatchers.IO) {
        playbackCache.clear()
        if (externalAudio.size() > 0L) {
            (appContext as? com.markio520.cloudymusic.CloudyApp)?.let { externalAudio.pruneUnused(it) }
        }
        val protectedParts = _tasks.value
            .filter { it.isActive }
            .mapTo(HashSet()) { "${it.id}.part" }
        heldForUndo.keys.forEach { protectedParts.add("$it.part") }
        CacheDirectoryPolicy.clearDirContentsSafely(playbackCacheDir, appContext.cacheDir)
        CacheDirectoryPolicy.clearDirContentsSafely(
            targetDir = downloadTmpDir,
            cacheRoot = appContext.cacheDir,
            protectedFileNames = protectedParts,
        )
        scanCacheStats()
    }

    suspend fun clearAllCache(): CacheStats = withContext(Dispatchers.IO) {
        covers.clear()
        clearPlaybackTempCache()
    }

    fun close() {
        libraryChangeCoalescer.cancel()
        activePartStreams.values.forEach { stream -> runCatching { stream.close() } }
        activePartStreams.clear()
        activeConnections.values.forEach { conn -> runCatching { conn.disconnect() } }
        activeConnections.clear()
        activeJobs.values.forEach { it.cancel() }
        activeJobs.clear()
        scope.cancel()
        playbackCache.close()
    }

    // --- Scheduler & Execution ---

    private fun scheduleDownloads() {
        control {
            val queued = stateMutex.withLock {
                _tasks.value.filter { it.status == DownloadStatus.QUEUED }
            }
            if (queued.isEmpty()) {
                if (activeJobs.isEmpty()) mobileDataAllowedOnce = false
                _mobileDataPrompt.value = MobileDataPromptState()
                return@control
            }
            val online = hasNetworkConnection()
            val blocked = online && _settings.value.wifiOnly && !isOnWifi() && !mobileDataAllowedOnce
            _networkUsable.value = online && !blocked
            if (blocked) refreshMobileDataPromptLocked()
            if (!_networkUsable.value) return@control
            _mobileDataPrompt.value = MobileDataPromptState()
            reserveDownloadJobs(scope, activeJobs, queued, ::scheduleDownloads, ::executeDownload)
        }
    }

    private suspend fun executeDownload(taskId: String) {
        val generation = networkLosses.get()
        val part = File(downloadTmpDir, "$taskId.part")
        try {
            transfer(taskId, generation)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // A connection closed by pause or cancel ends in an ordinary read error.
            currentCoroutineContext().ensureActive()
            if (e is IOException && (networkLosses.get() != generation || !hasNetworkConnection())) {
                requeueInterrupted(taskId, part)
            } else {
                markTaskFailed(taskId, "下载失败，请检查来源和可用存储后重试")
            }
        } finally {
            withContext(NonCancellable) {
                stateMutex.withLock {
                    if (!heldForUndo.containsKey(taskId) && _tasks.value.none { it.id == taskId }) deleteLeftovers(taskId)
                }
            }
        }
    }

    private suspend fun requeueInterrupted(taskId: String, file: File) {
        val bytes = file.length()
        updateSingleTask(taskId, persist = true) {
            if (it.status == DownloadStatus.DOWNLOADING) it.waitForNetwork(bytes) else it
        }
    }

    private suspend fun transfer(taskId: String, generation: Long) {

        if (!hasNetworkConnection()) {
            // Keep QUEUED during brief network outages; NetworkCallback will resume scheduling.
            return
        }

        if (_settings.value.wifiOnly && !isOnWifi() && !mobileDataAllowedOnce) {
            refreshMobileDataPromptLocked()
            return
        }

        var workingTask = stateMutex.withLock {
            val task = _tasks.value.firstOrNull { it.id == taskId && it.status == DownloadStatus.QUEUED } ?: return
            val started = task.copy(status = DownloadStatus.DOWNLOADING, errorMessage = "",
                speedBytesPerSec = 0L, updatedAt = System.currentTimeMillis())
            updateTasksLocked(_tasks.value.map { if (it.id == taskId) started else it }, persist = true)
            started
        }

        val partFile = File(downloadTmpDir, "$taskId.part")
        var existingBytes = if (partFile.exists()) partFile.length().coerceAtLeast(0L) else 0L
        val received = workingTask.hasWholeFile(existingBytes)

        // Re-verify license and resolve fresh URL if needed.
        if (!received && workingTask.resolvedUrl.isBlank()) {
            val resolved = resolveForDownload(workingTask.toMinimalTrack(), workingTask.quality)
            if (resolved == null || resolved.url.isBlank()) {
                if (generation != networkLosses.get() || !hasNetworkConnection()) {
                    requeueInterrupted(taskId, File(downloadTmpDir, "$taskId.part"))
                } else markTaskFailed(taskId, "音源解析失败，请稍后重试")
                return
            }
            if (!resolved.downloadable) {
                markTaskFailed(taskId, "该音源未开放下载许可，已拦截下载")
                return
            }
            workingTask = workingTask.copy(
                resolvedUrl = resolved.url,
                format = resolved.format.ifBlank { workingTask.format }.uppercase(Locale.ROOT),
                totalBytes = if (resolved.size > 0L) resolved.size else workingTask.totalBytes,
                sourceName = resolved.sourceName.ifBlank { workingTask.sourceName },
            )
            updateSingleTask(taskId, persist = true) { workingTask }
        }

        // Pre-download storage space check (rest of the file, its saved copy and a 50 MB buffer).
        val spaceError = checkAvailableSpace(workingTask.totalBytes - existingBytes, workingTask.totalBytes)
        if (spaceError != null) {
            markTaskFailed(taskId, spaceError)
            return
        }

        var receiving = true
        var connection: HttpURLConnection? = null
        try {
            if (received) {
                receiving = false
                publish(workingTask, partFile, existingBytes)
                return
            }
            val url = URL(workingTask.resolvedUrl)
            connection = (url.openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 15_000
                readTimeout = 25_000
                instanceFollowRedirects = true
                setRequestProperty("User-Agent", "CloudyMusic-Android/1.0")
                if (existingBytes > 0L) {
                    setRequestProperty("Range", "bytes=$existingBytes-")
                    // Another version of the file is then sent from the start instead of being appended.
                    if (workingTask.partValidator.isNotEmpty()) setRequestProperty("If-Range", workingTask.partValidator)
                }
            }
            activeConnections[taskId] = connection
            currentCoroutineContext().ensureActive()
            connection.connect()

            val responseCode = connection.responseCode
            val validator = resumeValidator(connection.getHeaderField("ETag"), connection.getHeaderField("Last-Modified"))
            val appendMode: Boolean
            val resumable: Boolean
            val totalBytes: Long

            when (responseCode) {
                HttpURLConnection.HTTP_PARTIAL -> {
                    appendMode = true
                    resumable = true
                    totalBytes = validResumeTotal(
                        connection.getHeaderField("Content-Range"),
                        existingBytes,
                        connection.contentLengthLong,
                    ) ?: run {
                        markTaskFailed(taskId, "断点响应范围不匹配，已保留原下载片段")
                        return
                    }
                    if (!workingTask.continuesSameFile(totalBytes, validator)) {
                        connection.disconnect()
                        restartFromZero(taskId, partFile)
                        return
                    }
                }
                HttpURLConnection.HTTP_OK -> {
                    if (existingBytes > 0L) {
                        // Server ignored Range header; explicitly downgrade to full restart.
                        existingBytes = 0L
                        resumable = false
                    } else {
                        resumable = connection.getHeaderField("Accept-Ranges")
                            ?.equals("bytes", ignoreCase = true) != false
                    }
                    appendMode = false
                    totalBytes = connection.contentLengthLong.takeIf { it > 0L } ?: workingTask.totalBytes
                }
                416 -> {
                    // Requested Range Not Satisfiable — restart cleanly from byte 0.
                    connection.disconnect()
                    restartFromZero(taskId, partFile)
                    return
                }
                else -> {
                    markTaskFailed(taskId, "服务器返回异常状态码（HTTP $responseCode）")
                    return
                }
            }

            // Re-check disk space now that Content-Length is known.
            val confirmedSpaceError = checkAvailableSpace(totalBytes - existingBytes, totalBytes)
            if (confirmedSpaceError != null) {
                markTaskFailed(taskId, confirmedSpaceError)
                return
            }

            // Saved now: a later resume compares the remote file with these two values.
            updateSingleTask(taskId, persist = true) {
                it.copy(
                    downloadedBytes = existingBytes,
                    totalBytes = totalBytes,
                    progress = computeProgress(existingBytes, totalBytes),
                    resumable = resumable,
                    partTotalBytes = if (appendMode) totalBytes else connection.contentLengthLong.coerceAtLeast(0L),
                    partValidator = validator,
                )
            }

            var downloaded = existingBytes
            var lastEmitTime = System.currentTimeMillis()
            var lastEmitBytes = downloaded
            val buffer = ByteArray(16 * 1024)

            connection.inputStream.use { input ->
                FileOutputStream(partFile, appendMode).use { output ->
                    activePartStreams[taskId] = output
                    try {
                        while (true) {
                            currentCoroutineContext().ensureActive()
                            if (_settings.value.wifiOnly && !isOnWifi() && !mobileDataAllowedOnce) {
                                updateSingleTask(taskId, persist = true) {
                                    it.copy(
                                        status = DownloadStatus.QUEUED,
                                        resolvedUrl = "",
                                        downloadedBytes = downloaded,
                                        totalBytes = totalBytes,
                                        progress = computeProgress(downloaded, totalBytes),
                                        speedBytesPerSec = 0L,
                                        updatedAt = System.currentTimeMillis(),
                                    )
                                }
                                refreshMobileDataPromptLocked()
                                return
                            }
                            val read = input.read(buffer)
                            if (read == -1) break
                            output.write(buffer, 0, read)
                            downloaded += read

                            val now = System.currentTimeMillis()
                            val elapsed = now - lastEmitTime
                            if (elapsed >= 350L) {
                                val speed = ((downloaded - lastEmitBytes) * 1000L / elapsed.coerceAtLeast(1L)).coerceAtLeast(0L)
                                lastEmitTime = now
                                lastEmitBytes = downloaded
                                updateSingleTask(taskId, persist = false) {
                                    it.copy(
                                        downloadedBytes = downloaded,
                                        totalBytes = totalBytes.coerceAtLeast(downloaded),
                                        progress = computeProgress(downloaded, totalBytes),
                                        speedBytesPerSec = speed,
                                        updatedAt = now,
                                    )
                                }
                            }
                        }
                        output.flush()
                    } finally {
                        activePartStreams.remove(taskId, output)
                    }
                }
            }

            currentCoroutineContext().ensureActive()

            // [AUD-05] Truncation / premature EOF check: if server reported totalBytes > 0,
            // refuse to mark COMPLETED unless the received .part length matches exactly.
            val actualPartBytes = partFile.length()
            if (totalBytes <= 0L && (generation != networkLosses.get() || !hasNetworkConnection())) {
                requeueInterrupted(taskId, partFile)
                return
            }
            if (totalBytes > 0L && actualPartBytes != totalBytes) {
                if (actualPartBytes < totalBytes && (generation != networkLosses.get() || !hasNetworkConnection())) {
                    requeueInterrupted(taskId, partFile)
                    return
                }
                if (actualPartBytes > totalBytes) {
                    partFile.delete()
                }
                markTaskFailed(
                    taskId,
                    "下载未完整结束（已接收 ${formatByteSize(actualPartBytes)} / 预期 ${formatByteSize(totalBytes)}），请重试",
                )
                return
            }

            receiving = false
            publish(workingTask, partFile, downloaded)
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            currentCoroutineContext().ensureActive()
            if (receiving && e is IOException && (generation != networkLosses.get() || !hasNetworkConnection())) {
                requeueInterrupted(taskId, partFile)
            } else {
                val reason = when {
                    receiving -> "网络传输中断，请重试"
                    _settings.value.downloadTreeUri.isNotBlank() -> "所选下载目录不可写，请重新授权或更换目录后重试"
                    else -> "文件保存失败，请检查可用存储和目录权限"
                }
                markTaskFailed(taskId, reason)
            }
        } finally {
            activeConnections.remove(taskId)
            runCatching { connection?.disconnect() }
        }
    }

    private suspend fun restartFromZero(taskId: String, partFile: File) {
        if (partFile.length() == 0L || !partFile.delete()) {
            markTaskFailed(taskId, "服务器拒绝断点续传，请重新下载")
            return
        }
        updateSingleTask(taskId, persist = true) {
            it.copy(
                downloadedBytes = 0L,
                progress = 0f,
                resumable = false,
                status = DownloadStatus.QUEUED,
                partTotalBytes = 0L,
                partValidator = "",
                updatedAt = System.currentTimeMillis(),
            )
        }
    }

    /** Validates the received file, saves it to the chosen place and registers it in the library. */
    private suspend fun publish(workingTask: DownloadTask, partFile: File, downloaded: Long) {
        val taskId = workingTask.id
        // D04: Audio header magic-byte validation (local + Go core).
        val validation = validateDownloadedFile(partFile)
        if (!validation.valid) {
            partFile.delete()
            markTaskFailed(taskId, validation.reason.ifBlank { "音频完整性校验失败，已拦截保存" })
            return
        }

        val detectedExt = DownloadFileNameHelper.normalizeExtension(
            validation.format.ifBlank { workingTask.format }.ifBlank { "mp3" },
        )
        val safeFileName = resolveSafeFileName(
            title = workingTask.title,
            artist = workingTask.artist,
            album = workingTask.album,
            ext = detectedExt,
        )

        // Fetch lyrics & cache cover locally so offline playback has lyrics and artwork.
        val lyricsText = repository.fetchDeclarativeLyrics(workingTask.toMinimalTrack()).orEmpty()

        val wanted = currentCoroutineContext().job
        val cachedCoverUri = cacheCoverForOffline(workingTask.id, workingTask.coverUri) { wanted.isActive }

        // For other players, and for this one after a reinstall. Without it the song is still complete.
        if (detectedExt == "mp3" || detectedExt == "flac") {
            CloudyCore.writeTrackTags(
                partFile.path, detectedExt, workingTask.title, workingTask.artist, workingTask.album, lyricsText,
                coverPath = cachedCoverUri.takeIf { it.startsWith("file:") }?.let { Uri.parse(it).path }.orEmpty(),
            )
        }

        // Copying a large file takes seconds, so nothing is locked meanwhile. Whether the download is
        // still wanted is decided once more below, together with its library entry and final state.
        wanted.ensureActive()
        withContext(NonCancellable) {
            val saved = persistValidatedFile(
                taskId = workingTask.id,
                partFile = partFile,
                desiredFileName = safeFileName,
                extension = detectedExt,
                title = workingTask.title,
                artist = workingTask.artist,
                album = workingTask.album,
                lyricsText = lyricsText,
            )
            val finalFormat = validation.format.ifBlank { detectedExt.uppercase(Locale.ROOT) }
            val finalSize = saved.fileSizeBytes.coerceAtLeast(downloaded)
            val now = System.currentTimeMillis()
            val namespacedSourceKey = buildString {
                append("dl:")
                append(workingTask.sourceId.ifBlank { "remote" })
                append(':')
                append(workingTask.sourceKey.ifBlank { workingTask.trackIdentityKey })
            }

            // Register newly downloaded local track into SQLite library.
            // Clear rawSourceJson so offline playback always resolves the local file directly.
            val localTrack = TrackItem(
                identityKey = "local:dl:${workingTask.id}",
                title = workingTask.title,
                artist = workingTask.artist,
                album = workingTask.album,
                durationMs = workingTask.durationMs,
                uri = saved.uri,
                coverUri = cachedCoverUri.ifBlank { workingTask.coverUri },
                sourceId = "local",
                sourceKey = namespacedSourceKey,
                originSource = workingTask.sourceId,
                originKey = workingTask.sourceKey,
                format = finalFormat,
                lyricsText = lyricsText,
                rawSourceJson = "",
                addedAt = now,
            )
            val finish: (DownloadTask) -> DownloadTask = {
                it.copy(
                    status = DownloadStatus.COMPLETED,
                    coverUri = cachedCoverUri.ifBlank { it.coverUri },
                    format = finalFormat,
                    downloadedBytes = finalSize,
                    totalBytes = finalSize,
                    progress = 1f,
                    speedBytesPerSec = 0L,
                    errorMessage = "",
                    targetUri = saved.uri,
                    targetDisplayPath = saved.displayPath,
                    localFileName = saved.fileName,
                    lyricsSaved = saved.lyricsSaved,
                    lyricsUri = saved.lyricsUri,
                    completedAt = now,
                    updatedAt = now,
                )
            }
            try {
                stateMutex.withLock {
                    wanted.ensureActive()
                    repository.db.upsertTracks(listOf(localTrack))
                    updateTasksLocked(_tasks.value.map { if (it.id == taskId) finish(it) else it }, persist = true)
                }
            } catch (e: Exception) {
                deleteDownloadedTarget(workingTask.copy(targetUri = saved.uri, localFileName = saved.fileName, lyricsSaved = saved.lyricsSaved, lyricsUri = saved.lyricsUri))
                deletePrivateSidecars(taskId)
                throw e
            }
            partFile.delete()
        }
        libraryChangeCoalescer.trigger()
    }

    private suspend fun validateDownloadedFile(partFile: File): LocalHeaderValidation {
        val fileLen = partFile.length()
        val header = ByteArray(minOf(64L, fileLen).toInt().coerceAtLeast(0))
        if (header.isNotEmpty()) {
            FileInputStream(partFile).use { fis ->
                var offset = 0
                while (offset < header.size) {
                    val n = fis.read(header, offset, header.size - offset)
                    if (n <= 0) break
                    offset += n
                }
            }
        }
        val localResult = AudioHeaderValidator.validateBytes(header, fileLen)
        if (!localResult.valid) return localResult

        // Cross-check with Go shared core when available.
        val b64 = java.util.Base64.getEncoder().encodeToString(header.copyOf(minOf(32, header.size)))
        val coreRes = CloudyCore.validateAudioHeader(b64)
        if (coreRes.ok && coreRes.data != null) {
            val data = coreRes.data!!
            if (!data.valid) {
                return LocalHeaderValidation(
                    valid = false,
                    format = "",
                    reason = data.reason.ifBlank { "核心音频头校验未通过" },
                )
            }
            return LocalHeaderValidation(
                valid = true,
                format = data.format.ifBlank { localResult.format }.uppercase(Locale.ROOT),
                reason = "",
            )
        }
        return localResult
    }

    private suspend fun resolveSafeFileName(
        title: String,
        artist: String,
        album: String,
        ext: String,
    ): String {
        val coreRes = runCatching {
            CloudyCore.safeDownloadFilename(title, artist, album, ext)
        }.getOrNull()
        val coreName = if (coreRes != null && coreRes.ok) coreRes.data.orEmpty().trim() else ""
        return coreName.ifBlank {
            DownloadFileNameHelper.sanitizeFileName(title, artist, ext)
        }
    }

    private data class SavedFileResult(
        val uri: String,
        val fileName: String,
        val displayPath: String,
        val fileSizeBytes: Long,
        val lyricsSaved: Boolean,
        val lyricsUri: String = "",
    )

    private fun persistValidatedFile(
        taskId: String,
        partFile: File,
        desiredFileName: String,
        extension: String,
        title: String,
        artist: String,
        album: String,
        lyricsText: String,
    ): SavedFileResult {
        val mimeType = DownloadFileNameHelper.mimeTypeForExtension(extension)
        val treeUriStr = _settings.value.downloadTreeUri
        if (treeUriStr.isNotBlank()) {
            return requireSelectedDirectory {
                saveToSafTree(
                    treeUri = Uri.parse(treeUriStr),
                    partFile = partFile,
                    desiredFileName = desiredFileName,
                    mimeType = mimeType,
                    lyricsText = lyricsText,
                )
            }
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val mediaStoreSaved = runCatching {
                saveToMediaStoreQ(
                    taskId = taskId,
                    partFile = partFile,
                    desiredFileName = desiredFileName,
                    mimeType = mimeType,
                    title = title,
                    artist = artist,
                    album = album,
                    lyricsText = lyricsText,
                )
            }.getOrNull()
            if (mediaStoreSaved != null) return mediaStoreSaved
        }

        return saveToAppMusicDirectory(
            partFile = partFile,
            desiredFileName = desiredFileName,
            lyricsText = lyricsText,
        )
    }

    private fun saveToSafTree(
        treeUri: Uri,
        partFile: File,
        desiredFileName: String,
        mimeType: String,
        lyricsText: String,
    ): SavedFileResult? {
        val resolver = appContext.contentResolver
        val treeDocId = DocumentsContract.getTreeDocumentId(treeUri)
        val parentDocUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, treeDocId)
        val existingNames = listSafChildNames(treeUri, treeDocId)
        val finalName = DownloadFileNameHelper.resolveConflictName(desiredFileName, existingNames)

        val createdUri = DocumentsContract.createDocument(resolver, parentDocUri, mimeType, finalName)
            ?: return null
        val savedName = displayName(createdUri) ?: finalName
        try {
            resolver.openOutputStream(createdUri, "w")?.use { out ->
                FileInputStream(partFile).use { input ->
                    input.copyTo(out, 16 * 1024)
                }
                out.flush()
            } ?: throw IOException("无法打开所选文档")
        } catch (t: Throwable) {
            runCatching { DocumentsContract.deleteDocument(resolver, createdUri) }
            throw t
        }

        var lyricsUri = ""
        val lrcName = replaceExtension(savedName, "lrc")
        if (lyricsText.isNotBlank() && existingNames.none { it.equals(lrcName, ignoreCase = true) }) {
            val sidecar = runCatching {
                createSidecar(parentDocUri, lrcName)
            }.getOrNull()
            if (sidecar != null) {
                runCatching {
                    requireNotNull(resolver.openOutputStream(sidecar, "w")).use { out ->
                        out.write(lyricsText.toByteArray(Charsets.UTF_8))
                    }
                    lyricsUri = sidecar.toString()
                }.onFailure { runCatching { DocumentsContract.deleteDocument(resolver, sidecar) } }
            }
        }

        return SavedFileResult(
            uri = createdUri.toString(),
            fileName = savedName,
            displayPath = "${_settings.value.downloadDirLabel}/$savedName",
            fileSizeBytes = partFile.length(),
            lyricsSaved = lyricsUri.isNotBlank(),
            lyricsUri = lyricsUri,
        )
    }

    /** A type the system knows makes it append its own extension, `text/plain` gives `.lrc.txt`. */
    private fun createSidecar(parentDocUri: Uri, name: String): Uri? {
        val resolver = appContext.contentResolver
        val created = DocumentsContract.createDocument(resolver, parentDocUri, "application/octet-stream", name) ?: return null
        if (DownloadFileNameHelper.keepsExtension(name, displayName(created))) return created
        return runCatching { DocumentsContract.renameDocument(resolver, created, name) }.getOrNull() ?: created
    }

    private fun displayName(document: Uri): String? = runCatching {
        appContext.contentResolver
            .query(document, arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME), null, null, null)
            ?.use { if (it.moveToFirst()) it.getString(0) else null }
    }.getOrNull()?.takeIf { it.isNotBlank() }

    private fun listSafChildNames(treeUri: Uri, parentDocId: String): Set<String> {
        val names = HashSet<String>()
        val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
        runCatching {
            appContext.contentResolver.query(
                childrenUri,
                arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME),
                null,
                null,
                null,
            )?.use { cursor ->
                while (cursor.moveToNext()) {
                    cursor.getString(0)?.takeIf { it.isNotBlank() }?.let { names.add(it) }
                }
            }
        }
        return names
    }

    private fun saveToMediaStoreQ(
        taskId: String,
        partFile: File,
        desiredFileName: String,
        mimeType: String,
        title: String,
        artist: String,
        album: String,
        lyricsText: String,
    ): SavedFileResult? {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return null
        val resolver = appContext.contentResolver
        val relPath = "${Environment.DIRECTORY_MUSIC}/Cloudy/"
        val existingNames = listMediaStoreCloudyNames(relPath)
        val finalName = DownloadFileNameHelper.resolveConflictName(desiredFileName, existingNames)

        val values = ContentValues().apply {
            put(MediaStore.Audio.Media.DISPLAY_NAME, finalName)
            put(MediaStore.Audio.Media.MIME_TYPE, mimeType)
            put(MediaStore.Audio.Media.TITLE, title)
            put(MediaStore.Audio.Media.ARTIST, artist)
            if (album.isNotBlank()) put(MediaStore.Audio.Media.ALBUM, album)
            put(MediaStore.Audio.Media.RELATIVE_PATH, relPath)
            put(MediaStore.Audio.Media.IS_MUSIC, 1)
            put(MediaStore.Audio.Media.IS_PENDING, 1)
        }

        val itemUri = resolver.insert(MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, values) ?: return null
        try {
            resolver.openOutputStream(itemUri, "w")?.use { out ->
                FileInputStream(partFile).use { input ->
                    input.copyTo(out, 16 * 1024)
                }
                out.flush()
            } ?: run {
                resolver.delete(itemUri, null, null)
                return null
            }
            val done = ContentValues().apply {
                put(MediaStore.Audio.Media.IS_PENDING, 0)
            }
            check(resolver.update(itemUri, done, null, null) > 0) { "媒体库未发布下载文件" }
        } catch (t: Throwable) {
            runCatching { resolver.delete(itemUri, null, null) }
            throw t
        }

        var lyricsSaved = false
        if (lyricsText.isNotBlank()) {
            runCatching {
                val lrcBackup = File(downloadedLyricsDir, "$taskId.lrc")
                lrcBackup.writeText(lyricsText, Charsets.UTF_8)
                lyricsSaved = true
            }
        }

        return SavedFileResult(
            uri = itemUri.toString(),
            fileName = finalName,
            displayPath = "Music/Cloudy/$finalName",
            fileSizeBytes = partFile.length(),
            lyricsSaved = lyricsSaved,
        )
    }

    private fun cacheCoverForOffline(taskId: String, coverUri: String, isWanted: () -> Boolean): String {
        val trimmed = coverUri.trim()
        if (!trimmed.startsWith("http://", ignoreCase = true) && !trimmed.startsWith("https://", ignoreCase = true)) {
            return trimmed
        }
        return runCatching {
            val conn = (URL(trimmed).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 10_000
                readTimeout = 12_000
                instanceFollowRedirects = true
                setRequestProperty("User-Agent", "CloudyMusic-Android/1.0")
            }
            // Pause and cancel close it like the download itself.
            activeConnections[taskId] = conn
            var tmpFile: File? = null
            try {
                if (!isWanted()) return@runCatching trimmed
                conn.connect()
                if (conn.responseCode !in 200..299) return@runCatching trimmed
                val contentType = conn.contentType.orEmpty().lowercase(Locale.ROOT)
                val ext = when {
                    contentType.contains("png") -> "png"
                    contentType.contains("webp") -> "webp"
                    else -> "jpg"
                }
                val outFile = File(downloadedCoversDir, "$taskId.$ext")
                tmpFile = File(downloadedCoversDir, "$taskId.$ext.tmp")
                var total = 0L
                val maxCoverBytes = 5L * 1024L * 1024L
                conn.inputStream.use { input ->
                    FileOutputStream(tmpFile).use { output ->
                        val buf = ByteArray(8 * 1024)
                        while (true) {
                            val n = input.read(buf)
                            if (n == -1) break
                            total += n
                            if (total > maxCoverBytes) return@runCatching trimmed
                            output.write(buf, 0, n)
                        }
                        output.flush()
                    }
                }
                if (total == 0L) return@runCatching trimmed
                // Some CDNs return WebP even when the URL and Content-Type say JPEG.
                val jpeg = File(downloadedCoversDir, "$taskId.jpg")
                if (convertWebpForTags(tmpFile, jpeg)) return@runCatching Uri.fromFile(jpeg).toString()
                if (!tmpFile.renameTo(outFile)) tmpFile.copyTo(outFile, overwrite = true)
                Uri.fromFile(outFile).toString()
            } finally {
                tmpFile?.delete()
                activeConnections.remove(taskId, conn)
                runCatching { conn.disconnect() }
            }
        }.getOrDefault(trimmed)
    }

    /** Pictures of downloads that neither a song nor a task knows any more. */
    private fun deleteOrphanCovers() {
        val files = downloadedCoversDir.listFiles().orEmpty()
        if (files.isEmpty()) return
        val used = repository.db.coverUris().mapNotNullTo(hashSetOf()) { it.substringAfterLast('/', "").ifEmpty { null } }
        orphanCovers(files.map { it.name }, used, _tasks.value.mapTo(hashSetOf()) { it.id })
            .forEach { File(downloadedCoversDir, it).delete() }
    }

    private fun deletePrivateSidecars(taskId: String) {
        runCatching {
            File(downloadedLyricsDir, "$taskId.lrc").takeIf { it.exists() }?.delete()
        }
        runCatching {
            downloadedCoversDir.listFiles { _, name -> name.startsWith("$taskId.") }
                ?.forEach { it.delete() }
        }
    }

    private fun listMediaStoreCloudyNames(relativePath: String): Set<String> {
        val names = HashSet<String>()
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return names
        runCatching {
            appContext.contentResolver.query(
                MediaStore.Audio.Media.EXTERNAL_CONTENT_URI,
                arrayOf(MediaStore.Audio.Media.DISPLAY_NAME),
                "${MediaStore.Audio.Media.RELATIVE_PATH} = ? OR ${MediaStore.Audio.Media.RELATIVE_PATH} = ?",
                arrayOf(relativePath, relativePath.trimEnd('/')),
                null,
            )?.use { c ->
                while (c.moveToNext()) {
                    c.getString(0)?.takeIf { it.isNotBlank() }?.let { names.add(it) }
                }
            }
        }
        return names
    }

    private fun saveToAppMusicDirectory(
        partFile: File,
        desiredFileName: String,
        lyricsText: String,
    ): SavedFileResult {
        val baseDir = appContext.getExternalFilesDir(Environment.DIRECTORY_MUSIC)
            ?: File(appContext.filesDir, "CloudyMusic")
        val targetDir = File(baseDir, "Cloudy").apply { mkdirs() }
        val finalFile = reserveNewDownload(targetDir, desiredFileName)
        val finalName = finalFile.name
        try {
            FileInputStream(partFile).use { input ->
                FileOutputStream(finalFile).use { out -> input.copyTo(out, 16 * 1024) }
            }
        } catch (e: Exception) {
            finalFile.delete()
            throw e
        }

        var lyricsSaved = false
        if (lyricsText.isNotBlank()) {
            runCatching {
                val lrcFile = File(targetDir, replaceExtension(finalName, "lrc"))
                if (lrcFile.createNewFile()) {
                    lrcFile.writeText(lyricsText, Charsets.UTF_8)
                    lyricsSaved = true
                }
            }
        }

        return SavedFileResult(
            uri = Uri.fromFile(finalFile).toString(),
            fileName = finalName,
            displayPath = finalFile.absolutePath,
            fileSizeBytes = finalFile.length(),
            lyricsSaved = lyricsSaved,
        )
    }

    private fun checkAvailableSpace(remainingBytes: Long, totalBytes: Long): String? {
        val checkDir = downloadTmpDir.takeIf { it.exists() } ?: appContext.cacheDir
        val cacheFree = runCatching { StatFs(checkDir.absolutePath).availableBytes }.getOrDefault(Long.MAX_VALUE)
        val (required, available) = spaceShortage(
            remainingBytes, totalBytes, SPACE_BUFFER_BYTES, cacheFree, separateTargetFree(),
        ) ?: return null
        return "存储空间不足（需至少 ${formatByteSize(required)}，当前可用 ${formatByteSize(available)}）"
    }

    /** Free space where the file is saved, or null when that is the storage the part is on. */
    private fun separateTargetFree(): Long? {
        val tree = _settings.value.downloadTreeUri
        val volume = if (tree.isBlank()) "primary" else runCatching {
            DocumentsContract.getTreeDocumentId(Uri.parse(tree)).substringBefore(':')
        }.getOrDefault("")
        val root = if (volume == "primary") {
            if (Environment.isExternalStorageEmulated()) return null
            Environment.getExternalStorageDirectory()
        } else {
            File("/storage", volume)
        }
        // A folder of another app reports nothing. It must not block the download.
        return runCatching { StatFs(root.absolutePath).availableBytes }.getOrDefault(Long.MAX_VALUE)
    }

    private fun isTargetAccessible(task: DownloadTask): Boolean {
        if (task.fileRemoved || task.targetUri.isBlank()) return false
        return runCatching {
            val uri = Uri.parse(task.targetUri)
            when (uri.scheme?.lowercase(Locale.ROOT)) {
                "file" -> File(uri.path.orEmpty()).exists()
                "content" -> appContext.contentResolver.openAssetFileDescriptor(uri, "r")?.use { true } ?: false
                else -> File(task.targetUri).exists()
            }
        }.getOrDefault(false)
    }

    /**
     * Deletes the downloaded audio file (and sibling `.lrc` when applicable).
     * Returns `null` on success (or if the file is already gone), or a user-facing error message on failure.
     */
    private fun deleteDownloadedTarget(task: DownloadTask): String? {
        val rawUri = task.targetUri
        if (rawUri.isBlank()) return "下载文件位置缺失，请核对后仅删记录"
        val uri = Uri.parse(rawUri)
        return when (uri.scheme?.lowercase(Locale.ROOT)) {
            "file" -> {
                val f = File(uri.path.orEmpty())
                val hadFile = f.isFile
                val deleted = deleteLocalFile(f)
                val lrc = File(f.parentFile, replaceExtension(f.name, "lrc"))
                if (deleted && hadFile && task.lyricsSaved && task.localFileName == f.name) deleteLocalFile(lrc)
                if (deleted) null else "未能删除本地音频文件，请检查存储权限"
            }
            "content" -> {
                val isMediaStore = uri.authority.equals("media", ignoreCase = true)
                if (!isMediaStore) {
                    if (!singleDocument(uri)) return "文件位置不是单个文档，已保留下载记录"
                    // A SAF child directory has exactly the same URI shape as a regular document.
                    val type = runCatching { appContext.contentResolver.getType(uri) }.getOrNull()
                    if (type?.startsWith("audio/", ignoreCase = true) != true) {
                        if (type == null && isTargetGone(uri)) return null
                        return "无法确认是音频文件，已保留下载记录"
                    }
                    val lyrics = if (task.lyricsSaved) verifiedLyrics(task, uri) else null
                    val deletedDoc = runCatching {
                        DocumentsContract.deleteDocument(appContext.contentResolver, uri)
                    }.getOrDefault(false)
                    // Providers report a file the user already removed as a failure.
                    if (deletedDoc || isTargetGone(uri)) {
                        if (deletedDoc && lyrics != null) runCatching {
                            DocumentsContract.deleteDocument(appContext.contentResolver, lyrics)
                        }
                        null
                    } else {
                        "未能删除所选目录中的音频文件，请检查目录权限"
                    }
                } else {
                    try {
                        // A collection URI with a null selection would target
                        // the entire collection. Only accept a single audio item.
                        val parts = uri.pathSegments
                        if (parts.size != 4 || parts[1] != "audio" || parts[2] != "media" ||
                            parts[3].any { it !in '0'..'9' } || parts[3].toLongOrNull() == null
                        ) {
                            return "文件位置不是单首音频，已保留下载记录"
                        }
                        val type = appContext.contentResolver.getType(uri)
                        if (type?.startsWith("audio/", ignoreCase = true) != true && type != "vnd.android.cursor.item/audio") {
                            if (type == null && isTargetGone(uri)) return null
                            return "无法确认媒体库中的音频文件，已保留下载记录"
                        }
                        val rows = appContext.contentResolver.delete(uri, null, null)
                        if (rows > 0 || isTargetGone(uri)) {
                            null
                        } else {
                            "系统媒体库拒绝删除该文件，请手动清理"
                        }
                    } catch (_: SecurityException) {
                        "系统受限，未能删除媒体库中的音频文件，请手动清理"
                    } catch (_: Exception) {
                        "删除本地音频文件失败"
                    }
                }
            }
            else -> {
                val f = File(rawUri)
                if (deleteLocalFile(f)) null else "未能删除本地音频文件"
            }
        }
    }

    private fun singleDocument(uri: Uri): Boolean {
        val parts = uri.pathSegments
        if (uri.scheme != "content" || uri.authority.isNullOrBlank() || parts.lastOrNull().isNullOrBlank()) return false
        return parts.size == 2 && parts[0] == "document" ||
            parts.size == 4 && parts[0] == "tree" && parts[2] == "document" && parts[1] != parts[3]
    }

    /** We only create sidecars directly in the selected tree. Opaque document IDs do not prove parentage. */
    private fun verifiedLyrics(task: DownloadTask, audio: Uri): Uri? = runCatching {
        val lyrics = Uri.parse(task.lyricsUri)
        if (!singleDocument(lyrics) || lyrics.authority != audio.authority ||
            !DocumentsContract.isTreeUri(audio) || !DocumentsContract.isTreeUri(lyrics) ||
            task.localFileName.isBlank()
        ) return null
        val tree = DocumentsContract.getTreeDocumentId(audio)
        if (tree != DocumentsContract.getTreeDocumentId(lyrics)) return null
        val audioId = DocumentsContract.getDocumentId(audio)
        val lyricsId = DocumentsContract.getDocumentId(lyrics)
        if (audioId == lyricsId) return null
        val expected = replaceExtension(task.localFileName, "lrc")
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(audio, tree)
        val columns = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID, DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE,
        )
        appContext.contentResolver.query(children, columns, null, null, null)?.use { rows ->
            if (rows.extras.getBoolean(DocumentsContract.EXTRA_LOADING) ||
                !rows.extras.getString(DocumentsContract.EXTRA_ERROR).isNullOrBlank()
            ) return null
            var foundAudio = false
            var foundLyrics = false
            while (rows.moveToNext()) {
                when (rows.getString(0)) {
                    audioId -> foundAudio = rows.getString(1) == task.localFileName
                    lyricsId -> foundLyrics = rows.getString(1) == expected &&
                        rows.getString(2) in setOf("application/octet-stream", "text/plain", "text/lrc", "application/x-lrc")
                }
            }
            lyrics.takeIf { foundAudio && foundLyrics }
        }
    }.getOrNull()

    private fun deleteLocalFile(file: File): Boolean = file.isAbsolute && runCatching {
        val path = file.toPath()
        val noLinks = java.nio.file.LinkOption.NOFOLLOW_LINKS
        java.nio.file.Files.notExists(path, noLinks) ||
            (java.nio.file.Files.isRegularFile(path, noLinks) && file.delete())
    }.getOrDefault(false)

    /** A missing provider can itself throw FileNotFoundException. Require an empty, complete query too. */
    private fun isTargetGone(uri: Uri): Boolean {
        val resolver = appContext.contentResolver
        try {
            resolver.openAssetFileDescriptor(uri, "r")?.close()
            return false
        } catch (_: java.io.FileNotFoundException) {
            // Check with the provider below before removing any library or download record.
        } catch (_: Exception) {
            return false
        }
        return runCatching {
            resolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
                !it.extras.getBoolean(DocumentsContract.EXTRA_LOADING) &&
                    it.extras.getString(DocumentsContract.EXTRA_ERROR).isNullOrBlank() && it.count == 0
            } == true
        }.getOrDefault(false)
    }

    private fun deletePartFile(taskId: String) {
        runCatching {
            val part = File(downloadTmpDir, "$taskId.part")
            if (part.exists()) part.delete()
        }
    }

    // --- State & Persistence Helpers ---

    private suspend fun markTaskFailed(taskId: String, reason: String) {
        updateSingleTask(taskId, persist = true) {
            if (it.status != DownloadStatus.DOWNLOADING) return@updateSingleTask it
            it.copy(
                status = DownloadStatus.FAILED,
                speedBytesPerSec = 0L,
                errorMessage = reason,
                updatedAt = System.currentTimeMillis(),
            )
        }
    }

    private suspend fun updateSingleTask(
        taskId: String,
        persist: Boolean,
        refreshKeys: Boolean = persist,
        transform: (DownloadTask) -> DownloadTask,
    ) {
        stateMutex.withLock {
            // A paused or cancelled download no longer writes its state.
            currentCoroutineContext().ensureActive()
            val updated = _tasks.value.map { task ->
                if (task.id == taskId) transform(task) else task
            }
            updateTasksLocked(updated, persist = persist, refreshKeys = refreshKeys)
        }
    }

    private fun updateTasksLocked(
        updated: List<DownloadTask>,
        persist: Boolean,
        refreshKeys: Boolean = persist,
    ) {
        _tasks.value = updated
        if (refreshKeys) {
            refreshDownloadedKeys(updated)
        }
        if (persist) {
            persistTasks(updated)
        }
    }

    private fun refreshDownloadedKeys(list: List<DownloadTask>) {
        val previous = _downloadedTrackKeys.value
        val next = downloadedKeys(list, missingIds)
        if (next == previous) return
        // Covers completion, re-downloads and files returning after a storage outage.
        for (key in next) if (key !in previous) onFileDownloaded(key)
        _downloadedTrackKeys.value = next
    }

    private suspend fun refreshMobileDataPromptLocked() {
        val queuedCount = stateMutex.withLock {
            _tasks.value.count { it.status == DownloadStatus.QUEUED }
        }
        val shouldPrompt = queuedCount > 0 &&
            _settings.value.wifiOnly &&
            !isOnWifi() &&
            hasNetworkConnection() &&
            !mobileDataAllowedOnce
        _mobileDataPrompt.value = MobileDataPromptState(
            visible = shouldPrompt,
            pendingTaskCount = if (shouldPrompt) queuedCount else 0,
        )
    }

    private fun loadSettings(): DownloadSettings {
        val wifiOnly = repository.db.getState(KEY_WIFI_ONLY, "true") != "false"
        val quality = DownloadQuality.fromStorage(
            repository.db.getState(KEY_DOWNLOAD_QUALITY, DownloadQuality.LOSSLESS_FIRST.name),
        )
        val treeUri = repository.db.getState(KEY_DOWNLOAD_TREE_URI, "")
        val dirLabel = repository.db.getState(KEY_DOWNLOAD_DIR_LABEL, DEFAULT_DIR_LABEL)
            .ifBlank { DEFAULT_DIR_LABEL }
        return DownloadSettings(
            wifiOnly = wifiOnly,
            quality = quality,
            downloadTreeUri = treeUri,
            downloadDirLabel = dirLabel,
        )
    }

    private fun loadAndRestoreTasks(): DownloadStateCodec.Snapshot? {
        val fileRaw = runCatching {
            if (persistenceFile.exists()) persistenceFile.readText(Charsets.UTF_8) else ""
        }.getOrDefault("")
        val primary = DownloadStateCodec.decodeSnapshot(fileRaw)
        val snapshot = if (primary?.complete == true) primary else {
            val backup = DownloadStateCodec.decodeSnapshot(repository.db.getState(KEY_TASKS_JSON, ""))
            backup?.takeIf { it.complete } ?: primary ?: backup ?: return null
        }
        val restored = DownloadStateCodec.restoreTasksAfterRestart(snapshot.tasks).map { task ->
            if (!task.fileRemoved && !removalMarker(task.id).exists()) task else task.copy(
                status = DownloadStatus.COMPLETED,
                fileRemoved = true,
                errorMessage = task.errorMessage.ifBlank { "删除曾中断，请核对文件。重试仅清理曲库记录" },
            )
        }
        if (snapshot.complete && restored != snapshot.tasks) {
            persistTasks(restored)
        }
        return snapshot.copy(tasks = restored)
    }

    private fun persistTasks(list: List<DownloadTask>): Boolean {
        val encoded = DownloadStateCodec.encodeTasks(list)
        val fileSaved = runCatching {
            val tmp = File(appContext.filesDir, "$PERSISTENCE_FILE_NAME.tmp")
            tmp.writeText(encoded, Charsets.UTF_8)
            if (!tmp.renameTo(persistenceFile)) {
                persistenceFile.writeText(encoded, Charsets.UTF_8)
                tmp.delete()
            }
        }.isSuccess
        val dbSaved = runCatching {
            repository.db.putState(KEY_TASKS_JSON, encoded)
        }.isSuccess
        return fileSaved && dbSaved
    }

    private fun DownloadTask.toMinimalTrack(): TrackItem = TrackItem(
        identityKey = trackIdentityKey,
        title = title,
        artist = artist,
        album = album,
        durationMs = durationMs,
        coverUri = coverUri,
        sourceId = sourceId,
        sourceKey = sourceKey,
        format = format,
        rawSourceJson = rawSourceJson,
    )

    private fun computeProgress(downloaded: Long, total: Long): Float {
        if (total <= 0L) return 0f
        return (downloaded.toFloat() / total.toFloat()).coerceIn(0f, 1f)
    }

    private fun replaceExtension(fileName: String, newExt: String): String {
        val dot = fileName.lastIndexOf('.')
        val stem = if (dot > 0) fileName.substring(0, dot) else fileName
        return "$stem.$newExt"
    }

    private fun deriveTreeLabel(treeUri: Uri): String {
        val docId = runCatching { DocumentsContract.getTreeDocumentId(treeUri) }.getOrNull().orEmpty()
        val cleaned = docId.substringAfter(':', docId).trim('/')
        return if (cleaned.isNotBlank()) "已选目录 / $cleaned" else "已选自定义目录"
    }

    companion object {
        private const val RESTORE_WAIT_MS = 2_000L
        private const val PERSISTENCE_FILE_NAME = "cloudy_downloads.json"
        private const val DOWNLOADED_LYRICS_DIR = "downloaded_lyrics"
        private const val DOWNLOADED_COVERS_DIR = "downloaded_covers"
        private const val KEY_TASKS_JSON = "downloads_tasks_json"
        private const val KEY_WIFI_ONLY = "downloads_wifi_only"
        private const val KEY_DOWNLOAD_QUALITY = "downloads_quality"
        internal const val KEY_DOWNLOAD_TREE_URI = "downloads_tree_uri"
        private const val KEY_DOWNLOAD_DIR_LABEL = "downloads_dir_label"
        private const val DEFAULT_DIR_LABEL = "系统音乐目录 / Cloudy"
    }
}
