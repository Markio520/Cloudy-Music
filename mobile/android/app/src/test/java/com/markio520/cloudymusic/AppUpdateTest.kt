package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.update.ApkFacts
import com.markio520.cloudymusic.data.update.UpdateInstallException
import com.markio520.cloudymusic.data.update.UpdateInstallProgress
import com.markio520.cloudymusic.data.update.UpdateManifest
import com.markio520.cloudymusic.data.update.apkProblem
import com.markio520.cloudymusic.data.update.downloadUpdate
import com.markio520.cloudymusic.ui.screens.withUpdateNotes
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import java.io.File
import java.nio.file.Files
import java.security.MessageDigest
import com.markio520.cloudymusic.data.docs.ChangelogEntry
import com.markio520.cloudymusic.data.update.Ed25519
import com.markio520.cloudymusic.data.update.HttpResponse
import com.markio520.cloudymusic.data.update.InstalledApp
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateChecker
import com.markio520.cloudymusic.data.update.UpdateEndpoints
import com.markio520.cloudymusic.data.update.UpdateHttp
import com.markio520.cloudymusic.data.update.UpdateManifestException
import com.markio520.cloudymusic.data.update.UpdateManifestParser
import com.markio520.cloudymusic.data.update.UpdateRules
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.IOException
import java.security.KeyPairGenerator
import java.security.Signature
import java.util.Base64

class AppUpdateTest {

    private fun hex(c: Char) = c.toString().repeat(64)
    private val installedSha = hex('a')

    private fun manifestJson(
        versionCode: Int = 2,
        applicationId: String = "com.markio520.cloudymusic",
        minSdk: Int = 28,
        abi: String = "universal",
        deltas: String = """[{"fromVersionCode":1,"fromApkSha256":"$installedSha","algorithm":"bsdiff",
            "url":"https://example.org/1-2.patch","size":2516582,"sha256":"${hex('c')}"}]""",
        notes: String = """["播放页新增换场景动效","设置页精简","修复歌词偶尔不同步"]""",
    ) = """
        {"schemaVersion":1,"applicationId":"$applicationId","versionCode":$versionCode,"versionName":"1.0.$versionCode",
         "minSdk":$minSdk,"abi":"$abi","url":"https://example.org/cloudy-1.0.$versionCode.apk","size":40474214,
         "sha256":"${hex('b')}","signingCertSha256":"${hex('d').uppercase()}","notes":$notes,"deltas":$deltas}
    """.trimIndent()

    private val installed = InstalledApp("com.markio520.cloudymusic", 1, 34, listOf("arm64-v8a", "armeabi-v7a"))

    private class FakeHttp(val responses: Map<String, () -> HttpResponse>) : UpdateHttp {
        val requested = mutableListOf<String>()
        override fun get(url: String, maxBytes: Int): HttpResponse {
            requested += url
            return responses[url]?.invoke() ?: HttpResponse(404)
        }
    }

    private fun checker(
        http: UpdateHttp,
        key: String = "",
        consent: Boolean = true,
        apkSha: String? = installedSha,
    ) = UpdateChecker(http, key, installed, { consent }, { apkSha })

    // ---- manifest parsing ----

    @Test
    fun parsesAllFields() {
        val m = UpdateManifestParser.parse(manifestJson().toByteArray())
        assertEquals(1, m.schemaVersion)
        assertEquals(2, m.versionCode)
        assertEquals("1.0.2", m.versionName)
        assertEquals("universal", m.abi)
        assertEquals(40474214L, m.size)
        assertEquals(hex('d'), m.signingCertSha256) // normalised to lower case
        assertEquals(listOf("播放页新增换场景动效", "设置页精简", "修复歌词偶尔不同步"), m.notes)
        assertEquals(1, m.deltas.size)
        assertEquals("bsdiff", m.deltas[0].algorithm)
        assertEquals(1, m.deltas[0].fromVersionCode)
    }

