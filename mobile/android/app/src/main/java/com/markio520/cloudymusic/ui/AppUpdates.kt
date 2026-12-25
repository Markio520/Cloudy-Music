package com.markio520.cloudymusic.ui

import android.os.Build
import com.markio520.cloudymusic.BuildConfig
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.update.ApkUpdateInstaller
import com.markio520.cloudymusic.data.update.InstalledApp
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateChecker
import com.markio520.cloudymusic.data.update.UpdateEndpoints
import com.markio520.cloudymusic.data.update.UpdateInstallException
import com.markio520.cloudymusic.data.update.UpdateInstallProgress
import com.markio520.cloudymusic.data.update.UrlConnectionUpdateHttp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException

/** 关于 → 检查更新 row state. */
sealed interface UpdateUiState {
    data object Idle : UpdateUiState
    data object Checking : UpdateUiState
    data object UpToDate : UpdateUiState
    data class Failed(val step: UpdateCheckResult.FailedStep) : UpdateUiState
    data class Available(val result: UpdateCheckResult.Available) : UpdateUiState
}

/** What the page has to do after 立即更新 / 前往下载 was tapped. */
sealed interface UpdateStep {
    data class OpenPage(val url: String) : UpdateStep

    /** 「安装未知应用」 is off for this app; ask for it, then call [AppUpdates.startUpdate] again. */
    data object AllowInstalling : UpdateStep
    data object Running : UpdateStep
}

/**
 * Drives 检查更新: one request per tap, no polling, nothing before consent. A manifest signed with the
 * release key is downloaded and installed here; without that key only the release page is opened.
 */
class AppUpdates(
    private val app: CloudyApp,
    private val scope: CoroutineScope,
) {
    private val http = UrlConnectionUpdateHttp("CloudyMusic-Android/${BuildConfig.VERSION_NAME}")
    private val checker by lazy {
        UpdateChecker(
            http = http,
            publicKeyBase64 = BuildConfig.UPDATE_PUBLIC_KEY,
            installed = InstalledApp(
                applicationId = BuildConfig.APPLICATION_ID,
                versionCode = BuildConfig.VERSION_CODE,
                sdkInt = Build.VERSION.SDK_INT,
                supportedAbis = Build.SUPPORTED_ABIS.toList(),
            ),
            consentGranted = { app.consent.isAccepted },
        )
    }
    private val installer = ApkUpdateInstaller(app, http::open)
    private var installJob: Job? = null

    private val _state = MutableStateFlow<UpdateUiState>(UpdateUiState.Idle)
    val state: StateFlow<UpdateUiState> = _state.asStateFlow()

    private val _dialog = MutableStateFlow(false)
    val dialogOpen: StateFlow<Boolean> = _dialog.asStateFlow()

    private val _install = MutableStateFlow<UpdateInstallProgress?>(null)
    /** Null while nothing is being installed. */
    val install: StateFlow<UpdateInstallProgress?> = _install.asStateFlow()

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
                is UpdateCheckResult.Failed -> UpdateUiState.Failed(result.step)
            }
            if (result is UpdateCheckResult.Available) _dialog.value = true
        }
    }

    fun dismissDialog() {
        _dialog.value = false
    }

    fun startUpdate(): UpdateStep {
        val available = (_state.value as? UpdateUiState.Available)?.result
        if (available?.verified != true) {
            _dialog.value = false
            return UpdateStep.OpenPage(UpdateEndpoints.RELEASES_PAGE)
        }
        if (!installer.mayInstall()) return UpdateStep.AllowInstalling
        _dialog.value = false
        if (installJob?.isActive == true) return UpdateStep.Running
        _install.value = UpdateInstallProgress.Downloading(0L, available.manifest.size)
        installJob = scope.launch {
            _install.value = try {
                installer.install(available.manifest) { if (isActive) _install.value = it }
                null
            } catch (e: CancellationException) {
                throw e
            } catch (e: UpdateInstallException) {
                UpdateInstallProgress.Failed(e.message.orEmpty())
            } catch (_: IOException) {
                UpdateInstallProgress.Failed("下载中断，请检查网络和剩余空间")
            } catch (_: Exception) {
                UpdateInstallProgress.Failed("系统没有完成安装")
            }
        }
        return UpdateStep.Running
    }

    /** 取消 while downloading, 关闭 after a failure. */
    fun cancelInstall() {
        installJob?.cancel()
        _install.value = null
    }
}
