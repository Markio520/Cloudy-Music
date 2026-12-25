package com.markio520.cloudymusic.ui.screens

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
    )
}

@Composable
fun SmartDuplicates(tracks: List<TrackItem>, onBack: () -> Unit, onPreview: (TrackItem) -> Unit, onRemove: (List<TrackItem>) -> Unit) {
    val groups by produceState<List<SmartDuplicateGroup>>(emptyList(), tracks) {
        value = withContext(Dispatchers.Default) { SmartDuplicateAnalyzer.analyze(tracks) }
    }
    SmartDuplicateManagerScreen(groups, onBack, { _, _, removed -> onRemove(removed) }, onRemove, onPreview)
}
