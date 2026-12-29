package com.markio520.cloudymusic

import android.app.Application
import coil.ImageLoader
import coil.ImageLoaderFactory
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.MovedLibrary
import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.consent.ConsentGate
import com.markio520.cloudymusic.data.consent.SharedPrefsConsentStorage
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.download.CacheDirectoryPolicy
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadBackground
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.asKeyValueStore
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.playback.CloudyMediaButtonReceiver
import com.markio520.cloudymusic.playback.PlaybackController
import com.markio520.cloudymusic.ui.components.trimSceneCaches
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers

class CloudyApp : Application(), ImageLoaderFactory {
    internal val externalAudioCopies by lazy { com.markio520.cloudymusic.data.ExternalAudioCopies.of(this) }

    val coverCache: CoverCache by lazy {
        CoverCache(File(cacheDir, CacheDirectoryPolicy.COVER_CACHE_DIR), getSharedPreferences("cover_cache", MODE_PRIVATE))
    }

    override fun newImageLoader(): ImageLoader = ImageLoader.Builder(this)
        .crossfade(true)
        .components { add(LocalAudioScanner.ArtworkFetcherFactory()) }
        .diskCache { coverCache.disk }
        .build()

    lateinit var repository: CloudyRepository
        private set

    lateinit var playback: PlaybackController
        private set

    lateinit var downloadManager: DownloadManager
        private set

    lateinit var downloadBackground: DownloadBackground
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

    val startTheme by lazy { com.markio520.cloudymusic.ui.theme.StartTheme(this) }

    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        val low = level == TRIM_MEMORY_RUNNING_LOW || level == TRIM_MEMORY_RUNNING_CRITICAL || level >= TRIM_MEMORY_MODERATE
        if (!low && level < TRIM_MEMORY_UI_HIDDEN) return
        trimSceneCaches(all = low) // Coil trims its own cache.
    }

    @androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
    override fun onCreate() {
        super.onCreate()
        MovedLibrary.check(this)
        consent = ConsentGate(SharedPrefsConsentStorage(this))
        repository = CloudyRepository(this)
        repository.passNetworkToCore()
        playback = PlaybackController(this, repository)
        playback.connectAllowed = { consent.isAccepted }
        CloudyMediaButtonReceiver.canResume = {
            consent.isAccepted && runCatching { repository.hasResumableQueue() }.getOrDefault(false)
        }
        downloadManager = DownloadManager(
            this, repository, coverCache, startGate = consent::whenAccepted,
            onFileDownloaded = playback::onFileDownloaded,
        )
        downloadManager.onFilesDeleted = playback::onLocalFilesDeleted
        downloadBackground = DownloadBackground(this, downloadManager).apply { attach(CoroutineScope(Dispatchers.Default)) }
    }
}
