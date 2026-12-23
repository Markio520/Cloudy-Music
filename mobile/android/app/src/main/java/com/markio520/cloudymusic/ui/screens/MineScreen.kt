package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.pressScale
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import com.markio520.cloudymusic.ui.components.CloudyDialog
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.platform.LocalContext
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.StatsPeriod
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.IconTile
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import java.time.ZoneId
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** Tile colours of the final design (mock 18). They stay the same in light and dark. */
private object MineTileColors {
    val Red = Color(0xFFE14249)
    val Amber = Color(0xFFE0A526)
    val Teal = Color(0xFF2E9191)
    val Blue = Color(0xFF3D7BD9)
    val Violet = Color(0xFF7C5CD6)
    val Rose = Color(0xFFD6608E)
    val Grey = Color(0xFF8E8E93)
    val Green = Color(0xFF4E9E60)
}

/** 「本周听歌」card data: the last 7 days (today last), compared with the 7 days before. */
data class MineWeekStats(
    val totalMs: Long,
    val previousTotalMs: Long,
    val streakDays: Int,
    val dailyMs: List<Long>,
)

/** Builds [MineWeekStats] from the listening ledger with the same rules as 听歌统计 (effective plays only). */
fun buildMineWeekStats(
    events: List<ListeningEvent>,
    nowMs: Long = System.currentTimeMillis(),
    zoneId: ZoneId = ZoneId.systemDefault(),
): MineWeekStats {
    val week = ListeningLedgerStore.buildPeriodReport(events, StatsPeriod.Last7Days, nowMs = nowMs, zoneId = zoneId)
    val previousEnd = week.rangeStartMs - 1L
    val previousStart = java.time.Instant.ofEpochMilli(week.rangeStartMs).atZone(zoneId).toLocalDate()
        .minusDays(7).atStartOfDay(zoneId).toInstant().toEpochMilli()
    val previous = ListeningLedgerStore.buildPeriodReport(
        events, StatsPeriod.Custom(previousStart, previousEnd), nowMs = nowMs, zoneId = zoneId,
    )
    val overview = ListeningLedgerStore.buildOverview(events, nowMs = nowMs, zoneId = zoneId)
    return MineWeekStats(
        totalMs = week.totalDurationMs,
        previousTotalMs = previous.totalDurationMs,
        streakDays = overview.streakDays,
        dailyMs = week.dailyTrend.map { it.durationMs }.takeLast(7),
    )
}

/** "6 小时 12 分" / "38 分钟". */
internal fun formatListenTotal(ms: Long): String {
    val minutes = ms / 60_000L
    val hours = minutes / 60
    return if (hours > 0) "$hours 小时 ${minutes % 60} 分" else "$minutes 分钟"
}

/** "比上周多 38 分钟 · 连续 5 天". */
internal fun formatWeekComparison(stats: MineWeekStats): String {
    if (stats.totalMs <= 0L && stats.previousTotalMs <= 0L) return "还没有听歌记录"
    val diffMinutes = (stats.totalMs - stats.previousTotalMs) / 60_000L
    val diff = when {
        diffMinutes > 0 -> "比上周多 ${formatMinutes(diffMinutes)}"
        diffMinutes < 0 -> "比上周少 ${formatMinutes(-diffMinutes)}"
        else -> "与上周持平"
    }
    return if (stats.streakDays > 0) "$diff · 连续 ${stats.streakDays} 天" else diff
}

private fun formatMinutes(minutes: Long): String =
    if (minutes >= 60) "${minutes / 60} 小时 ${minutes % 60} 分" else "$minutes 分钟"

