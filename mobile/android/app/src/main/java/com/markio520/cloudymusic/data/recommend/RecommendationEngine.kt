package com.markio520.cloudymusic.data.recommend

import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.model.TrackItem
import org.json.JSONArray
import org.json.JSONObject
import java.time.LocalDate
import java.time.ZoneId
import kotlin.math.ln
import kotlin.math.min
import kotlin.random.Random

/**
 * Local listening behavior statistics for a single track.
 * Maintained strictly offline on device; never uploaded.
 */
data class TrackPlayStats(
    val identityKey: String,
    val playCount: Int = 0,
    val completedCount: Int = 0,
    val skipCount: Int = 0,
    val repeatCount: Int = 0,
    val totalListenMs: Long = 0L,
    val lastPlayedAtMs: Long = 0L,
)

/**
 * A recommended track paired with its deterministic score and a truthful,
 * human-readable Chinese explanation derived from real local signals.
 */
data class RecommendedTrack(
    val track: TrackItem,
    val score: Double,
    val reason: String,
)

/**
 * User-controlled offline recommendation preferences persisted under `kv_state`.
 */
data class RecommendationPreferences(
    val personalizedEnabled: Boolean = true,
    val recordBehaviorEnabled: Boolean = true,
    val dislikedTrackKeys: Set<String> = emptySet(),
    val reducedArtists: Set<String> = emptySet(),
    val recentDailyHistory: Map<String, List<String>> = emptyMap(),
)

/**
 * Undo token returned after a Private FM negative feedback action.
 */
data class FmFeedbackUndo(
    val kind: String,
    val target: String,
    val label: String,
)

/**
 * Pure Kotlin offline recommendation engine implementing R01–R05:
 * - R01: Local preference scoring model with explainable Chinese reasons
 * - R02: Deterministic daily recommendations with manual batch refresh & cross-day decay
 * - R03: Private FM session engine (via [PrivateFmEngine])
 * - R04: Metadata & co-play based similar track finder without fabricated reasons
 * - R05: Isolated preference persistence in `kv_state` (`recommend_prefs_v1`)
 */
object RecommendationEngine {

    const val PREFS_STATE_KEY = "recommend_prefs_v1"
    const val UNDO_KIND_DISLIKE_TRACK = "dislike_track"
    const val UNDO_KIND_REDUCE_ARTIST = "reduce_artist"

    private const val DAY_MS = 86_400_000L
    private const val RECENT_PLAY_COOLDOWN_MS = 2L * 3_600_000L
    internal const val NEW_TRACK_WINDOW_MS = 7L * DAY_MS

    internal fun isNewlyAdded(addedAt: Long, nowMs: Long): Boolean =
        addedAt > 0L && nowMs >= addedAt && nowMs - addedAt < NEW_TRACK_WINDOW_MS
    private const val MAX_HISTORY_DAYS = 7

    private val UNKNOWN_TOKENS = setOf(
        "",
        "unknown",
        "unknown artist",
        "unknown album",
        "various artists",
        "未知歌手",
        "未知专辑",
        "未知",
        "群星",
    )

    private val ARTIST_SPLIT_REGEX = Regex("\\s*(?:/|、|,|，|&|\\bfeat\\.?\\b|\\bft\\.?)\\s*", RegexOption.IGNORE_CASE)
    private val GENRE_SPLIT_REGEX = Regex("\\s*(?:/|、|,|，|;|；)\\s*")

    internal data class AffinityProfile(
        val artistScores: Map<String, Double>,
        val albumScores: Map<String, Double>,
        val recentDailyCounts: Map<String, Int>,
    )

    // -------------------------------------------------------------------------
    // R01: Local Preference Model
    // -------------------------------------------------------------------------

    fun isTrackExcluded(track: TrackItem, prefs: RecommendationPreferences): Boolean {
        if (!track.playable) return true
        if (track.identityKey in prefs.dislikedTrackKeys) return true
        if (isArtistReduced(track.artist, prefs.reducedArtists)) return true
        return false
    }

    fun isArtistReduced(artist: String, reducedArtists: Set<String>): Boolean {
        if (reducedArtists.isEmpty() || artist.isBlank()) return false
        val normalizedReduced = reducedArtists.mapTo(HashSet()) { normalizeToken(it) }.apply { remove("") }
        if (normalizedReduced.isEmpty()) return false
        val full = normalizeToken(artist)
        if (full in normalizedReduced) return true
        return splitArtists(artist).any { it in normalizedReduced }
    }

    /**
     * Scores a single track against local listening stats, favorites, artist/album affinity,
     * recent 3-day daily recommendation decay, and cold-start exposure for newly added tracks.
     */
    fun scoreTrack(
        track: TrackItem,
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        dateKey: String = LocalDate.now().toString(),
        nowMs: Long = defaultNowMsForDate(dateKey),
    ): RecommendedTrack {
        val profile = buildAffinityProfile(allTracks, favoriteKeys, playStats, prefs, dateKey)
        return scoreTrackWithProfile(
            track = track,
            favoriteKeys = favoriteKeys,
            playStats = playStats,
            prefs = prefs,
            profile = profile,
            nowMs = nowMs,
        )
    }

