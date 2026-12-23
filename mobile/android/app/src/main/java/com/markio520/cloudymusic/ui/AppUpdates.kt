package com.markio520.cloudymusic.ui

import android.os.Build
import com.markio520.cloudymusic.BuildConfig
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.update.InstalledApp
import com.markio520.cloudymusic.data.update.PendingSigningKeyInstaller
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateChecker
import com.markio520.cloudymusic.data.update.UpdateEndpoints
import com.markio520.cloudymusic.data.update.UpdateInstaller
import com.markio520.cloudymusic.data.update.UrlConnectionUpdateHttp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.security.MessageDigest

/** 关于 → 检查更新 row state. */
sealed interface UpdateUiState {
    data object Idle : UpdateUiState
    data object Checking : UpdateUiState
    data object UpToDate : UpdateUiState
    data object Failed : UpdateUiState
    data class Available(val result: UpdateCheckResult.Available) : UpdateUiState
}

/**
 * Drives 检查更新: one request per tap, no polling, nothing before consent. Installing is stubbed
 * ([PendingSigningKeyInstaller]); 立即更新 opens the release page until the signing key exists.
 */
class AppUpdates(
    private val app: CloudyApp,
    private val scope: CoroutineScope,
    private val installer: UpdateInstaller = PendingSigningKeyInstaller,
) {
    private val checker by lazy {
        UpdateChecker(
            http = UrlConnectionUpdateHttp("CloudyMusic-Android/${BuildConfig.VERSION_NAME}"),
            publicKeyBase64 = BuildConfig.UPDATE_PUBLIC_KEY,
            installed = InstalledApp(
                applicationId = BuildConfig.APPLICATION_ID,
                versionCode = BuildConfig.VERSION_CODE,
                sdkInt = Build.VERSION.SDK_INT,
                supportedAbis = Build.SUPPORTED_ABIS.toList(),
            ),
            consentGranted = { app.consent.isAccepted },
            installedApkSha256 = ::baseApkSha256,
        )
    }

    private val _state = MutableStateFlow<UpdateUiState>(UpdateUiState.Idle)
    val state: StateFlow<UpdateUiState> = _state.asStateFlow()

    private val _dialog = MutableStateFlow(false)
    val dialogOpen: StateFlow<Boolean> = _dialog.asStateFlow()

    /** Tap on 检查更新: re-open the dialog for a found update, otherwise (re)check. */
    fun onCheckTapped() {
        when (_state.value) {
            is UpdateUiState.Available -> _dialog.value = true
            UpdateUiState.Checking -> Unit
            else -> check()
        }
    }

    private fun check() {
        if (!app.consent.isAccepted) return
        _state.value = UpdateUiState.Checking
        scope.launch {
            val result = withContext(Dispatchers.IO) { checker.check() }
            _state.value = when (result) {
                is UpdateCheckResult.Available -> UpdateUiState.Available(result)
                UpdateCheckResult.UpToDate -> UpdateUiState.UpToDate
                UpdateCheckResult.NotAllowed -> UpdateUiState.Idle
                is UpdateCheckResult.Failed -> UpdateUiState.Failed
            }
            if (result is UpdateCheckResult.Available) _dialog.value = true
        }
    }

    fun dismissDialog() {
        _dialog.value = false
    }

    /**
     * 立即更新. Returns the page to open in the browser when the update cannot be installed in-app
     * (unverified manifest, or the installer still waiting for the release key).
     */
    fun startUpdate(): String? {
        _dialog.value = false
        val available = (_state.value as? UpdateUiState.Available)?.result ?: return null
        if (!available.verified || !installer.isAvailable(available)) return UpdateEndpoints.RELEASES_PAGE
        scope.launch { installer.install(available) {} }
        return null
    }

    private fun baseApkSha256(): String? = runCatching {
        val info = app.applicationInfo
        if (!info.splitSourceDirs.isNullOrEmpty()) return null
        val digest = MessageDigest.getInstance("SHA-256")
        File(info.sourceDir).inputStream().use { input ->
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                digest.update(buf, 0, n)
            }
        }
        digest.digest().joinToString("") { "%02x".format(it) }
    }.getOrNull()
}
