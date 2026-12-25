package com.markio520.cloudymusic.data

import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState

/** What 「导出诊断」 reports. Only counts and states get in: no names, paths, addresses or tokens. */
data class DiagnosticFacts(
    val appVersion: String,
    val androidVersion: String,
    val device: String,
    val tracks: List<TrackItem>,
    val playlistCount: Int,
    val sourcePackCount: Int,
    val cloudConnected: Boolean,
    val lastSyncAt: Long,
    val playback: PlaybackUiState,
    val downloads: List<DownloadTask>,
)

fun diagnosticsText(facts: DiagnosticFacts): String = buildString {
    fun yes(value: Boolean) = if (value) "是" else "否"
    val p = facts.playback
    appendLine("Cloudy ${facts.appVersion}")
    appendLine("安卓 ${facts.androidVersion} · ${facts.device}")
    appendLine()
    appendLine("曲库：${facts.tracks.size} 首（本机 ${facts.tracks.count { it.isLocal }}）")
    appendLine("歌单：${facts.playlistCount} 个")
    appendLine("音源包：${facts.sourcePackCount} 个")
    appendLine("私人云：${if (facts.cloudConnected) "已连接" else "未连接"}")
    if (facts.lastSyncAt > 0L) appendLine("上次同步：${java.time.Instant.ofEpochMilli(facts.lastSyncAt)}")
    appendLine()
    appendLine("队列：${p.queue.size} 首，第 ${p.currentIndex + 1} 首")
    appendLine("播放中：${yes(p.isPlaying)}，缓冲中：${yes(p.isBuffering)}")
    appendLine("当前来源：${sourceKind(p.currentTrack)}")
    appendLine("播放报错：${if (p.errorMessage == null) "无" else "有"}")
    appendLine()
    val byStatus = facts.downloads.groupingBy { it.status }.eachCount()
    append("下载：").append(DownloadStatus.entries.mapNotNull { s -> byStatus[s]?.let { "${s.label} $it" } }.ifEmpty { listOf("无") }.joinToString("，"))
}

private fun sourceKind(track: TrackItem?): String = when {
    track == null -> "无"
    track.uri.startsWith("content:") -> "系统媒体库"
    track.uri.startsWith("file:") || track.uri.startsWith("/") -> "本机文件"
    else -> "在线"
}
