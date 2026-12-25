package com.markio520.cloudymusic.data.download

import android.content.SharedPreferences
import coil.annotation.ExperimentalCoilApi
import coil.disk.DiskCache
import java.io.File

/**
 * The one disk cache for covers. Coil keeps an open journal in [directory], so nothing else may delete
 * files there, and a second cache on the same directory would corrupt it. A new limit is therefore
 * used from the next start on.
 */
@OptIn(ExperimentalCoilApi::class)
class CoverCache(
    private val directory: File,
    private val readLimitMb: () -> Int,
    private val writeLimitMb: (Int) -> Unit,
) {
    constructor(directory: File, prefs: SharedPreferences) : this(
        directory,
        { prefs.getInt(KEY_LIMIT_MB, DEFAULT_LIMIT_MB) },
        { prefs.edit().putInt(KEY_LIMIT_MB, it).apply() },
    )

    val limitMb: Int get() = readLimitMb().coerceIn(MIN_LIMIT_MB, MAX_LIMIT_MB)

    val disk: DiskCache by lazy {
        // Without a journal the files belong to nobody and would never be counted or removed.
        if (!File(directory, "journal").exists() && !File(directory, "journal.bkp").exists()) {
            directory.deleteRecursively()
        }
        DiskCache.Builder().directory(directory).maxSizeBytes(limitMb * BYTES_PER_MB).build()
    }

    val size: Long get() = disk.size

    fun setLimitMb(mb: Int) {
        writeLimitMb(mb.coerceIn(MIN_LIMIT_MB, MAX_LIMIT_MB))
        if (disk.size > limitMb * BYTES_PER_MB) disk.clear()
    }

    fun clear() = disk.clear()

    companion object {
        const val DEFAULT_LIMIT_MB = 512
        private const val MIN_LIMIT_MB = 128
        private const val MAX_LIMIT_MB = 4096
        private const val BYTES_PER_MB = 1024L * 1024L
        private const val KEY_LIMIT_MB = "cover_cache_limit_mb"
    }
}
