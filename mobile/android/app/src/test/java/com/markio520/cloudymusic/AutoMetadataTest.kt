package com.markio520.cloudymusic.playback

import android.app.Application
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class AutoMetadataTest {
    @Test fun albumCreditsSplitNamesAndTrackTotalsReachTheCar() {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val song = TrackItem("local:a", "合唱", "甲 / 乙", "同名", uri = "file:///a.mp3",
            albumArtist = "甲", discNumber = 2, trackNumber = 3, totalTrackCount = 9, year = 2026)
        try {
            repo.db.upsertTracks(listOf(song, song.copy(identityKey = "local:b", albumArtist = "乙")))
            with(CloudyAutoBrowseTree) {
                val albums = getChildren(repo, NODE_ALBUMS, 0, 10)
                assertEquals(2, albums.map { it.mediaId }.distinct().size)
                assertEquals(2, getChildren(repo, NODE_ARTISTS, 0, 10).size)
                assertEquals(2, getChildren(repo, PREFIX_ARTIST + "乙", 0, 10).size)
                val rows = getChildren(repo, albums.first().mediaId, 0, 10)
                assertEquals(1, rows.size)
                val meta = rows.single().mediaMetadata
                assertEquals(3, meta.trackNumber)
                assertEquals(2, meta.discNumber)
                assertEquals(9, meta.totalTrackCount)
                assertEquals(2026, meta.recordingYear)
                assertEquals(albums.first().mediaMetadata.subtitle.toString().substringBefore(" ·"), meta.albumArtist)
                assertNull(song.copy(totalTrackCount = 0).mediaMetadataBuilder().build().totalTrackCount)
            }
        } finally {
            repo.db.close()
        }
    }
}