    @Test
    fun notesMayBeAString() {
        val m = UpdateManifestParser.parse(manifestJson(notes = "\"- 一\\n- 二\"").toByteArray())
        assertEquals(listOf("一", "二"), m.notes)
    }

    @Test
    fun rejectsMalformedManifests() {
        val bad = listOf(
            "not json",
            manifestJson().replace("\"schemaVersion\":1", "\"schemaVersion\":2"),
            manifestJson().replace("https://example.org/cloudy", "http://example.org/cloudy"),
            manifestJson().replace("\"sha256\":\"${hex('b')}\"", "\"sha256\":\"abc\""),
            manifestJson().replace("\"versionCode\":2,", ""),
        )
        bad.forEach {
            try {
                UpdateManifestParser.parse(it.toByteArray())
                fail("accepted: $it")
            } catch (_: UpdateManifestException) {
            }
        }
    }

    // ---- version comparison / compatibility ----

    @Test
    fun versionCodeDecidesNewer() {
        val m = UpdateManifestParser.parse(manifestJson(versionCode = 5).toByteArray())
        assertTrue(UpdateRules.isNewer(m, 4))
        assertFalse(UpdateRules.isNewer(m, 5))
        assertFalse(UpdateRules.isNewer(m, 6))
    }

    @Test
    fun compatibilityChecksSdkAndAbi() {
        val universal = UpdateManifestParser.parse(manifestJson(minSdk = 30).toByteArray())
        assertTrue(UpdateRules.isCompatible(universal, 30, listOf("x86_64")))
        assertFalse(UpdateRules.isCompatible(universal, 29, listOf("x86_64")))
        val arm = UpdateManifestParser.parse(manifestJson(abi = "arm64-v8a").toByteArray())
        assertTrue(UpdateRules.isCompatible(arm, 34, listOf("arm64-v8a")))
        assertFalse(UpdateRules.isCompatible(arm, 34, listOf("x86_64")))
    }

    // ---- delta matching ----

    @Test
    fun deltaMustMatchVersionDigestAndAlgorithm() {
        val deltas = """[
            {"fromVersionCode":1,"fromApkSha256":"$installedSha","algorithm":"bsdiff","url":"https://e.org/a","size":3000000,"sha256":"${hex('1')}"},
            {"fromVersionCode":1,"fromApkSha256":"$installedSha","algorithm":"bsdiff","url":"https://e.org/b","size":2000000,"sha256":"${hex('2')}"},
            {"fromVersionCode":1,"fromApkSha256":"$installedSha","algorithm":"xdelta","url":"https://e.org/c","size":1000,"sha256":"${hex('3')}"},
            {"fromVersionCode":1,"fromApkSha256":"${hex('f')}","algorithm":"bsdiff","url":"https://e.org/d","size":1000,"sha256":"${hex('4')}"},
            {"fromVersionCode":0,"fromApkSha256":"$installedSha","algorithm":"bsdiff","url":"https://e.org/e","size":1000,"sha256":"${hex('5')}"},
            {"fromVersionCode":1,"fromApkSha256":"$installedSha","algorithm":"bsdiff","url":"https://e.org/f","size":50000000,"sha256":"${hex('6')}"}
        ]"""
        val m = UpdateManifestParser.parse(manifestJson(deltas = deltas).toByteArray())
        assertEquals("https://e.org/b", UpdateRules.matchingDelta(m, 1, installedSha)?.url)
        assertEquals("https://e.org/b", UpdateRules.matchingDelta(m, 1, installedSha.uppercase())?.url)
        assertNull(UpdateRules.matchingDelta(m, 1, null)) // split install / unreadable APK → full package
        assertNull(UpdateRules.matchingDelta(m, 1, hex('9')))
        assertNull(UpdateRules.matchingDelta(m, 2, installedSha))
    }

    @Test
    fun formatsMegabytes() {
        assertEquals("2.4 MB", UpdateRules.formatMb(2_516_582))
        assertEquals("38.6 MB", UpdateRules.formatMb(40_474_214))
    }

