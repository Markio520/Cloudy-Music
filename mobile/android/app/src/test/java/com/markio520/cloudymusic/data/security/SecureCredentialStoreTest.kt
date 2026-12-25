package com.markio520.cloudymusic.data.security

import com.markio520.cloudymusic.core.ApprovalPollOutcome
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.DevicePairingInvite
import com.markio520.cloudymusic.core.PendingApprovalMeta
import com.markio520.cloudymusic.ui.PendingLoginContext
import java.security.InvalidKeyException
import java.security.KeyStoreException
import java.security.ProviderException
import java.security.UnrecoverableKeyException
import javax.crypto.AEADBadTagException
import javax.crypto.BadPaddingException
import javax.crypto.IllegalBlockSizeException
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class SecureCredentialStoreTest {
    @Test
    fun temporaryOrUnknownErrorsPreserveKeyAndEncryptedPreferences() {
        val errors = listOf(
            InvalidKeyException(), KeyStoreException(), UnrecoverableKeyException(),
            ProviderException(), IllegalArgumentException(), IllegalStateException(),
            ProviderException(IllegalArgumentException()),
            ProviderException(KeyStoreException()),
            IllegalBlockSizeException().apply { initCause(KeyStoreException()) },
            BadPaddingException().apply { initCause(ProviderException()) },
        )
        for (error in errors) {
            assertEquals(error.javaClass.name, CredentialFailure.TEMPORARY, CredentialFailure.classify(error))
        }
    }

    @Test
    fun explicitMalformedDataAndFailedAuthenticationAreNotKeyInvalidation() {
        for (error in listOf(CorruptedCredential(), AEADBadTagException(), BadPaddingException())) {
            assertEquals(CredentialFailure.CORRUPTED, CredentialFailure.classify(error))
        }
    }

    private class Keys(var key: SecretKey? = null) : DeviceKeys {
        var readFailures = 0
        var created = 0
        var deleted = 0
        override fun find(): SecretKey? {
            if (readFailures-- > 0) throw UnrecoverableKeyException()
            return key
        }
        override fun create(): SecretKey = newKey().also { key = it; created++; readFailures = 0 }
        override fun delete() { key = null; deleted++ }
    }

    private class Saved : CredentialFile {
        val values = hashMapOf<String, String>()
        override fun read(name: String) = values[name]
        override fun write(values: Map<String, String?>): Boolean {
            for ((name, value) in values) if (value == null) this.values.remove(name) else this.values[name] = value
            return true
        }
    }

    private val device = CloudDevice("https://cloud.invalid", "token", "library")

    @Test
    fun aLoginComesBackAsItWasSaved() {
        val file = Saved()
        val store = SecureCredentialStore(Keys(), file)
        assertNull(store.loadDevice().getOrThrow())
        store.saveDevice(device).getOrThrow()
        assertEquals(device, store.loadDevice().getOrThrow())
        assertFalse(file.values.values.any { "token" in it })
        store.clearDevice().getOrThrow()
        assertNull(store.loadDevice().getOrThrow())
    }

    @Test
    fun aLoginWithoutItsKeyIsForgottenAndTheNextOneWorks() {
        val keys = Keys()
        val file = Saved()
        val store = SecureCredentialStore(keys, file)
        store.saveDevice(device).getOrThrow()
        keys.key = null
        assertEquals(CredentialFailure.PERMANENT_KEY, CredentialFailure.classify(store.loadDevice().exceptionOrNull()!!))
        assertNull("只提示一次", store.loadDevice().getOrThrow())
        store.saveDevice(device).getOrThrow()
        assertEquals(device, store.loadDevice().getOrThrow())
    }

    @Test
    fun anUnreadableKeyNeverLosesTheLoginWhenReading() {
        val keys = Keys()
        val file = Saved()
        val store = SecureCredentialStore(keys, file)
        store.saveDevice(device).getOrThrow()
        keys.readFailures = 1
        assertEquals(CredentialFailure.TEMPORARY, CredentialFailure.classify(store.loadDevice().exceptionOrNull()!!))
        assertEquals(device, store.loadDevice().getOrThrow())
        assertEquals(0, keys.deleted)
    }

    @Test
    fun aNewLoginGetsPastABrokenKey() {
        for ((failures, replaced) in listOf(1 to 0, 1000 to 1)) {
            val keys = Keys()
            val store = SecureCredentialStore(keys, Saved())
            store.saveDevice(device).getOrThrow()
            keys.readFailures = failures
            val next = device.copy(token = "next")
            store.saveDevice(next).getOrThrow()
            assertEquals("先重试一次，仍不行才换密钥", replaced, keys.deleted)
            assertEquals(next, store.loadDevice().getOrThrow())
        }
    }

    @Test
    fun secretsAreNotPrinted() {
        val approval = PendingApprovalMeta("id", "admin", "SECRET", 1, 1, 2)
        listOf(
            CloudDevice("https://cloud.invalid", "SECRET", "library"),
            approval,
            ApprovalPollOutcome("approved", token = "SECRET"),
            DevicePairingInvite("https://cloud.invalid/#SECRET", "SECRET", 1),
            PendingLoginContext("https://cloud.invalid", "me", "SECRET", approvalMeta = approval),
        ).forEach { assertFalse("$it", "SECRET" in "$it") }
    }

    private companion object {
        fun newKey(): SecretKey = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
    }
}
