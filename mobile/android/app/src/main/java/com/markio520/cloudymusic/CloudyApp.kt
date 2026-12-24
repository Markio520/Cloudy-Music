package com.markio520.cloudymusic

import android.app.Application
import coil.Coil
import coil.ImageLoader
import coil.ImageLoaderFactory
import coil.disk.DiskCache
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.consent.ConsentGate
import com.markio520.cloudymusic.data.consent.SharedPrefsConsentStorage
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.download.CacheDirectoryPolicy
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.asKeyValueStore
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.playback.CloudyMediaButtonReceiver
import com.markio520.cloudymusic.playback.PlaybackController
import java.io.File

class CloudyApp : Application(), ImageLoaderFactory {

    override fun newImageLoader(): ImageLoader {
        val maxCacheMb = when {
            ::downloadManager.isInitialized -> downloadManager.settings.value.maxCacheMb
            ::repository.isInitialized -> (repository.db.getState("downloads_max_cache_mb", "512").toIntOrNull() ?: 512)
                .coerceIn(128, 4096)
            else -> 512
        }
        val maxCacheBytes = maxCacheMb.toLong() * 1024L * 1024L
        return ImageLoader.Builder(this)
            .components { add(LocalAudioScanner.ArtworkFetcherFactory()) }
            .diskCache {
                DiskCache.Builder()
                    .directory(File(cacheDir, CacheDirectoryPolicy.COVER_CACHE_DIR))
                    .maxSizeBytes(maxCacheBytes)
                    .build()
            }
            .build()
    }

    fun refreshImageLoader() {
        Coil.setImageLoader(newImageLoader())
    }

    lateinit var repository: CloudyRepository
        private set

    lateinit var playback: PlaybackController
        private set

    lateinit var downloadManager: DownloadManager
        private set

    val listeningLedger: ListeningLedgerStore by lazy {
        ListeningLedgerStore(this)
    }

    val proAudio: ProAudioManager by lazy {
        ProAudioManager(repository.db.asKeyValueStore())
    }

    val cloudSyncCoordinator: CloudSyncCoordinator
        get() = CloudSyncCoordinator

    /** First-run 用户协议 / 隐私政策 consent: gates scanning, network, permissions and the playback service. */
    lateinit var consent: ConsentGate
        private set

    override fun onCreate() {
        super.onCreate()
        consent = ConsentGate(SharedPrefsConsentStorage(this))
        repository = CloudyRepository(this)
        playback = PlaybackController(this, repository)
        playback.connectAllowed = { consent.isAccepted }
        CloudyMediaButtonReceiver.canResume = {
            consent.isAccepted && runCatching { repository.hasResumableQueue() }.getOrDefault(false)
        }
        downloadManager = DownloadManager(this, repository, startGate = consent::whenAccepted)
    }
}
