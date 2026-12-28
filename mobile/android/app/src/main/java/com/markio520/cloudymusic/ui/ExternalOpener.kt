package com.markio520.cloudymusic.ui

import android.app.SearchManager
import android.content.Intent
import android.net.Uri
import android.provider.MediaStore
import androidx.lifecycle.SavedStateHandle
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.ExternalAudioCopies
import com.markio520.cloudymusic.data.ExternalKind
import com.markio520.cloudymusic.data.PLAYLIST_LIMIT
import com.markio520.cloudymusic.data.acceptExternalUri
import com.markio520.cloudymusic.data.displayName
import com.markio520.cloudymusic.data.externalKind
import com.markio520.cloudymusic.data.externalUris
import com.markio520.cloudymusic.data.readDocument
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.playback.CloudyAutoBrowseTree
import com.markio520.cloudymusic.system.SystemShareAndShortcuts as Sharing
import com.markio520.cloudymusic.widget.EXTRA_OPEN_NOW_PLAYING
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal fun mediaSearchQuery(intent: Intent): String? {
    if (intent.action != MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH) return null
    return intent.getStringExtra(SearchManager.QUERY)?.trim()?.takeIf {
        it.length in 1..256 && it.none(Char::isISOControl)
    }
}

internal fun externalImportMessage(requested: Int, added: Int): String = when {
    added == 0 -> "未加入曲库，请检查文件权限和可用空间后重新打开"
    added < requested -> "已加入曲库 $added 首，另有 ${requested - added} 首无法保存，请检查文件权限和可用空间"
    else -> "已加入曲库 $added 首"
}

