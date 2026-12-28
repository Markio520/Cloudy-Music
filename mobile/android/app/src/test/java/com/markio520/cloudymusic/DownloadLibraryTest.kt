package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.download.*
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.*
import org.junit.Test

class DownloadLibraryTest {
    private fun track(id: Int) = TrackItem("key-$id", "同名", "合成", uri = "content://example/$id")
    private fun task(id: Int) = DownloadTask("task-$id", "key-$id", "同名", "合成",
        status = DownloadStatus.COMPLETED, targetUri = "content://example/$id")

    @Test fun preferTheSavedFileAndKeepDisplayOrder() {
        val tasks = listOf(task(1), task(3), task(2))
        val first = track(1)
        val second = track(2)
        val library = listOf(first.copy(uri = "content://example/source"), second, first)
        val clicked = downloadedLibrary(tasks, library, "task-2")
        assertEquals(listOf(first, second), clicked.tracks)
        assertEquals(1, clicked.index)
        assertEquals(-1, downloadedLibrary(tasks, library, "task-3").index)
        assertEquals(library, downloadedLibrary(tasks, library, null).tracks)
    }

    @Test fun noBlankOrIncompleteDownloadCanMatchByAccident() {
        val tasks = listOf(task(1).copy(status = DownloadStatus.DOWNLOADING),
            task(2).copy(targetUri = "", trackIdentityKey = ""),
            task(3).copy(status = DownloadStatus.FAILED))
        val library = listOf(track(1), track(2).copy(uri = ""), track(3))
        assertEquals(DownloadCounts(1, 1), tasks.downloadCounts())
        assertEquals(tasks.downloadCounts(), tasks.map { it.copy(downloadedBytes = 800) }.downloadCounts())
        assertTrue(downloadedLibrary(tasks, library, "task-2").tracks.isEmpty())
        assertTrue(downloadedLibrary(tasks, library, null).tracks.isEmpty())
    }

    @Test fun tenThousandCompletedDownloadsNeedOnlyOneLibraryPass() {
        var reads = 0
        val rows = List(10_000, ::track)
        val library = object : AbstractList<TrackItem>() {
            override val size = rows.size
            override fun get(index: Int): TrackItem {
                reads++
                return rows[index]
            }
        }
        val match = downloadedLibrary(List(10_000, ::task).asReversed(), library, "task-3")
        assertEquals(rows.size, reads)
        assertEquals(9996, match.index)
        assertSame(rows[3], match.tracks[match.index])
        println("10k reversed completed downloads, nested firstOrNull reads=50005000, indexed reads=$reads")
    }

    @Test fun aCompletedQueueIgnoresProgressButInvalidatesDeletedMovedOrReplacedFiles() {
        val pending = task(3).copy(status = DownloadStatus.DOWNLOADING)
        val tasks = listOf(task(1), pending, task(2))
        assertTrue(tasks.sameCompletedDownloads(listOf(task(1), task(2), pending.copy(downloadedBytes = 900))))
        for (changed in listOf(
            listOf(task(1)), listOf(task(2), task(1)), listOf(task(1), task(2), task(3)),
            listOf(task(1), task(2).copy(targetUri = "content://example/new")),
            listOf(task(1), task(2).copy(trackIdentityKey = "replaced")),
            listOf(task(1), task(2).copy(id = "new-task")),
        )) {
            assertFalse(tasks.sameCompletedDownloads(changed))
            assertFalse(changed.sameCompletedDownloads(tasks))
        }
    }
}
