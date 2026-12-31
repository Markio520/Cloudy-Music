package com.markio520.cloudymusic.data.update

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInfo
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import android.os.StatFs
import android.os.storage.StorageManager
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.security.MessageDigest

/** Progress of a download → verify → install run, for the 正在更新 dialog (preview b3). */
sealed interface UpdateInstallProgress {
    data class Downloading(val bytes: Long, val total: Long) : UpdateInstallProgress
    data object Verifying : UpdateInstallProgress

    /** The system's own installer is asking the user. */
    data object HandedToInstaller : UpdateInstallProgress
    data class Failed(val reason: String) : UpdateInstallProgress
}

/** A reason that is shown as it is. */
class UpdateInstallException(message: String) : Exception(message)

/** Opens a download; faked in tests. */
fun interface UpdateDownload {
    @Throws(IOException::class)
    fun open(url: String): InputStream
}

/** What an APK file says about itself. */
data class ApkFacts(val applicationId: String, val versionCode: Long, val signingCertSha256: Set<String>)

@SuppressLint("UsableSpace")
private fun allocatableSpaceBytes(dir: File, storageManager: StorageManager? = null): Long {
    if (storageManager != null) {
        val allocatable = runCatching { storageManager.getAllocatableBytes(storageManager.getUuidForPath(dir)) }.getOrNull()
        if (allocatable != null) return allocatable
    }
    return runCatching { StatFs(dir.path).availableBytes }.getOrElse { dir.usableSpace }
}

/** Downloads the whole package into [target] and checks length and digest; nothing partial is ever left behind. */
suspend fun downloadUpdate(
    manifest: UpdateManifest,
    target: File,
    download: UpdateDownload,
    storageManager: StorageManager? = null,
    onProgress: (UpdateInstallProgress) -> Unit,
) = withContext(Dispatchers.IO) {
    var whole = false
    try {
        target.parentFile?.mkdirs()
        val available = target.parentFile?.let { allocatableSpaceBytes(it, storageManager) } ?: 0L
        if (available < manifest.size) throw UpdateInstallException("手机剩余空间不足")
        val digest = MessageDigest.getInstance("SHA-256")
        var bytes = 0L
        var reported = -1L
        download.open(manifest.url).use { input ->
            target.outputStream().use { output ->
                val buffer = ByteArray(64 * 1024)
                while (true) {
                    currentCoroutineContext().ensureActive()
                    val count = input.read(buffer)
                    if (count < 0) break
                    bytes += count
                    if (bytes > manifest.size) throw UpdateInstallException("下载的安装包大小不对")
                    digest.update(buffer, 0, count)
                    output.write(buffer, 0, count)
                    val percent = bytes * 100 / manifest.size
                    if (percent != reported) {
                        reported = percent
                        onProgress(UpdateInstallProgress.Downloading(bytes, manifest.size))
                    }
                }
            }
        }
        onProgress(UpdateInstallProgress.Verifying)
        if (bytes != manifest.size) throw UpdateInstallException("下载的安装包不完整")
        if (digest.digest().toHex() != manifest.sha256) throw UpdateInstallException("安装包校验没有通过")
        whole = true
    } finally {
        if (!whole) target.delete()
    }
}

/** Why [apk] must not be installed over this app, or null when it is the package the signed manifest describes. */
fun apkProblem(apk: ApkFacts?, manifest: UpdateManifest, installed: ApkFacts): String? = when {
    apk == null -> "安装包无法读取"
    apk.applicationId != manifest.applicationId || apk.applicationId != installed.applicationId -> "安装包不属于本应用"
    apk.versionCode != manifest.versionCode.toLong() || apk.versionCode <= installed.versionCode -> "安装包版本不对"
    apk.signingCertSha256 != setOf(manifest.signingCertSha256) || apk.signingCertSha256 != installed.signingCertSha256 ->
        "安装包签名与本应用不一致"
    else -> null
}

private fun ByteArray.toHex() = joinToString("") { "%02x".format(it) }

/**
 * Full-package update (patches are not applied yet): download into the cache, check it against the signed
 * manifest and the installed app, then hand it to the system installer, which asks the user itself.
 */
class ApkUpdateInstaller(private val context: Context, private val download: UpdateDownload) {
    private val packages get() = context.packageManager

