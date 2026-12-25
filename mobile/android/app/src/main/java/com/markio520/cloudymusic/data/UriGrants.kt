package com.markio520.cloudymusic.data

import android.content.Context
import android.content.Intent
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.download.DownloadManager

/** The system keeps a limited number of lasting file permissions per app. Those nothing refers to any more go back. */
internal object UriGrants {
    fun releaseUnused(context: Context, db: CloudyDatabase, coverUris: Collection<String>) {
        val used = buildSet {
            addAll(LibraryManager.loadScanConfig(db).folders.map { it.uri })
            add(db.getState(DownloadManager.KEY_DOWNLOAD_TREE_URI, ""))
            addAll(db.contentUris())
            addAll(coverUris)
        }
        val resolver = context.contentResolver
        val held = resolver.persistedUriPermissions
        val unused = unusedGrants(held.map { it.uri.toString() }, used).toHashSet()
        for (grant in held) {
            if (grant.uri.toString() !in unused) continue
            val flags = (if (grant.isReadPermission) Intent.FLAG_GRANT_READ_URI_PERMISSION else 0) or
                (if (grant.isWritePermission) Intent.FLAG_GRANT_WRITE_URI_PERMISSION else 0)
            runCatching { resolver.releasePersistableUriPermission(grant.uri, flags) }
        }
    }
}

/** A folder stays allowed as long as any song in it is known, for example downloads in an earlier download folder. */
internal fun unusedGrants(held: Collection<String>, used: Set<String>): List<String> =
    held.filter { grant -> grant !in used && used.none { it.startsWith("$grant/") } }