    internal fun buildAffinityProfile(
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        dateKey: String,
    ): AffinityProfile {
        val artistScores = HashMap<String, Double>()
        val albumScores = HashMap<String, Double>()

        if (prefs.personalizedEnabled) {
            for (t in allTracks) {
                if (t.identityKey in prefs.dislikedTrackKeys) continue
                val stats = playStats[t.identityKey]
                val isFav = t.identityKey in favoriteKeys
                val signal = computeRawTrackAffinity(isFav, stats)
                if (signal == 0.0) continue

                for (artistToken in splitArtists(t.artist)) {
                    artistScores[artistToken] = (artistScores[artistToken] ?: 0.0) + signal
                }
                val albumToken = normalizeAlbum(t.album)
                if (albumToken.isNotEmpty()) {
                    albumScores[albumToken] = (albumScores[albumToken] ?: 0.0) + signal
                }
            }
        }

        val recentDailyCounts = computeRecentDailyPenaltyMap(prefs.recentDailyHistory, dateKey)
        return AffinityProfile(
            artistScores = artistScores,
            albumScores = albumScores,
            recentDailyCounts = recentDailyCounts,
        )
    }

    internal fun scoreTrackWithProfile(
        track: TrackItem,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        profile: AffinityProfile,
        nowMs: Long,
        sessionArtistBoost: Double = 0.0,
    ): RecommendedTrack {
        if (track.identityKey in prefs.dislikedTrackKeys) {
            return RecommendedTrack(track, -1000.0, "已标记不喜欢")
        }

        val reducedPenalty = if (isArtistReduced(track.artist, prefs.reducedArtists)) -60.0 else 0.0
        val recentDecay = (profile.recentDailyCounts[track.identityKey] ?: 0) * -16.0
        val isNewTrack = isNewlyAdded(track.addedAt, nowMs)

        if (!prefs.personalizedEnabled) {
            val base = 10.0 + (if (isNewTrack) 6.0 else 0.0) + recentDecay + reducedPenalty
            val reason = if (isNewTrack) "近期新加入曲库" else "曲库精选发现"
            return RecommendedTrack(track, base, reason)
        }

        val stats = playStats[track.identityKey]
        val isFavorite = track.identityKey in favoriteKeys
        val playCount = stats?.playCount ?: 0
        val completedCount = stats?.completedCount ?: 0
        val skipCount = stats?.skipCount ?: 0
        val repeatCount = stats?.repeatCount ?: 0
        val totalListenMs = stats?.totalListenMs ?: 0L
        val lastPlayedAtMs = stats?.lastPlayedAtMs ?: 0L

        var score = 10.0 + recentDecay + reducedPenalty + sessionArtistBoost
        val reasons = mutableListOf<Pair<Double, String>>()

        // 1. Favorite signal
        if (isFavorite) {
            score += 26.0
            reasons.add(26.0 to "你收藏的歌曲")
        }

        // 2. Effective play count
        if (playCount > 0) {
            val playBoost = min(22.0, ln(1.0 + playCount) * 8.0)
            score += playBoost
            if (playCount >= 3) {
                reasons.add(playBoost to "经常收听的曲目")
            }
        }

        // 3. Total effective listening duration
        if (totalListenMs > 0L) {
            val listenMinutes = totalListenMs / 60_000.0
            val listenBoost = min(14.0, ln(1.0 + listenMinutes) * 4.2)
            score += listenBoost
        }

        // 4. Completion ratio
        if (playCount > 0) {
            val completionRate = (completedCount.toDouble() / playCount.toDouble()).coerceIn(0.0, 1.0)
            if (completionRate >= 0.7 && completedCount >= 1) {
                val completeBoost = 9.0 * completionRate
                score += completeBoost
                if (completedCount >= 2) {
                    reasons.add((completeBoost + 6.0) to "经常完整听完")
                }
            } else if (completionRate < 0.3 && playCount >= 2) {
                score -= 5.0
            }
        }

        // 5. Repeat listening weight
        if (repeatCount > 0) {
            val repeatBoost = min(20.0, repeatCount * 5.5)
            score += repeatBoost
            if (repeatCount >= 2) {
                reasons.add((repeatBoost + 5.0) to "曾反复单曲循环")
            }
        }

        // 6. Active skip penalty
        if (skipCount > 0) {
            val skipPenalty = min(28.0, skipCount * 6.0)
            score -= skipPenalty
            if (skipCount > completedCount + 1) {
                score -= 6.0
            }
        }

        // 7. Recency / rediscovery
        if (lastPlayedAtMs > 0L && nowMs >= lastPlayedAtMs) {
            val ageMs = nowMs - lastPlayedAtMs
            when {
                ageMs < RECENT_PLAY_COOLDOWN_MS -> {
                    score -= 4.5
                }
                ageMs <= 7L * DAY_MS -> {
                    val recencyBoost = 9.0
                    score += recencyBoost
                    if (playCount >= 2 && skipCount == 0) {
                        reasons.add((recencyBoost + 4.0) to "最近常听")
                    }
                }
                ageMs >= 14L * DAY_MS && (isFavorite || completedCount >= 1) -> {
                    val rediscoverBoost = 8.5
                    score += rediscoverBoost
                    reasons.add((rediscoverBoost + 5.0) to "好久没听，再听一遍")
                }
            }
        }

        // 8. Frequent artist affinity
        val artistTokens = splitArtists(track.artist)
        val bestArtistAffinity = artistTokens.maxOfOrNull { profile.artistScores[it] ?: 0.0 } ?: 0.0
        if (bestArtistAffinity > 8.0) {
            val artistBoost = min(16.0, ln(1.0 + bestArtistAffinity) * 4.2)
            score += artistBoost
            val displayArtist = track.artist.trim().take(16)
            if (displayArtist.isNotEmpty()) {
                reasons.add(artistBoost to "常听歌手 · $displayArtist")
            }
        }

        // 9. Frequent album affinity
        val albumToken = normalizeAlbum(track.album)
        val albumAffinity = if (albumToken.isNotEmpty()) profile.albumScores[albumToken] ?: 0.0 else 0.0
        if (albumAffinity > 8.0) {
            val albumBoost = min(12.0, ln(1.0 + albumAffinity) * 3.6)
            score += albumBoost
            val displayAlbum = track.album.trim().take(14)
            if (displayAlbum.isNotEmpty()) {
                reasons.add(albumBoost to "常听专辑《$displayAlbum》")
            }
        }

        // 10. Cold-start exposure for newly added tracks
        if (isNewTrack && playCount <= 1 && skipCount == 0) {
            val freshBoost = 11.5
            score += freshBoost
            reasons.add((freshBoost + 3.0) to "近期新加入曲库")
        }

        val chosenReason = reasons.maxByOrNull { it.first }?.second ?: when {
            playCount == 0 -> "曲库中尚未听过，换换口味"
            playCount == 1 -> "曲库中较少播放，换换口味"
            else -> "根据你的本地听歌偏好推荐"
        }

        return RecommendedTrack(track = track, score = score, reason = chosenReason)
    }

