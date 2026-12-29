package com.markio520.cloudymusic.data.download

import android.content.Context
import android.net.Uri
import androidx.media3.common.util.UnstableApi
import androidx.media3.database.StandaloneDatabaseProvider
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.TransferListener
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.LeastRecentlyUsedCacheEvictor
import androidx.media3.datasource.cache.SimpleCache
import java.io.File
import java.security.MessageDigest

/** One owner per application, shared by the service, crossfade player and storage settings. */
@androidx.annotation.OptIn(UnstableApi::class)
internal class PlaybackCache(
    private val context: Context,
    private val readLimit: () -> Int,
    private val saveLimit: (Int) -> Unit,
) {
    private val directory = File(context.cacheDir, "stream_audio")
    private var store: SimpleCache? = null
    private var database: StandaloneDatabaseProvider? = null
    private var readers = 0
    private var resizePending = false
    private var closed = false
    private var savedLimit: Int? = null

    val limitMb: Int
        @Synchronized get() = savedLimit ?: readLimit().coerceIn(256, 2048).also { savedLimit = it }

    // Always called on a loader or IO thread. A full or unavailable cache must not prevent listening.
    private fun openCache(): SimpleCache? {
        if (closed) return null
        store?.let { return it }
        return try {
            if (!CacheDirectoryPolicy.isInsideCacheRoot(directory, context.cacheDir)) return null
            val provider = database ?: StandaloneDatabaseProvider(context).also { database = it }
            val cache = SimpleCache(directory, LeastRecentlyUsedCacheEvictor(limitMb * 1024L * 1024L), provider)
            try {
                cache.checkInitialization()
                store = cache
                cache
            } catch (_: java.io.IOException) {
                cache.release()
                null
            }
        } catch (_: RuntimeException) {
            null
        }
    }

    val size: Long
        @Synchronized get() = if (directory.exists()) openCache()?.cacheSpace ?: 0L else 0L

    @Synchronized
    fun clear() {
        if (!directory.exists()) return
        val cache = openCache() ?: return
        cache.keys.forEach(cache::removeResource)
    }

    @Synchronized
    fun setLimitMb(mb: Int) {
        val limit = mb.coerceIn(256, 2048)
        if (limit == limitMb) return
        saveLimit(limit)
        savedLimit = limit
        resizePending = true
        updateWhenIdle()
    }

    @Synchronized
    fun close() {
        closed = true
        updateWhenIdle()
    }

    // Media3's LRU limit is immutable. Never release its directory lock under an open DataSource.
    private fun updateWhenIdle() {
        if (readers != 0 || (!resizePending && !closed)) return
        store?.release()
        store = null
        resizePending = false
        if (closed) {
            database?.close()
            database = null
        } else if (directory.exists()) {
            openCache()
        }
    }

    fun dataSourceFactory(): DataSource.Factory {
        val http = DefaultHttpDataSource.Factory().setAllowCrossProtocolRedirects(true)
        return DefaultDataSource.Factory(context, DataSource.Factory { StreamSource(http) })
    }

    /** DefaultDataSource handles files and content URIs directly, including resolved downloads. */
    private inner class StreamSource(private val http: DataSource.Factory) : DataSource {
        private val listeners = mutableListOf<TransferListener>()
        private var source: DataSource? = null

        override fun addTransferListener(listener: TransferListener) {
            listeners += listener
            source?.addTransferListener(listener)
        }

        override fun open(dataSpec: DataSpec): Long {
            val upstream = synchronized(this@PlaybackCache) {
                val cache = when (dataSpec.uri.scheme) {
                    "http", "https" -> openCache()
                    else -> null
                }
                val next = if (cache == null) http.createDataSource() else CacheDataSource.Factory()
                    .setCache(cache)
                    .setUpstreamDataSourceFactory(http)
                    .setCacheKeyFactory { spec ->
                        // Include the full URL: quality, provider and signed query values can change the bytes.
                        val bytes = "${spec.key.orEmpty()}\u0000${spec.uri}".toByteArray()
                        android.util.Base64.encodeToString(MessageDigest.getInstance("SHA-256").digest(bytes), android.util.Base64.NO_WRAP)
                    }
                    .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)
                    .createDataSource()
                readers++
                source = next
                next
            }
            listeners.forEach(upstream::addTransferListener)
            // Commit bounded spans during long streams, so a backwards seek can reuse earlier bytes.
            val spec = dataSpec.buildUpon().setFlags(dataSpec.flags or DataSpec.FLAG_ALLOW_CACHE_FRAGMENTATION).build()
            return upstream.open(spec)
        }

        override fun read(buffer: ByteArray, offset: Int, length: Int) = checkNotNull(source).read(buffer, offset, length)
        override fun getUri(): Uri? = source?.uri
        override fun getResponseHeaders(): Map<String, List<String>> = source?.responseHeaders.orEmpty()

        override fun close() {
            val current = source ?: return
            source = null
            try {
                current.close()
            } finally {
                synchronized(this@PlaybackCache) {
                    readers--
                    updateWhenIdle()
                }
            }
        }
    }
}
