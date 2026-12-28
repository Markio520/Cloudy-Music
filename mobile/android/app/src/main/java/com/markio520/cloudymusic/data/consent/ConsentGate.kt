package com.markio520.cloudymusic.data.consent

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Version of 《用户协议》《隐私政策》 the user has to accept. Bump it when either document changes in a way
 * that needs fresh consent: everyone whose stored version is lower sees the first-run dialog again.
 */
const val CONSENT_VERSION = 1

/** Where the accepted version is kept (SharedPreferences on device, a field in tests). */
interface ConsentStorage {
    fun acceptedVersion(): Int
    fun saveAcceptedVersion(version: Int)
}

class SharedPrefsConsentStorage(context: Context) : ConsentStorage {
    private val prefs = context.getSharedPreferences("consent", Context.MODE_PRIVATE)
    override fun acceptedVersion(): Int = prefs.getInt(KEY, 0)
    override fun saveAcceptedVersion(version: Int) {
        // The gate only opens after a durable write. A failed commit can still
        // change the in-process preference, so restore its previous value too.
        val previous = acceptedVersion()
        if (!prefs.edit().putInt(KEY, version).commit()) {
            prefs.edit().putInt(KEY, previous).apply()
            throw java.io.IOException("无法保存同意状态")
        }
    }

    private companion object {
        const val KEY = "accepted_version"
    }
}

/**
 * First-run consent gate. Until the user taps 「同意并继续」 nothing that scans the library, touches the
 * network, asks for runtime permissions or starts the playback service may run; such work registers itself
 * with [whenAccepted] and starts the moment consent is given (or immediately if it already was).
 */
class ConsentGate(
    private val storage: ConsentStorage,
    private val currentVersion: Int = CONSENT_VERSION,
) {
    private val _accepted = MutableStateFlow(storage.acceptedVersion() >= currentVersion)
    val accepted: StateFlow<Boolean> = _accepted.asStateFlow()

    val isAccepted: Boolean get() = _accepted.value

    private val pending = mutableListOf<() -> Unit>()

    /** Runs [action] now if consent is in place, otherwise once [accept] is called. Never runs it twice. */
    fun whenAccepted(action: () -> Unit) {
        val runNow = synchronized(pending) {
            if (_accepted.value) true else {
                pending += action
                false
            }
        }
        if (runNow) action()
    }

    fun accept() {
        val actions = synchronized(pending) {
            if (_accepted.value) return
            storage.saveAcceptedVersion(currentVersion)
            _accepted.value = true
            pending.toList().also { pending.clear() }
        }
        actions.forEach { it() }
    }
}