    // -------------------------------------------------------------------------
    // R02: Daily Recommendations
    // -------------------------------------------------------------------------

    /**
     * Generates deterministic daily recommendations for `(dateKey, batchIndex)`.
     * - Stable within the same day & batch.
     * - Balances familiar songs, newly added songs, and less-played discovery songs.
     * - Applies cross-day decay based on `prefs.recentDailyHistory` (last 3 days).
     * - Supports manual refresh via `batchIndex + 1`.
     * - Never pads with duplicates or fabricated items when library is small.
     */
    fun generateDailyRecommendations(
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        dateKey: String,
        batchIndex: Int = 0,
        limit: Int = 20,
        nowMs: Long = defaultNowMsForDate(dateKey),
    ): List<RecommendedTrack> {
        if (limit <= 0 || allTracks.isEmpty()) return emptyList()

        val eligible = allTracks
            .distinctBy { it.identityKey }
            .filterNot { isTrackExcluded(it, prefs) }
            .sortedBy { it.identityKey }

        if (eligible.isEmpty()) return emptyList()

        val profile = buildAffinityProfile(allTracks, favoriteKeys, playStats, prefs, dateKey)
        val safeBatch = batchIndex.coerceAtLeast(0)

        // When user taps "换一批" (batchIndex > 0), softly deprioritize tracks shown in the
        // immediately preceding batches of the same day so each batch feels genuinely fresh.
        val previousBatchKeys = if (safeBatch > 0 && eligible.size > limit) {
            collectPreviousBatchKeys(
                eligible = eligible,
                favoriteKeys = favoriteKeys,
                playStats = playStats,
                prefs = prefs,
                profile = profile,
                dateKey = dateKey,
                batchIndex = safeBatch,
                limit = limit,
                nowMs = nowMs,
            )
        } else {
            emptySet()
        }

        return selectDailyBatch(
            eligible = eligible,
            favoriteKeys = favoriteKeys,
            playStats = playStats,
            prefs = prefs,
            profile = profile,
            dateKey = dateKey,
            batchIndex = safeBatch,
            limit = limit,
            nowMs = nowMs,
            previousBatchKeys = previousBatchKeys,
        )
    }

    /**
     * Records a day's recommended track keys into `recentDailyHistory` while keeping
     * only the most recent [maxDays] days.
     */
    fun recordDailyHistory(
        prefs: RecommendationPreferences,
        dateKey: String,
        tracks: List<RecommendedTrack>,
        maxDays: Int = MAX_HISTORY_DAYS,
    ): RecommendationPreferences {
        if (tracks.isEmpty()) return prefs
        val updated = LinkedHashMap(prefs.recentDailyHistory)
        updated[dateKey] = tracks.map { it.track.identityKey }.distinct()
        val trimmed = updated.entries
            .sortedByDescending { it.key }
            .take(maxDays.coerceAtLeast(1))
            .associate { it.key to it.value }
        return prefs.copy(recentDailyHistory = trimmed)
    }

    private fun collectPreviousBatchKeys(
        eligible: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        profile: AffinityProfile,
        dateKey: String,
        batchIndex: Int,
        limit: Int,
        nowMs: Long,
    ): Set<String> {
        val seen = HashSet<String>()
        val lookbackStart = (batchIndex - 2).coerceAtLeast(0)
        for (prev in lookbackStart until batchIndex) {
            val prevBatch = selectDailyBatch(
                eligible = eligible,
                favoriteKeys = favoriteKeys,
                playStats = playStats,
                prefs = prefs,
                profile = profile,
                dateKey = dateKey,
                batchIndex = prev,
                limit = limit,
                nowMs = nowMs,
                previousBatchKeys = seen,
            )
            prevBatch.forEach { seen.add(it.track.identityKey) }
        }
        return seen
    }

