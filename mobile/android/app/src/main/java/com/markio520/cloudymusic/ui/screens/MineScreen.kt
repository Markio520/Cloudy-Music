package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.pressScale
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.ui.platform.LocalDensity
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
import com.markio520.cloudymusic.ui.rememberLoaded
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
import com.markio520.cloudymusic.ui.components.CloudyTextField
import androidx.compose.runtime.saveable.rememberSaveable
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
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.avatarInitial
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.Role
import java.time.ZoneId
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** "2/5 台设备" / "3 台设备", or null without a known device count. */
private fun cloudDeviceCount(ui: MainUiState): String? {
    val profile = ui.accountProfile
    return when {
        profile != null && profile.deviceLimit > 0 -> "${profile.deviceCount}/${profile.deviceLimit} 台设备"
        profile != null -> "${profile.deviceCount} 台设备"
        else -> null
    }
}

/** 「本周听歌」card data: the last 7 days (today last), compared with the 7 days before. */
data class MineWeekStats(
    val totalMs: Long,
    val previousTotalMs: Long,
    val streakDays: Int,
    val dailyMs: List<Long>,
)

private val EmptyWeek = MineWeekStats(0L, 0L, 0, emptyList())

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
    onSaveLocalNickname: (String) -> Unit = {},
) {
    val c = CloudyTheme.colors
    val cloudConnected = ui.cloudDevice != null
    var nicknameDraft by rememberSaveable(cloudConnected) { mutableStateOf<String?>(null) }
    if (!cloudConnected && nicknameDraft != null) {
        CloudyDialog(
            title = "编辑本地昵称",
            subtitle = "只在这台设备上显示，留空恢复为「本地听众」。",
            confirmLabel = "保存",
            onDismissRequest = { nicknameDraft = null },
            onConfirm = {
                onSaveLocalNickname(nicknameDraft.orEmpty().trim())
                nicknameDraft = null
            },
        ) {
            CloudyTextField(
                value = nicknameDraft.orEmpty(),
                onValueChange = { nicknameDraft = it },
                placeholder = "本地听众",
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    val profile = ui.accountProfile
    val enabledSources = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }
    val zone = ZoneId.systemDefault()
    val today = java.time.LocalDate.now(zone)
    val week by rememberLoaded(EmptyWeek, listeningEvents, zone, today) {
        withContext(Dispatchers.Default) { buildMineWeekStats(listeningEvents, zoneId = zone) }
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
                .statusBarsPadding().sideInsets(),
            contentPadding = PaddingValues(bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // Header: 「我的」 24 + plain settings icon (mock 18 `.head`). The scan icon used to live
            // here too; it now lives in the dedicated 私人云 row below, its only entry point.
            item(key = "head") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 20.dp, end = 10.dp, top = 6.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "我的",
                        modifier = Modifier.weight(1f).align(Alignment.Bottom),
                        style = MaterialTheme.typography.displaySmall,
                        color = c.inkPrimary,
                    )
                    PlainIconButton(icon = CloudyIcons.Sliders, contentDescription = "设置", onClick = onOpenSettings)
                }
            }

            // Account card: narrowed down to just avatar (tap = pick photo, long-press = remove) and
            // name (tap = rename). It no longer opens 私人云 — that is now solely the dedicated row's
            // job below, so the rest of the card is no longer clickable.
            item(key = "account") {
                GroupCard {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 15.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        val avatarName = if (cloudConnected) profile?.nickname?.ifBlank { profile.username }.orEmpty() else ui.localNickname
                        UserAvatar(
                            file = avatarFile, name = avatarName, size = 52.dp,
                            onClick = onPickAvatar, onLongClick = if (avatarFile != null) onClearAvatar else null,
                            showCameraBadge = true,
                        )
                        Row(
                            modifier = Modifier.weight(1f).then(if (cloudConnected) Modifier else
                                Modifier.clickable(onClickLabel = "编辑本地昵称") { nicknameDraft = ui.localNickname })
                                .heightIn(min = 48.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = avatarName.ifBlank { if (cloudConnected) "家庭成员" else "本地听众" },
                                modifier = Modifier.weight(1f, fill = false),
                                fontSize = CloudyType.Section,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (!cloudConnected) Icon(
                                CloudyIcons.Edit, "编辑本地昵称", tint = c.inkSecondary,
                                modifier = Modifier.padding(start = 6.dp).size(15.dp),
                            )
                        }
                    }
                    // The one and only 私人云 entry point (mine.md decisions item 1), the card's second row.
                    MineCloudRow(
                        connected = cloudConnected,
                        deviceCount = cloudDeviceCount(ui),
                        onClick = onOpenPrivateCloud,
                        onScan = onOpenQrScanner,
                    )
                }
            }

            // 本周听歌 card with a mini 7-day bar chart → 听歌统计. Swapped above the 4-tile block
            // (mine.md decisions item 3): easier to reach one-handed, and read first.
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

            // Keep both tiles in a row equally tall when a count needs its own line.
            item(key = "tiles") {
                BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 20.dp)) {
                    val maxCount = maxOf(ui.favoriteTracks.size, ui.recentTracks.size, ui.localTracks.size, downloadedCount)
                    val tileContent = (maxWidth - 12.dp) / 2 - 28.dp
                    val stacked = tileContent < (if (maxCount >= 1000) 138.dp else 110.dp) * LocalDensity.current.fontScale
                    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            MineQuickTile("我喜欢", ui.favoriteTracks.size, CloudyIcons.HeartFilled, onOpenFavorites, stacked, Modifier.weight(1f), accented = true)
                            MineQuickTile("最近播放", ui.recentTracks.size, CloudyIcons.Clock, onOpenRecent, stacked, Modifier.weight(1f))
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            MineQuickTile("本地音乐", ui.localTracks.size, CloudyIcons.Phone, onOpenLocal, stacked, Modifier.weight(1f))
                            // 圆圈打勾，和「下载管理」的下载堆叠图标区分开，两者不再撞脸。
                            MineQuickTile("已下载", downloadedCount, CloudyIcons.CheckCircle, onOpenDownloaded, stacked, Modifier.weight(1f))
                        }
                    }
                }
            }

            // Tools: plain gray line icons.
            item(key = "tools") {
                GroupCard {
                    GroupRow(
                        title = "下载管理",
                        leading = { MineRowIcon(CloudyIcons.Download) },
                        dividerStart = 48.dp,
                        value = if (activeDownloadCount > 0) "$activeDownloadCount 个进行中" else null,
                        onClick = onOpenDownloads,
                    )
                    GroupRow(
                        title = "扫描管理",
                        leading = { MineRowIcon(CloudyIcons.Folder) },
                        dividerStart = 48.dp,
                        value = "${ui.scanConfig.folders.size} 个文件夹",
                        onClick = onOpenScanManage,
                        divider = true,
                    )
                    GroupRow(
                        title = "音源管理",
                        leading = { MineRowIcon(CloudyIcons.Globe) },
                        dividerStart = 48.dp,
                        value = if (enabledSources > 0) "$enabledSources 个已启用" else "未启用",
                        onClick = onOpenSources,
                        divider = true,
                    )
                    GroupRow(
                        title = "备份与恢复",
                        leading = { MineRowIcon(CloudyIcons.Archive) },
                        dividerStart = 48.dp,
                        onClick = onOpenCloudBackup,
                        divider = true,
                    )
                }
            }

        }
    }
}

