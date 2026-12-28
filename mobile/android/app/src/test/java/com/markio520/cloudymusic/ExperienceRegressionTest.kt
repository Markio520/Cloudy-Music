package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.playback.*
import org.junit.Assert.*
import org.junit.Test

class ExperienceRegressionTest {
    private val blue = TrackItem("blue","Blue","Fixture","Mix",uri="file:///blue")
    private val amber = blue.copy(identityKey="amber",title="Amber",uri="file:///amber")
    private val green = blue.copy(identityKey="green",title="Green")
    private val queue = listOf(blue,amber,green)

    @Test fun insertMoveAndRepeat() {
        val x = blue.copy(identityKey="X")
        val repeated = listOf(amber, blue, amber, green)
        assertEquals(2, repeated.matchForInsert(1, amber))
        assertSame(repeated, repeated.insertNext(1, amber))
        val moved = queue.insertNext(1, blue)
        assertEquals(blue, moved[1])
        assertEquals(green, moved[2])
        val now = queue.insertNext(0,x)
        assertEquals(listOf(blue,x,amber,green),now)
        assertEquals(now,now.insertNext(0,x))
        assertEquals(queue,queue.insertNext(0,blue))
        assertEquals(listOf(amber,blue,green),queue.insertNext(1,blue))
        assertEquals(listOf(blue,green,amber),queue.insertNext(0,green))
        assertEquals(listOf(blue),emptyList<TrackItem>().insertNext(-1,blue))
        assertEquals(listOf(blue,amber,green,amber), (queue+amber).insertNext(0,amber))
    }

    @Test fun importCountsAndMissing() {
        val rows = listOf("Blue","Blue","Amber","NeverFound","").mapIndexed { i,name ->
            PlaylistImportEntry(i,name,listOf("Fixture"),"",0,"","")
        }
        val preview = PlaylistImportPreview("Mix","csv",rows,1,1,emptyList())
        val plan = preview.planImport(queue)
        assertEquals(3,plan.tracks.size)
        assertEquals(1,plan.duplicates)
        assertEquals(1,plan.missing)
        assertEquals(1,plan.pending)
        assertEquals(listOf(blue,amber),plan.tracks.filter { it.playable })
        assertEquals("待匹配",plan.tracks.last().qualityBadge)
        assertEquals("导入歌单",playlistFileName("document:102"))
        assertEquals("UXcheck",playlistFileName("UXcheck.csv"))
    }

    @Test fun albumUsesFullGroupAndSeparatesNamesakes() {
        val library=queue+blue.copy(identityKey="other",artist="Other")
        assertEquals(queue,library.albumsMatching(listOf(blue)).single().tracks)
        assertEquals(2,library.albumsMatching(library).size)
        val compilation = listOf(blue,amber.copy(artist="Other")).mapIndexed { i,song ->
            song.copy(coverUri="content://media/external/audio/media/$i#cloudy-audio-cover:701")
        }
        assertEquals(2,compilation.albumsMatching(compilation.take(1)).single().tracks.size)
        assertEquals("合辑",compilation.albumsMatching(compilation).single().artist)
        val unknown=queue.map { it.copy(album="") }
        assertTrue(unknown.albumsMatching(unknown).isEmpty())
    }

    @Test fun coverRevisionsLeaveAlbumsAndNamesakesSeparate() {
        val old = blue.copy(coverUri = "content://media/external/audio/media/1#cloudy-audio-cover:701")
        val fresh = amber.copy(artist = "Other", coverUri = "content://media/external/audio/media/2#cloudy-audio-cover:701;v=200")
        val different = green.copy(coverUri = "content://media/external/audio/media/3#cloudy-audio-cover:702;v=200")
        val library = listOf(old, fresh, different)
        assertEquals(listOf(old, fresh), library.albumsMatching(listOf(fresh)).single().tracks)
        assertEquals(listOf(different), library.albumsMatching(listOf(different)).single().tracks)
        assertEquals(2, library.albumsMatching(library).size)
    }

    @Test fun onlyACertainMatchIsTakenAndTheRestWaitsForTheUser() {
        val live = blue.copy(identityKey = "live", title = "晴天(Live)", artist = "周杰伦")
        val source = file(line(1, "晴天 （ＬＩＶＥ）"), line(2, "晴天"))
        val plan = source.planImport(listOf(live), listOf(PlaylistMatch("matched", listOf(0), 0), PlaylistMatch("pending", listOf(0), 0)))
        assertEquals(live, plan.tracks[0])
        assertEquals(listOf(ImportTrackStatus.MATCHED, ImportTrackStatus.PENDING), plan.rows.map { it.status })
        // Without the core's answer nothing is guessed.
        assertEquals(2, source.planImport(listOf(live), emptyList()).pending)
    }

    @Test fun pendingRowsMatchLikeANewImport() {
        val lines = listOf(
            PlaylistImportEntry(1, "稻香", listOf("周杰伦", "方文山"), "魔杰座", 200, "one", "7", path = "周杰伦/稻香.mp3"),
            PlaylistImportEntry(2, "稻香", emptyList(), "", 0, "", ""),
        )
        val source = file(*lines.toTypedArray())
        val record = source.planImport(emptyList(), emptyList()).importRecord("p", source, "Mix", 1L)
        val read = checkNotNull(PlaylistImportRecord.fromJson(record.toJson()))
        assertEquals(lines.map { it.copy(pos = 0) }, read.items.map { it.toEntry() })
        assertEquals(emptyList<String>(), ImportTrackRecord("x", "稻香", UNKNOWN_ARTIST).toEntry().artists)
        assertEquals("import:x", read.items[1].copy(placeholderKey = "import:x").songKey)
        assertNull(read.items[1].copy(placeholderKey = null).songKey)
    }

