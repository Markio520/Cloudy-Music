package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.AudioFile
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.RealAudioProbe
import com.markio520.cloudymusic.data.audio.VerifiedAudioInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import com.markio520.cloudymusic.data.local.TrackAudioDetails
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.util.Locale

/**
 * L04 Track Detail Bottom Sheet:
 * Displays grouped basic tags, file & source info, truthful audio technical parameters
 * (never fabricated; unreadable fields shown as "未读取到"), and cover/lyrics status.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TrackDetailSheet(
    track: TrackItem,
    isDownloaded: Boolean = false,
    preloadedDetails: TrackAudioDetails? = null,
    onDismiss: () -> Unit,
    onPlayTrack: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val context = LocalContext.current
    var verified by remember(track.identityKey, track.uri) { mutableStateOf<VerifiedAudioInfo?>(null) }
    var details by remember(track.identityKey, preloadedDetails) { mutableStateOf(preloadedDetails) }
    var isLoading by remember(track.identityKey, preloadedDetails) { mutableStateOf(preloadedDetails == null) }

    LaunchedEffect(track.identityKey, track.uri, isDownloaded, preloadedDetails) {
        if (preloadedDetails != null) {
            details = preloadedDetails
            isLoading = false
        } else {
            isLoading = true
            val app = context.applicationContext as CloudyApp
            val detail = LibraryManager.inspectTrackDetails(context, track, isDownloaded)
            val info = withContext(Dispatchers.IO) {
                val pref = app.repository.getAudioQualityPreference()
                val local = RealAudioProbe.probeUri(context, track.uri, pref)
                if (local.isActualStreamVerified) local else {
                    app.playback.streamInfo.value?.takeIf { it.first == track.identityKey }?.second?.copy(userPreference = pref) ?: local
                }
            }
            verified = info
            val edit = app.proAudio.getTagOverride(track.identityKey)
            details = detail.copy(
                title = track.title, artist = track.artist, album = track.album,
                year = edit?.year?.takeIf { it.isNotBlank() } ?: detail.year,
                trackNumber = edit?.trackNumber?.toIntOrNull() ?: detail.trackNumber,
                genre = edit?.genre?.takeIf { it.isNotBlank() } ?: detail.genre,
                codec = info.detectedCodec.takeUnless { it == "UNKNOWN" },
                bitrateKbps = info.bitrateKbps.takeIf { it > 0 } ?: detail.bitrateKbps,
                sampleRateHz = info.sampleRateHz.takeIf { it > 0 } ?: detail.sampleRateHz,
                bitDepth = info.bitDepth.takeIf { it > 0 } ?: detail.bitDepth,
                channelCount = info.channelCount.takeIf { it > 0 } ?: detail.channelCount,
            )
            isLoading = false
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
        containerColor = if (c.isDark) Color(0xFF1A1A20) else Color(0xFFFAFAFC),
        contentColor = c.inkPrimary,
        dragHandle = {
            Box(
                modifier = Modifier
                    .padding(top = 10.dp, bottom = 6.dp)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(c.inkMuted.copy(alpha = 0.35f)),
            )
        },
    ) {
        TrackDetailContent(
            track = track,
            details = details,
            verified = verified,
            isLoading = isLoading,
            onDismiss = onDismiss,
            onPlayTrack = onPlayTrack,
        )
    }
}

@Composable
fun TrackDetailContent(
    track: TrackItem,
    details: TrackAudioDetails?,
    verified: VerifiedAudioInfo? = null,
    isLoading: Boolean,
    onDismiss: () -> Unit,
    onPlayTrack: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    val scrollState = rememberScrollState()

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .verticalScroll(scrollState)
            .padding(start = 18.dp, end = 18.dp, bottom = 20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // Header: Cover + Title + Artist + Quality badge
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 4.dp, bottom = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CoverArt(
                coverUri = track.coverUri,
                size = 60.dp,
                cornerRadius = 15.dp,
                seed = track.title + track.artist,
            )
            Spacer(Modifier.width(14.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = details?.title ?: track.title,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(4.dp))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    QualityBadge(label = verified?.verifiedTier?.badge ?: track.qualityBadge)
                    Text(
                        text = buildString {
                            append(details?.artist ?: track.artist)
                            val alb = details?.album ?: track.album
                            if (alb.isNotBlank()) append(" · $alb")
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }

        if (isLoading && details == null) {
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Card,
                padding = 20.dp,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center,
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(18.dp),
                        strokeWidth = 2.dp,
                        color = c.accent,
                    )
                    Spacer(Modifier.width(10.dp))
                    Text(
                        text = "正在读取音频文件真实元数据…",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
            }
        } else if (details != null) {
            // Group 1: 基础信息
            DetailSectionCard(
                title = "基础信息",
                icon = Icons.Rounded.Album,
            ) {
                DetailRow(label = "歌曲名称", value = details.title.ifBlank { "未读取到" })
                DetailDivider()
                DetailRow(label = "歌手", value = details.artist.ifBlank { "未读取到" })
                DetailDivider()
                DetailRow(label = "专辑", value = details.album.ifBlank { "未读取到" })
                DetailDivider()
                DetailRow(
                    label = "时长",
                    value = if (details.durationMs > 0L) formatDuration(details.durationMs) else "未读取到",
                )
                if (details.trackNumber != null) {
                    DetailDivider()
                    DetailRow(label = "曲目编号", value = "第 ${details.trackNumber} 首")
                }
                if (!details.year.isNullOrBlank()) {
                    DetailDivider()
                    DetailRow(label = "年份", value = details.year)
                }
                if (!details.genre.isNullOrBlank()) {
                    DetailDivider()
                    DetailRow(label = "流派", value = details.genre)
                }
            }

            // Group 2: 音频技术参数 (strictly truthful, never fabricated)
            DetailSectionCard(
                title = "音频技术参数",
                icon = Icons.Rounded.GraphicEq,
            ) {
                DetailRow(
                    label = "编码格式",
                    value = details.codec ?: "未读取到",
                    isMissing = details.codec == null,
                )
                DetailDivider()
                DetailRow(
                    label = "码率",
                    value = details.bitrateKbps?.let { "$it kbps" } ?: "未读取到",
                    isMissing = details.bitrateKbps == null,
                )
                DetailDivider()
                DetailRow(
                    label = "采样率",
                    value = details.sampleRateHz?.let { formatSampleRate(it) } ?: "未读取到",
                    isMissing = details.sampleRateHz == null,
                )
                DetailDivider()
                DetailRow(
                    label = "位深",
                    value = details.bitDepth?.let { "$it bit" } ?: "未读取到",
                    isMissing = details.bitDepth == null,
                )
                DetailDivider()
                DetailRow(
                    label = "声道数",
                    value = details.channelCount?.let { formatChannels(it) } ?: "未读取到",
                    isMissing = details.channelCount == null,
                )
                verified?.let {
                    DetailDivider()
                    DetailRow("解码支持", when {
                        !it.isActualStreamVerified -> "未核验"
                        it.decoderAvailable -> "设备支持"
                        else -> "未找到系统解码器"
                    })
                    DetailDivider()
                    DetailRow("音质偏好", it.userPreference?.label ?: "未设置")
                }
            }

            // Group 3: 文件与来源
            DetailSectionCard(
                title = "文件与来源",
                icon = Icons.Rounded.AudioFile,
            ) {
                DetailRow(label = "曲库来源", value = details.sourceName)
                DetailDivider()
                DetailRow(label = "来源类型", value = details.sourceType)
                DetailDivider()
                DetailRow(
                    label = "文件名",
                    value = details.fileName ?: "未读取到",
                    isMissing = details.fileName == null,
                )
                DetailDivider()
                DetailRow(
                    label = "所在位置",
                    value = details.displayLocation ?: "未读取到",
                    isMissing = details.displayLocation == null,
                )
                DetailDivider()
                DetailRow(
                    label = "文件大小",
                    value = details.fileSizeBytes?.let { formatFileSize(it) } ?: "未读取到",
                    isMissing = details.fileSizeBytes == null,
                )
                DetailDivider()
                DetailRow(
                    label = "离线状态",
                    value = if (track.isLocal || details.isDownloaded) "本机可用" else "在线流式",
                )
            }

            // Group 4: 封面与歌词状态
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Card,
                padding = 14.dp,
            ) {
                Text(
                    text = "封面与歌词状态",
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
                Spacer(Modifier.height(10.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    AssetStatusChip(
                        icon = Icons.Rounded.Image,
                        label = if (details.hasCover) "已包含封面" else "暂无封面",
                        active = details.hasCover,
                        modifier = Modifier.weight(1f),
                    )
                    AssetStatusChip(
                        icon = Icons.Rounded.Lyrics,
                        label = if (details.hasLyrics) "已关联歌词" else "暂无歌词",
                        active = details.hasLyrics,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }

        // Footer actions
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CloudySecondaryButton(
                label = "关闭",
                onClick = onDismiss,
                modifier = Modifier.weight(1f),
            )
            if (onPlayTrack != null) {
                CloudyPrimaryButton(
                    label = "立即播放",
                    icon = CloudyIcons.Play,
                    onClick = {
                        onDismiss()
                        onPlayTrack()
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun DetailSectionCard(
    title: String,
    icon: ImageVector,
    content: @Composable () -> Unit,
) {
    val c = CloudyTheme.colors
    GlassCard(
        modifier = Modifier.fillMaxWidth(),
        cornerRadius = CloudyCorners.Card,
        padding = 14.dp,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(bottom = 10.dp),
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = c.accent,
                modifier = Modifier.size(16.dp),
            )
            Spacer(Modifier.width(6.dp))
            Text(
                text = title,
                fontSize = 13.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
        }
        content()
    }
}

@Composable
private fun DetailRow(
    label: String,
    value: String,
    isMissing: Boolean = false,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 6.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.Top,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkSecondary,
            modifier = Modifier.width(82.dp),
        )
        Spacer(Modifier.width(10.dp))
        Text(
            text = value,
            style = MaterialTheme.typography.bodyMedium.copy(
                fontWeight = if (isMissing) FontWeight.Normal else FontWeight.Medium,
            ),
            color = if (isMissing) c.inkMuted else c.inkPrimary,
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun DetailDivider() {
    HorizontalDivider(
        thickness = 0.6.dp,
        color = CloudyTheme.colors.hairline,
    )
}

@Composable
private fun AssetStatusChip(
    icon: ImageVector,
    label: String,
    active: Boolean,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val bg = if (active) c.tileGreen else c.hoverVeil
    val fg = if (active) c.emerald else c.inkSecondary
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(12.dp))
            .background(bg)
            .border(
                width = 0.75.dp,
                color = if (active) c.emerald.copy(alpha = 0.28f) else c.hairline,
                shape = RoundedCornerShape(12.dp),
            )
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = fg,
            modifier = Modifier.size(16.dp),
        )
        Spacer(Modifier.width(6.dp))
        Text(
            text = label,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = fg,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

private fun formatSampleRate(hz: Int): String {
    val khz = hz / 1000.0
    return if (hz % 1000 == 0) {
        "${hz / 1000} kHz"
    } else {
        String.format(Locale.US, "%.1f kHz", khz)
    }
}

private fun formatChannels(count: Int): String = when (count) {
    1 -> "1 声道 (单声道)"
    2 -> "2 声道 (立体声)"
    else -> "$count 声道"
}

private fun formatFileSize(bytes: Long): String {
    if (bytes < 1024L) return "$bytes B"
    val kb = bytes / 1024.0
    if (kb < 1024.0) return String.format(Locale.US, "%.1f KB", kb)
    val mb = kb / 1024.0
    if (mb < 1024.0) return String.format(Locale.US, "%.2f MB", mb)
    val gb = mb / 1024.0
    return String.format(Locale.US, "%.2f GB", gb)
}