    private fun selectDailyBatch(
        eligible: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        prefs: RecommendationPreferences,
        profile: AffinityProfile,
        dateKey: String,
        batchIndex: Int,
        limit: Int,
        nowMs: Long,
        previousBatchKeys: Set<String>,
    ): List<RecommendedTrack> {
        val rng = Random(stableHash64("daily:$dateKey:$batchIndex"))
        val jitterScale = if (prefs.personalizedEnabled) 6.5 else 20.0

        val scored = eligible.map { track ->
            val base = scoreTrackWithProfile(
                track = track,
                favoriteKeys = favoriteKeys,
                playStats = playStats,
                prefs = prefs,
                profile = profile,
                nowMs = nowMs,
            )
            val prevPenalty = if (track.identityKey in previousBatchKeys) -24.0 else 0.0
            val jitter = rng.nextDouble() * jitterScale
            base.copy(score = base.score + prevPenalty + jitter)
        }.sortedWith(compareByDescending<RecommendedTrack> { it.score }.thenBy { it.track.identityKey })

        val targetCount = min(limit, scored.size)
        if (!prefs.personalizedEnabled || scored.size <= 3) {
            return scored.take(targetCount)
        }

        val familiarBucket = mutableListOf<RecommendedTrack>()
        val freshBucket = mutableListOf<RecommendedTrack>()
        val exploreBucket = mutableListOf<RecommendedTrack>()

        for (item in scored) {
            val stats = playStats[item.track.identityKey]
            val plays = stats?.playCount ?: 0
            val isNew = isNewlyAdded(item.track.addedAt, nowMs)
            val isFamiliar = item.track.identityKey in favoriteKeys || plays >= 2

            when {
                isNew && plays <= 1 -> freshBucket.add(item)
                isFamiliar -> familiarBucket.add(item)
                else -> exploreBucket.add(item)
            }
        }

        val familiarQuota = ((targetCount * 0.50).toInt()).coerceAtLeast(1)
        val freshQuota = if (freshBucket.isNotEmpty()) ((targetCount * 0.20).toInt()).coerceAtLeast(1) else 0
        val exploreQuota = (targetCount - familiarQuota - freshQuota).coerceAtLeast(0)

        val picked = mutableListOf<RecommendedTrack>()
        val pickedKeys = HashSet<String>()
        val artistCounts = HashMap<String, Int>()
        val maxPerArtist = if (targetCount >= 8) 3 else 2

        fun pickFrom(bucket: List<RecommendedTrack>, quota: Int, enforceArtistCap: Boolean) {
            var added = 0
            for (item in bucket) {
                if (added >= quota || picked.size >= targetCount) break
                if (item.track.identityKey in pickedKeys) continue
                val artistKey = normalizeToken(item.track.artist)
                if (enforceArtistCap && artistKey.isNotEmpty() && (artistCounts[artistKey] ?: 0) >= maxPerArtist) {
                    continue
                }
                picked.add(item)
                pickedKeys.add(item.track.identityKey)
                if (artistKey.isNotEmpty()) {
                    artistCounts[artistKey] = (artistCounts[artistKey] ?: 0) + 1
                }
                added++
            }
        }

        pickFrom(familiarBucket, familiarQuota, enforceArtistCap = true)
        pickFrom(freshBucket, freshQuota, enforceArtistCap = true)
        pickFrom(exploreBucket, exploreQuota, enforceArtistCap = true)

        // Fill remaining slots with highest-scoring unpicked items (first respecting artist cap, then relaxing)
        if (picked.size < targetCount) {
            pickFrom(scored, targetCount - picked.size, enforceArtistCap = true)
        }
        if (picked.size < targetCount) {
            pickFrom(scored, targetCount - picked.size, enforceArtistCap = false)
        }

        return interleaveSmoothly(picked, favoriteKeys, playStats)
    }

    private fun interleaveSmoothly(
        items: List<RecommendedTrack>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
    ): List<RecommendedTrack> {
        if (items.size <= 3) return items
        val primary = ArrayDeque<RecommendedTrack>()
        val discovery = ArrayDeque<RecommendedTrack>()
        for (item in items) {
            val plays = playStats[item.track.identityKey]?.playCount ?: 0
            if (item.track.identityKey in favoriteKeys || plays >= 2) {
                primary.addLast(item)
            } else {
                discovery.addLast(item)
            }
        }
        val result = ArrayList<RecommendedTrack>(items.size)
        while (primary.isNotEmpty() || discovery.isNotEmpty()) {
            if (primary.isNotEmpty()) result.add(primary.removeFirst())
            if (primary.isNotEmpty()) result.add(primary.removeFirst())
            if (discovery.isNotEmpty()) result.add(discovery.removeFirst())
        }
        return result
    }

    // -------------------------------------------------------------------------
    // R04: Similar Tracks Recommendation
    // -------------------------------------------------------------------------

