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
}
