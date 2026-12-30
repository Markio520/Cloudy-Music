package com.markio520.cloudymusic.ui

import android.app.Application
import android.net.Uri
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.longClick
import org.junit.Assert.assertEquals
import com.markio520.cloudymusic.data.audio.sameTagDocument
import com.markio520.cloudymusic.data.local.TrackAudioDetails
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.TrackDetailSheet
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class TrackTagEditorTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    @Test
    fun detailLinksOpenEachArtistAndAlbumAndLongPressCopiesTheLocalPath() {
        val song = TrackItem("local:x", "合成", "甲 / 乙", "合辑", uri = "file:///Music/Test%20Song.flac")
        val details = TrackAudioDetails(song.title, song.artist, song.album, durationMs = 20_000L, sourceName = "本机",
            sourceType = "FLAC", isDownloaded = false, hasCover = false, hasLyrics = false)
        val opened = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                TrackDetailSheet(song, preloadedDetails = details, onDismiss = {},
                    onOpenArtist = { opened += it }, onOpenAlbum = { opened += "专辑" })
            }
        }
        screen.settle()
        compose.onNodeWithText("乙").performScrollTo().performClick()
        compose.onNodeWithText("专辑").performScrollTo().performClick()
        assertEquals(listOf("乙", "专辑"), opened)
        compose.onNodeWithText("所在位置").performScrollTo().performTouchInput { longClick() }
        screen.settle()
        val clipboard = compose.activity.getSystemService(android.content.ClipboardManager::class.java)
        assertEquals("/Music/Test Song.flac", clipboard?.primaryClip?.getItemAt(0)?.text?.toString())
    }

    private fun open(format: String) {
        val song = TrackItem("local:test", "合成测试", "示例歌手", format = format, uri = "content://media/test")
        val details = TrackAudioDetails(song.title, song.artist, "", durationMs = 20_000L, sourceName = "本机",
            sourceType = format, isDownloaded = false, hasCover = false, hasLyrics = false)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                TrackDetailSheet(song, preloadedDetails = details, onDismiss = {})
            }
        }
        screen.settle()
        compose.onNodeWithText("编辑标签与封面").performClick()
        screen.settle()
    }

    @Test fun localFlacOffersBothChoicesAndAllowsCancel() {
        open("FLAC")
        compose.onNodeWithText("更换封面").assertIsDisplayed()
        // Both stay pinned under the form, no scrolling needed.
        compose.onNodeWithText("写入原文件").assertIsDisplayed()
        compose.onNodeWithText("仅在 Cloudy 保存").assertIsDisplayed()
        compose.onNodeWithContentDescription("返回").performClick()
        screen.settle()
        compose.onNodeWithText("基础信息").assertIsDisplayed()
    }

    @Test fun wavOffersOnlyLocalEdits() {
        open("WAV")
        compose.onNodeWithText("写入原文件").assertDoesNotExist()
        compose.onNodeWithText("仅在 Cloudy 保存").assertIsDisplayed()
    }

    @Test fun safPermissionIsRestrictedToTheOriginalDocument() {
        val tree = Uri.parse("content://provider/tree/folder/document/song")
        assertTrue(sameTagDocument(tree, Uri.parse("content://provider/document/song")))
        assertFalse(sameTagDocument(tree, Uri.parse("content://provider/document/other")))
        assertFalse(sameTagDocument(tree, Uri.parse("content://other/document/song")))
    }
}
