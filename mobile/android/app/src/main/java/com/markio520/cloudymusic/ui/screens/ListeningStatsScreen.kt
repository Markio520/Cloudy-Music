package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CloudyDialog
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.rememberDatePickerState
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import androidx.compose.material3.Surface
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.stats.DailyListeningPoint
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.PeriodReport
import com.markio520.cloudymusic.data.stats.RankBy
import com.markio520.cloudymusic.data.stats.StatsExportFormat
import com.markio520.cloudymusic.data.stats.StatsPeriod
import com.markio520.cloudymusic.data.stats.TrackRankEntry
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.avatarInitial
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

internal enum class RankingTab(val label: String) {
    TRACKS("歌曲"),
    ARTISTS("歌手"),
    ALBUMS("专辑"),
}

private val ISO_DATE_FMT: DateTimeFormatter = DateTimeFormatter.ISO_LOCAL_DATE

internal class ListeningReportState {
    val list = LazyListState()
    val period = mutableStateOf<StatsPeriod>(StatsPeriod.Last7Days)
    val tab = mutableStateOf(RankingTab.TRACKS)
    val sort = mutableStateOf(RankBy.PLAY_COUNT)
}

/**
 * T02–T05 Listening Stats & Report Screen built strictly on real listening ledger data.
 */