@Composable
fun MineScreen(
    ui: MainUiState,
    bottomContentPadding: Dp,
    onOpenQrScanner: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenFavorites: () -> Unit,
    onOpenRecent: () -> Unit,
    onOpenLocal: () -> Unit,
    onOpenDownloads: () -> Unit = {},
    onOpenScanManage: () -> Unit = {},
    activeDownloadCount: Int = 0,
    onOpenListeningStats: () -> Unit = {},
    onOpenCloudBackup: () -> Unit = {},
    avatarFile: java.io.File? = null,
    onPickAvatar: () -> Unit = {},
    onClearAvatar: () -> Unit = {},
    onOpenSources: () -> Unit = {},
    downloadedCount: Int = 0,
    onOpenDownloaded: () -> Unit = onOpenDownloads,
    listeningEvents: List<ListeningEvent> = emptyList(),
) {
    val c = CloudyTheme.colors
    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile
    val enabledSources = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }
    val week by produceState(buildMineWeekStats(emptyList()), listeningEvents) {
        value = withContext(Dispatchers.Default) { buildMineWeekStats(listeningEvents) }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // Header: 「我的」 24 + plain scan / settings icons (mock 18 `.head`).
            item(key = "head") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 20.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "我的",
                        modifier = Modifier.weight(1f),
                        style = MaterialTheme.typography.displaySmall,
                        color = c.inkPrimary,
                    )
                    if (!cloudConnected) {
                        PlainIconButton(icon = CloudyIcons.Scan, contentDescription = "扫码配对私人云", onClick = onOpenQrScanner)
                    }
                    PlainIconButton(icon = CloudyIcons.Sliders, contentDescription = "设置", onClick = onOpenSettings)
                }
            }

            // Account card: avatar (tap = pick photo, long-press = remove) + name + cloud status.
            item(key = "account") {
                GroupCard(onClick = onOpenPrivateCloud) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        val avatarName = profile?.nickname?.ifBlank { profile.username }.orEmpty()
                        UserAvatar(
                            file = avatarFile,
                            name = avatarName,
                            size = 52.dp,
                            onClick = onPickAvatar,
                            onLongClick = if (avatarFile != null) onClearAvatar else null,
                        )
                        Column(Modifier.weight(1f)) {
                            val displayName = if (cloudConnected) {
                                avatarName.ifBlank { "家庭成员" }
                            } else {
                                avatarName.ifBlank { "本地听众" }
                            }
                            Text(
                                text = displayName,
                                fontSize = CloudyType.Section,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val status = if (cloudConnected) {
                                val devices = when {
                                    profile != null && profile.deviceLimit > 0 -> "${profile.deviceCount}/${profile.deviceLimit} 台设备"
                                    profile != null -> "${profile.deviceCount} 台设备"
                                    else -> "管理同步与设备"
                                }
                                buildAnnotatedString {
                                    withStyle(SpanStyle(color = c.emerald, fontWeight = FontWeight.SemiBold)) { append("私人云已连接") }
                                    append(" · $devices")
                                }
                            } else {
                                buildAnnotatedString {
                                    append("仅本地 · ")
                                    withStyle(SpanStyle(color = c.accent, fontWeight = FontWeight.SemiBold)) { append("连接私人云…") }
                                }
                            }
                            Text(
                                text = status,
                                modifier = Modifier.padding(top = 2.dp),
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                    }
                }
            }

            // 2×2 quick tiles: solid coloured square + white glyph, label and count on one line.
            item(key = "tiles") {
                Column(
                    modifier = Modifier.padding(horizontal = 20.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        MineQuickTile("我喜欢", ui.favoriteTracks.size, CloudyIcons.HeartFilled, MineTileColors.Red, onOpenFavorites, Modifier.weight(1f))
                        MineQuickTile("最近播放", ui.recentTracks.size, CloudyIcons.Clock, MineTileColors.Amber, onOpenRecent, Modifier.weight(1f))
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        MineQuickTile("本地音乐", ui.localTracks.size, CloudyIcons.Phone, MineTileColors.Teal, onOpenLocal, Modifier.weight(1f))
                        MineQuickTile("已下载", downloadedCount, CloudyIcons.Download, MineTileColors.Blue, onOpenDownloaded, Modifier.weight(1f))
                    }
                }
            }

            // 本周听歌 card with a mini 7-day bar chart → 听歌统计.
            item(key = "week") {
                GroupCard(onClick = onOpenListeningStats) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(16.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text("本周听歌", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                            Text(
                                text = formatListenTotal(week.totalMs),
                                modifier = Modifier.padding(top = 2.dp),
                                style = MaterialTheme.typography.headlineMedium,
                                color = c.inkPrimary,
                            )
                            Text(
                                text = formatWeekComparison(week),
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        WeekMiniBars(week.dailyMs)
                        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                    }
                }
            }

            // Single-column list with coloured icon squares and right-aligned values.
            item(key = "tools") {
                GroupCard {
                    GroupRow(
                        title = "下载与缓存",
                        leading = { IconTile(CloudyIcons.Download, MineTileColors.Blue) },
                        value = if (activeDownloadCount > 0) "$activeDownloadCount 个进行中" else null,
                        onClick = onOpenDownloads,
                    )
                    GroupRow(
                        title = "本地与扫描",
                        leading = { IconTile(CloudyIcons.Folder, MineTileColors.Teal) },
                        value = "${ui.scanConfig.folders.size} 个文件夹",
                        onClick = onOpenScanManage,
                        divider = true,
                    )
                    GroupRow(
                        title = "音源管理",
                        leading = { IconTile(CloudyIcons.Globe, MineTileColors.Violet) },
                        value = if (enabledSources > 0) "$enabledSources 个已启用" else "未启用",
                        onClick = onOpenSources,
                        divider = true,
                    )
                    GroupRow(
                        title = "私人云",
                        leading = { IconTile(CloudyIcons.Cloud, MineTileColors.Rose) },
                        value = if (cloudConnected) "已连接" else "未连接",
                        onClick = onOpenPrivateCloud,
                        divider = true,
                    )
                    GroupRow(
                        title = "备份与恢复",
                        leading = { IconTile(CloudyIcons.Archive, MineTileColors.Grey) },
                        onClick = onOpenCloudBackup,
                        divider = true,
                    )
                }
            }

            // 关于: one line of small text at the very bottom (AGPL v3 and the original authors must stay visible).
            item(key = "about") {
                AboutFooter()
            }
        }
    }
}

