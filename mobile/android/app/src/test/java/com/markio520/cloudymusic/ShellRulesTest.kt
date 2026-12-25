package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.DiagnosticFacts
import com.markio520.cloudymusic.data.diagnosticsText
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.system.NotificationAccess
import com.markio520.cloudymusic.ui.screens.SettingsRow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShellRulesTest {
    @Test
    fun notificationAccessFollowsTheSystem() {
        assertEquals(NotificationAccess.CAN_ASK, NotificationAccess.of(permission = false, enabled = false))
        assertEquals(NotificationAccess.GRANTED, NotificationAccess.of(permission = true, enabled = true))
        // Allowed once, then switched off in the system settings: the dialog would not come up again.
        assertEquals(NotificationAccess.SETTINGS, NotificationAccess.of(permission = true, enabled = false))
        assertEquals(NotificationAccess.GRANTED, NotificationAccess.of(permission = null, enabled = true))
        assertEquals(NotificationAccess.SETTINGS, NotificationAccess.of(permission = null, enabled = false))
    }

    @Test
    fun settingsSearchFindsTheRowItself() {
        assertEquals(setOf(SettingsRow.SCENE), SettingsRow.matching("换场景"))
        assertEquals(setOf(SettingsRow.AUDIO), SettingsRow.matching("replaygain"))
        assertEquals(
            setOf(
                SettingsRow.THEME, SettingsRow.ACCENT, SettingsRow.MATERIAL, SettingsRow.SCENE,
                SettingsRow.ANIMATION, SettingsRow.FONT_SIZE, SettingsRow.FONT, SettingsRow.ICON,
            ),
            SettingsRow.matching("外观"),
        )
        assertEquals(SettingsRow.entries.toSet(), SettingsRow.matching("  "))
        assertTrue(SettingsRow.matching("不存在的设置").isEmpty())
        SettingsRow.entries.forEach { row -> row.words.forEach { assertTrue(row in SettingsRow.matching(it)) } }
    }

    @Test
    fun diagnosticsHoldCountsButNoContent() {
        val track = TrackItem(
            identityKey = "秘密键", title = "秘密歌名", artist = "秘密歌手", album = "秘密专辑",
            uri = "https://secret.example/a.mp3?token=abc", sourceKey = "秘密来源",
        )
        val text = diagnosticsText(
            DiagnosticFacts(
                appVersion = "1.0.0 (1)", androidVersion = "15", device = "测试机", tracks = listOf(track, track),
                playlistCount = 3, sourcePackCount = 1, cloudConnected = true, lastSyncAt = 1_700_000_000_000L,
                playback = PlaybackUiState(currentTrack = track, queue = listOf(track), currentIndex = 0, errorMessage = "无法打开 秘密歌名"),
                downloads = emptyList(),
            ),
        )
        assertTrue(text, "2 首" in text && "3 个" in text && "已连接" in text && "在线" in text)
        listOf("秘密", "secret", "http", "token", "abc").forEach { assertFalse("$it 不该出现：$text", it in text) }
    }
}
