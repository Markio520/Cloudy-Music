package com.markio520.cloudymusic.data.security

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import com.markio520.cloudymusic.core.CloudDevice
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Protects Private Cloud device credentials using an AES-256-GCM key
 * hardware-backed by AndroidKeyStore. Plaintext tokens never touch disk.
 */
class SecureCredentialStore(context: Context) {

    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private fun getOrCreateKey(): SecretKey {
        val ks = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }
        val existing = ks.getKey(KEY_ALIAS, null) as? SecretKey
        if (existing != null) return existing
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

    private fun encrypt(plaintext: String): String {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
        val iv = cipher.iv
        val ciphertext = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))
        val combined = ByteArray(1 + iv.size + ciphertext.size)
        combined[0] = iv.size.toByte()
        System.arraycopy(iv, 0, combined, 1, iv.size)
        System.arraycopy(ciphertext, 0, combined, 1 + iv.size, ciphertext.size)
        return Base64.encodeToString(combined, Base64.NO_WRAP)
    }

    private fun decrypt(encoded: String): String? {
        return try {
            val combined = Base64.decode(encoded, Base64.NO_WRAP)
            if (combined.size < 14) return null
            val ivLen = combined[0].toInt() and 0xFF
            if (combined.size <= 1 + ivLen) return null
            val iv = combined.copyOfRange(1, 1 + ivLen)
            val ciphertext = combined.copyOfRange(1 + ivLen, combined.size)
            val cipher = Cipher.getInstance(TRANSFORMATION)
            cipher.init(Cipher.DECRYPT_MODE, getOrCreateKey(), GCMParameterSpec(128, iv))
            String(cipher.doFinal(ciphertext), Charsets.UTF_8)
        } catch (_: Throwable) {
            null
        }
    }

    fun saveDevice(device: CloudDevice) {
        prefs.edit()
            .putString(KEY_BASE, encrypt(device.base))
            .putString(KEY_TOKEN, encrypt(device.token))
            .putString(KEY_LIBRARY, encrypt(device.library))
            .apply()
    }

    fun loadDevice(): CloudDevice? {
        val encBase = prefs.getString(KEY_BASE, null) ?: return null
        val encToken = prefs.getString(KEY_TOKEN, null) ?: return null
        val encLib = prefs.getString(KEY_LIBRARY, null) ?: return null
        val base = decrypt(encBase) ?: return null
        val token = decrypt(encToken) ?: return null
        val lib = decrypt(encLib) ?: return null
        if (base.isBlank() || token.isBlank() || lib.isBlank()) return null
        return CloudDevice(base = base, token = token, library = lib)
    }

    fun clearDevice() {
        prefs.edit()
            .remove(KEY_BASE)
            .remove(KEY_TOKEN)
            .remove(KEY_LIBRARY)
            .apply()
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