@Composable
private fun AboutFooter() {
    val c = CloudyTheme.colors
    val context = LocalContext.current
    val version = remember {
        runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull() ?: "1.0.0"
    }
    var open by remember { mutableStateOf(false) }
    Text(
        text = "Cloudy v$version · GNU AGPL v3 · 原作 Cloudy / Cloudy Independent",
        fontSize = 11.5.sp,
        color = c.inkMuted,
        textAlign = TextAlign.Center,
        modifier = Modifier
            .fillMaxWidth()
            .clickable { open = true }
            .padding(horizontal = 20.dp, vertical = 18.dp),
    )
    if (open) {
        CloudyDialog(
            title = "关于 Cloudy",
            subtitle = "v$version · Android · GNU AGPL v3",
            onDismissRequest = { open = false },
            confirmLabel = "好",
            onConfirm = { open = false },
            dismissLabel = null,
        ) {
            Text(
                text = "听歌记录、推荐与本地曲库完全在本机离线运行；私人云凭据加密保存在本机，备份与同步不上传凭据或本地路径。",
                fontSize = 12.5.sp,
                color = c.inkSecondary,
            )
            Text(
                text = "保留原作 Cloudy / Cloudy Independent 与各贡献者署名。完全离线独立可用，私人云始终可选。",
                fontSize = 12.5.sp,
                color = c.inkMuted,
                modifier = Modifier.padding(top = 6.dp),
            )
        }
    }
}

@Composable
private fun MineQuickTile(
    title: String,
    count: Int,
    icon: ImageVector,
    color: Color,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Pane)
    Column(
        modifier = modifier
            .pressScale()
            .heightIn(min = 84.dp)
            .clip(shape)
            .background(c.surface)
            .border(0.5.dp, c.hairline, shape)
            .clickable(onClick = onClick)
            .padding(14.dp),
        verticalArrangement = Arrangement.SpaceBetween,
    ) {
        IconTile(icon, color, size = 30.dp)
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                text = title,
                modifier = Modifier.alignByBaseline(),
                fontSize = CloudyType.Body,
                fontWeight = FontWeight.SemiBold,
                color = c.inkPrimary,
                maxLines = 1,
            )
            Text(
                text = "%,d 首".format(count),
                modifier = Modifier.alignByBaseline(),
                fontSize = CloudyType.Secondary,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** Seven 6dp capsules (max 34dp), today in full accent, the rest at 30%. */
@Composable
private fun WeekMiniBars(dailyMs: List<Long>) {
    val c = CloudyTheme.colors
    val days = if (dailyMs.size >= 7) dailyMs.takeLast(7) else List(7 - dailyMs.size) { 0L } + dailyMs
    val max = days.maxOrNull()?.takeIf { it > 0L } ?: 1L
    Row(
        modifier = Modifier.height(36.dp),
        verticalAlignment = Alignment.Bottom,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        days.forEachIndexed { index, ms ->
            val h = (6f + 28f * (ms.toFloat() / max)).dp
            Box(
                Modifier
                    .width(6.dp)
                    .height(h)
                    .clip(CircleShape)
                    .background(if (index == days.lastIndex) c.accent else c.accent.copy(alpha = 0.30f)),
            )
        }
    }
}

/**
 * Account avatar (decisions.md item 4): the user's picked photo, otherwise the first character of
 * the nickname ("我" without one). Tap to choose a photo; long-press removes it.
 */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun UserAvatar(
    file: java.io.File?,
    name: String,
    size: Dp,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)? = null,
    /** Over a scene photo (home header) the translucent tint vanishes on bright skies: use a solid disc. */
    onScene: Boolean = false,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .background(if (onScene) c.accent else c.accentSoft)
            .combinedClickable(
                onClickLabel = "更换头像",
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) "移除头像" else null,
                onLongClick = onLongClick,
            ),
        contentAlignment = Alignment.Center,
    ) {
        if (file != null) {
            coil.compose.AsyncImage(
                model = coil.request.ImageRequest.Builder(androidx.compose.ui.platform.LocalContext.current)
                    .data(file)
                    .memoryCacheKey("avatar:${file.lastModified()}")
                    .diskCacheKey("avatar:${file.lastModified()}")
                    .build(),
                contentDescription = "头像",
                contentScale = androidx.compose.ui.layout.ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        } else {
            Text(
                text = name.trim().take(1).ifBlank { "我" },
                fontSize = (size.value * 0.42f).sp,
                fontWeight = FontWeight.Bold,
                color = if (onScene) c.accentOnSolid else c.accent,
            )
        }
    }
}