@Composable
private fun MineRowIcon(icon: ImageVector) {
    Icon(icon, contentDescription = null, tint = CloudyTheme.colors.inkSecondary, modifier = Modifier.size(20.dp))
}

/** 「私人云」 under the avatar (mine-1offline / mine-2connected): state, and the scan shortcut while not connected. */
@Composable
private fun MineCloudRow(connected: Boolean, deviceCount: String?, onClick: () -> Unit, onScan: () -> Unit) {
    val c = CloudyTheme.colors
    val line = c.hairline
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .drawBehind {
                val y = 0.5.dp.toPx()
                drawLine(line, Offset(48.dp.toPx(), y), Offset(size.width, y), strokeWidth = 1.dp.toPx())
            },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            modifier = Modifier
                .weight(1f)
                .heightIn(min = 48.dp)
                .clickable(onClick = onClick)
                .padding(start = 16.dp, end = if (connected) 15.dp else 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            MineRowIcon(CloudyIcons.Cloud)
            Text("私人云", fontSize = CloudyType.Body, color = c.inkPrimary)
            Text(
                text = buildAnnotatedString {
                    if (connected) {
                        withStyle(SpanStyle(color = c.emerald, fontWeight = FontWeight.SemiBold)) { append("已连接") }
                        deviceCount?.let { append(" · $it") }
                    } else {
                        append("未连接")
                    }
                },
                modifier = Modifier.weight(1f),
                fontSize = CloudyType.Value,
                color = c.inkSecondary,
                textAlign = TextAlign.End,
            )
            Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
        }
        if (!connected) {
            Box(Modifier.width(1.dp).height(20.dp).background(line))
            Box(
                modifier = Modifier.width(52.dp).heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onScan),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Scan, contentDescription = "扫码配对私人云", tint = c.accentInk, modifier = Modifier.size(20.dp))
            }
        }
    }
}

