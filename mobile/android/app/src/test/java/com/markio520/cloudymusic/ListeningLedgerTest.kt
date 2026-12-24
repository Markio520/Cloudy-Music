package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.stats.EffectiveListenTracker
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.data.stats.RankBy
import com.markio520.cloudymusic.data.stats.StatsPeriod
import com.markio520.cloudymusic.model.TrackItem
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.time.LocalDate
import java.time.ZoneId

class ListeningLedgerTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    private val zone: ZoneId = ZoneId.of("Asia/Shanghai")

    private fun sampleTrack(
        key: String = "local:ms:1",
        title: String = "夜曲",
        artist: String = "周杰伦",
        album: String = "十一月的萧邦",
        durationMs: Long = 226_000L,
        sourceId: String = "local",
        format: String = "FLAC",
    ): TrackItem = TrackItem(
        identityKey = key,
        title = title,
        artist = artist,
        album = album,
        durationMs = durationMs,
        sourceId = sourceId,
        format = format,
    )

    private fun epochMs(date: LocalDate, hour: Int, minute: Int = 0): Long =
        date.atTime(hour, minute).atZone(zone).toInstant().toEpochMilli()

    @Test
    fun collaborationsLinkToSeparateArtistPagesWithoutDoubleCountingOverall() {
        val event = ListeningEvent(id = "01", identityKey = "t1", title = "Song", artist = "Alice / Bob",
            startedAtMs = 1_700_000_000_000L, effectiveDurationMs = 45_000L)
        val report = ListeningLedgerStore.buildPeriodReport(listOf(event), StatsPeriod.Today, nowMs = event.startedAtMs)
        assertEquals(listOf("Alice", "Bob"), report.topArtists.map { it.artist })
        assertEquals(1, report.totalEffectivePlays)
        assertEquals(45_000L, report.totalDurationMs)
    }

    @Test
    fun unreadableLedgerCannotBeOverwrittenOrEnableRecordingSilently() {
        val file = File(tempFolder.root, "broken.json")
        val damaged = "{\"recordingEnabled\":false,\"events\":["
        file.writeText(damaged)
        val store = ListeningLedgerStore(file)
        assertTrue(store.snapshot.value.readFailed)
        assertFalse(store.isRecordingEnabled)
        assertTrue(runCatching { store.setRecordingEnabled(true) }.isFailure)
        assertEquals(damaged, file.readText())
    }

    @Test
    fun recordingAppendsInsteadOfRewritingTheWholeFile() {
        fun event(id: Int) = ListeningEvent(id = "$id", identityKey = "track:$id", title = "歌\n$id", artist = "a",
            startedAtMs = 1_700_000_000_000L + id, effectiveDurationMs = 40_000L)
        val file = File(tempFolder.root, "append.json")
        val store = ListeningLedgerStore(file)
        store.recordEvents(List(20) { event(it) })
        store.setRecordingEnabled(false)
        store.setRecordingEnabled(true)
        val main = file.readText()
        store.recordEvent(event(20))
        store.recordEvent(event(21))
        assertEquals(main, file.readText())
        assertEquals(List(22) { event(it) }, ListeningLedgerStore(file).getAllEvents())

        // A line cut off by a crash loses that play only.
        val log = tempFolder.root.listFiles()!!.single { ".new-" in it.name }
        log.appendText("\n{\"id\":\"cut")
        val reopened = ListeningLedgerStore(file)
        assertTrue(reopened.recordEvent(event(22)))
        assertEquals(List(23) { event(it) }, ListeningLedgerStore(file).getAllEvents())

        // Deleted plays stay deleted even if the old log could not be removed.
        val leftover = log.readText()
        assertEquals(1, reopened.deleteByTrack("track:21"))
        log.writeText(leftover)
        assertEquals(22, ListeningLedgerStore(file).getAllEvents().size)
    }

    @Test
    fun aLongLogIsFoldedBackIntoTheMainFile() {
        val file = File(tempFolder.root, "fold.json")
        val store = ListeningLedgerStore(file)
        repeat(1500) {
            store.recordEvent(ListeningEvent(id = "$it", identityKey = "k", title = "t".repeat(200), artist = "a", startedAtMs = it.toLong(), effectiveDurationMs = 40_000L))
        }
        assertTrue(file.exists())
        assertTrue(tempFolder.root.listFiles()!!.filter { ".new-" in it.name }.sumOf { it.length() } < 600 * 1024)
        assertEquals(store.getAllEvents(), ListeningLedgerStore(file).getAllEvents())
    }

    @Test
    fun clearingADamagedLedgerKeepsABackupAndMakesRecordingPossibleAgain() {
        val file = File(tempFolder.root, "broken-clear.json")
        file.writeText("{\"events\":[")
        val store = ListeningLedgerStore(file)
        assertEquals(0, store.clearAll())
        assertFalse(store.snapshot.value.readFailed)
        assertFalse(store.isRecordingEnabled)
        assertEquals("{\"events\":[", tempFolder.root.listFiles()!!.single { ".damaged-" in it.name }.readText())
        store.setRecordingEnabled(true)
        assertTrue(ListeningLedgerStore(file).isRecordingEnabled)
    }

    @Test
    fun largeLedgerRoundTripMaintainsCountsAndBoundedLongReports() {
        val file = File(tempFolder.root, "many-events.json")
        val events = List(5000) { index ->
            ListeningEvent(id = index.toString(), identityKey = "track:${index % 50}", title = "Song $index",
                artist = "Artist ${index % 8}", startedAtMs = 1_700_000_000_000L + 60_000L * index,
                effectiveDurationMs = 40_000L)
        }
        assertEquals(5000, ListeningLedgerStore(file).recordEvents(events))
        val restored = ListeningLedgerStore(file)
        assertEquals(events, restored.getAllEvents())
        val period = StatsPeriod.Custom(epochMs(LocalDate.of(1, 1, 1), 0), epochMs(LocalDate.of(9999, 12, 31), 0))
        val report = ListeningLedgerStore.buildPeriodReport(restored.getAllEvents(), period)
        assertEquals(5000, report.totalEffectivePlays)
        assertEquals(200_000_000L, report.totalDurationMs)
        assertTrue(report.dailyTrend.size < 10)
        assertEquals(100, restored.deleteByTrack("track:4"))
        assertEquals(4900, ListeningLedgerStore(file).getAllEvents().size)
    }

    @Test
    fun trackerCountsOnlyRealPlaybackAfterRestoredPauseAndWallClockChange() {
        var elapsed = 10L
        var wall = 1_700_000_000_000L
        val tracker = EffectiveListenTracker(clockMs = { elapsed }, wallClockMs = { wall })
        tracker.onTrackStarted(sampleTrack("a"), isPlaying = false)
        elapsed += 300_000L
        assertNull(tracker.onTrackSkipped())
        tracker.onTrackStarted(sampleTrack("b"), isBuffering = true)
        assertTrue(tracker.hasActiveTrack)
        elapsed += 60_000L
        wall += 60_000L
        val started = wall
        tracker.onPlaybackStateChanged(true)
        wall -= 3_600_000L
        elapsed += 1_000L
        tracker.onSeek(225_000L)
        elapsed += 1_000L
        val event = tracker.onTrackCompleted()!!
        assertFalse(tracker.hasActiveTrack)
        assertEquals(started, event.startedAtMs)
        assertEquals(2_000L, event.effectiveDurationMs)
        assertFalse(event.isEffectivePlay())
        assertFalse(event.completed)
    }

    @Test
    fun trackerRecordingPauseDiscardsInFlightSessionAndSuppressesRepeat() {
        var elapsed = 1L
        val tracker = EffectiveListenTracker(clockMs = { elapsed }, losslessCheck = { it.isLossless })
        val track = sampleTrack("a")
        tracker.onTrackStarted(track)
        elapsed += 45_000L
        assertFalse(tracker.onTrackCompleted()!!.isLossless)
        tracker.onTrackStarted(track)
        elapsed += 10_000L
        tracker.setRecordingEnabled(false)
        elapsed += 180_000L
        assertNull(tracker.onTrackCompleted())
        tracker.setRecordingEnabled(true)
        tracker.onTrackStarted(track.copy(sampleRateHz = 44_100))
        elapsed += 32_000L
        val event = tracker.onTrackCompleted()!!
        assertTrue(event.isLossless)
        assertFalse(event.repeated)
        assertEquals(32_000L, event.effectiveDurationMs)
    }

    @Test
    fun exportAvoidsSpreadsheetFormulasWithoutChangingOriginalJson() {
        val event = ListeningEvent(id = "01", identityKey = "t1", title = "=1+2", artist = " @music",
            startedAtMs = 100L, effectiveDurationMs = 45_000L)
        val csv = ListeningLedgerStore.exportCsv(listOf(event))
        assertTrue(csv.contains(",'=1+2,' @music,"))
        assertEquals("=1+2", JSONObject(ListeningLedgerStore.exportJson(listOf(event)))
            .getJSONArray("events").getJSONObject(0).getString("title"))
    }

    @Test
    fun effectiveListenTracker_excludesPauseBufferingAndSeek() {
        var now = 1_000_000L
        val emitted = mutableListOf<ListeningEvent>()
        val tracker = EffectiveListenTracker(
            clockMs = { now },
            onEventFinalized = { emitted.add(it) },
        )

        val track = sampleTrack()
        tracker.onTrackStarted(track, playSource = ListeningPlaySources.PLAYLIST, isPlaying = true, isBuffering = false, nowMs = now)

        // Real play: 15s
        now += 15_000L
        tracker.onPlaybackStateChanged(isPlaying = false, isBuffering = false, nowMs = now)

        // Paused for 60s -> must NOT count
        now += 60_000L
        tracker.onPlaybackStateChanged(isPlaying = true, isBuffering = true, nowMs = now)

        // Buffering for 30s -> must NOT count
        now += 30_000L
        tracker.onPlaybackStateChanged(isPlaying = true, isBuffering = false, nowMs = now)

        // Seek forward +120s -> must NOT inflate effective duration
        now += 5_000L
        tracker.onSeek(newPositionMs = 140_000L, nowMs = now)

        // Real play: another 10s (total = 15 + 5 + 10 = 30s)
        now += 10_000L
        val event = tracker.finalizeCurrent(completed = false, nowMs = now)

        assertNotNull(event)
        assertEquals(30_000L, event!!.effectiveDurationMs)
        assertTrue(event.isEffectivePlay())
        assertFalse(event.skipped)
        assertTrue(event.isLossless)
        assertTrue(event.isLocal)
        assertEquals(ListeningPlaySources.PLAYLIST, event.playSource)
        assertEquals(1, emitted.size)
    }

    @Test
    fun effectiveListenTracker_validates30s80PercentCompletedAndSkipRules() {
        var now = 2_000_000L
        val tracker = EffectiveListenTracker(clockMs = { now })

        // Case 1: 29s on a 200s track -> skipped, not effective
        tracker.onTrackStarted(sampleTrack(key = "t1", durationMs = 200_000L), nowMs = now)
        now += 29_000L
        val skippedEvent = tracker.onTrackSkipped(nowMs = now)!!
        assertFalse(skippedEvent.isEffectivePlay())
        assertTrue(skippedEvent.skipped)
        assertEquals(29_000L, skippedEvent.effectiveDurationMs)

        // Case 2: 16s on a 20s short track (80%) -> effective, not skipped
        tracker.onTrackStarted(sampleTrack(key = "t2", durationMs = 20_000L), nowMs = now)
        now += 16_000L
        val shortEffective = tracker.onTrackSkipped(nowMs = now)!!
        assertTrue(shortEffective.isEffectivePlay())
        assertFalse(shortEffective.skipped)

        // Case 3: Natural completion -> completed = true, effective
        tracker.onTrackStarted(sampleTrack(key = "t3", durationMs = 180_000L), nowMs = now)
        now += 10_000L
        val completedEvent = tracker.onTrackCompleted(nowMs = now)!!
        assertTrue(completedEvent.completed)
        assertTrue(completedEvent.isEffectivePlay())
        assertFalse(completedEvent.skipped)
    }

    @Test
    fun effectiveListenTracker_marksRepeatedAndRespectsRecordingSwitch() {
        var now = 3_000_000L
        val tracker = EffectiveListenTracker(clockMs = { now })
        val track = sampleTrack(key = "repeat:1")

        tracker.onTrackStarted(track, nowMs = now)
        now += 40_000L
        val first = tracker.onTrackCompleted(nowMs = now)!!
        assertFalse(first.repeated)

        tracker.onTrackStarted(track, nowMs = now)
        now += 40_000L
        val second = tracker.onTrackCompleted(nowMs = now)!!
        assertTrue(second.repeated)

        // Pause recording
        tracker.setRecordingEnabled(false, nowMs = now)
        tracker.onTrackStarted(track, nowMs = now)
        now += 45_000L
        val suppressed = tracker.onTrackCompleted(nowMs = now)
        assertNull(suppressed)
    }

    @Test
    fun ledgerStore_persistsReloadsAndBuildsStats() {
        val file = File(tempFolder.root, "ledger.json")
        val store = ListeningLedgerStore(file)
        val base = 1_700_000_000_000L

        val e1 = ListeningEvent(
            id = "e1",
            identityKey = "k1",
            title = "Song A",
            artist = "Artist 1",
            album = "Album 1",
            startedAtMs = base,
            effectiveDurationMs = 60_000L,
            trackDurationMs = 180_000L,
            completed = false,
            skipped = false,
            repeated = false,
            playSource = ListeningPlaySources.FM,
        )
        val e2 = ListeningEvent(
            id = "e2",
            identityKey = "k2",
            title = "Song B",
            artist = "Artist 2",
            album = "Album 2",
            startedAtMs = base + 120_000L,
            effectiveDurationMs = 90_000L,
            trackDurationMs = 180_000L,
            completed = true,
            skipped = false,
            repeated = false,
            playSource = ListeningPlaySources.FM,
        )
        val e3 = ListeningEvent(
            id = "e3",
            identityKey = "k1",
            title = "Song A",
            artist = "Artist 1",
            album = "Album 1",
            startedAtMs = base + 240_000L,
            effectiveDurationMs = 10_000L,
            trackDurationMs = 180_000L,
            completed = false,
            skipped = true,
            repeated = false,
            playSource = ListeningPlaySources.FM,
        )

        store.recordEvents(listOf(e1, e2, e3))

        // Reload from disk in a fresh instance
        val reloaded = ListeningLedgerStore(file)
        assertEquals(3, reloaded.getAllEvents().size)
        assertTrue(reloaded.isRecordingEnabled)

        val statsMap = ListeningLedgerStore.buildTrackPlayStatsMap(reloaded.getAllEvents())
        val k1Stats = statsMap["k1"]!!
        assertEquals(2, k1Stats.playCount)
        assertEquals(1, k1Stats.effectivePlayCount)
        assertEquals(1, k1Stats.skipCount)
        assertEquals(70_000L, k1Stats.totalEffectiveDurationMs)
    }

    @Test
    fun overview_calculatesStreakLosslessAndLocalOnlineRatios() {
        val today = LocalDate.of(2026, 12, 23)
        val nowMs = epochMs(today, 21, 30)

        val events = listOf(
            // Today: local lossless, 60s
            ListeningEvent(
                id = "1",
                identityKey = "k1",
                title = "T1",
                artist = "A1",
                album = "Alb1",
                sourceId = "local",
                format = "FLAC",
                isLocal = true,
                isLossless = true,
                startedAtMs = epochMs(today, 20),
                effectiveDurationMs = 60_000L,
            ),
            // Yesterday: online non-lossless, 120s
            ListeningEvent(
                id = "2",
                identityKey = "k2",
                title = "T2",
                artist = "A2",
                album = "Alb2",
                sourceId = "remote",
                format = "MP3",
                isLocal = false,
                isLossless = false,
                startedAtMs = epochMs(today.minusDays(1), 19),
                effectiveDurationMs = 120_000L,
            ),
            // 2 days ago: local lossless, 90s
            ListeningEvent(
                id = "3",
                identityKey = "k1",
                title = "T1",
                artist = "A1",
                album = "Alb1",
                sourceId = "local",
                format = "FLAC",
                isLocal = true,
                isLossless = true,
                startedAtMs = epochMs(today.minusDays(2), 18),
                effectiveDurationMs = 90_000L,
            ),
            // 5 days ago (gap breaks streak): local non-lossless, 45s
            ListeningEvent(
                id = "4",
                identityKey = "k3",
                title = "T3",
                artist = "A2",
                album = "Alb2",
                sourceId = "local",
                format = "MP3",
                isLocal = true,
                isLossless = false,
                startedAtMs = epochMs(today.minusDays(5), 9),
                effectiveDurationMs = 45_000L,
            ),
            // Skipped event (5s) -> must NOT count toward effective overview metrics
            ListeningEvent(
                id = "5",
                identityKey = "k9",
                title = "Skipped",
                artist = "A9",
                startedAtMs = epochMs(today, 21),
                effectiveDurationMs = 5_000L,
                trackDurationMs = 200_000L,
                skipped = true,
            ),
        )

        val overview = ListeningLedgerStore.buildOverview(events, nowMs = nowMs, zoneId = zone)
        assertEquals(60_000L, overview.todayDurationMs)
        assertEquals(315_000L, overview.totalDurationMs)
        assertEquals(4, overview.totalEffectivePlays)
        assertEquals(3, overview.distinctTrackCount)
        assertEquals(2, overview.frequentArtistCount)
        assertEquals(3, overview.streakDays)
        assertEquals(50, overview.losslessRatioPercent) // 2 of 4
        assertEquals(75, overview.localRatioPercent) // 3 of 4
        assertEquals(25, overview.onlineRatioPercent)
    }

    @Test
    fun periodReport_supportsPeriodsAndCountVsDurationRanking() {
        val today = LocalDate.of(2026, 12, 23)
        val nowMs = epochMs(today, 22, 0)

        // Track A: 3 plays * 40s = 120s (wins by PLAY_COUNT)
        // Track B: 1 play * 300s = 300s (wins by DURATION)
        // Track C: 20 days ago (excluded from Last7Days, included in Last30Days)
        val events = listOf(
            ListeningEvent(
                id = "a1", identityKey = "A", title = "Short Hit", artist = "Singer A", album = "Album A",
                startedAtMs = epochMs(today, 21), effectiveDurationMs = 40_000L,
            ),
            ListeningEvent(
                id = "a2", identityKey = "A", title = "Short Hit", artist = "Singer A", album = "Album A",
                startedAtMs = epochMs(today, 21, 5), effectiveDurationMs = 40_000L,
            ),
            ListeningEvent(
                id = "a3", identityKey = "A", title = "Short Hit", artist = "Singer A", album = "Album A",
                startedAtMs = epochMs(today.minusDays(1), 8), effectiveDurationMs = 40_000L,
            ),
            ListeningEvent(
                id = "b1", identityKey = "B", title = "Long Epic", artist = "Singer B", album = "Album B",
                startedAtMs = epochMs(today.minusDays(2), 21), effectiveDurationMs = 300_000L,
            ),
            ListeningEvent(
                id = "c1", identityKey = "C", title = "Old Track", artist = "Singer C", album = "Album C",
                startedAtMs = epochMs(today.minusDays(20), 14), effectiveDurationMs = 100_000L,
            ),
        )

        val report7ByCount = ListeningLedgerStore.buildPeriodReport(
            events = events,
            period = StatsPeriod.Last7Days,
            rankBy = RankBy.PLAY_COUNT,
            nowMs = nowMs,
            zoneId = zone,
        )
        assertEquals(4, report7ByCount.totalEffectivePlays)
        assertEquals(420_000L, report7ByCount.totalDurationMs)
        assertEquals(7, report7ByCount.dailyTrend.size)
        assertEquals(3, report7ByCount.hourlyDistribution[21])
        assertEquals(1, report7ByCount.hourlyDistribution[8])
        assertEquals("A", report7ByCount.topTracks.first().identityKey)
        assertEquals("Singer A", report7ByCount.topArtists.first().artist)
        assertEquals("Album A", report7ByCount.topAlbums.first().album)

        val report7ByDuration = ListeningLedgerStore.buildPeriodReport(
            events = events,
            period = StatsPeriod.Last7Days,
            rankBy = RankBy.DURATION,
            nowMs = nowMs,
            zoneId = zone,
        )
        assertEquals("B", report7ByDuration.topTracks.first().identityKey)
        assertEquals("Singer B", report7ByDuration.topArtists.first().artist)
        assertEquals("Album B", report7ByDuration.topAlbums.first().album)

        val report30 = ListeningLedgerStore.buildPeriodReport(
            events = events,
            period = StatsPeriod.Last30Days,
            rankBy = RankBy.PLAY_COUNT,
            nowMs = nowMs,
            zoneId = zone,
        )
        assertEquals(5, report30.totalEffectivePlays)

        // Custom range covering only 20 days ago
        val customStart = epochMs(today.minusDays(21), 0)
        val customEnd = epochMs(today.minusDays(19), 23, 59)
        val customReport = ListeningLedgerStore.buildPeriodReport(
            events = events,
            period = StatsPeriod.Custom(customStart, customEnd),
            nowMs = nowMs,
            zoneId = zone,
        )
        assertEquals(1, customReport.totalEffectivePlays)
        assertEquals("C", customReport.topTracks.first().identityKey)
    }

    @Test
    fun privacyManagement_deleteByTrackDateRangeClearPauseAndExport() {
        val file = File(tempFolder.root, "privacy_ledger.json")
        val store = ListeningLedgerStore(file)
        val today = LocalDate.of(2026, 12, 23)

        val e1 = ListeningEvent(
            id = "1",
            identityKey = "track:1",
            title = "Hello, \"World\"",
            artist = "Artist A",
            album = "Album A",
            startedAtMs = epochMs(today.minusDays(5), 10),
            effectiveDurationMs = 50_000L,
        )
        val e2 = ListeningEvent(
            id = "2",
            identityKey = "track:2",
            title = "Track Two",
            artist = "Artist B",
            album = "Album B",
            startedAtMs = epochMs(today.minusDays(2), 10),
            effectiveDurationMs = 60_000L,
        )
        val e3 = ListeningEvent(
            id = "3",
            identityKey = "track:3",
            title = "Track Three",
            artist = "Artist C",
            album = "Album C",
            startedAtMs = epochMs(today, 10),
            effectiveDurationMs = 70_000L,
        )
        store.recordEvents(listOf(e1, e2, e3))

        // Export JSON & CSV before deletion
        val jsonStr = store.exportJson()
        val parsed = JSONObject(jsonStr)
        assertEquals(3, parsed.getInt("count"))
        assertEquals(3, parsed.getJSONArray("events").length())

        val csvStr = store.exportCsv()
        assertTrue(csvStr.startsWith("id,identityKey,title,artist,"))
        assertTrue(csvStr.contains("\"Hello, \"\"World\"\"\""))

        // Delete by track
        val deletedTrack = store.deleteByTrack("track:1")
        assertEquals(1, deletedTrack)
        assertEquals(2, store.getAllEvents().size)

        // Delete by date range (only e2 at today-2)
        val deletedRange = store.deleteByDateRange(
            epochMs(today.minusDays(3), 0),
            epochMs(today.minusDays(1), 23, 59),
        )
        assertEquals(1, deletedRange)
        assertEquals(listOf("track:3"), store.getAllEvents().map { it.identityKey })

        // Pause recording and verify persistence + write suppression
        store.setRecordingEnabled(false)
        val reloadedPaused = ListeningLedgerStore(file)
        assertFalse(reloadedPaused.isRecordingEnabled)
        assertFalse(reloadedPaused.recordEvent(e1))
        assertEquals(1, reloadedPaused.getAllEvents().size)

        // Clear all
        val cleared = reloadedPaused.clearAll()
        assertEquals(1, cleared)
        assertTrue(reloadedPaused.getAllEvents().isEmpty())
    }
}