    // ---- Ed25519 ----

    private fun hexBytes(s: String) = ByteArray(s.length / 2) { s.substring(it * 2, it * 2 + 2).toInt(16).toByte() }

    @Test
    fun ed25519Rfc8032Vector() {
        // RFC 8032 §7.1 TEST 1 (empty message) and TEST 2 (one byte).
        val pk1 = hexBytes("d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")
        val sig1 = hexBytes(
            "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b",
        )
        assertTrue(Ed25519.verify(pk1, ByteArray(0), sig1))
        assertFalse(Ed25519.verify(pk1, byteArrayOf(0), sig1))
        val pk2 = hexBytes("3d4017c3e843895a92b70aa74d1b7ebc9c982ccf2ec4968cc0cd55f12af4660c")
        val sig2 = hexBytes(
            "92a009a9f0d4cab8720e820b5f642540a2b27b5416503f8fb3762223ebdb69da085ac1e43e15996e458f3613d0f11d8c387b2eaeb4302aeeb00d291612bb0c00",
        )
        assertTrue(Ed25519.verify(pk2, byteArrayOf(0x72), sig2))
    }

    /** Test release key made with the JDK; the app verifies with its own implementation. */
    private class TestKey {
        private val pair = KeyPairGenerator.getInstance("Ed25519").generateKeyPair()
        val publicBase64: String = Base64.getEncoder().encodeToString(pair.public.encoded.takeLast(32).toByteArray())
        fun sign(bytes: ByteArray): ByteArray = Signature.getInstance("Ed25519").run {
            initSign(pair.private)
            update(bytes)
            sign()
        }
        fun sigFile(bytes: ByteArray) = (Base64.getEncoder().encodeToString(sign(bytes)) + "\n").toByteArray()
    }

    @Test
    fun ed25519VerifiesJdkSignatures() {
        val key = TestKey()
        val pk = UpdateChecker.decodeKey(key.publicBase64)!!
        val msg = manifestJson().toByteArray()
        val sig = key.sign(msg)
        assertTrue(Ed25519.verify(pk, msg, sig))
        val tampered = msg.copyOf().also { it[10] = (it[10] + 1).toByte() }
        assertFalse(Ed25519.verify(pk, tampered, sig))
        val badSig = sig.copyOf().also { it[0] = (it[0].toInt() xor 1).toByte() }
        assertFalse(Ed25519.verify(pk, msg, badSig))
        assertFalse(Ed25519.verify(UpdateChecker.decodeKey(TestKey().publicBase64)!!, msg, sig))
    }

    // ---- checker behaviour over a fake HTTP layer ----

    @Test
    fun notFoundMeansUpToDate() {
        val http = FakeHttp(emptyMap())
        assertEquals(UpdateCheckResult.UpToDate, checker(http).check())
        assertEquals(listOf(UpdateEndpoints.MANIFEST_URL), http.requested)
    }