    /**
     * Finds tracks similar to [seedTrack] using only verifiable local signals:
     * same artist, same album, shared genre/style metadata, frequent co-play pairs,
     * and shared favorite collection. Never fabricates reasons or pads unrelated tracks.
     */
    fun findSimilarTracks(
        seedTrack: TrackItem,
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        coPlayPairs: Map<String, Map<String, Int>> = emptyMap(),
        prefs: RecommendationPreferences = RecommendationPreferences(),
        limit: Int = 20,
        genres: Map<String, String> = emptyMap(),
        albumArtists: Map<String, String> = emptyMap(),
    ): List<RecommendedTrack> {
        if (limit <= 0 || allTracks.isEmpty()) return emptyList()

        val seedArtists = splitArtists(seedTrack.artist).toSet()
        val seedAlbum = normalizeAlbum(seedTrack.album)
        fun genreTokens(track: TrackItem): Set<String> {
            val override = genres[track.identityKey].orEmpty()
            return if (override.isBlank()) extractGenres(track)
            else override.split(GENRE_SPLIT_REGEX).map { it.trim() }.filter { normalizeToken(it).isNotBlank() }.toSet()
        }
        fun artistCredit(track: TrackItem) = normalizeToken(albumArtists[track.identityKey].orEmpty().ifBlank { track.artist })
        val seedCredit = artistCredit(seedTrack)
        val seedGenres = genreTokens(seedTrack)
        val seedIsFav = seedTrack.identityKey in favoriteKeys

        val candidates = mutableListOf<RecommendedTrack>()

        for (candidate in allTracks.distinctBy { it.identityKey }) {
            if (candidate.identityKey == seedTrack.identityKey) continue
            if (isTrackExcluded(candidate, prefs)) continue

            var score = 0.0
            val signals = mutableListOf<Pair<Double, String>>()

            // 1. Same artist
            if (seedArtists.isNotEmpty()) {
                val candArtists = splitArtists(candidate.artist)
                val sharedArtist = candArtists.firstOrNull { it in seedArtists }
                if (sharedArtist != null) {
                    val artistWeight = 36.0
                    score += artistWeight
                    val displayName = findDisplayArtistToken(candidate.artist, sharedArtist)
                    signals.add(artistWeight to "同一歌手 · $displayName")
                }
            }

            // 2. Same album
            val candAlbum = normalizeAlbum(candidate.album)
            if (seedAlbum.isNotEmpty() && candAlbum == seedAlbum &&
                seedCredit.isNotEmpty() && artistCredit(candidate) == seedCredit) {
                val albumWeight = 28.0
                score += albumWeight
                signals.add(albumWeight to "来自同一专辑《${seedTrack.album.trim()}》")
            }

            // 3. Shared genre / style from reliable metadata
            if (seedGenres.isNotEmpty()) {
                val candGenres = genreTokens(candidate)
                val sharedGenres = seedGenres.filter { a -> candGenres.any { b -> a.equals(b, ignoreCase = true) } }
                if (sharedGenres.isNotEmpty()) {
                    val genreWeight = min(30.0, sharedGenres.size * 22.0)
                    score += genreWeight
                    signals.add(genreWeight to "相似风格 · ${sharedGenres.first()}")
                }
            }

            // 4. Co-play pairs (frequently played consecutively)
            val forwardCoPlay = coPlayPairs[seedTrack.identityKey]?.get(candidate.identityKey) ?: 0
            val reverseCoPlay = coPlayPairs[candidate.identityKey]?.get(seedTrack.identityKey) ?: 0
            val totalCoPlay = forwardCoPlay + reverseCoPlay
            if (totalCoPlay > 1) {
                val coPlayWeight = min(32.0, totalCoPlay * 11.0)
                score += coPlayWeight
                signals.add(coPlayWeight to "经常和这首歌连续收听")
            }

            // 5. Related favorites (only when BOTH seed and candidate are favorited)
            if (seedIsFav && candidate.identityKey in favoriteKeys) {
                val favWeight = 10.0
                score += favWeight
                signals.add(favWeight to "同在你的喜欢曲库中")
            }

            if (score > 0.0 && signals.isNotEmpty()) {
                val topReason = signals.maxByOrNull { it.first }!!.second
                candidates.add(RecommendedTrack(track = candidate, score = score, reason = topReason))
            }
        }

        return candidates
            .sortedWith(compareByDescending<RecommendedTrack> { it.score }.thenBy { it.track.identityKey })
            .take(limit)
    }

    /**
     * Builds a roam playback queue starting with [seedTrack] followed by verified similar tracks.
     */
    fun buildRoamQueueFromSeed(
        seedTrack: TrackItem,
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        coPlayPairs: Map<String, Map<String, Int>> = emptyMap(),
        prefs: RecommendationPreferences = RecommendationPreferences(),
        limit: Int = 20,
    ): List<TrackItem> {
        val similar = findSimilarTracks(
            seedTrack = seedTrack,
            allTracks = allTracks,
            favoriteKeys = favoriteKeys,
            coPlayPairs = coPlayPairs,
            prefs = prefs,
            limit = limit,
        )
        return buildList {
            add(seedTrack)
            similar.forEach { add(it.track) }
        }
    }

    // -------------------------------------------------------------------------
    // R05: Preference Persistence & Reset
    // -------------------------------------------------------------------------

    fun serializePreferences(prefs: RecommendationPreferences): String {
        val root = JSONObject()
        root.put("personalizedEnabled", prefs.personalizedEnabled)
        root.put("recordBehaviorEnabled", prefs.recordBehaviorEnabled)
        root.put("dislikedTrackKeys", JSONArray(prefs.dislikedTrackKeys.sorted()))
        root.put("reducedArtists", JSONArray(prefs.reducedArtists.sorted()))

        val historyObj = JSONObject()
        for ((date, keys) in prefs.recentDailyHistory.toSortedMap()) {
            historyObj.put(date, JSONArray(keys))
        }
        root.put("recentDailyHistory", historyObj)
        return root.toString()
    }

