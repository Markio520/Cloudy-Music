package com.markio520.cloudymusic.data.security

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import com.markio520.cloudymusic.core.CloudDevice
import java.security.KeyStore
import java.security.KeyStoreException
import java.util.Base64
import javax.crypto.AEADBadTagException
import javax.crypto.BadPaddingException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class CorruptedCredential : Exception()

/** There is a saved login but not the key it was saved with, as after moving to another phone. */
internal class MissingDeviceKey : Exception()

internal enum class CredentialFailure {
    TEMPORARY, PERMANENT_KEY, CORRUPTED;

    companion object {
        fun classify(error: Throwable): CredentialFailure = when {
            error is MissingDeviceKey ||
                generateSequence(error) { it.cause }.take(8).any { it is KeyPermanentlyInvalidatedException } -> PERMANENT_KEY
            // Only an explicit decoding error or a direct authentication failure identifies bad data.
            error is CorruptedCredential || error is AEADBadTagException ||
                (error is BadPaddingException && error.cause == null) -> CORRUPTED
            else -> TEMPORARY
        }
    }
}

/** The key in the system's key store. */
internal interface DeviceKeys {
    /** Null when there is none. Throws when there is one that cannot be read. */
    fun find(): SecretKey?
    fun create(): SecretKey
    fun delete()
}

/** Where the encrypted login is kept. */
internal interface CredentialFile {
    fun read(name: String): String?
    fun write(values: Map<String, String?>): Boolean
}

/**
 * Protects Private Cloud device credentials with an AndroidKeyStore AES-256-GCM key.
 * Hardware backing depends on the device.
 */
class SecureCredentialStore internal constructor(private val keys: DeviceKeys, private val file: CredentialFile) {
    constructor(context: Context) : this(AndroidDeviceKeys, PrefsCredentialFile(context.applicationContext))

    private fun encrypt(plaintext: String, key: SecretKey): String {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, key)
        val iv = cipher.iv
        val ciphertext = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))
        val combined = ByteArray(1 + iv.size + ciphertext.size)
        combined[0] = iv.size.toByte()
        System.arraycopy(iv, 0, combined, 1, iv.size)
        System.arraycopy(ciphertext, 0, combined, 1 + iv.size, ciphertext.size)
        return Base64.getEncoder().encodeToString(combined)
    }

    private fun decrypt(encoded: String, key: SecretKey): String {
        val combined = try {
            Base64.getDecoder().decode(encoded)
        } catch (_: IllegalArgumentException) {
            throw CorruptedCredential()
        }
        if (combined.isEmpty()) throw CorruptedCredential()
        val ivLen = combined[0].toInt() and 0xFF
        if (ivLen == 0 || combined.size <= 1 + ivLen + 16) throw CorruptedCredential()
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, combined, 1, ivLen))
        val plaintext = cipher.doFinal(combined, 1 + ivLen, combined.size - 1 - ivLen)
        return String(plaintext, Charsets.UTF_8).ifBlank { throw CorruptedCredential() }
    }

    /**
     * What was saved before is replaced anyway, so a key that keeps failing is replaced as well.
     * Otherwise a damaged key would make every new login fail.
     */
    @Synchronized
    fun saveDevice(device: CloudDevice): Result<Unit> = runCatching {
        fun encrypted(key: SecretKey) = mapOf(
            KEY_BASE to encrypt(device.base, key),
            KEY_TOKEN to encrypt(device.token, key),
            KEY_LIBRARY to encrypt(device.library, key),
        )
        val attempt = { encrypted(keys.find() ?: keys.create()) }
        val values = runCatching(attempt).recoverCatching { attempt() }.getOrElse {
            keys.delete()
            encrypted(keys.create())
        }
        check(file.write(values))
    }

    @Synchronized
    fun loadDevice(): Result<CloudDevice?> = runCatching {
        val saved = ALL_KEYS.map(file::read)
        if (saved.all { it == null }) return@runCatching null
        try {
            val (base, token, library) = saved.map { it ?: throw CorruptedCredential() }
            val key = keys.find() ?: throw MissingDeviceKey()
            CloudDevice(decrypt(base, key), decrypt(token, key), decrypt(library, key))
        } catch (e: Exception) {
            // Kept after any other error, which may be gone at the next start.
            if (CredentialFailure.classify(e) != CredentialFailure.TEMPORARY) runCatching { clear() }
            throw e
        }
    }

    @Synchronized
    fun clearDevice(): Result<Unit> = runCatching { check(clear()) }

    private fun clear() = file.write(ALL_KEYS.associateWith { null })

    companion object {
        internal const val PREFS_NAME = "cloudy_secure_cloud_creds"
        private const val TRANSFORMATION = "AES/GCM/NoPadding"
        private const val KEY_BASE = "enc_base"
        private const val KEY_TOKEN = "enc_token"
        private const val KEY_LIBRARY = "enc_library"
        private val ALL_KEYS = listOf(KEY_BASE, KEY_TOKEN, KEY_LIBRARY)
    }
}

private class PrefsCredentialFile(context: Context) : CredentialFile {
    private val prefs by lazy { context.getSharedPreferences(SecureCredentialStore.PREFS_NAME, Context.MODE_PRIVATE) }
    override fun read(name: String): String? = prefs.getString(name, null)
    override fun write(values: Map<String, String?>): Boolean =
        prefs.edit().apply { for ((name, value) in values) putString(name, value) }.commit()
}

private object AndroidDeviceKeys : DeviceKeys {
    private const val ANDROID_KEYSTORE = "AndroidKeyStore"
    private const val KEY_ALIAS = "cloudy_music_private_cloud_v1"

    private fun store() = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }

    override fun find(): SecretKey? {
        val ks = store()
        return ks.getKey(KEY_ALIAS, null) as? SecretKey
            ?: if (ks.containsAlias(KEY_ALIAS)) throw KeyStoreException("Device key unavailable") else null
    }

    override fun create(): SecretKey {
        val spec = KeyGenParameterSpec.Builder(KEY_ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE).apply { init(spec) }.generateKey()
    }

    override fun delete() = store().deleteEntry(KEY_ALIAS)
}