@Composable
internal fun ListeningStatsScreen(
    state: ListeningReportState,
    events: List<ListeningEvent>,
    trackIndex: Map<String, TrackItem>?,
    isRecordingEnabled: Boolean,
    readFailed: Boolean,
    onBack: () -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onOpenArtist: (artist: String) -> Unit,
    onOpenAlbum: (album: String, artist: String) -> Unit,
    onToggleRecording: (Boolean) -> Unit,
    onDeleteByTrack: (identityKey: String) -> Unit,
    onDeleteByDateRange: (startMs: Long, endMs: Long) -> Unit,
    onClearAllRecords: () -> Unit,
    onExportData: (format: StatsExportFormat, suggestedFileName: String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    var selectedPeriod by state.period
    var selectedRankTab by state.tab
    var selectedRankBy by state.sort

    var showPrivacyDialog by remember { mutableStateOf(false) }
    var showDeleteRangeDialog by remember { mutableStateOf(false) }
    var showClearConfirmDialog by remember { mutableStateOf(false) }
    var chooseTrack by remember { mutableStateOf(false) }
    var deleteTrack by remember { mutableStateOf<ListeningEvent?>(null) }
    var deleteRange by remember { mutableStateOf<Pair<Long, Long>?>(null) }

    val albumCoverIndex = if (selectedRankTab == RankingTab.ALBUMS && trackIndex != null) {
        rememberRows(trackIndex.size, SnapshotRef(trackIndex)) {
            trackIndex.values.asSequence().filter { it.album.isNotBlank() && it.coverUri.isNotBlank() }
                .associate { (it.album.trim() to it.artist.trim()) to it.coverUri }
        }.orEmpty()
    } else emptyMap()

    val period = selectedPeriod
    val rankBy = selectedRankBy
    val summary = rememberProjection(SnapshotRef(events), period, rankBy) {
        val report = ListeningLedgerStore.buildPeriodReport(events, period, rankBy)
        val start = report.rangeStartMs
        val end = report.rangeEndMs
        val distinct = events.asSequence()
            .filter { it.isEffectivePlay() && it.startedAtMs in start..end }
            .map { it.identityKey }
            .toSet().size
        // Publish the matching comparison window with its report, even after a rapid period switch.
        val previous = if (end <= start) null else {
            ListeningLedgerStore.buildPeriodReport(events, StatsPeriod.Custom(start - (end - start + 1), start - 1))
        }
        Triple(report, previous, distinct)
    }
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = if (summary == null || trackIndex == null) remember { LazyListState() } else state.list,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .navigationBarsPadding(),
            contentPadding = PaddingValues(bottom = 104.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item(key = "header") {
                Column {
                    PageTopBar(onBack) {
                        PlainIconButton(
                            icon = CloudyIcons.More,
                            contentDescription = "隐私与记录管理",
                            onClick = { showPrivacyDialog = true },
                            tint = if (isRecordingEnabled) c.inkPrimary else c.warn,
                        )
                    }
                    PageTitle(
                        title = "听歌统计",
                        subtitle = when {
                            readFailed -> "记录读取失败"
                            !isRecordingEnabled -> "已暂停记录新播放"
                            else -> null
                        },
                        subtitleColor = c.warn,
                    )
                }
            }

            item(key = "period_selector") {
                PeriodSegment(selectedPeriod = selectedPeriod, onSelectPeriod = { selectedPeriod = it })
            }

            item(key = "summary") {
                Box(Modifier.fillMaxWidth().padding(horizontal = 20.dp)) {
                    if (summary == null) androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth())
                    else PeriodSummaryCard(summary.first, summary.second, summary.third)
                }
            }

            item(key = "rankings") {
                if (summary != null && trackIndex != null && summary.first.totalEffectivePlays > 0) RankingSectionCard(
                    report = summary.first,
                    selectedTab = selectedRankTab,
                    rankBy = selectedRankBy,
                    onSelectSort = { selectedRankBy = it },
                    trackIndex = trackIndex,
                    albumCoverIndex = albumCoverIndex,
                    onSelectTab = { selectedRankTab = it },
                    onPlayTrack = onPlayTrack,
                    onOpenArtist = onOpenArtist,
                    onOpenAlbum = onOpenAlbum,
                )
            }

        }
    }

    if (showPrivacyDialog) {
        CloudyDialog(docked = true,
            title = "隐私与记录管理",
            onDismissRequest = { showPrivacyDialog = false },
            confirmLabel = "完成",
            dismissLabel = null,
            onConfirm = { showPrivacyDialog = false },
        ) {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("记录听歌", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, modifier = Modifier.weight(1f))
                        CloudySwitch(
                            checked = isRecordingEnabled,
                            onCheckedChange = onToggleRecording,
                        )
                    }
                    HorizontalDivider(color = c.hairline)
                    Text(
                        text = "共 ${events.size} 条记录",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CompactActionChip(
                            label = "导出 JSON",
                            onClick = {
                                showPrivacyDialog = false
                                val dateTag = LocalDate.now().format(ISO_DATE_FMT)
                                onExportData(
                                    StatsExportFormat.JSON,
                                    "cloudy-listening-stats-$dateTag.json",
                                )
                            },
                        )
                        CompactActionChip(
                            label = "导出 CSV",
                            onClick = {
                                showPrivacyDialog = false
                                val dateTag = LocalDate.now().format(ISO_DATE_FMT)
                                onExportData(
                                    StatsExportFormat.CSV,
                                    "cloudy-listening-stats-$dateTag.csv",
                                )
                            },
                        )
                    }
                    if (events.isNotEmpty()) {
                        CompactActionChip("按歌曲删除", onClick = { showPrivacyDialog = false; chooseTrack = true })
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CompactActionChip(
                            label = "按日期删除",
                            onClick = {
                                showPrivacyDialog = false
                                showDeleteRangeDialog = true
                            },
                        )
                        CompactActionChip(
                            label = "清空全部",
                            danger = true,
                            onClick = {
                                showPrivacyDialog = false
                                showClearConfirmDialog = true
                            },
                        )
                    }
                }
        }
    }

    if (showDeleteRangeDialog) {
        DateRangeInputDialog(
            title = "删除指定日期范围记录",
            confirmLabel = "删除记录",
            isDanger = true,
            onDismiss = { showDeleteRangeDialog = false },
            onConfirm = { startMs, endMs ->
                deleteRange = startMs to endMs
                showDeleteRangeDialog = false
            },
        )
    }

    if (chooseTrack) {
        val recent = rememberRows(events.size, SnapshotRef(events)) { events.asReversed().distinctBy { it.identityKey } }.orEmpty()
        var filter by remember { mutableStateOf("") }
        val matches = rememberRows(recent.size, filter, SnapshotRef(recent)) {
            if (filter.isEmpty()) recent else recent.filter { it.title.contains(filter, true) || it.artist.contains(filter, true) }
        }.orEmpty()
        CloudyDialog(docked = true,
            title = "选择要清理的歌曲",
            onDismissRequest = { chooseTrack = false },
            confirmLabel = "取消",
            dismissLabel = null,
            onConfirm = { chooseTrack = false },
        ) {
                Column {
                    CloudyTextField(value = filter, onValueChange = { filter = it }, placeholder = "歌曲或歌手")
                    LazyColumn(Modifier.weight(1f, fill = false)) {
                        items(matches, key = { it.identityKey }) { event ->
                            Column(Modifier.fillMaxWidth().clickable {
                                chooseTrack = false
                                deleteTrack = event
                            }.padding(vertical = 10.dp)) {
                                Text(event.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text("${event.artist} · ${event.album} · ${event.sourceId}", style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
        }
    }

    val target = deleteTrack
    val interval = deleteRange
    if (target != null || interval != null) {
        val dismiss = { deleteTrack = null; deleteRange = null }
        val count = events.count {
            if (target != null) it.identityKey == target.identityKey
            else interval != null && it.startedAtMs in interval.first..interval.second
        }
        CloudyDialog(
            title = "确认删除听歌记录？",
            subtitle = "将删除 $count 条记录，无法撤销。",
            onDismissRequest = dismiss,
            confirmLabel = "确认删除",
            isDanger = true,
            onConfirm = {
                if (target != null) onDeleteByTrack(target.identityKey)
                else if (interval != null) onDeleteByDateRange(interval.first, interval.second)
                dismiss()
            },
        ) {}
    }
    if (showClearConfirmDialog) {
        CloudyDialog(
            title = "确认清空全部听歌记录？",
            subtitle = "将删除 ${events.size} 条记录，无法撤销。",
            onDismissRequest = { showClearConfirmDialog = false },
            confirmLabel = "确认清空",
            isDanger = true,
            onConfirm = {
                showClearConfirmDialog = false
                onClearAllRecords()
            },
        ) {}
    }
}



/** 本周 / 本月 / 今年 segment (mock 20). */
@Composable
private fun PeriodSegment(selectedPeriod: StatsPeriod, onSelectPeriod: (StatsPeriod) -> Unit) {
    DesktopSegmentedControl(
        items = listOf<Pair<StatsPeriod, String>>(
            StatsPeriod.Last7Days to "本周",
            StatsPeriod.ThisMonth to "本月",
            StatsPeriod.ThisYear to "今年",
        ),
        modifier = Modifier.padding(horizontal = 20.dp),
        selected = selectedPeriod,
        onSelect = onSelectPeriod,
        fill = true,
    )
}

private val RANGE_DAY_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("M月d日", Locale.CHINA)
private val WEEKDAY_SHORT = listOf("一", "二", "三", "四", "五", "六", "日")

/**
 * Period card (mock 20): date range, 24sp total, comparison with the window before, a bar per day
 * (today in full accent, 22dp bars with weekday labels for a week; thin bars for longer ranges), then
 * 有效播放 / 听过的歌 / 连续收听.
 */
@Composable
private fun PeriodSummaryCard(report: PeriodReport, previous: PeriodReport?, distinct: Int) {
    val c = CloudyTheme.colors
    val zone = remember { ZoneId.systemDefault() }
    val startDate = remember(report.rangeStartMs) { java.time.Instant.ofEpochMilli(report.rangeStartMs).atZone(zone).toLocalDate() }
    val endDate = remember(report.rangeEndMs) { java.time.Instant.ofEpochMilli(report.rangeEndMs).atZone(zone).toLocalDate() }
    val streak = remember(report.dailyTrend) {
        report.dailyTrend.asReversed().dropWhile { it.durationMs <= 0L && it.date == LocalDate.now() }
            .takeWhile { it.durationMs > 0L }.size
    }
    // Mock 20 `.card` padding 18 / 16 / 14.
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 0.dp) { Column(Modifier.padding(start = 16.dp, end = 16.dp, top = 18.dp, bottom = 14.dp)) {
        Text(
            text = if (startDate == endDate) startDate.format(RANGE_DAY_FMT) else "${startDate.format(RANGE_DAY_FMT)} – ${endDate.format(RANGE_DAY_FMT)}",
            style = MaterialTheme.typography.bodyMedium.copy(fontFeatureSettings = "tnum"),
            color = c.inkSecondary,
        )
        Text(
            text = formatListenTotal(report.totalDurationMs),
            modifier = Modifier.padding(top = 2.dp),
            style = MaterialTheme.typography.displaySmall.copy(fontFeatureSettings = "tnum"),
            color = c.inkPrimary,
        )
        val prevMs = previous?.totalDurationMs
        if (prevMs != null) {
            val diff = (report.totalDurationMs - prevMs) / 60_000L
            val unit = if (report.period == StatsPeriod.Last7Days) "上周" else "上一周期"
            Text(
                text = when {
                    diff > 0 -> "比${unit}多 ${formatListenTotal(diff * 60_000L)}"
                    diff < 0 -> "比${unit}少 ${formatListenTotal(-diff * 60_000L)}"
                    else -> "与${unit}持平"
                },
                style = MaterialTheme.typography.bodyMedium.copy(fontFeatureSettings = "tnum"),
                color = c.inkSecondary,
            )
        }
        Spacer(Modifier.height(12.dp))
        val points = remember(report.dailyTrend) { downsampleDailyPoints(report.dailyTrend, maxBars = 31) }
        if (points.isEmpty() || report.totalEffectivePlays == 0) {
            ChartEmptyPlaceholder(title = "该周期暂无听歌记录")
        } else if (points.size <= 7) {
            val max = points.maxOf { it.durationMs }.coerceAtLeast(1L)
            val today = LocalDate.now()
            Row(Modifier.fillMaxWidth().height(150.dp), verticalAlignment = Alignment.Bottom) {
                points.forEach { pt ->
                    val isToday = pt.date == today
                    Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(
                            Modifier
                                .width(22.dp)
                                .height((8f + 112f * pt.durationMs / max).dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (isToday) c.accent else c.accent.copy(alpha = 0.22f)),
                        )
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = if (isToday) "今天" else WEEKDAY_SHORT[pt.date.dayOfWeek.value - 1],
                            fontSize = 11.5.sp,
                            fontWeight = if (isToday) FontWeight.SemiBold else FontWeight.Normal,
                            color = if (isToday) c.accentInk else c.inkMuted,
                        )
                    }
                }
            }
        } else {
            val maxDur = points.maxOf { it.durationMs }.coerceAtLeast(1L)
            val accent = c.accent
            val soft = c.accent.copy(alpha = 0.22f)
            val hairline = c.hairline
            Canvas(Modifier.fillMaxWidth().height(132.dp)) {
                val n = points.size
                val gap = if (n > 18) 3.dp.toPx() else 6.dp.toPx()
                val w = ((size.width - gap * (n - 1)) / n).coerceAtLeast(3.dp.toPx())
                points.forEachIndexed { i, pt ->
                    val h = if (pt.durationMs > 0L) maxOf(6.dp.toPx(), size.height * pt.durationMs / maxDur) else 2.dp.toPx()
                    drawRoundRect(
                        color = if (pt.durationMs <= 0L) hairline else if (i == n - 1) accent else soft,
                        topLeft = Offset(i * (w + gap), size.height - h),
                        size = Size(w, h),
                        cornerRadius = CornerRadius(w / 2f, w / 2f),
                    )
                }
            }
            Spacer(Modifier.height(6.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                Text(points.first().label, style = MaterialTheme.typography.labelSmall, color = c.inkMuted)
                Text(points.last().label, style = MaterialTheme.typography.labelSmall, color = c.inkMuted)
            }
        }
        HorizontalDivider(Modifier.padding(vertical = 14.dp), thickness = 0.5.dp, color = c.hairline)
        // Baseline-aligned: a CJK glyph (「天」) would otherwise push its own line box down.
        Row(Modifier.fillMaxWidth()) {
            SummaryMetric("${report.totalEffectivePlays}", "有效播放", Modifier.weight(1f).alignByBaseline())
            SummaryMetric("$distinct", "听过的歌", Modifier.weight(1f).alignByBaseline())
            SummaryMetric("$streak 天", "连续收听", Modifier.weight(1f).alignByBaseline())
        }
    } }
}

@Composable
private fun SummaryMetric(value: String, label: String, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    Column(modifier) {
        Text(value, style = MaterialTheme.typography.titleLarge.copy(fontFeatureSettings = "tnum"), color = c.inkPrimary)
        Text(label, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
    }
}



@Composable
private fun RankingSectionCard(
    report: PeriodReport,
    selectedTab: RankingTab,
    rankBy: RankBy,
    onSelectSort: (RankBy) -> Unit,
    trackIndex: Map<String, TrackItem>,
    albumCoverIndex: Map<Pair<String, String>, String>,
    onSelectTab: (RankingTab) -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onOpenArtist: (artist: String) -> Unit,
    onOpenAlbum: (album: String, artist: String) -> Unit,
) {
    val c = CloudyTheme.colors

    Column(
        Modifier.padding(horizontal = 20.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("最常听", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary, modifier = Modifier.weight(1f))
            DesktopSegmentedControl(
                items = RankBy.entries.map { it to it.label },
                selected = rankBy,
                onSelect = onSelectSort,
            )
        }
        DesktopSegmentedControl(
            items = RankingTab.entries.map { it to it.label },
            selected = selectedTab,
            onSelect = onSelectTab,
            fill = true,
        )
        when (selectedTab) {
            RankingTab.TRACKS -> {
                if (report.topTracks.isEmpty()) EmptyStateView(icon = CloudyIcons.Note, title = "暂无歌曲排行")
                val queueTracks = remember(report.topTracks, SnapshotRef(trackIndex)) {
                    report.topTracks.map { trackIndex[it.identityKey] ?: it.toFallbackTrackItem() }
                }
                report.topTracks.forEachIndexed { i, entry ->
                    val song = queueTracks[i]
                    RankRow(
                        i + 1, entry.title, entry.artist.ifBlank { "未知歌手" }, song.coverUri,
                        entry.playCount, entry.totalDurationMs, rankBy,
                    ) { onPlayTrack(song, queueTracks) }
                }
            }
            RankingTab.ARTISTS -> {
                if (report.topArtists.isEmpty()) EmptyStateView(icon = CloudyIcons.Mine, title = "暂无歌手排行")
                report.topArtists.forEachIndexed { i, entry ->
                    RankRow(
                        i + 1, entry.artist, "听过 ${entry.distinctTrackCount} 首歌", null,
                        entry.playCount, entry.totalDurationMs, rankBy,
                    ) { onOpenArtist(entry.artist) }
                }
            }
            RankingTab.ALBUMS -> {
                if (report.topAlbums.isEmpty()) EmptyStateView(icon = CloudyIcons.Disc, title = "暂无专辑排行")
                report.topAlbums.forEachIndexed { i, entry ->
                    RankRow(
                        i + 1, entry.album, "${entry.artist.ifBlank { "未知歌手" }} · ${entry.distinctTrackCount} 首",
                        albumCoverIndex[entry.album to entry.artist].orEmpty(),
                        entry.playCount, entry.totalDurationMs, rankBy,
                    ) { onOpenAlbum(entry.album, entry.artist) }
                }
            }
        }
    }
}

@Composable
private fun RankRow(
    rank: Int,
    title: String,
    subtitle: String,
    coverUri: String?,
    playCount: Int,
    totalDurationMs: Long,
    rankBy: RankBy,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 54.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card)).clickable(onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        RankIndexLabel(rank)
        if (coverUri != null) {
            CoverArt(coverUri = coverUri, size = 42.dp, cornerRadius = 8.dp, seed = title + subtitle)
        } else {
            Box(Modifier.size(42.dp).clip(CircleShape).background(c.accentSoft), contentAlignment = Alignment.Center) {
                Text(avatarInitial(title, uppercase = true), style = MaterialTheme.typography.titleMedium, color = c.accentInk)
            }
        }
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(subtitle, fontSize = CloudyType.Secondary, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Text(
            if (rankBy == RankBy.PLAY_COUNT) "$playCount 次" else formatHumanDuration(totalDurationMs),
            style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
            fontSize = CloudyType.Secondary,
            color = c.inkSecondary,
        )
    }
}

@Composable
private fun RankIndexLabel(rank: Int) {
    val c = CloudyTheme.colors
    // `.num`: 24 wide, 14sp; the top three in accent and bold.
    Box(
        modifier = Modifier.width(24.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = rank.toString(),
            style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
            fontSize = CloudyType.Value,
            fontWeight = if (rank <= 3) FontWeight.Bold else FontWeight.Normal,
            color = if (rank <= 3) c.accentInk else c.inkMuted,
        )
    }
}


@Composable
private fun CompactActionChip(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    danger: Boolean = false,
) {
    val c = CloudyTheme.colors
    val bg = if (danger) c.dangerSoft else c.surfaceElevated
    val fg = if (danger) c.danger else c.inkPrimary
    Surface(
        modifier = modifier
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .border(1.dp, if (danger) c.danger.copy(alpha = 0.25f) else c.hairline, RoundedCornerShape(CloudyCorners.Small))
            .clickable(onClick = onClick),
        color = bg,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 9.dp),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (icon != null) {
                Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(15.dp))
                Spacer(Modifier.width(5.dp))
            }
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                color = fg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun ChartEmptyPlaceholder(title: String) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(c.surfaceElevated.copy(alpha = 0.6f))
            .padding(horizontal = 16.dp, vertical = 22.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = title,
            style = MaterialTheme.typography.titleMedium,
            color = c.inkPrimary,
        )
    }
}

internal fun listeningDayRange(start: LocalDate, end: LocalDate, zone: ZoneId = ZoneId.systemDefault()): LongRange {
    require(!end.isBefore(start))
    return start.atStartOfDay(zone).toInstant().toEpochMilli() until
        end.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli()
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DateRangeInputDialog(
    title: String,
    confirmLabel: String,
    isDanger: Boolean = false,
    onDismiss: () -> Unit,
    onConfirm: (startMs: Long, endMs: Long) -> Unit,
) {
    val c = CloudyTheme.colors
    val today = remember { LocalDate.now() }
    var start by remember { mutableStateOf(today.minusDays(6)) }
    var end by remember { mutableStateOf(today) }
    var pickingStart by remember { mutableStateOf<Boolean?>(null) }
    val startField = pickingStart
    if (startField != null) {
        // Material dates are UTC midnights. Keep civil dates until the deletion range is confirmed.
        val picker = rememberDatePickerState(initialSelectedDateMillis = (if (startField) start else end).toEpochDay() * 86_400_000L)
        DatePickerDialog(
            onDismissRequest = { pickingStart = null },
            confirmButton = {
                TextButton(onClick = {
                    val date = LocalDate.ofEpochDay(checkNotNull(picker.selectedDateMillis) / 86_400_000L)
                    if (startField) start = date else end = date
                    pickingStart = null
                }, enabled = picker.selectedDateMillis != null) { Text("确定") }
            },
            dismissButton = { TextButton(onClick = { pickingStart = null }) { Text("取消") } },
        ) {
            DatePicker(picker, showModeToggle = false, title = null)
        }
        return
    }
    CloudyDialog(
        title = title,
        onDismissRequest = onDismiss,
        confirmLabel = confirmLabel,
        isDanger = isDanger,
        confirmEnabled = !end.isBefore(start),
        onConfirm = {
            if (!end.isBefore(start)) {
                val range = listeningDayRange(start, end)
                onConfirm(range.first, range.last)
            }
        },
    ) {
        Column {
            listOf(true, false).forEach { first ->
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable { pickingStart = first },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(if (first) "开始日期" else "结束日期", color = c.inkPrimary, modifier = Modifier.weight(1f))
                    Text((if (first) start else end).format(ISO_DATE_FMT), color = c.accentInk)
                    Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                }
            }
            if (end.isBefore(start)) Text("开始日期不能晚于结束日期", color = c.danger)
        }
    }
}

private fun TrackRankEntry.toFallbackTrackItem(): TrackItem = TrackItem(
    identityKey = identityKey,
    title = title,
    artist = artist,
    album = album,
    sourceId = sourceId,
    format = format,
)

private fun downsampleDailyPoints(
    points: List<DailyListeningPoint>,
    maxBars: Int,
): List<DailyListeningPoint> {
    if (points.size <= maxBars) return points
    val bucketSize = (points.size + maxBars - 1) / maxBars
    return points.chunked(bucketSize).map { chunk ->
        DailyListeningPoint(
            date = chunk.first().date,
            label = chunk.first().label,
            durationMs = chunk.sumOf { it.durationMs },
            playCount = chunk.sumOf { it.playCount },
        )
    }
}

private fun formatHumanDuration(ms: Long): String {
    val totalMinutes = (ms.coerceAtLeast(0L) / 60_000L)
    if (totalMinutes < 1L) {
        val secs = (ms.coerceAtLeast(0L) / 1000L)
        return if (secs == 0L) "0 分钟" else "${secs} 秒"
    }
    val hours = totalMinutes / 60L
    val mins = totalMinutes % 60L
    return when {
        hours == 0L -> "$mins 分钟"
        mins == 0L -> "$hours 小时"
        else -> "${hours}h ${mins}m"
    }
}