    fun deserializePreferences(raw: String): RecommendationPreferences {
        if (raw.isBlank()) return RecommendationPreferences()
        return runCatching {
            val root = JSONObject(raw)
            val personalized = root.optBoolean("personalizedEnabled", true)
            val recordBehavior = root.optBoolean("recordBehaviorEnabled", true)

            val disliked = LinkedHashSet<String>()
            val dislikedArr = root.optJSONArray("dislikedTrackKeys")
            if (dislikedArr != null) {
                for (i in 0 until dislikedArr.length()) {
                    val v = dislikedArr.optString(i).trim()
                    if (v.isNotEmpty()) disliked.add(v)
                }
            }

            val reduced = LinkedHashSet<String>()
            val reducedArr = root.optJSONArray("reducedArtists")
            if (reducedArr != null) {
                for (i in 0 until reducedArr.length()) {
                    val v = reducedArr.optString(i).trim()
                    if (v.isNotEmpty()) reduced.add(v)
                }
            }

            val history = LinkedHashMap<String, List<String>>()
            val historyObj = root.optJSONObject("recentDailyHistory")
            if (historyObj != null) {
                val keysIter = historyObj.keys()
                while (keysIter.hasNext()) {
                    val dateKey = keysIter.next()
                    val arr = historyObj.optJSONArray(dateKey) ?: continue
                    val list = ArrayList<String>(arr.length())
                    for (i in 0 until arr.length()) {
                        val trackKey = arr.optString(i).trim()
                        if (trackKey.isNotEmpty()) list.add(trackKey)
                    }
                    if (list.isNotEmpty()) {
                        history[dateKey] = list
                    }
                }
            }

            RecommendationPreferences(
                personalizedEnabled = personalized,
                recordBehaviorEnabled = recordBehavior,
                dislikedTrackKeys = disliked,
                reducedArtists = reduced,
                recentDailyHistory = history,
            )
        }.getOrElse { RecommendationPreferences() }
    }

    fun loadPreferences(db: CloudyDatabase): RecommendationPreferences {
        return deserializePreferences(db.getState(PREFS_STATE_KEY))
    }

    fun savePreferences(db: CloudyDatabase, prefs: RecommendationPreferences) {
        db.putState(PREFS_STATE_KEY, serializePreferences(prefs))
    }

    /**
     * Resets ONLY recommendation preferences in `kv_state`.
     * Never touches favorites, playlists, tracks, or local audio files.
     */
    fun resetPreferences(db: CloudyDatabase): RecommendationPreferences {
        val defaults = RecommendationPreferences()
        savePreferences(db, defaults)
        return defaults
    }

    // -------------------------------------------------------------------------
    // Internal Helpers
    // -------------------------------------------------------------------------

    fun defaultNowMsForDate(dateKey: String): Long {
        val date = runCatching { LocalDate.parse(dateKey) }.getOrElse { LocalDate.now() }
        return if (date == LocalDate.now()) System.currentTimeMillis()
            else date.plusDays(1).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli() - 1L
    }

    internal fun computeRawTrackAffinity(isFavorite: Boolean, stats: TrackPlayStats?): Double {
        var score = if (isFavorite) 18.0 else 0.0
        if (stats != null) {
            score += min(16.0, stats.playCount * 2.5)
            score += min(12.0, stats.completedCount * 3.0)
            score += min(14.0, stats.repeatCount * 4.0)
            score -= min(18.0, stats.skipCount * 4.0)
        }
        return score
    }

    internal fun computeRecentDailyPenaltyMap(
        history: Map<String, List<String>>,
        currentDateKey: String,
    ): Map<String, Int> {
        if (history.isEmpty()) return emptyMap()
        val currentDate = runCatching { LocalDate.parse(currentDateKey) }.getOrNull()
        val counts = HashMap<String, Int>()
        for ((dateStr, keys) in history) {
            if (dateStr == currentDateKey) continue
            val include = if (currentDate != null) {
                val histDate = runCatching { LocalDate.parse(dateStr) }.getOrNull()
                if (histDate != null) {
                    val diff = currentDate.toEpochDay() - histDate.toEpochDay()
                    diff in 1L..3L
                } else {
                    false
                }
            } else {
                true
            }
            if (!include) continue
            for (k in keys.distinct()) {
                counts[k] = (counts[k] ?: 0) + 1
            }
        }
        return counts
    }

    internal fun normalizeToken(raw: String): String {
        val trimmed = raw.trim().lowercase()
        return if (trimmed in UNKNOWN_TOKENS) "" else trimmed
    }

    internal fun normalizeAlbum(album: String): String = normalizeToken(album)

    internal fun splitArtists(artist: String): List<String> {
        if (artist.isBlank()) return emptyList()
        return artist.split(ARTIST_SPLIT_REGEX)
            .map { normalizeToken(it) }
            .filter { it.isNotEmpty() }
            .distinct()
    }

    private fun findDisplayArtistToken(rawArtist: String, normalizedTarget: String): String {
        val parts = rawArtist.split(ARTIST_SPLIT_REGEX).map { it.trim() }.filter { it.isNotEmpty() }
        return parts.firstOrNull { normalizeToken(it) == normalizedTarget } ?: rawArtist.trim()
    }