    /** Android's per-app 「安装未知应用」 switch. */
    fun mayInstall(): Boolean = packages.canRequestPackageInstalls()

    suspend fun install(manifest: UpdateManifest, onProgress: (UpdateInstallProgress) -> Unit) {
        val apk = File(File(context.cacheDir, "updates"), "update.apk")
        try {
            downloadUpdate(manifest, apk, download, context.getSystemService(StorageManager::class.java), onProgress)
            withContext(Dispatchers.IO) {
                val installed = checkNotNull(facts(packages.getPackageInfo(context.packageName, PackageManager.GET_SIGNING_CERTIFICATES)))
                // Android 9 reads the certificates of a file only when the old flag is there too.
                @Suppress("DEPRECATION")
                val offered = packages.getPackageArchiveInfo(
                    apk.path, PackageManager.GET_SIGNING_CERTIFICATES or PackageManager.GET_SIGNATURES,
                )
                apkProblem(facts(offered), manifest, installed)?.let { throw UpdateInstallException(it) }
            }
            handOver(apk) { onProgress(UpdateInstallProgress.HandedToInstaller) }
        } finally {
            withContext(Dispatchers.IO + kotlinx.coroutines.NonCancellable) { apk.delete() }
        }
    }

    private fun facts(info: PackageInfo?): ApkFacts? {
        val signing = info?.signingInfo ?: return null
        val certificates = if (signing.hasMultipleSigners()) signing.apkContentsSigners else signing.signingCertificateHistory.takeLast(1).toTypedArray()
        return ApkFacts(
            info.packageName,
            info.longVersionCode,
            certificates.map { MessageDigest.getInstance("SHA-256").digest(it.toByteArray()).toHex() }.toSet(),
        )
    }

    /** Returns when the user refused or the installer failed; on success the system ends this process. */
    private suspend fun handOver(apk: File, onAsked: () -> Unit) {
        val installer = packages.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(context.packageName)
            setSize(apk.length())
        }
        val id = withContext(Dispatchers.IO) { installer.createSession(params) }
        val finished = CompletableDeferred<Pair<Int, String?>>()
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
                if (status != PackageInstaller.STATUS_PENDING_USER_ACTION) {
                    finished.complete(status to intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE))
                    return
                }
                @Suppress("DEPRECATION")
                val ask = if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java)
                else intent.getParcelableExtra(Intent.EXTRA_INTENT)
                onAsked()
                runCatching { context.startActivity(checkNotNull(ask).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
                    .onFailure { finished.complete(PackageInstaller.STATUS_FAILURE to null) }
            }
        }
        val action = "${context.packageName}.UPDATE_STATUS"
        ContextCompat.registerReceiver(context, receiver, IntentFilter(action), ContextCompat.RECEIVER_NOT_EXPORTED)
        try {
            // The installer adds the result to this intent, so it has to stay mutable; it can only reach this app.
            val mutable = if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0
            val result = PendingIntent.getBroadcast(
                context, id, Intent(action).setPackage(context.packageName), PendingIntent.FLAG_UPDATE_CURRENT or mutable,
            )
            withContext(Dispatchers.IO) {
                installer.openSession(id).use { session ->
                    session.openWrite("base.apk", 0, apk.length()).use { output ->
                        apk.inputStream().use { it.copyTo(output) }
                        session.fsync(output)
                    }
                    session.commit(result.intentSender)
                }
            }
            val (status, _) = finished.await()
            when (status) {
                PackageInstaller.STATUS_SUCCESS -> Unit
                PackageInstaller.STATUS_FAILURE_ABORTED -> throw UpdateInstallException("已取消安装，现有版本不变")
                PackageInstaller.STATUS_FAILURE_STORAGE -> throw UpdateInstallException("手机剩余空间不足")
                PackageInstaller.STATUS_FAILURE_CONFLICT, PackageInstaller.STATUS_FAILURE_INCOMPATIBLE ->
                    throw UpdateInstallException("安装包与本机已装的版本冲突")
                else -> throw UpdateInstallException("系统没有完成安装")
            }
        } finally {
            runCatching { installer.abandonSession(id) }
            runCatching { context.unregisterReceiver(receiver) }
        }
    }
}
