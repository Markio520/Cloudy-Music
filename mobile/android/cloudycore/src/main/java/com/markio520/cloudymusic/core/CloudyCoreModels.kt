package com.markio520.cloudymusic.core

/**
 * Strongly typed models exchanged with the Go shared core (`mobile/core`).
 */
data class CoreResult<T>(
    val ok: Boolean,
    val data: T? = null,
    val error: String = "",
    val code: String = "",
    val deviceLimit: DeviceLimitMeta? = null,
    val pendingApproval: PendingApprovalMeta? = null,
)

data class DeviceLimitMeta(
    val current: Int,
    val limit: Int,
    val user: String,
)

data class PendingApprovalMeta(
    val approvalId: String,
    val approvalMode: String, // "admin" | "device"
    val pollToken: String,
    val expires: Long,
    val current: Int,
    val limit: Int,
)

data class LyricWord(
    val text: String,
    val startMs: Long,
    val endMs: Long,
)

data class LyricLine(
    val startMs: Long,
    val endMs: Long,
    val text: String,
    val translation: String = "",
    val roman: String = "",
    val timed: Boolean = false,
    val words: List<LyricWord> = emptyList(),
)

data class CloudDevice(
    val base: String,
    val token: String,
    val library: String,
)

data class PairOutcome(
    val device: CloudDevice,
    val firstJoin: Boolean = false,
    val canSetPassword: Boolean = false,
    val hasPassword: Boolean = false,
    val nickname: String = "",
    val username: String = "",
)

data class ApprovalRequestInfo(
    val id: String,
    val kind: String,
    val owner: String,
    val userName: String,
    val nickname: String,
    val status: String,
    val approverScope: String,
    val deviceName: String,
    val platform: String,
    val currentDevices: Int,
    val deviceLimit: Int,
    val requestedLimit: Int,
    val reason: String,
    val createdAt: Long,
    val expiresAt: Long,
)

data class AccountProfile(
    val userId: String,
    val nickname: String,
    val username: String,
    val hasPassword: Boolean,
    val admin: Boolean,
    val joinedAt: Long,
    val deviceLimit: Int,
    val deviceCount: Int,
    val onlineCount: Int,
    val approvalMode: String,
    val allowSelfRemove: Boolean,
    val allowPassword: Boolean,
    val currentDeviceHash: String,
    val currentDeviceName: String,
    val pendingApprovals: List<ApprovalRequestInfo>,
)

data class AuthorizedDevice(
    val hash: String,
    val name: String,
    val current: Boolean,
    val platform: String,
    val createdAt: Long,
    val lastSeenAt: Long,
    val online: Boolean,
)

data class DevicePairingInvite(
    val link: String,
    val code: String,
    val expires: Long,
)

data class ApprovalPollOutcome(
    val status: String,
    val approvalMode: String = "",
    val expires: Long = 0L,
    val token: String = "",
    val library: String = "",
)

data class CloudSong(
    val source: String,
    val key: String,
    val title: String,
    val artist: String,
    val album: String,
    val duration: Long,
)

data class CloudChange(
    val id: String,
    val kind: String, // "create" | "rename" | "delete" | "add" | "remove"
    val list: String, // "likes" or 48-hex playlist ID
    val name: String = "",
    val song: CloudSong? = null,
)

data class ExchangeOutcome(
    val after: Long,
    val changes: List<CloudChange>,
)

data class SourcePackPreview(
    val id: String,
    val version: String,
    val format: Int,
    val origin: String,
    val permissions: List<String>,
    val fingerprint: String,
    val subscription: String,
    val sourcesJson: String, // JSON array of customsource.SourceConfig
    val sourceNames: List<String>,
)

data class RemoteTrack(
    val id: Long,
    val sourceId: String,
    val key: String,
    val title: String,
    val artists: List<String>,
    val album: String,
    val durationMs: Long,
    val coverUrl: String,
    val codec: String,
    val bitrate: Int,
    val rawJson: String,
)

data class ResolvedStream(
    val url: String,
    val format: String,
    val size: Long,
    val durationMs: Long,
    val sourceName: String,
    val downloadable: Boolean,
)

data class PlaylistImportEntry(
    val pos: Int,
    val title: String,
    val artists: List<String>,
    val album: String,
    val durationMs: Long,
    val sourceId: String,
    val sourceKey: String,
)

data class PlaylistImportPreview(
    val name: String,
    val format: String,
    val entries: List<PlaylistImportEntry>,
    val duplicateCount: Int,
    val missingCount: Int,
    val warnings: List<String>,
)

data class AudioHeaderValidation(
    val valid: Boolean,
    val format: String,
    val reason: String,
)

data class PlaylistExportResult(
    val content: String,
    val mimeType: String,
    val extension: String,
    val count: Int,
    val skipped: Int,
)

data class ExportTrackPayload(
    val title: String,
    val artist: String,
    val album: String,
    val durationMs: Long,
    val uri: String,
    val sourceId: String,
    val sourceKey: String,
)

data class CloudProgressExtra(
    val song: CloudSong,
    val positionMs: Long,
    val updatedAt: Long,
    val deviceName: String = "",
)

data class CloudHistoryExtra(
    val songs: List<CloudSong>,
    val updatedAt: Long,
)

data class CloudQueueExtra(
    val songs: List<CloudSong>,
    val index: Int,
    val positionMs: Long,
    val updatedAt: Long,
)

data class CloudLyricOffsetExtra(
    val offsets: Map<String, Int>,
    val updatedAt: Long,
)

data class CloudExtraUploadItem(
    val kind: String, // "history" | "progress" | "queue" | "lyric_offset"
    val updatedAt: Long,
    val payloadJson: String,
    val clear: Boolean = false,
)

data class CloudExtrasOutcome(
    val supported: Boolean,
    val after: Long,
    val history: CloudHistoryExtra? = null,
    val progress: CloudProgressExtra? = null,
    val queue: CloudQueueExtra? = null,
    val lyricOffset: CloudLyricOffsetExtra? = null,
)

data class CloudProfilePreferences(
    val appearance: String = "",
    val motion: String = "",
    val liquidGlass: Boolean = false,
    val globalGlass: Boolean = false,
    val sidebarGlass: Boolean = false,
    val mainGlass: Boolean = false,
    val glassPanels: Boolean = false,
    val lyricTrans: Boolean = true,
    val lyricBlur: Boolean = false,
)

data class CloudProfileChild(
    val id: String,
    val enabled: Boolean,
)

data class CloudProfileSource(
    val id: String,
    val fingerprint: String,
    val enabled: Boolean,
    val children: List<CloudProfileChild> = emptyList(),
)

data class CloudProfile(
    val version: Long = 0L,
    val preferences: CloudProfilePreferences? = null,
    val sources: List<CloudProfileSource>? = null,
)

data class CloudProfileOutcome(
    val supported: Boolean,
    val profile: CloudProfile? = null,
)

data class CloudRestorePreview(
    val library: String,
    val extraFailed: Boolean,
    val profileFailed: Boolean,
    val extras: CloudExtrasOutcome,
    val profile: CloudProfile? = null,
)