@Composable
private fun MineQuickTile(
    title: String,
    count: Int,
    icon: ImageVector,
    onClick: () -> Unit,
    stacked: Boolean,
    modifier: Modifier = Modifier,
    accented: Boolean = false,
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
        IconTile(
            icon, if (accented) c.accentSoft else c.hoverVeil, size = 30.dp,
            tint = if (accented) c.accentInk else c.inkPrimary,
        )
        val label = "%,d 首".format(count)
        val name: @Composable (Modifier) -> Unit = {
            Text(
                title, modifier = it, fontSize = CloudyType.Body, fontWeight = FontWeight.SemiBold,
                color = c.inkPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
        }
        val total: @Composable (Modifier) -> Unit = {
            Text(label, modifier = it, fontSize = CloudyType.Secondary, color = c.inkSecondary)
        }
        if (stacked) {
            Column(Modifier.padding(top = 4.dp)) {
                name(Modifier)
                total(Modifier)
            }
        } else {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                name(Modifier.alignByBaseline())
                total(Modifier.alignByBaseline())
            }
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
        modifier = Modifier.heightIn(min = 36.dp),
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
    onClickLabel: String = "更换头像",
    /** Over a scene photo (home header) the translucent tint vanishes on bright skies: use a solid disc. */
    onScene: Boolean = false,
    /** A small camera badge so the avatar visibly reads as tappable (mine.md item 2). */
    showCameraBadge: Boolean = false,
) {
    val c = CloudyTheme.colors
    Box {
        Box(
            modifier = Modifier
                .size(size.coerceAtLeast(48.dp))
                .clip(CircleShape)
                .combinedClickable(
                    onClickLabel = onClickLabel,
                    onClick = onClick,
                    onLongClickLabel = if (onLongClick != null) "移除头像" else null,
                    onLongClick = onLongClick,
                )
                .padding(((48.dp - size) / 2).coerceAtLeast(0.dp))
                .clip(CircleShape)
                .background(if (onScene) Color.White.copy(alpha = 0.24f) else c.accentSoft)
                .then(if (onScene) Modifier.border(1.dp, Color.White.copy(alpha = 0.44f), CircleShape) else Modifier),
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
                    text = remember(name) { avatarInitial(name).ifBlank { "我" } },
                    fontSize = (size.value * 0.40f).sp,
                    fontWeight = FontWeight.Bold,
                    color = if (onScene) Color.White else c.accentInk,
                )
            }
        }
        if (showCameraBadge) {
            Box(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .offset(y = 3.dp)
                    .size(21.dp)
                    .clip(CircleShape)
                    .background(c.surface.compositeOver(c.background)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Camera, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(14.dp))
            }
        }
    }
}

// ConnectCloudButton (the prominent red "连接私人云" CTA) was removed: the disconnected state now
// uses the plain 私人云 row above instead (mine.md decisions item 2).
