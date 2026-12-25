package com.markio520.cloudymusic.data.update

import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale

/**
 * Android update manifest `update-android.json` (docs/desktop/updates.md「Android 预留协议」), published as a
 * GitHub Release asset next to its detached Ed25519 signature `update-android.json.sig`.
 */
object UpdateEndpoints {
    const val MANIFEST_NAME = "update-android.json"
    const val SIGNATURE_NAME = "$MANIFEST_NAME.sig"
    const val MANIFEST_URL = "https://github.com/Markio520/Cloudy-Music/releases/latest/download/$MANIFEST_NAME"
    const val SIGNATURE_URL = "https://github.com/Markio520/Cloudy-Music/releases/latest/download/$SIGNATURE_NAME"
    const val RELEASES_PAGE = "https://github.com/Markio520/Cloudy-Music/releases/latest"
    const val SUPPORTED_SCHEMA = 1

    /** Patch formats a manifest may name; the installer still takes the whole package (decisions 21–23). */
    val SUPPORTED_DELTA_ALGORITHMS = setOf("bsdiff")
}

data class UpdateDelta(
    val fromVersionCode: Int,
    val fromApkSha256: String,
    val algorithm: String,
    val url: String,
    val size: Long,
    val sha256: String,
)

data class UpdateManifest(
    val schemaVersion: Int,
    val applicationId: String,
    val versionCode: Int,
    val versionName: String,
    val minSdk: Int,
    /** ABI of the APK, or `universal`. */
    val abi: String,
    val url: String,
    val size: Long,
    val sha256: String,
    val signingCertSha256: String,
    val notes: List<String>,
    val deltas: List<UpdateDelta>,
)

class UpdateManifestException(message: String) : Exception(message)

object UpdateManifestParser {
    private val HEX64 = Regex("^[0-9a-f]{64}$")

    /** Parses and validates the raw manifest bytes; throws [UpdateManifestException] on anything malformed. */
    fun parse(bytes: ByteArray): UpdateManifest {
        val json = runCatching { JSONObject(String(bytes, Charsets.UTF_8)) }
            .getOrElse { throw UpdateManifestException("清单不是有效的 JSON") }
        fun str(obj: JSONObject, key: String): String {
            if (!obj.has(key) || obj.isNull(key)) throw UpdateManifestException("缺少字段 $key")
            return obj.get(key) as? String ?: throw UpdateManifestException("字段 $key 类型错误")
        }
        fun int(obj: JSONObject, key: String): Int {
            val v = obj.opt(key) as? Number ?: throw UpdateManifestException("缺少字段 $key")
            if (v.toDouble() != v.toLong().toDouble() || v.toLong() !in 0..Int.MAX_VALUE) throw UpdateManifestException("字段 $key 无效")
            return v.toInt()
        }
        fun long(obj: JSONObject, key: String): Long {
            val v = obj.opt(key) as? Number ?: throw UpdateManifestException("缺少字段 $key")
            if (v.toLong() <= 0L) throw UpdateManifestException("字段 $key 无效")
            return v.toLong()
        }
        fun hash(obj: JSONObject, key: String): String {
            val v = str(obj, key).lowercase(Locale.ROOT).replace(":", "")
            if (!HEX64.matches(v)) throw UpdateManifestException("字段 $key 不是 SHA-256")
            return v
        }
        fun https(obj: JSONObject, key: String): String {
            val v = str(obj, key)
            if (!v.startsWith("https://")) throw UpdateManifestException("字段 $key 必须是 HTTPS 地址")
            return v
        }

        val schema = int(json, "schemaVersion")
        if (schema != UpdateEndpoints.SUPPORTED_SCHEMA) throw UpdateManifestException("不支持的清单版本 $schema")
        val notes = when (val raw = json.opt("notes")) {
            null, JSONObject.NULL -> emptyList()
            is JSONArray -> (0 until raw.length()).map { raw.optString(it) }
            is String -> raw.lines()
            else -> throw UpdateManifestException("字段 notes 类型错误")
        }.map { it.trim().removePrefix("-").removePrefix("·").removePrefix("•").trim() }.filter { it.isNotEmpty() }
        val deltas = when (val raw = json.opt("deltas")) {
            null, JSONObject.NULL -> emptyList()
            is JSONArray -> (0 until raw.length()).map { i ->
                val d = raw.optJSONObject(i) ?: throw UpdateManifestException("deltas[$i] 类型错误")
                UpdateDelta(
                    fromVersionCode = int(d, "fromVersionCode"),
                    fromApkSha256 = hash(d, "fromApkSha256"),
                    algorithm = str(d, "algorithm"),
                    url = https(d, "url"),
                    size = long(d, "size"),
                    sha256 = hash(d, "sha256"),
                )
            }
            else -> throw UpdateManifestException("字段 deltas 类型错误")
        }
        return UpdateManifest(
            schemaVersion = schema,
            applicationId = str(json, "applicationId"),
            versionCode = int(json, "versionCode"),
            versionName = str(json, "versionName").ifBlank { throw UpdateManifestException("字段 versionName 为空") },
            minSdk = int(json, "minSdk"),
            abi = str(json, "abi"),
            url = https(json, "url"),
            size = long(json, "size"),
            sha256 = hash(json, "sha256"),
            signingCertSha256 = hash(json, "signingCertSha256"),
            notes = notes,
            deltas = deltas,
        )
    }
}

object UpdateRules {
    /** versionCode is the only ordering that matters; versionName is for display. */
    fun isNewer(manifest: UpdateManifest, installedVersionCode: Int): Boolean = manifest.versionCode > installedVersionCode

    fun isCompatible(manifest: UpdateManifest, sdkInt: Int, deviceAbis: List<String>): Boolean {
        if (sdkInt < manifest.minSdk) return false
        val abi = manifest.abi.trim()
        return abi.isEmpty() || abi.equals("universal", ignoreCase = true) || abi in deviceAbis
    }

    /**
     * The patch that applies to this exact install: same versionCode, same base-APK digest, a known algorithm
     * and actually smaller than the full APK. Null when [installedApkSha256] is unknown (split install,
     * unreadable APK) — the full package is used then.
     */
    fun matchingDelta(manifest: UpdateManifest, installedVersionCode: Int, installedApkSha256: String?): UpdateDelta? {
        val digest = installedApkSha256?.lowercase(Locale.ROOT) ?: return null
        return manifest.deltas
            .filter {
                it.fromVersionCode == installedVersionCode && it.fromApkSha256 == digest &&
                    it.algorithm.lowercase(Locale.ROOT) in UpdateEndpoints.SUPPORTED_DELTA_ALGORITHMS &&
                    it.size < manifest.size
            }
            .minByOrNull { it.size }
    }

    /** 「2.4 MB」: one decimal, binary megabytes. */
    fun formatMb(bytes: Long): String = String.format(Locale.ROOT, "%.1f MB", bytes / 1024.0 / 1024.0)
}
