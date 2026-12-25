package com.markio520.cloudymusic.data

import android.content.Context
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.security.SecureCredentialStore
import java.io.File
import java.io.RandomAccessFile

/**
 * Recognizes a library a phone maker's tool copied from another phone: a marker in the folder that is
 * never copied is missing although there is a library. The songs' files, the login, the consent and
 * the permissions asked for belong to the old phone.
 */
object MovedLibrary {
    private const val MARKER = "installed"
    private const val FORGET_FILES = "moved_library"

    /** Call first thing at start. */
    fun check(context: Context) {
        val marker = File(context.noBackupFilesDir, MARKER)
        if (marker.exists()) return
        if (version(context.getDatabasePath(CloudyDatabase.DB_NAME)) >= CloudyDatabase.FIRST_MARKED_VERSION) {
            for (name in listOf(SecureCredentialStore.PREFS_NAME, "consent", "hints")) context.deleteSharedPreferences(name)
            File(context.filesDir, FORGET_FILES).writeText("")
        }
        runCatching { marker.writeText("") }
    }

    /** Whether the addresses of the files have to go. The database asks once when it opens. */
    internal fun takeForgetFiles(filesDir: File): Boolean = File(filesDir, FORGET_FILES).delete()

    /** The version in the header of a database file, without opening it. 0 when there is none. */
    internal fun version(db: File): Int = runCatching {
        RandomAccessFile(db, "r").use {
            it.seek(60)
            it.readInt()
        }
    }.getOrDefault(0)
}
