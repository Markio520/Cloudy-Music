package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.BarChart
import androidx.compose.material.icons.rounded.CalendarMonth
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.DeleteSweep
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.LocalFireDepartment
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.PauseCircleOutline
import androidx.compose.material.icons.rounded.Person
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.stats.AlbumRankEntry
import com.markio520.cloudymusic.data.stats.ArtistRankEntry
import com.markio520.cloudymusic.data.stats.CalendarDayCell
import com.markio520.cloudymusic.data.stats.DailyListeningPoint
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.ListeningOverview
import com.markio520.cloudymusic.data.stats.PeriodReport
import com.markio520.cloudymusic.data.stats.RankBy
import com.markio520.cloudymusic.data.stats.StatsExportFormat
import com.markio520.cloudymusic.data.stats.StatsPeriod
import com.markio520.cloudymusic.data.stats.TrackRankEntry
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.PlainIconButton
import androidx.compose.foundation.layout.offset
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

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
    allTracks: List<TrackItem>,
    favoriteTimes: Map<String, Long>,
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

    val trackIndex = remember(allTracks) { allTracks.associateBy { it.identityKey } }
    val albumCoverIndex = remember(allTracks) {
        allTracks.filter { it.album.isNotBlank() && it.coverUri.isNotBlank() }
            .associate { (it.album.trim() to it.artist.trim()) to it.coverUri }
    }

    val report by produceState(
        ListeningLedgerStore.buildPeriodReport(emptyList(), StatsPeriod.Last7Days),
        events, selectedPeriod, selectedRankBy,
    ) {
        val period = selectedPeriod
        val rankBy = selectedRankBy
        value = withContext(Dispatchers.Default) {
            ListeningLedgerStore.buildPeriodReport(events, period, rankBy)
        }
    }
    // Same-length window right before the selected one, for「比上周多 …」.
    val previousReport by produceState<PeriodReport?>(null, events, report.rangeStartMs, report.rangeEndMs) {
        val start = report.rangeStartMs
        val end = report.rangeEndMs
        value = if (end <= start) null else withContext(Dispatchers.Default) {
            ListeningLedgerStore.buildPeriodReport(events, StatsPeriod.Custom(start - (end - start + 1), start - 1))
        }
    }
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = state.list,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 0.dp, bottom = 104.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // Top bar (plain back + ⋯ privacy) and large title (mock 20).
            item(key = "header") {
                Column {
                    Row(
                        modifier = Modifier.fillMaxWidth().height(52.dp).offset(x = (-12).dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        PlainIconButton(icon = CloudyIcons.Back, contentDescription = "返回", onClick = onBack)
                        Spacer(Modifier.weight(1f))
                        PlainIconButton(
                            icon = CloudyIcons.More,
                            contentDescription = "隐私与记录管理",
                            onClick = { showPrivacyDialog = true },
                            tint = if (isRecordingEnabled) c.inkPrimary else c.warn,
                            modifier = Modifier.offset(x = 24.dp),
                        )
                    }
                    Text("听歌统计", style = MaterialTheme.typography.displaySmall, color = c.inkPrimary)
                    if (!isRecordingEnabled) {
                        Text(
                            text = if (readFailed) "账本读取失败，已保留原文件并暂停写入" else "已暂停记录新播放",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.warn,
                        )
                    }
                }
            }

            // 本周 / 本月 / 今年 segment (mock 20).
            item(key = "period_selector") {
                PeriodSegment(selectedPeriod = selectedPeriod, onSelectPeriod = { selectedPeriod = it })
            }

            item(key = "summary") {
                PeriodSummaryCard(report = report, previous = previousReport, events = events)
            }

            // 最常听 (mock 20): category switch on the right of the title.
            item(key = "rankings") {
                RankingSectionCard(
                    report = report,
                    selectedTab = selectedRankTab,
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
        AlertDialog(
            onDismissRequest = { showPrivacyDialog = false },
            containerColor = c.surfaceElevated,
            title = {
                Text("隐私与记录管理", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
            },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("记录听歌账本", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                            Text(
                                "关闭后将暂停写入新的播放统计",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                        }
                        Switch(
                            checked = isRecordingEnabled,
                            onCheckedChange = onToggleRecording,
                            colors = SwitchDefaults.colors(checkedTrackColor = c.accent),
                        )
                    }
                    HorizontalDivider(color = c.hairline)
                    Text(
                        text = "当前共保存 ${events.size} 条账本记录，仅存储在本机应用私有目录中。",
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
            },
            confirmButton = {
                TextButton(onClick = { showPrivacyDialog = false }) {
                    Text("完成", color = c.accent)
                }
            },
        )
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
        val recent = remember(events) { events.asReversed().distinctBy { it.identityKey } }
        var filter by remember { mutableStateOf("") }
        val matches = remember(filter, recent) {
            recent.filter { it.title.contains(filter, true) || it.artist.contains(filter, true) }
        }
        AlertDialog(
            onDismissRequest = { chooseTrack = false },
            title = { Text("选择要清理的歌曲") },
            text = {
                Column {
                    OutlinedTextField(filter, { filter = it }, label = { Text("歌曲或歌手") }, singleLine = true)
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
            },
            confirmButton = { TextButton(onClick = { chooseTrack = false }) { Text("取消") } },
        )
    }

    val target = deleteTrack
    val interval = deleteRange
    if (target != null || interval != null) {
        val dismiss = { deleteTrack = null; deleteRange = null }
        val label = if (target != null) "《${target.title}》" else "所选日期内"
        val count = events.count {
            if (target != null) it.identityKey == target.identityKey
            else interval != null && it.startedAtMs in interval.first..interval.second
        }
        AlertDialog(
            onDismissRequest = dismiss,
            title = { Text("确认删除听歌记录？") },
            text = { Text("将永久删除${label}的 $count 条记录。音乐文件、歌单与收藏会保留。") },
            dismissButton = { TextButton(onClick = dismiss) { Text("取消") } },
            confirmButton = {
                TextButton(onClick = {
                    if (target != null) onDeleteByTrack(target.identityKey)
                    else if (interval != null) onDeleteByDateRange(interval.first, interval.second)
                    dismiss()
                }) { Text("确认删除", color = c.danger) }
            },
        )
    }
    if (showClearConfirmDialog) {
        AlertDialog(
            onDismissRequest = { showClearConfirmDialog = false },
            containerColor = c.surfaceElevated,
            title = {
                Text("确认清空全部听歌记录？", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
            },
            text = {
                Text(
                    "此操作将永久删除本机听歌账本中的全部 ${events.size} 条记录，统计图表与排行榜将归零且无法撤销。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
            },
            dismissButton = {
                TextButton(onClick = { showClearConfirmDialog = false }) {
                    Text("取消", color = c.inkSecondary)
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showClearConfirmDialog = false
                        onClearAllRecords()
                    },
                ) {
                    Text("确认清空", color = c.danger, fontWeight = FontWeight.Bold)
                }
            },
        )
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
private fun PeriodSummaryCard(report: PeriodReport, previous: PeriodReport?, events: List<ListeningEvent>) {
    val c = CloudyTheme.colors
    val zone = remember { ZoneId.systemDefault() }
    val startDate = remember(report.rangeStartMs) { java.time.Instant.ofEpochMilli(report.rangeStartMs).atZone(zone).toLocalDate() }
    val endDate = remember(report.rangeEndMs) { java.time.Instant.ofEpochMilli(report.rangeEndMs).atZone(zone).toLocalDate() }
    val distinct = remember(events, report.rangeStartMs, report.rangeEndMs) {
        events.asSequence()
            .filter { it.isEffectivePlay() && it.startedAtMs in report.rangeStartMs..report.rangeEndMs }
            .map { it.identityKey }
            .toSet().size
    }
    val streak = remember(report.dailyTrend) {
        report.dailyTrend.asReversed().dropWhile { it.durationMs <= 0L && it.date == LocalDate.now() }
            .takeWhile { it.durationMs > 0L }.size
    }
    // Mock 20 `.card` padding 18 / 16 / 14.
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 0.dp) { Column(Modifier.padding(start = 16.dp, end = 16.dp, top = 18.dp, bottom = 14.dp)) {
        Text(
            text = if (startDate == endDate) startDate.format(RANGE_DAY_FMT) else "${startDate.format(RANGE_DAY_FMT)} – ${endDate.format(RANGE_DAY_FMT)}",
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkSecondary,
        )
        Text(
            text = formatListenTotal(report.totalDurationMs),
            modifier = Modifier.padding(top = 2.dp),
            style = MaterialTheme.typography.displaySmall,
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
                style = MaterialTheme.typography.bodyMedium,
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
                            color = if (isToday) c.accent else c.inkMuted,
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
        Text(value, style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
        Text(label, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
    }
}



@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun RankingSectionCard(
    report: PeriodReport,
    selectedTab: RankingTab,
    trackIndex: Map<String, TrackItem>,
    albumCoverIndex: Map<Pair<String, String>, String>,
    onSelectTab: (RankingTab) -> Unit,
    onPlayTrack: (TrackItem, List<TrackItem>) -> Unit,
    onOpenArtist: (artist: String) -> Unit,
    onOpenAlbum: (album: String, artist: String) -> Unit,
) {
    val c = CloudyTheme.colors

    // Mock 20: a plain `.sect` header (no card) — 「最常听」 + a muted 「歌手 ›」 link that steps through
    // 歌曲 → 歌手 → 专辑 — then `.song`-style rank rows straight on the page.
    Column(Modifier.padding(top = 14.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = if (selectedTab == RankingTab.TRACKS) "最常听" else "最常听 · ${selectedTab.label}",
                style = MaterialTheme.typography.titleLarge,
                color = c.inkPrimary,
            )
            val next = RankingTab.entries[(selectedTab.ordinal + 1) % RankingTab.entries.size]
            Row(
                modifier = Modifier
                    .clip(CircleShape)
                    .clickable(onClickLabel = "看${next.label}排行") { onSelectTab(next) }
                    .padding(start = 8.dp, top = 2.dp, bottom = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(next.label, fontSize = CloudyType.Control, color = c.inkSecondary)
                Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(14.dp))
            }
        }
        Spacer(Modifier.height(12.dp))

        when (selectedTab) {
            RankingTab.TRACKS -> {
                if (report.topTracks.isEmpty()) {
                    EmptyStateView(
                        icon = Icons.Rounded.MusicNote,
                        title = "暂无歌曲排行",
                    )
                } else {
                    val queueTracks = remember(report.topTracks, trackIndex) {
                        report.topTracks.map { entry ->
                            trackIndex[entry.identityKey] ?: entry.toFallbackTrackItem()
                        }
                    }
                    Column(Modifier.padding(horizontal = 0.dp)) {
                        report.topTracks.forEachIndexed { idx, entry ->
                            val resolved = trackIndex[entry.identityKey] ?: entry.toFallbackTrackItem()
                            TrackRankRow(
                                rank = idx + 1,
                                entry = entry,
                                coverUri = resolved.coverUri,
                                rankBy = RankBy.PLAY_COUNT,
                                onClick = { onPlayTrack(resolved, queueTracks) },
                            )
                        }
                    }
                }
            }

            RankingTab.ARTISTS -> {
                if (report.topArtists.isEmpty()) {
                    EmptyStateView(
                        icon = Icons.Rounded.Person,
                        title = "暂无歌手排行",
                    )
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        report.topArtists.forEachIndexed { idx, entry ->
                            ArtistRankRow(
                                rank = idx + 1,
                                entry = entry,
                                rankBy = RankBy.PLAY_COUNT,
                                onClick = { onOpenArtist(entry.artist) },
                            )
                        }
                    }
                }
            }

            RankingTab.ALBUMS -> {
                if (report.topAlbums.isEmpty()) {
                    EmptyStateView(
                        icon = Icons.Rounded.Album,
                        title = "暂无专辑排行",
                    )
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        report.topAlbums.forEachIndexed { idx, entry ->
                            val cover = albumCoverIndex[entry.album to entry.artist].orEmpty()
                            AlbumRankRow(
                                rank = idx + 1,
                                entry = entry,
                                coverUri = cover,
                                rankBy = RankBy.PLAY_COUNT,
                                onClick = { onOpenAlbum(entry.album, entry.artist) },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TrackRankRow(
    rank: Int,
    entry: TrackRankEntry,
    coverUri: String,
    rankBy: RankBy,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    // `.song` (54 high, gap 12): rank 24 · 42dp cover · title 15 / artist 12.5 · count 12.5 muted.
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(54.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .clickable(onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        RankIndexLabel(rank = rank)
        CoverArt(coverUri = coverUri, size = 42.dp, cornerRadius = 8.dp, seed = entry.title + entry.artist)
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = entry.title,
                fontSize = CloudyType.Body,
                lineHeight = 21.sp,
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = entry.artist.ifBlank { "未知歌手" },
                fontSize = CloudyType.Secondary,
                lineHeight = 18.sp,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Text(
            text = if (rankBy == RankBy.PLAY_COUNT) "${entry.playCount} 次" else formatHumanDuration(entry.totalDurationMs),
            fontSize = CloudyType.Secondary,
            color = c.inkSecondary,
            modifier = Modifier.padding(end = 0.dp),
        )
    }
}

@Composable
private fun ArtistRankRow(
    rank: Int,
    entry: ArtistRankEntry,
    rankBy: RankBy,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .clickable(onClick = onClick)
            .padding(horizontal = 6.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RankIndexLabel(rank = rank)
        Spacer(Modifier.width(8.dp))
        Box(
            modifier = Modifier
                .size(40.dp)
                .clip(CircleShape)
                .background(c.accentSoft),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = entry.artist.take(1).uppercase(Locale.ROOT),
                style = MaterialTheme.typography.titleMedium,
                color = c.accent,
            )
        }
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = entry.artist,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = "听过 ${entry.distinctTrackCount} 首歌曲",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
        Column(horizontalAlignment = Alignment.End) {
            Text(
                text = if (rankBy == RankBy.PLAY_COUNT) "${entry.playCount} 次" else formatHumanDuration(entry.totalDurationMs),
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold),
                color = c.inkPrimary,
            )
        }
    }
}

@Composable
private fun AlbumRankRow(
    rank: Int,
    entry: AlbumRankEntry,
    coverUri: String,
    rankBy: RankBy,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .clickable(onClick = onClick)
            .padding(horizontal = 6.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RankIndexLabel(rank = rank)
        Spacer(Modifier.width(8.dp))
        CoverArt(coverUri = coverUri, size = 42.dp, cornerRadius = 10.dp, seed = entry.album + entry.artist)
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = entry.album,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = buildString {
                    append(entry.artist.ifBlank { "未知歌手" })
                    append(" · ")
                    append("${entry.distinctTrackCount} 首")
                },
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Column(horizontalAlignment = Alignment.End) {
            Text(
                text = if (rankBy == RankBy.PLAY_COUNT) "${entry.playCount} 次" else formatHumanDuration(entry.totalDurationMs),
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold),
                color = c.inkPrimary,
            )
        }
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
            fontSize = CloudyType.Value,
            fontWeight = if (rank <= 3) FontWeight.Bold else FontWeight.Normal,
            color = if (rank <= 3) c.accent else c.inkMuted,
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
    var startText by remember { mutableStateOf(today.minusDays(6).format(ISO_DATE_FMT)) }
    var endText by remember { mutableStateOf(today.format(ISO_DATE_FMT)) }
    var errorText by remember { mutableStateOf<String?>(null) }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = c.surfaceElevated,
        title = {
            Text(title, style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
        },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = "请输入起止日期（格式 YYYY-MM-DD）：",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
                OutlinedTextField(
                    value = startText,
                    onValueChange = {
                        startText = it.trim()
                        errorText = null
                    },
                    label = { Text("开始日期") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = endText,
                    onValueChange = {
                        endText = it.trim()
                        errorText = null
                    },
                    label = { Text("结束日期") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (errorText != null) {
                    Text(
                        text = errorText.orEmpty(),
                        style = MaterialTheme.typography.labelMedium,
                        color = c.danger,
                    )
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("取消", color = c.inkSecondary)
            }
        },
        confirmButton = {
            TextButton(
                onClick = {
                    val zone = ZoneId.systemDefault()
                    val parsedStart = runCatching { LocalDate.parse(startText, ISO_DATE_FMT) }.getOrNull()
                    val parsedEnd = runCatching { LocalDate.parse(endText, ISO_DATE_FMT) }.getOrNull()
                    when {
                        parsedStart == null || parsedEnd == null -> {
                            errorText = "日期格式不正确，请使用 YYYY-MM-DD"
                        }
                        parsedStart.isAfter(parsedEnd) -> {
                            errorText = "开始日期不能晚于结束日期"
                        }
                        parsedStart.year !in 1..9999 || parsedEnd.year !in 1..9999 -> {
                            errorText = "请使用四位年份"
                        }
                        else -> {
                            val startMs = parsedStart.atStartOfDay(zone).toInstant().toEpochMilli()
                            val endMs = parsedEnd.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli() - 1L
                            onConfirm(startMs, endMs)
                        }
                    }
                },
            ) {
                Text(
                    text = confirmLabel,
                    color = if (isDanger) c.danger else c.accent,
                    fontWeight = FontWeight.Bold,
                )
            }
        },
    )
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
