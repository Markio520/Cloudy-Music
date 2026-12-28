package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.player.KaraokeLine
import com.markio520.cloudymusic.ui.screens.ArtistAvatar
import com.markio520.cloudymusic.ui.screens.UserAvatar
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Render the real fallback avatars and lyric units with no image provider or audio session. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h640dp-port-mdpi", fontScale = 1.3f)
class PolishMainGlyphTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test fun avatarsAndLyricHighlightsKeepTheWholeVisibleCharacter() {
        val position = mutableLongStateOf(1_400L)
        val line = LyricLine(startMs = 0L, endMs = 2_400L, text = "云 🧑‍🚀 星")
        screen.compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                val c = CloudyTheme.colors
                Column(
                    Modifier.fillMaxSize().background(c.background).padding(20.dp),
                    verticalArrangement = Arrangement.spacedBy(22.dp),
                ) {
                    Text("个人头像", color = c.inkPrimary, fontSize = 17.sp)
                    Row(horizontalArrangement = Arrangement.spacedBy(18.dp)) {
                        UserAvatar(null, " 👩🏽‍🎤 合成昵称", 60.dp, {})
                        UserAvatar(null, "  ", 60.dp, {})
                        UserAvatar(null, "云端", 60.dp, {})
                    }
                    Text("歌手头像", color = c.inkPrimary, fontSize = 17.sp)
                    for (name in listOf("e\u0301cho", "𠮷野", "aLab")) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                            ArtistAvatar(name, "", 48.dp)
                            Text(name, color = c.inkPrimary, fontSize = 16.sp)
                        }
                    }
                    Text("逐字高亮", color = c.inkPrimary, fontSize = 17.sp)
                    KaraokeLine(
                        line, null, position, TextStyle(color = c.inkPrimary, fontSize = 26.sp, lineHeight = 34.sp),
                        intensity = 0.5f, uniform = true,
                    )
                }
            }
        }
        screen.shot("M-glyphs-360-light-130")
        for (expected in listOf("我", "A", "E\u0301", "𠮷", "👩🏽‍🎤", "🧑‍🚀")) {
            screen.compose.onNodeWithText(expected, useUnmergedTree = true).assertIsDisplayed()
        }
    }
}
