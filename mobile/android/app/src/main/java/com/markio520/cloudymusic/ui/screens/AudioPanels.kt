package com.markio520.cloudymusic.ui.screens

import android.net.Uri
import android.widget.Toast
import androidx.compose.runtime.*
import androidx.compose.ui.platform.LocalContext
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.*
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@Composable
fun ProAudioPanel(onDismiss: () -> Unit) {
    val context = LocalContext.current
    val app = context.applicationContext as CloudyApp
    val scope = rememberCoroutineScope()
    val writes = remember { Dispatchers.IO.limitedParallelism(1) }
    val playback = app.playback
    val audio = app.proAudio
    val device by audio.activeDeviceType.collectAsState()
    val profiles by audio.deviceProfiles.collectAsState()
    val config by audio.playbackConfig.collectAsState()
    val player by playback.state.collectAsState()
    val track = player.currentTrack
    var selected by remember(device) { mutableStateOf(device) }
    val verified by produceState<VerifiedAudioInfo?>(null, track?.identityKey, track?.uri) {
        value = null
        if (track != null) value = withContext(Dispatchers.IO) {
            RealAudioProbe.probeUri(app, track.uri, app.repository.getAudioQualityPreference())
        }
    }
    val stream by playback.streamInfo.collectAsState()
    val info = if (verified?.isActualStreamVerified == true) verified
        else stream?.takeIf { it.first == track?.identityKey }?.second?.copy(userPreference = verified?.userPreference) ?: verified
    ProAudioControlSheet(
        activeDeviceType = device,
        selectedDeviceProfile = profiles[selected] ?: DeviceAudioProfile.defaultFor(selected),
        playbackConfig = config,
        abLoopState = player.abLoop,
        currentTrackKey = track?.identityKey.orEmpty(),
        currentPositionMs = player.positionMs,
        bookmarks = player.bookmarks,
        verifiedAudioInfo = info,
        onDismiss = onDismiss,
        onSelectDeviceProfile = { selected = it },
        onUpdateDeviceProfile = { scope.launch(writes) { audio.updateDeviceProfile(it) } },
        onDisableDeviceEffects = {
            if (it == device) playback.audioEffects.setEnabled(false)
            scope.launch(writes) { audio.disableProfileEffects(it) }
        },
        onResetDeviceProfile = {
            if (it == device) playback.audioEffects.resetToDefault()
            scope.launch(writes) { audio.resetProfileToDefault(it) }
        },
        onUpdatePlaybackConfig = { scope.launch(writes) { audio.updatePlaybackConfig(it) } },
        onSetAbPointA = { playback.setAbLoopPointA() },
        onSetAbPointB = {
            if (!playback.setAbLoopPointB()) Toast.makeText(context, "B 点须在 A 点之后超过 1 秒", Toast.LENGTH_SHORT).show()
        },
        onClearAbLoop = playback::clearAbLoop,
        onAddBookmark = { scope.launch(writes) { playback.addBookmark(it) } },
        onSeekToBookmark = { playback.jumpToBookmark(it.positionMs) },
        onDeleteBookmark = { scope.launch(writes) { playback.deleteBookmark(it.id) } },
    )
}

@Composable
fun TrackTagEditor(track: TrackItem, onBack: () -> Unit, onRefresh: () -> Unit) {
    val context = LocalContext.current
    val app = context.applicationContext as CloudyApp
    val audio = app.proAudio
    val overrides by audio.tagOverrides.collectAsState()
    val scope = rememberCoroutineScope()
    var result by remember(track.identityKey) { mutableStateOf<TagWriteResult?>(null) }
    var busy by remember { mutableStateOf(false) }
    val hasBackup by produceState(false, track.uri, result) {
        value = withContext(Dispatchers.IO) {
            SafeTagFileWriter.resolveLocalFile(track.uri)?.let { SafeTagFileWriter.backupFileFor(it).isFile } == true
        }
    }

    fun update(close: Boolean = false, block: suspend () -> TagWriteResult) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                result = withContext(Dispatchers.IO) { block() }
                onRefresh()
                if (close) onBack()
                if (app.playback.state.value.currentTrack?.identityKey == track.identityKey) {
                    app.playback.reloadCurrentLyrics()
                }
            } catch (e: Exception) {
                if (e is kotlinx.coroutines.CancellationException) throw e
                result = TagWriteResult(TagWriteStatus.FAILED, "保存失败，请检查文件权限与存储空间")
            } finally {
                busy = false
            }
            Toast.makeText(context, result?.message, Toast.LENGTH_SHORT).show()
        }
    }
    TrackTagEditorScreen(
        track = track, existingOverride = overrides[track.identityKey],
        hasBackupFile = hasBackup, lastWriteResult = result, onBack = onBack,
        onSave = { edit, writeBack ->
            update {
                if (edit.customLyricsPath.isNotBlank() &&
                    edit.customLyricsPath != audio.getTagOverride(track.identityKey)?.customLyricsPath
                ) {
                    val uri = Uri.parse(edit.customLyricsPath)
                    require(uri.scheme == "content")
                    val content = app.contentResolver.openInputStream(uri)?.bufferedReader()?.use {
                        val chars = CharArray(512 * 1024 + 1)
                        var used = 0
                        while (used < chars.size) {
                            val n = it.read(chars, used, chars.size - used)
                            if (n < 0) break
                            used += n
                        }
                        require(used < chars.size)
                        String(chars, 0, used)
                    }
                    require(!content.isNullOrBlank())
                    app.repository.updateTrackLyrics(track.identityKey, content)
                    val prefs = app.repository.loadLyricsPrefs()
                    app.repository.saveLyricsPrefs(prefs.bindLocalLyrics(track.identityKey, edit.customLyricsPath))
                }
                audio.saveTagAndOptionallyWriteFile(edit, track.uri, writeBack)
            }
        },
        onResetOverride = {
            update(close = true) {
                audio.removeTagOverride(track.identityKey)
                TagWriteResult(TagWriteStatus.SAVED_INTERNAL_ONLY, "已恢复曲库原始标签")
            }
        },
        onRestoreBackup = { update { SafeTagFileWriter.restoreFromBackup(track.uri) } },
    )
}

@Composable
fun SmartDuplicates(tracks: List<TrackItem>, onBack: () -> Unit, onRemove: (List<TrackItem>) -> Unit) {
    val groups by produceState<List<SmartDuplicateGroup>>(emptyList(), tracks) {
        value = withContext(Dispatchers.Default) { SmartDuplicateAnalyzer.analyze(tracks) }
    }
    SmartDuplicateManagerScreen(groups, onBack) { _, _, removed -> onRemove(removed) }
}