    internal fun extractGenres(track: TrackItem): Set<String> {
        val raw = track.rawSourceJson.trim()
        if (!raw.startsWith("{")) return emptySet()
        return runCatching {
            val obj = JSONObject(raw)
            val result = LinkedHashSet<String>()
            for (field in listOf("genre", "style", "tags")) {
                when (val value = obj.opt(field)) {
                    is String -> {
                        value.split(GENRE_SPLIT_REGEX)
                            .map { it.trim() }
                            .filter { it.isNotEmpty() && normalizeToken(it).isNotEmpty() }
                            .forEach { result.add(it) }
                    }
                    is JSONArray -> {
                        for (i in 0 until value.length()) {
                            val item = value.optString(i).trim()
                            if (item.isNotEmpty() && normalizeToken(item).isNotEmpty()) {
                                result.add(item)
                            }
                        }
                    }
                }
            }
            result
        }.getOrElse { emptySet() }
    }

    internal fun stableHash64(input: String): Long {
        var hash = -0x340d631b7bdddcdbL // FNV-1a 64-bit offset basis
        for (ch in input) {
            hash = hash xor ch.code.toLong()
            hash *= 0x100000001b3L
        }
        return hash
    }
}

/**
 * R03: Offline Private FM session engine.
 * Generates & refills an adaptive queue, avoids short-term repetition,
 * reacts to like/play/skip feedback, and supports dislike / reduce-artist with undo.
 */