    /** Stands in for the shared core, whose own tests cover the matching: the same title, and album if one is named. */
    private fun PlaylistImportPreview.planImport(library: List<TrackItem>): ImportPlan {
        val songs = library.filter { it.playable }
        return planImport(songs, entries.map { e ->
            val same = songs.indices.filter { foldTitle(songs[it].title) == foldTitle(e.title) && (e.album.isEmpty() || songs[it].album == e.album) }
            PlaylistMatch(if (same.size == 1) "matched" else if (same.isEmpty()) "unmatched" else "pending", same, 0)
        })
    }

    private fun line(pos: Int, title: String, artist: String = "周杰伦", album: String = "") =
        PlaylistImportEntry(pos, title, listOf(artist).filter { it.isNotEmpty() }, album, 0, "", "")
    private fun file(vararg lines: PlaylistImportEntry) = PlaylistImportPreview("Mix", "csv", lines.toList(), 0, 0, emptyList())

    @Test fun lockingOneOfTwoAlbumVersionsKeepsBothRowsOnReimport() {
        val first = blue.copy(identityKey = "a", title = "稻香", artist = "周杰伦", album = "魔杰座")
        val second = first.copy(identityKey = "b", album = "演唱会")
        val again = file(line(1, "稻香", album = "魔杰座"), line(2, "稻香", album = "演唱会"))
        val plan = again.planImport(listOf(first, second))
        val before = plan.importRecord("p", again, "Mix", 1L)
        assertEquals(listOf("a", "b"), before.items.map { it.matchedIdentityKey })
        val locked = before.copy(items = before.items.mapIndexed { i, row -> if (i == 0) row.copy(locked = true) else row })

        val after = plan.importRecord("p", again, "Mix", 2L, locked)
        assertEquals(2, after.items.size)
        assertEquals(2, after.items.map { it.id }.toSet().size)
        assertEquals(listOf(true, false), after.items.map { it.locked })
        assertEquals(listOf("a", "b"), after.items.map { it.matchedIdentityKey })
        assertEquals(listOf("a", "b"), mergeReimportKeepingManual(listOf("a", "b"), locked, after.items))
    }

    @Test fun aLockedMatchSurvivesEvenWhenTheLibraryWritesTheTitleDifferently() {
        val live = blue.copy(identityKey = "live", title = "晴天(Live)", artist = "周杰伦")
        val source = file(line(1, "晴天 （ＬＩＶＥ）"), line(2, "没有的歌"))
        val before = source.planImport(listOf(live)).importRecord("p", source, "Mix", 1L)
        assertEquals("晴天 （ＬＩＶＥ）", before.items[0].rawTitle)
        val chosen = blue.copy(identityKey = "chosen", title = "别的写法")
        val locked = before.copy(items = before.items.map { it.matchedTo(chosen, locked = true) })

        val after = source.planImport(listOf(live)).importRecord("p", source, "Mix", 2L, locked)
        assertEquals(locked.items, after.items)
        // The file dropped a line: its locked row stays.
        val shorter = file(line(1, "晴天 （ＬＩＶＥ）"))
        assertEquals(locked.items, shorter.planImport(listOf(live)).importRecord("p", shorter, "Mix", 3L, locked).items)
    }

    @Test fun duplicateAndFailedLinesAreListedAndTheCountsStayAfterARematch() {
        val source = file(line(1, "Blue", "Fixture"), line(2, "Blue", "Fixture"), line(3, ""), line(4, "Amber", "Fixture"))
        val record = source.planImport(listOf(blue)).importRecord("p", source, "Mix", 1L)
        assertEquals(listOf(ImportTrackStatus.MATCHED, ImportTrackStatus.DUPLICATE, ImportTrackStatus.FAILED, ImportTrackStatus.PENDING),
            record.items.map { it.status })
        assertEquals(4, record.totalRawRows)
        val again = record.copy(items = record.items.map { if (it.status == ImportTrackStatus.PENDING) it.matchedTo(amber) else it })
            .recalculateCounts()
        assertEquals(listOf(2, 0, 1, 1), listOf(again.matchedCount, again.pendingCount, again.duplicateCount, again.failedCount))
        assertEquals(listOf("blue", null, null, "amber"), again.items.map { it.songKey })
    }

    @Test fun repeatedRowIdsGetNewOnesWhenRead() {
        val source = file(line(1, "Blue"), line(2, "Amber"), line(3, "Green"))
        val good = source.planImport(emptyList()).importRecord("p", source, "Mix", 1L)
        assertSame(good, good.withUniqueIds())
        val broken = good.copy(items = good.items.mapIndexed { i, row -> row.copy(id = if (i == 2) "" else "same") })
        val fixed = broken.withUniqueIds()
        assertEquals("same", fixed.items[0].id)
        assertEquals(3, fixed.items.map { it.id }.toSet().size)
        assertEquals(good.items.map { it.rawTitle }, fixed.items.map { it.rawTitle })
    }
}