    @Test
    fun networkErrorAndServerErrorFail() {
        val down = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { throw IOException("offline") }))
        assertTrue(checker(down).check() is UpdateCheckResult.Failed)
        val broken = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(500) }))
        assertTrue(checker(broken).check() is UpdateCheckResult.Failed)
    }

    @Test
    fun noConsentMeansNoRequest() {
        val http = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, manifestJson().toByteArray()) }))
        assertEquals(UpdateCheckResult.NotAllowed, checker(http, consent = false).check())
        assertTrue(http.requested.isEmpty())
    }

    @Test
    fun withoutKeyUpdateIsShownButUnverified() {
        val http = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, manifestJson().toByteArray()) }))
        val c = checker(http)
        assertFalse(c.hasPublicKey)
        val r = c.check() as UpdateCheckResult.Available
        assertFalse(r.verified)
        assertEquals("1.0.2", r.manifest.versionName)
        assertEquals(2516582L, r.delta?.size)
        assertEquals(listOf(UpdateEndpoints.MANIFEST_URL), http.requested) // no .sig fetched without a key
    }

    @Test
    fun olderOrForeignOrIncompatibleManifests() {
        fun run(json: String) = checker(FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, json.toByteArray()) }))).check()
        assertEquals(UpdateCheckResult.UpToDate, run(manifestJson(versionCode = 1)))
        assertEquals(UpdateCheckResult.UpToDate, run(manifestJson(minSdk = 35)))
        assertEquals(UpdateCheckResult.UpToDate, run(manifestJson(abi = "x86_64")))
        assertTrue(run(manifestJson(applicationId = "com.example.other")) is UpdateCheckResult.Failed)
        assertTrue(run("{}") is UpdateCheckResult.Failed)
    }

    @Test
    fun noDeltaWhenApkDigestUnknown() {
        val http = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, manifestJson().toByteArray()) }))
        val r = checker(http, apkSha = null).check() as UpdateCheckResult.Available
        assertNull(r.delta)
    }

    @Test
    fun withKeyValidSignatureIsVerified() {
        val key = TestKey()
        val bytes = manifestJson().toByteArray()
        val http = FakeHttp(
            mapOf(
                UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, bytes) },
                UpdateEndpoints.SIGNATURE_URL to { HttpResponse(200, key.sigFile(bytes)) },
            ),
        )
        val r = checker(http, key = key.publicBase64).check() as UpdateCheckResult.Available
        assertTrue(r.verified)
    }

    @Test
    fun withKeyBadOrMissingSignatureFails() {
        val key = TestKey()
        val bytes = manifestJson().toByteArray()
        val otherKey = TestKey()
        val wrong = FakeHttp(
            mapOf(
                UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, bytes) },
                UpdateEndpoints.SIGNATURE_URL to { HttpResponse(200, otherKey.sigFile(bytes)) },
            ),
        )
        assertTrue(checker(wrong, key = key.publicBase64).check() is UpdateCheckResult.Failed)
        val missing = FakeHttp(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, bytes) }))
        assertTrue(checker(missing, key = key.publicBase64).check() is UpdateCheckResult.Failed)
        val garbage = FakeHttp(
            mapOf(
                UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, bytes) },
                UpdateEndpoints.SIGNATURE_URL to { HttpResponse(200, "not base64!".toByteArray()) },
            ),
        )
        assertTrue(checker(garbage, key = key.publicBase64).check() is UpdateCheckResult.Failed)
        // Still 404 → up to date, signature not requested.
        val none = FakeHttp(emptyMap())
        assertEquals(UpdateCheckResult.UpToDate, checker(none, key = key.publicBase64).check())
        assertEquals(listOf(UpdateEndpoints.MANIFEST_URL), none.requested)
    }

    @Test
    fun malformedKeyIsTreatedAsNoKey() {
        assertNull(UpdateChecker.decodeKey(""))
        assertNull(UpdateChecker.decodeKey("abc"))
        assertNull(UpdateChecker.decodeKey(Base64.getEncoder().encodeToString(ByteArray(31))))
    }

    @Test
    fun failuresSayWhetherNetworkOrSignature() {
        val key = TestKey()
        val bytes = manifestJson().toByteArray()
        fun step(responses: Map<String, () -> HttpResponse>) =
            (checker(FakeHttp(responses), key = key.publicBase64).check() as UpdateCheckResult.Failed).step
        assertEquals(UpdateCheckResult.FailedStep.NETWORK, step(mapOf(UpdateEndpoints.MANIFEST_URL to { throw IOException() })))
        assertEquals(UpdateCheckResult.FailedStep.NETWORK, step(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(503) })))
        assertEquals(UpdateCheckResult.FailedStep.SIGNATURE, step(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, bytes) })))
        assertEquals(
            UpdateCheckResult.FailedStep.MANIFEST,
            step(mapOf(UpdateEndpoints.MANIFEST_URL to { HttpResponse(200, "{}".toByteArray()) }, UpdateEndpoints.SIGNATURE_URL to { HttpResponse(200, key.sigFile("{}".toByteArray())) })),
        )
    }

    @Test
    fun unverifiedNotesStayOutOfTheChangelog() {
        val bundled = listOf(ChangelogEntry("1.0.0", listOf("首个版本")))
        val manifest = UpdateManifestParser.parse(manifestJson().toByteArray())
        assertEquals(bundled, withUpdateNotes(bundled, UpdateCheckResult.Available(manifest, verified = false, delta = null)))
        val merged = withUpdateNotes(bundled, UpdateCheckResult.Available(manifest, verified = true, delta = null))
        assertEquals(listOf("1.0.2", "1.0.0"), merged.map { it.version })
        assertEquals(merged, withUpdateNotes(merged, UpdateCheckResult.Available(manifest, verified = true, delta = null)))
    }

    // ---- installing ----

    private val apk = ByteArray(200_000) { (it % 251).toByte() }

    private fun manifestFor(bytes: ByteArray, sha: String = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }) =
        UpdateManifestParser.parse(manifestJson().toByteArray()).copy(size = bytes.size.toLong(), sha256 = sha)

    private fun withTarget(block: suspend (File) -> Unit) {
        val dir = Files.createTempDirectory("update").toFile()
        try {
            runBlocking { block(File(dir, "updates/update.apk")) }
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun wholePackageIsKeptWhenSizeAndDigestMatch() = withTarget { target ->
        val seen = mutableListOf<UpdateInstallProgress>()
        downloadUpdate(manifestFor(apk), target, { apk.inputStream() }) { seen += it }
        assertArrayEquals(apk, target.readBytes())
        assertEquals(UpdateInstallProgress.Downloading(apk.size.toLong(), apk.size.toLong()), seen[seen.size - 2])
        assertEquals(UpdateInstallProgress.Verifying, seen.last())
    }

    @Test
    fun brokenDownloadsLeaveNothingBehind() = withTarget { target ->
        suspend fun reason(manifest: UpdateManifest, body: ByteArray): String? {
            val error = runCatching { downloadUpdate(manifest, target, { body.inputStream() }) {} }.exceptionOrNull()
            assertFalse(target.exists())
            return (error as UpdateInstallException).message
        }
        assertEquals("安装包校验没有通过", reason(manifestFor(apk, sha = hex('0')), apk))
        assertEquals("下载的安装包不完整", reason(manifestFor(apk), apk.copyOf(1000)))
        assertEquals("下载的安装包大小不对", reason(manifestFor(apk), apk + 1))
        assertTrue(runCatching { downloadUpdate(manifestFor(apk), target, { throw IOException("断网") }) {} }.exceptionOrNull() is IOException)
        assertFalse(target.exists())
    }

    @Test
    fun onlyTheDescribedPackageOfThisAppIsInstalled() {
        val manifest = manifestFor(apk)
        val here = ApkFacts("com.markio520.cloudymusic", 1, setOf(hex('d')))
        val good = here.copy(versionCode = 2)
        assertNull(apkProblem(good, manifest, here))
        assertEquals("安装包无法读取", apkProblem(null, manifest, here))
        assertEquals("安装包不属于本应用", apkProblem(good.copy(applicationId = "com.example"), manifest, here))
        assertEquals("安装包版本不对", apkProblem(good.copy(versionCode = 3), manifest, here))
        assertEquals("安装包版本不对", apkProblem(good, manifest, here.copy(versionCode = 2)))
        assertEquals("安装包签名与本应用不一致", apkProblem(good.copy(signingCertSha256 = setOf(hex('e'))), manifest, here))
        // Even a certificate the manifest names must be the one this install carries.
        assertEquals("安装包签名与本应用不一致", apkProblem(good, manifest, here.copy(signingCertSha256 = setOf(hex('e')))))
        assertEquals("安装包签名与本应用不一致", apkProblem(good.copy(signingCertSha256 = setOf(hex('d'), hex('e'))), manifest, here))
    }
}