class PrivateFmEngine(
    initialPreferences: RecommendationPreferences = RecommendationPreferences(),
    private val recentSessionWindow: Int = 30,
    private val randomSeed: Long? = null,
) {
    private var preferences: RecommendationPreferences = initialPreferences
    private val queue = ArrayDeque<RecommendedTrack>()
    private val sessionHistory = ArrayDeque<String>()
    private val sessionArtistAffinity = HashMap<String, Double>()
    private var current: RecommendedTrack? = null
    private var lastUndo: FmFeedbackUndo? = null
    private var refillCounter: Long = 0L

    fun currentPreferences(): RecommendationPreferences = preferences

    fun updatePreferences(newPrefs: RecommendationPreferences) {
        preferences = newPrefs
        purgeExcludedFromQueue()
    }

    fun peekCurrent(): RecommendedTrack? = current

    fun peekQueue(): List<RecommendedTrack> = queue.toList()

    fun peekLastUndo(): FmFeedbackUndo? = lastUndo

    fun resetSession() {
        queue.clear()
        sessionHistory.clear()
        sessionArtistAffinity.clear()
        current = null
        lastUndo = null
        refillCounter = 0L
    }

    /**
     * Ensures the upcoming FM queue has up to [minSize] eligible candidates.
     * Returns empty list when no playable, non-excluded tracks exist.
     */
    fun ensureQueue(
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        minSize: Int = 10,
        nowMs: Long = System.currentTimeMillis(),
        avoidKeys: Set<String> = emptySet(),
    ): List<RecommendedTrack> {
        purgeExcludedFromQueue()
        if (queue.size >= minSize) return queue.toList()

        val eligible = allTracks
            .distinctBy { it.identityKey }
            .filterNot { it.identityKey in avoidKeys || RecommendationEngine.isTrackExcluded(it, preferences) }
            .sortedBy { it.identityKey }

        if (eligible.isEmpty()) return emptyList()

        val queuedKeys = queue.mapTo(HashSet()) { it.track.identityKey }
        current?.let { queuedKeys.add(it.track.identityKey) }

        val recentSet = sessionHistory.toHashSet()
        var candidates = eligible.filter { it.identityKey !in queuedKeys && it.identityKey !in recentSet }

        // If the entire eligible library has been played in this session, allow cycling
        // while still avoiding the currently playing track and already queued items.
        if (candidates.isEmpty()) {
            candidates = eligible.filter { it.identityKey !in queuedKeys }
        }
        if (candidates.isEmpty()) return queue.toList()

        val dateKey = LocalDate.now().toString()
        val profile = RecommendationEngine.buildAffinityProfile(allTracks, favoriteKeys, playStats, preferences, dateKey)
        val rng = Random((randomSeed ?: nowMs) xor (++refillCounter * -7046029254386353131L))

        val scored = candidates.map { track ->
            val artistBoost = RecommendationEngine.splitArtists(track.artist)
                .sumOf { sessionArtistAffinity[it] ?: 0.0 }
                .coerceIn(-25.0, 28.0)

            val base = RecommendationEngine.scoreTrackWithProfile(
                track = track,
                favoriteKeys = favoriteKeys,
                playStats = playStats,
                prefs = preferences,
                profile = profile,
                nowMs = nowMs,
                sessionArtistBoost = artistBoost,
            )

            val reason = when {
                artistBoost >= 10.0 && track.artist.isNotBlank() -> "根据你刚喜欢的歌手 · ${track.artist.trim()}"
                else -> base.reason
            }
            val jitter = rng.nextDouble() * 8.0
            base.copy(score = base.score + jitter, reason = reason)
        }.sortedWith(compareByDescending<RecommendedTrack> { it.score }.thenBy { it.track.identityKey })

        val needed = (minSize - queue.size).coerceAtLeast(0)
        for (item in scored.take(needed)) {
            queue.addLast(item)
        }
        return queue.toList()
    }

    /**
     * Advances to the next FM track and tops up the queue on demand.
     * Returns null when no eligible tracks are available.
     */
    fun nextTrack(
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        nowMs: Long = System.currentTimeMillis(),
    ): RecommendedTrack? {
        if (queue.isEmpty()) {
            ensureQueue(allTracks, favoriteKeys, playStats, minSize = 10, nowMs = nowMs)
        }
        val next = queue.removeFirstOrNull() ?: return null
        current = next
        recordSessionPlay(next.track.identityKey)
        ensureQueue(allTracks, favoriteKeys, playStats, minSize = 10, nowMs = nowMs)
        return next
    }

    /**
     * Reacts to user hearting/unhearting a track in Private FM by adjusting
     * in-session artist affinity and refreshing queued upcoming tracks.
     */
    fun onTrackLiked(
        track: TrackItem,
        liked: Boolean,
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        nowMs: Long = System.currentTimeMillis(),
    ) {
        val delta = if (liked) 14.0 else -6.0
        adjustSessionArtistAffinity(track.artist, delta)
        rebuildUpcomingQueue(allTracks, favoriteKeys, playStats, nowMs)
    }

    /**
     * Reacts to playback completion or early skip in Private FM.
     */
    fun onTrackPlayed(
        track: TrackItem,
        completed: Boolean,
        skippedEarly: Boolean,
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        nowMs: Long = System.currentTimeMillis(),
    ) {
        val delta = when {
            completed -> 7.0
            skippedEarly -> -9.0
            else -> 0.0
        }
        if (delta != 0.0) {
            adjustSessionArtistAffinity(track.artist, delta)
            rebuildUpcomingQueue(allTracks, favoriteKeys, playStats, nowMs)
        }
    }

    /**
     * Marks a track as disliked, removes it from the queue, and produces an undo token.
     */
    fun dislikeTrack(track: TrackItem): Pair<RecommendationPreferences, FmFeedbackUndo> {
        val updated = preferences.copy(
            dislikedTrackKeys = preferences.dislikedTrackKeys + track.identityKey,
        )
        preferences = updated
        purgeExcludedFromQueue()
        if (current?.track?.identityKey == track.identityKey) {
            current = null
        }
        val undo = FmFeedbackUndo(
            kind = RecommendationEngine.UNDO_KIND_DISLIKE_TRACK,
            target = track.identityKey,
            label = "已不再推荐《${track.title}》",
        )
        lastUndo = undo
        return updated to undo
    }

    /**
     * Marks an artist as reduced, purges their tracks from the queue, and produces an undo token.
     */
    fun reduceArtist(artist: String): Pair<RecommendationPreferences, FmFeedbackUndo> {
        val trimmed = artist.trim()
        val updated = if (trimmed.isNotEmpty()) {
            preferences.copy(reducedArtists = preferences.reducedArtists + trimmed)
        } else {
            preferences
        }
        preferences = updated
        purgeExcludedFromQueue()
        if (current != null && RecommendationEngine.isArtistReduced(current!!.track.artist, preferences.reducedArtists)) {
            current = null
        }
        val undo = FmFeedbackUndo(
            kind = RecommendationEngine.UNDO_KIND_REDUCE_ARTIST,
            target = trimmed,
            label = "已减少推荐 $trimmed",
        )
        lastUndo = undo
        return updated to undo
    }

    /**
     * Undoes the most recent negative feedback (dislike track or reduce artist).
     * Returns updated preferences, or null if there is nothing to undo.
     */
    fun undoLastFeedback(): RecommendationPreferences? {
        val undo = lastUndo ?: return null
        lastUndo = null
        val updated = when (undo.kind) {
            RecommendationEngine.UNDO_KIND_DISLIKE_TRACK -> preferences.copy(
                dislikedTrackKeys = preferences.dislikedTrackKeys - undo.target,
            )
            RecommendationEngine.UNDO_KIND_REDUCE_ARTIST -> preferences.copy(
                reducedArtists = preferences.reducedArtists.filterNot {
                    RecommendationEngine.normalizeToken(it) == RecommendationEngine.normalizeToken(undo.target)
                }.toSet(),
            )
            else -> preferences
        }
        preferences = updated
        return updated
    }

    private fun adjustSessionArtistAffinity(artist: String, delta: Double) {
        for (token in RecommendationEngine.splitArtists(artist)) {
            val next = ((sessionArtistAffinity[token] ?: 0.0) + delta).coerceIn(-25.0, 28.0)
            sessionArtistAffinity[token] = next
        }
    }

    private fun rebuildUpcomingQueue(
        allTracks: List<TrackItem>,
        favoriteKeys: Set<String>,
        playStats: Map<String, TrackPlayStats>,
        nowMs: Long,
    ) {
        queue.clear()
        ensureQueue(allTracks, favoriteKeys, playStats, minSize = 10, nowMs = nowMs)
    }

    private fun recordSessionPlay(identityKey: String) {
        sessionHistory.remove(identityKey)
        sessionHistory.addLast(identityKey)
        while (sessionHistory.size > recentSessionWindow.coerceAtLeast(1)) {
            sessionHistory.removeFirst()
        }
    }

    private fun purgeExcludedFromQueue() {
        val iter = queue.iterator()
        while (iter.hasNext()) {
            if (RecommendationEngine.isTrackExcluded(iter.next().track, preferences)) {
                iter.remove()
            }
        }
    }
}
