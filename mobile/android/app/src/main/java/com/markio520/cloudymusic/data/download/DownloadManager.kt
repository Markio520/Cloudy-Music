package com.markio520.cloudymusic.data.download

import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.StatFs
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.util.Base64
import coil.Coil
import coil.annotation.ExperimentalCoilApi
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONArray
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
    .filter { it.status == DownloadStatus.COMPLETED && it.id !in missingIds }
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
        it.trackIdentityKey == track.identityKey && it.status == DownloadStatus.COMPLETED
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
 */
internal suspend fun evaluateBatchEnqueue(
    tracks: List<TrackItem>,
    existingTasks: List<DownloadTask>,
    quality: DownloadQuality,
    isCompletedFilePresent: (DownloadTask) -> Boolean,
    resolveStream: (suspend (TrackItem) -> ResolvedStream?)?,
): Pair<List<DownloadTask>, BatchEnqueueSummary> {
    val workingTasks = existingTasks.toMutableList()
    val createdTasks = mutableListOf<DownloadTask>()
    var enqueued = 0
    var skippedDownloaded = 0
    var skippedQueued = 0
    var skippedLocal = 0
    var skippedNotDownloadable = 0

    for (track in tracks) {
        val decision = evaluateEnqueueCandidate(
            track = track,
            existingTasks = workingTasks,
            isCompletedFilePresent = isCompletedFilePresent,
            resolveStream = resolveStream,
        )
        when (decision.outcome) {
            EnqueueOutcome.ENQUEUED -> {
                val task = buildDownloadTask(track, decision.resolved, quality)
                createdTasks.add(task)
                workingTasks.add(0, task)
                enqueued++
            }
            EnqueueOutcome.ALREADY_LOCAL -> skippedLocal++
            EnqueueOutcome.ALREADY_DOWNLOADED -> skippedDownloaded++
            EnqueueOutcome.ALREADY_IN_QUEUE -> skippedQueued++
            EnqueueOutcome.NOT_DOWNLOADABLE, EnqueueOutcome.NO_SOURCE -> skippedNotDownloadable++
        }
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
        artist = track.artist.ifBlank { "未知艺术家" },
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
    onLocalLibraryChanged: (() -> Unit)? = null,
    /** Defers restoring / resuming downloads and the network callback until first-run consent is given. */
    startGate: (start: () -> Unit) -> Unit = { it() },
) {
    private val appContext = context.applicationContext
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val stateMutex = Mutex()
    private val controlMutex = Mutex()
    private val restoredState = CompletableDeferred<Unit>()
    private val networkLosses = NetworkLosses()
    private val activeJobs = ConcurrentHashMap<String, Job>()
    private val activeConnections = ConcurrentHashMap<String, HttpURLConnection>()
    private val pausedByUserIds = ConcurrentHashMap.newKeySet<String>()
    private val cancelledByUserIds = ConcurrentHashMap.newKeySet<String>()

    @Volatile
    private var localLibraryChangedListener: (() -> Unit)? = onLocalLibraryChanged

    @Volatile
    private var mobileDataAllowedOnce: Boolean = false

    @Volatile
    private var networkCallbackRegistered: Boolean = false

    private val networkCallback = object : ConnectivityManager.NetworkCallback() {
        override fun onLost(network: Network) {
            networkLosses.onLost()
            val interrupted = activeConnections.values.toList()
            scope.launch { interrupted.forEach { runCatching { it.disconnect() } } }
        }

        override fun onAvailable(network: Network) {
            networkLosses.onAvailable(network)
            scheduleDownloads()
        }

        override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
            if (networkCapabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                scheduleDownloads()
            }
        }
    }

    private val persistenceFile: File
        get() = File(appContext.filesDir, PERSISTENCE_FILE_NAME)

    private val downloadTmpDir: File
        get() = File(appContext.cacheDir, CacheDirectoryPolicy.DOWNLOAD_TMP_DIR).apply { mkdirs() }

    private val coverCacheDir: File
        get() = File(appContext.cacheDir, CacheDirectoryPolicy.COVER_CACHE_DIR)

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

    private val _downloadedTrackKeys = MutableStateFlow<Set<String>>(emptySet())
    val downloadedTrackKeys: StateFlow<Set<String>> = _downloadedTrackKeys.asStateFlow()

    /** Completed downloads whose file was not there at the last check. Guarded by [stateMutex]. */
    @Volatile
    private var missingIds: Set<String> = emptySet()
    private var fileCheck: Job? = null

    private val _cacheStats = MutableStateFlow(CacheStats(maxCacheMb = _settings.value.maxCacheMb))
    val cacheStats: StateFlow<CacheStats> = _cacheStats.asStateFlow()

    private val _mobileDataPrompt = MutableStateFlow(MobileDataPromptState())
    val mobileDataPrompt: StateFlow<MobileDataPromptState> = _mobileDataPrompt.asStateFlow()

    init {
        startGate { start() }
    }

    private fun start() {
        registerNetworkCallback()
        scope.launch {
            val loadedSettings = loadSettings()
            _settings.value = loadedSettings
            _cacheStats.value = _cacheStats.value.copy(maxCacheMb = loadedSettings.maxCacheMb)
            val restored = loadAndRestoreTasks()
            stateMutex.withLock {
                _tasks.value = restored
                refreshDownloadedKeys(restored)
            }
            restoredState.complete(Unit)
            checkDownloadedFiles()
            scanCacheStats()
            if (restored.any { it.status == DownloadStatus.QUEUED }) {
                scheduleDownloads()
            }
        }
    }

    private fun registerNetworkCallback() {
        runCatching {
            val cm = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            if (cm != null && !networkCallbackRegistered) {
                cm.registerDefaultNetworkCallback(networkCallback)
                networkCallbackRegistered = true
            }
        }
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
            it.trackIdentityKey == identityKey && it.status == DownloadStatus.COMPLETED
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
                .filter { it.status == DownloadStatus.COMPLETED && !isTargetAccessible(it) }
                .mapTo(HashSet()) { it.id }
            stateMutex.withLock {
                missingIds = missing
                refreshDownloadedKeys(_tasks.value)
            }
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
                it.trackIdentityKey == track.identityKey && it.status == DownloadStatus.COMPLETED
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
                it.trackIdentityKey == track.identityKey && !it.isActive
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
            stateMutex.withLock {
                val current = _tasks.value
                val activeKeys = current.filter { it.isActive }.mapTo(HashSet()) { it.trackIdentityKey }
                val completedAccessibleKeys = current
                    .filter { it.status == DownloadStatus.COMPLETED && isTargetAccessible(it) }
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
                if (accepted.isNotEmpty()) {
                    val acceptedKeys = accepted.mapTo(HashSet()) { it.trackIdentityKey }
                    val retained = current.filterNot {
                        it.trackIdentityKey in acceptedKeys && !it.isActive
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
                )
            }
        }
        summary
    }

    private suspend fun resolveForDownload(
        track: TrackItem,
        quality: DownloadQuality,
    ): ResolvedStream? {
        if (track.rawSourceJson.isBlank()) return null
        val enabledPacks = repository.getSourcePacks().filter { it.enabled }
        val combined = JSONArray()
        for (pack in enabledPacks) {
            runCatching {
                val arr = JSONArray(pack.sourcesJson)
                for (i in 0 until arr.length()) combined.put(arr.get(i))
            }
        }
        val sourcesJson = combined.toString()
        if (sourcesJson == "[]") return null
        val res = CloudyCore.resolveDeclarativeStream(track.rawSourceJson, sourcesJson, quality.coreQuality)
        return if (res.ok) res.data else null
    }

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

    fun pauseTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            idSet.forEach { id ->
                pausedByUserIds.add(id)
                disconnectAndCancel(id)
            }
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
            pausedByUserIds.removeAll(idSet)
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    fun resumeTasks(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            idSet.forEach { id ->
                pausedByUserIds.remove(id)
                cancelledByUserIds.remove(id)
            }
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
            idSet.forEach { id ->
                pausedByUserIds.remove(id)
                cancelledByUserIds.remove(id)
            }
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
            idSet.forEach { id ->
                cancelledByUserIds.add(id)
                pausedByUserIds.remove(id)
                disconnectAndCancel(id)
                deletePartFile(id)
            }
            stateMutex.withLock {
                val updated = _tasks.value.filterNot { it.id in idSet }
                updateTasksLocked(updated, persist = true)
            }
            cancelledByUserIds.removeAll(idSet)
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    private suspend fun disconnectAndCancel(taskId: String) {
        val job = activeJobs[taskId]
        job?.cancel()
        activeConnections.remove(taskId)?.let { runCatching { it.disconnect() } }
        job?.join()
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
            .filter { it.isActive }
            .map { it.id }
        cancelTasks(ids)
    }

    // --- D04: Record-Only vs Record+File Deletion ---

    fun deleteRecordOnly(taskId: String) = deleteRecordsOnly(listOf(taskId))

    fun deleteRecordsOnly(taskIds: Collection<String>) = cancelTasks(taskIds)

    fun deleteRecordAndFile(taskId: String) = deleteRecordsAndFiles(listOf(taskId))

    fun deleteRecordsAndFiles(taskIds: Collection<String>) {
        if (taskIds.isEmpty()) return
        val idSet = taskIds.toSet()
        control {
            val targets = stateMutex.withLock {
                _tasks.value.filter { it.id in idSet }
            }
            idSet.forEach { id ->
                cancelledByUserIds.add(id)
                pausedByUserIds.remove(id)
                disconnectAndCancel(id)
                deletePartFile(id)
            }
            val removedTaskIds = HashSet<String>()
            val failedDeleteErrors = HashMap<String, String>()
            val libraryKeysToRemove = mutableListOf<String>()
            for (task in targets) {
                if (task.status == DownloadStatus.COMPLETED && task.targetUri.isNotBlank()) {
                    val deleteError = deleteDownloadedTarget(task)
                    if (deleteError == null) {
                        deletePrivateSidecars(task.id)
                        removedTaskIds.add(task.id)
                        libraryKeysToRemove.add("local:dl:${task.id}")
                    } else {
                        failedDeleteErrors[task.id] = deleteError
                    }
                } else {
                    deletePrivateSidecars(task.id)
                    removedTaskIds.add(task.id)
                    if (task.status == DownloadStatus.COMPLETED) {
                        libraryKeysToRemove.add("local:dl:${task.id}")
                    }
                }
            }
            // Also remove any taskIds that were not in targets snapshot (already gone).
            val targetIds = targets.mapTo(HashSet()) { it.id }
            idSet.forEach { id -> if (id !in targetIds) removedTaskIds.add(id) }

            if (libraryKeysToRemove.isNotEmpty()) {
                repository.db.removeTracks(libraryKeysToRemove)
            }
            stateMutex.withLock {
                val now = System.currentTimeMillis()
                val updated = _tasks.value.mapNotNull { task ->
                    when {
                        task.id in removedTaskIds -> null
                        task.id in failedDeleteErrors -> task.copy(
                            errorMessage = failedDeleteErrors[task.id].orEmpty(),
                            updatedAt = now,
                        )
                        else -> task
                    }
                }
                updateTasksLocked(updated, persist = true)
            }
            if (libraryKeysToRemove.isNotEmpty()) {
                localLibraryChangedListener?.invoke()
            }
            cancelledByUserIds.removeAll(idSet)
            refreshMobileDataPromptLocked()
            scheduleDownloads()
        }
    }

    // --- D03: Storage & Network Settings ---

    fun setWifiOnly(enabled: Boolean) {
        if (enabled) {
            mobileDataAllowedOnce = false
        }
        _settings.value = _settings.value.copy(wifiOnly = enabled)
        scope.launch {
            repository.db.putState(KEY_WIFI_ONLY, enabled.toString())
            if (!enabled) {
                _mobileDataPrompt.value = MobileDataPromptState(visible = false, pendingTaskCount = 0)
                scheduleDownloads()
            } else {
                refreshMobileDataPromptLocked()
            }
        }
    }

    fun setDownloadQuality(quality: DownloadQuality) {
        _settings.value = _settings.value.copy(quality = quality)
        scope.launch {
            repository.db.putState(KEY_DOWNLOAD_QUALITY, quality.name)
        }
    }

    fun setDownloadTreeUri(treeUri: Uri?, displayLabel: String = "") {
        if (treeUri == null) {
            clearDownloadTreeUri()
            return
        }
        val label = displayLabel.ifBlank { deriveTreeLabel(treeUri) }
        _settings.value = _settings.value.copy(
            downloadTreeUri = treeUri.toString(),
            downloadDirLabel = label,
        )
        scope.launch {
            runCatching {
                appContext.contentResolver.takePersistableUriPermission(
                    treeUri,
                    Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
                )
            }
            repository.db.putState(KEY_DOWNLOAD_TREE_URI, treeUri.toString())
            repository.db.putState(KEY_DOWNLOAD_DIR_LABEL, label)
        }
    }

    fun clearDownloadTreeUri() {
        _settings.value = _settings.value.copy(
            downloadTreeUri = "",
            downloadDirLabel = DEFAULT_DIR_LABEL,
        )
        scope.launch {
            repository.db.putState(KEY_DOWNLOAD_TREE_URI, "")
            repository.db.putState(KEY_DOWNLOAD_DIR_LABEL, DEFAULT_DIR_LABEL)
        }
    }

    fun allowMobileDataOnce() {
        mobileDataAllowedOnce = true
        _mobileDataPrompt.value = MobileDataPromptState(visible = false, pendingTaskCount = 0)
        scheduleDownloads()
    }

    fun dismissMobileDataPrompt() {
        _mobileDataPrompt.value = _mobileDataPrompt.value.copy(visible = false)
    }

    fun isOnWifi(): Boolean {
        val cm = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return false
        val network = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(network) ?: return false
        return caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
    }

    fun isOnMeteredMobileNetwork(): Boolean {
        val cm = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return false
        val network = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(network) ?: return false
        return caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) &&
            !caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
    }

    fun hasNetworkConnection(): Boolean {
        val cm = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return false
        val network = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(network) ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }

    // --- D05: Cache Management (Strictly Isolated from User Downloads & Local Music) ---

    suspend fun scanCacheStats(): CacheStats = withContext(Dispatchers.IO) {
        val coverBytes = CacheDirectoryPolicy.calculateDirectorySize(coverCacheDir)
        val playbackBytes = CacheDirectoryPolicy.calculateDirectorySize(playbackCacheDir)
        val tmpBytes = CacheDirectoryPolicy.calculateDirectorySize(downloadTmpDir)
        val combinedTemp = playbackBytes + tmpBytes
        val stats = CacheStats(
            coverCacheBytes = coverBytes,
            playbackTempCacheBytes = combinedTemp,
            totalCacheBytes = coverBytes + combinedTemp,
            maxCacheMb = _settings.value.maxCacheMb,
        )
        _cacheStats.value = stats
        stats
    }

    fun setMaxCacheMb(mb: Int) {
        val clamped = mb.coerceIn(128, 4096)
        _settings.value = _settings.value.copy(maxCacheMb = clamped)
        _cacheStats.value = _cacheStats.value.copy(maxCacheMb = clamped)
        scope.launch {
            repository.db.putState(KEY_MAX_CACHE_MB, clamped.toString())
            runCatching { (appContext as? CloudyApp)?.refreshImageLoader() }
        }
    }

    @OptIn(ExperimentalCoilApi::class)
    private fun clearCoilImageCache() {
        runCatching {
            val loader = Coil.imageLoader(appContext)
            loader.memoryCache?.clear()
            loader.diskCache?.clear()
        }
    }

    suspend fun clearCoverCache(): CacheStats = withContext(Dispatchers.IO) {
        clearCoilImageCache()
        CacheDirectoryPolicy.clearDirContentsSafely(coverCacheDir, appContext.cacheDir)
        scanCacheStats()
    }

    suspend fun clearPlaybackTempCache(): CacheStats = withContext(Dispatchers.IO) {
        val protectedParts = _tasks.value
            .filter { it.isActive }
            .mapTo(HashSet()) { "${it.id}.part" }
        CacheDirectoryPolicy.clearDirContentsSafely(playbackCacheDir, appContext.cacheDir)
        CacheDirectoryPolicy.clearDirContentsSafely(
            targetDir = downloadTmpDir,
            cacheRoot = appContext.cacheDir,
            protectedFileNames = protectedParts,
        )
        scanCacheStats()
    }

    suspend fun clearAllCache(): CacheStats = withContext(Dispatchers.IO) {
        val protectedParts = _tasks.value
            .filter { it.isActive }
            .mapTo(HashSet()) { "${it.id}.part" }
        clearCoilImageCache()
        CacheDirectoryPolicy.clearDirContentsSafely(coverCacheDir, appContext.cacheDir)
        CacheDirectoryPolicy.clearDirContentsSafely(playbackCacheDir, appContext.cacheDir)
        CacheDirectoryPolicy.clearDirContentsSafely(
            targetDir = downloadTmpDir,
            cacheRoot = appContext.cacheDir,
            protectedFileNames = protectedParts,
        )
        scanCacheStats()
    }

    fun close() {
        if (networkCallbackRegistered) {
            runCatching {
                val cm = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
                cm?.unregisterNetworkCallback(networkCallback)
            }
            networkCallbackRegistered = false
        }
        activeConnections.values.forEach { conn -> runCatching { conn.disconnect() } }
        activeConnections.clear()
        activeJobs.values.forEach { it.cancel() }
        activeJobs.clear()
        scope.cancel()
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
            if (!hasNetworkConnection()) return@control
            if (_settings.value.wifiOnly && !isOnWifi() && !mobileDataAllowedOnce) {
                refreshMobileDataPromptLocked()
                return@control
            }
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
            if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) return
            if (e is IOException && (networkLosses.get() != generation || !hasNetworkConnection())) {
                requeueInterrupted(taskId, part)
            } else {
                markTaskFailed(taskId, "下载失败，请检查来源和可用存储后重试")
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

        if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) return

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
            if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) {
                throw CancellationException("Download interrupted by user")
            }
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

            if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) {
                throw CancellationException("Download interrupted by user")
            }

            connection.inputStream.use { input ->
                FileOutputStream(partFile, appendMode).use { output ->
                    while (true) {
                        if (!scope.isActive || pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) {
                            throw CancellationException("Download interrupted by user")
                        }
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
                }
            }

            // Secondary check before validation & persistence to avoid orphan files on late pause/cancel.
            if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) {
                throw CancellationException("Download interrupted by user")
            }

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
            if (cancelledByUserIds.contains(taskId) || pausedByUserIds.contains(taskId)) return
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
        val lyricsText = runCatching {
            repository.fetchDeclarativeLyrics(workingTask.toMinimalTrack()).orEmpty()
        }.getOrDefault("")

        val cachedCoverUri = cacheCoverForOffline(workingTask.id, workingTask.coverUri)

        // Secondary check right before writing final file.
        if (pausedByUserIds.contains(taskId) || cancelledByUserIds.contains(taskId)) {
            throw CancellationException("Download interrupted by user")
        }

        // Serialize publication, library registration and terminal state with stop/delete.
        controlMutex.withLock {
            currentCoroutineContext().ensureActive()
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
                format = finalFormat,
                lyricsText = lyricsText,
                rawSourceJson = "",
                addedAt = now,
            )
            try {
                repository.db.upsertTracks(listOf(localTrack))
            } catch (e: Exception) {
                deleteDownloadedTarget(workingTask.copy(targetUri = saved.uri, localFileName = saved.fileName, lyricsSaved = saved.lyricsSaved, lyricsUri = saved.lyricsUri))
                deletePrivateSidecars(taskId)
                throw e
            }

            updateSingleTask(taskId, persist = true) {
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
            partFile.delete()
        }
        localLibraryChangedListener?.invoke()
        scanCacheStats()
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
        val b64 = Base64.encodeToString(header.copyOf(minOf(32, header.size)), Base64.NO_WRAP)
        val coreRes = runCatching { CloudyCore.validateAudioHeader(b64) }.getOrNull()
        if (coreRes != null && coreRes.ok && coreRes.data != null) {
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
        val lrcName = replaceExtension(finalName, "lrc")
        if (lyricsText.isNotBlank() && existingNames.none { it.equals(lrcName, ignoreCase = true) }) {
            val sidecar = runCatching {
                DocumentsContract.createDocument(resolver, parentDocUri, "text/plain", lrcName)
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
            fileName = finalName,
            displayPath = "${_settings.value.downloadDirLabel}/$finalName",
            fileSizeBytes = partFile.length(),
            lyricsSaved = lyricsUri.isNotBlank(),
            lyricsUri = lyricsUri,
        )
    }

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

    private fun cacheCoverForOffline(taskId: String, coverUri: String): String {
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
            try {
                conn.connect()
                if (conn.responseCode !in 200..299) return@runCatching trimmed
                val contentType = conn.contentType.orEmpty().lowercase(Locale.ROOT)
                val ext = when {
                    contentType.contains("png") -> "png"
                    contentType.contains("webp") -> "webp"
                    else -> "jpg"
                }
                val outFile = File(downloadedCoversDir, "$taskId.$ext")
                val tmpFile = File(downloadedCoversDir, "$taskId.$ext.tmp")
                var total = 0L
                val maxCoverBytes = 5L * 1024L * 1024L
                conn.inputStream.use { input ->
                    FileOutputStream(tmpFile).use { output ->
                        val buf = ByteArray(8 * 1024)
                        while (true) {
                            val n = input.read(buf)
                            if (n == -1) break
                            total += n
                            if (total > maxCoverBytes) {
                                tmpFile.delete()
                                return@runCatching trimmed
                            }
                            output.write(buf, 0, n)
                        }
                        output.flush()
                    }
                }
                if (total < 128L) {
                    tmpFile.delete()
                    return@runCatching trimmed
                }
                if (!tmpFile.renameTo(outFile)) {
                    tmpFile.copyTo(outFile, overwrite = true)
                    tmpFile.delete()
                }
                Uri.fromFile(outFile).toString()
            } finally {
                runCatching { conn.disconnect() }
            }
        }.getOrDefault(trimmed)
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
        if (task.targetUri.isBlank()) return false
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
        if (rawUri.isBlank()) return null
        val uri = Uri.parse(rawUri)
        return when (uri.scheme?.lowercase(Locale.ROOT)) {
            "file" -> {
                val f = File(uri.path.orEmpty())
                val deleted = !f.exists() || f.delete()
                val lrc = File(f.parentFile, replaceExtension(f.name, "lrc"))
                if (deleted && task.lyricsSaved && lrc.exists()) runCatching { lrc.delete() }
                if (deleted) null else "未能删除本地音频文件，请检查存储权限"
            }
            "content" -> {
                val isMediaStore = rawUri.startsWith("content://media/", ignoreCase = true)
                if (!isMediaStore) {
                    val deletedDoc = runCatching {
                        DocumentsContract.deleteDocument(appContext.contentResolver, uri)
                    }.getOrDefault(false)
                    // Providers report a file the user already removed as a failure.
                    if (deletedDoc || isTargetGone(uri)) {
                        if (task.lyricsUri.isNotBlank()) runCatching {
                            DocumentsContract.deleteDocument(appContext.contentResolver, Uri.parse(task.lyricsUri))
                        }
                        null
                    } else {
                        "未能删除所选目录中的音频文件，请检查目录权限"
                    }
                } else {
                    try {
                        val rows = appContext.contentResolver.delete(uri, null, null)
                        if (rows > 0 || !isTargetAccessible(task)) {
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
                if (!f.exists() || f.delete()) null else "未能删除本地音频文件"
            }
        }
    }

    /** Only an explicit "not found" counts. Lost access must stay an error. */
    private fun isTargetGone(uri: Uri): Boolean = try {
        appContext.contentResolver.openAssetFileDescriptor(uri, "r")?.close()
        false
    } catch (_: java.io.FileNotFoundException) {
        true
    } catch (_: IllegalArgumentException) {
        true
    } catch (_: Exception) {
        false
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
        transform: (DownloadTask) -> DownloadTask,
    ) {
        stateMutex.withLock {
            val updated = _tasks.value.map { task ->
                if (task.id == taskId) transform(task) else task
            }
            updateTasksLocked(updated, persist = persist)
        }
    }

    private fun updateTasksLocked(updated: List<DownloadTask>, persist: Boolean) {
        _tasks.value = updated
        refreshDownloadedKeys(updated)
        if (persist) {
            persistTasks(updated)
        }
    }

    private fun refreshDownloadedKeys(list: List<DownloadTask>) {
        _downloadedTrackKeys.value = downloadedKeys(list, missingIds)
    }

    private suspend fun refreshMobileDataPromptLocked() {
        val queuedCount = stateMutex.withLock {
            _tasks.value.count { it.status == DownloadStatus.QUEUED }
        }
        val shouldPrompt = queuedCount > 0 &&
            _settings.value.wifiOnly &&
            !isOnWifi() &&
            isOnMeteredMobileNetwork() &&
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
        val maxCacheMb = (repository.db.getState(KEY_MAX_CACHE_MB, "512").toIntOrNull() ?: 512)
            .coerceIn(128, 4096)
        return DownloadSettings(
            wifiOnly = wifiOnly,
            quality = quality,
            downloadTreeUri = treeUri,
            downloadDirLabel = dirLabel,
            maxCacheMb = maxCacheMb,
        )
    }

    private fun loadAndRestoreTasks(): List<DownloadTask> {
        val fileRaw = runCatching {
            if (persistenceFile.exists()) persistenceFile.readText(Charsets.UTF_8) else ""
        }.getOrDefault("")
        val raw = fileRaw.ifBlank { repository.db.getState(KEY_TASKS_JSON, "") }
        val decoded = DownloadStateCodec.decodeTasks(raw)
        val restored = DownloadStateCodec.restoreTasksAfterRestart(decoded)
        if (restored != decoded) {
            persistTasks(restored)
        }
        return restored
    }

    private fun persistTasks(list: List<DownloadTask>) {
        val encoded = DownloadStateCodec.encodeTasks(list)
        runCatching {
            val tmp = File(appContext.filesDir, "$PERSISTENCE_FILE_NAME.tmp")
            tmp.writeText(encoded, Charsets.UTF_8)
            if (!tmp.renameTo(persistenceFile)) {
                persistenceFile.writeText(encoded, Charsets.UTF_8)
                tmp.delete()
            }
        }
        runCatching {
            repository.db.putState(KEY_TASKS_JSON, encoded)
        }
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
        private const val KEY_DOWNLOAD_TREE_URI = "downloads_tree_uri"
        private const val KEY_DOWNLOAD_DIR_LABEL = "downloads_dir_label"
        private const val KEY_MAX_CACHE_MB = "downloads_max_cache_mb"
        private const val DEFAULT_DIR_LABEL = "系统音乐目录 / Cloudy"
    }
}
