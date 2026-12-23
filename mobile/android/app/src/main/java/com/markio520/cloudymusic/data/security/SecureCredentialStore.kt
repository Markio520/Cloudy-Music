package com.markio520.cloudymusic.data.security

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import com.markio520.cloudymusic.core.CloudDevice
import java.security.KeyStore
import java.security.KeyStoreException
import javax.crypto.AEADBadTagException
import javax.crypto.BadPaddingException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class CorruptedCredential : Exception()

internal enum class CredentialFailure {
    TEMPORARY, PERMANENT_KEY, CORRUPTED;

    companion object {
        fun classify(error: Throwable): CredentialFailure = when {
            generateSequence(error) { it.cause }.take(8).any { it is KeyPermanentlyInvalidatedException } -> PERMANENT_KEY
            // Only an explicit decoding error or a direct authentication failure identifies bad data.
            error is CorruptedCredential || error is AEADBadTagException ||
                (error is BadPaddingException && error.cause == null) -> CORRUPTED
            else -> TEMPORARY
        }
    }
}

/**
 * Protects Private Cloud device credentials with an AndroidKeyStore AES-256-GCM key.
 * Hardware backing depends on the device.
 */
class SecureCredentialStore(context: Context) {

    private val prefs by lazy { context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE) }

    // Regenerate only during an explicit save, and only after confirmed permanent invalidation.
    private fun <T> withWriteKey(action: (SecretKey) -> T): T {
        try {
            return action(deviceKey(create = true))
        } catch (e: Exception) {
            if (CredentialFailure.classify(e) != CredentialFailure.PERMANENT_KEY) throw e
            KeyStore.getInstance(ANDROID_KEYSTORE).apply {
                load(null)
                deleteEntry(KEY_ALIAS)
            }
            return action(deviceKey(create = true))
        }
    }

    private fun deviceKey(create: Boolean): SecretKey {
        val ks = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }
        val existing = ks.getKey(KEY_ALIAS, null) as? SecretKey
        if (existing != null) return existing
        // Creating a replacement on a failed read would make the saved ciphertext unreadable.
        if (!create || ks.containsAlias(KEY_ALIAS)) throw KeyStoreException("Device key unavailable")
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE)
        val spec = KeyGenParameterSpec.Builder(
            KEY_ALIAS,
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        gen.init(spec)
        return gen.generateKey()
    }

    private fun encrypt(plaintext: String, key: SecretKey): String {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, key)
        val iv = cipher.iv
        val ciphertext = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))
        val combined = ByteArray(1 + iv.size + ciphertext.size)
        combined[0] = iv.size.toByte()
        System.arraycopy(iv, 0, combined, 1, iv.size)
        System.arraycopy(ciphertext, 0, combined, 1 + iv.size, ciphertext.size)
        return Base64.encodeToString(combined, Base64.NO_WRAP)
    }

    private fun decrypt(encoded: String, key: SecretKey): String {
        val combined = try {
            Base64.decode(encoded, Base64.NO_WRAP)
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

    @Synchronized
    fun saveDevice(device: CloudDevice): Result<Unit> = runCatching {
        withWriteKey { key ->
            check(
                prefs.edit()
                    .putString(KEY_BASE, encrypt(device.base, key))
                    .putString(KEY_TOKEN, encrypt(device.token, key))
                    .putString(KEY_LIBRARY, encrypt(device.library, key))
                    .commit(),
            )
        }
    }

    @Synchronized
    fun loadDevice(): Result<CloudDevice?> = runCatching {
        val encBase = prefs.getString(KEY_BASE, null)
        val encToken = prefs.getString(KEY_TOKEN, null)
        val encLib = prefs.getString(KEY_LIBRARY, null)
        if (encBase == null && encToken == null && encLib == null) return@runCatching null
        if (encBase == null || encToken == null || encLib == null) {
            clearCorruptedPrefs()
            throw CorruptedCredential()
        }
        try {
            val key = deviceKey(create = false)
            CloudDevice(decrypt(encBase, key), decrypt(encToken, key), decrypt(encLib, key))
        } catch (e: Exception) {
            if (CredentialFailure.classify(e) == CredentialFailure.CORRUPTED) {
                clearCorruptedPrefs()
            }
            throw e
        }
    }

    private fun clearCorruptedPrefs() {
        runCatching {
            prefs.edit().remove(KEY_BASE).remove(KEY_TOKEN).remove(KEY_LIBRARY).commit()
        }
    }

    @Synchronized
    fun clearDevice(): Result<Unit> = runCatching {
        check(prefs.edit().remove(KEY_BASE).remove(KEY_TOKEN).remove(KEY_LIBRARY).commit())
    }

    companion object {
        private const val ANDROID_KEYSTORE = "AndroidKeyStore"
        private const val KEY_ALIAS = "cloudy_music_private_cloud_v1"
        private const val TRANSFORMATION = "AES/GCM/NoPadding"
        private const val PREFS_NAME = "cloudy_secure_cloud_creds"
        private const val KEY_BASE = "enc_base"
        private const val KEY_TOKEN = "enc_token"
        private const val KEY_LIBRARY = "enc_library"
    }
}