/** Files, shortcuts and widget taps that arrive as intents. Lives with the ViewModel, so a page restart loses none. */
class ExternalOpener(
    private val app: CloudyApp,
    private val vm: MainViewModel,
    private val scope: CoroutineScope,
    private val saved: SavedStateHandle,
) {
    private var launchTaken = false
    private var searchGeneration = 0L
    private val copies = ExternalAudioCopies.of(app)

    /** The intent the page was started with; a recreated page hands the same one over again. */
    fun onLaunch(intent: Intent?) {
        if (launchTaken || saved.get<Boolean>(LAUNCH_DONE) == true) return
        launchTaken = true
        open(intent) { saved[LAUNCH_DONE] = true }
    }

    fun onNew(intent: Intent) = open(intent) {}

    private fun open(intent: Intent?, onStarted: () -> Unit) {
        scope.launch {
            // Files and shortcuts opened before first-run consent are handled once the user agrees.
            app.consent.accepted.first { it }
            onStarted()
            if (intent != null) route(intent)
        }
    }

    private suspend fun route(intent: Intent) {
        val request = ++searchGeneration
        if (intent.getBooleanExtra(EXTRA_OPEN_NOW_PLAYING, false)) return vm.openPlayerWhenRestored()
        when (val action = intent.action) {
            MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH -> {
                val query = mediaSearchQuery(intent)
                if (query == null) {
                    vm.setSearchScope(SearchScope.LOCAL)
                    vm.updateSearchQuery("")
                    vm.openSearch()
                    return
                }
                // The intent contributes text only. Resolve against the consented local
                // library, without opening supplied locations or contacting a service.
                val revision = vm.playback.controlRevision
                val controller = vm.playback.awaitConnected()
                if (request != searchGeneration || revision != vm.playback.controlRevision) return
                if (controller == null) return vm.showMessage("暂时无法连接播放器，已保留当前队列")
                val before = vm.playbackState.value
                val hits = withContext(Dispatchers.IO) { CloudyAutoBrowseTree.selection(app.repository, "", query).tracks }
                if (request != searchGeneration || revision != vm.playback.controlRevision || !controller.isConnected) return
                val now = vm.playbackState.value
                if (before.queue !== now.queue || before.currentIndex != now.currentIndex || before.isActive != now.isActive ||
                    !before.isPlaying && before.positionMs != now.positionMs) return
                if (hits.isEmpty()) vm.showMessage("本机未找到可播放的歌曲，已保留当前队列")
                else vm.playTracksFrom(hits, 0, "search")
            }
            Sharing.ACTION_SHORTCUT_SEARCH -> vm.openSearch()
            Sharing.ACTION_SHORTCUT_FAVORITES, Sharing.ACTION_SHORTCUT_RECENT,
            Sharing.ACTION_SHORTCUT_FM, Sharing.ACTION_SHORTCUT_PLAYLIST,
            -> openShortcut(action, intent.getStringExtra(Sharing.EXTRA_PLAYLIST_ID))
            Intent.ACTION_VIEW, Intent.ACTION_SEND, Intent.ACTION_SEND_MULTIPLE ->
                openFiles(externalUris(intent), intent.type.orEmpty())
        }
    }

    private suspend fun openShortcut(action: String, playlistId: String?) {
        val ui = vm.ui.first { it.libraryReady }
        vm.closePlayer()
        when (action) {
            Sharing.ACTION_SHORTCUT_RECENT -> vm.openOverlay(AppOverlay.RECENT_PLAYS)
            Sharing.ACTION_SHORTCUT_FAVORITES -> vm.openVirtualCollection(
                "virtual_likes", "我喜欢的音乐", "${ui.favoriteTracks.size} 首红心私藏", ui.favoriteTracks,
            )
            Sharing.ACTION_SHORTCUT_FM -> vm.playPrivateFm()
            else -> ui.playlists.firstOrNull { it.id == playlistId }?.let(vm::openPlaylist)
                ?: vm.showMessage("找不到此歌单，可能已移除")
        }
    }

    private class Incoming(val uri: Uri, val name: String, val kind: ExternalKind)

    private suspend fun openFiles(uris: List<Uri>, statedType: String) {
        val files = withContext(Dispatchers.IO) {
            uris.filter(app::acceptExternalUri).map { uri ->
                val name = app.contentResolver.displayName(uri)
                val head = runCatching {
                    app.contentResolver.openInputStream(uri)?.use { input -> ByteArray(16).let { it.copyOf(input.read(it).coerceAtLeast(0)) } }
                }.getOrNull() ?: ByteArray(0)
                val type = runCatching { app.contentResolver.getType(uri) }.getOrNull() ?: statedType
                Incoming(uri, name, externalKind(name, type, head))
            }
        }
        val playlist = files.firstOrNull { it.kind == ExternalKind.PLAYLIST }
        val audio = files.filter { it.kind == ExternalKind.AUDIO }
        when {
            audio.isNotEmpty() -> openAudio(audio)
            playlist != null -> openPlaylist(playlist)
            else -> vm.showMessage("无法识别这个文件，可以打开音频和歌单文件")
        }
    }

    private suspend fun openPlaylist(file: Incoming) {
        val bytes = withContext(Dispatchers.IO) {
            runCatching { app.contentResolver.openInputStream(file.uri)?.use { it.readDocument(PLAYLIST_LIMIT) } }.getOrNull()
        }
        if (bytes == null || bytes.isEmpty()) return vm.showMessage("无法读取歌单，请检查文件权限和大小（上限 16 MB）")
        vm.setPendingReimportPlaylist(null)
        vm.previewPlaylistFile(bytes, file.name)
    }

    private suspend fun openAudio(files: List<Incoming>) {
        val lasting = mutableListOf<TrackItem>()
        val borrowed = mutableListOf<TrackItem>()
        withContext(Dispatchers.IO) {
            pruneCopies()
            for (file in files) {
                val keeps = runCatching {
                    app.contentResolver.takePersistableUriPermission(file.uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }.isSuccess
                if (keeps) {
                    lasting += app.repository.importSafAudio(listOf(file.uri))
                    continue
                }
                // The permission of a shared file ends with this run; a plain file needs none.
                val copy = if (file.uri.scheme == "file") null
                else copies.copy(file.uri.toString(), file.name) { app.contentResolver.openInputStream(file.uri) }
                LocalAudioScanner.importSafUri(app, copy?.let(Uri::fromFile) ?: file.uri)?.let(borrowed::add)
            }
        }
        val tracks = lasting + borrowed
        if (tracks.isEmpty()) return vm.showMessage("无法识别所选音频文件")
        if (lasting.isNotEmpty()) vm.refreshLibrary()
        vm.playExternal(tracks)
        if (borrowed.isEmpty()) vm.showMessage("已打开 ${tracks.size} 首音频")
        else vm.showAction("已临时打开 ${borrowed.size} 首", "加入曲库") { keep(borrowed) }
    }

    private fun keep(tracks: List<TrackItem>) {
        scope.launch {
            val added = try {
                withContext(Dispatchers.IO) {
                    // A temporary grant that is readable now can expire when this process exits.
                    val durable = tracks.mapNotNull {
                        val uri = Uri.parse(it.uri)
                        if (uri.scheme == "file") uri else {
                            val name = app.contentResolver.displayName(uri)
                            copies.copy(it.uri, name) { app.contentResolver.openInputStream(uri) }?.let(Uri::fromFile)
                        }
                    }
                    app.repository.importSafAudio(durable).size
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                return@launch vm.showMessage("未能保存到曲库，请检查文件权限和可用空间后重试")
            }
            if (added > 0) vm.refreshLibrary()
            vm.showMessage(externalImportMessage(tracks.size, added))
        }
    }

    /** Run once the queue is back, and before each new copy. */
    suspend fun pruneCopies() = withContext(Dispatchers.IO) {
        // Without the player the queue is unknown: keep everything.
        app.playback.awaitConnected() ?: return@withContext
        val queue = withContext(Dispatchers.Main) { app.playback.state.value.queue.map { it.uri } }
        copies.prune((queue + app.repository.getAllTracks().map { it.uri }).toSet())
    }

    private companion object {
        const val LAUNCH_DONE = "launch-intent-done"
    }
}
