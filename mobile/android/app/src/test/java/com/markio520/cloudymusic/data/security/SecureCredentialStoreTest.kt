package com.markio520.cloudymusic.data.security

import java.security.InvalidKeyException
import java.security.KeyStoreException
import java.security.ProviderException
import java.security.UnrecoverableKeyException
import javax.crypto.AEADBadTagException
import javax.crypto.BadPaddingException
import javax.crypto.IllegalBlockSizeException
import org.junit.Assert.assertEquals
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
}
