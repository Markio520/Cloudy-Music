package com.markio520.cloudymusic

import androidx.compose.ui.graphics.Color
import com.markio520.cloudymusic.ui.theme.contrastRatio
import com.markio520.cloudymusic.ui.theme.systemBarLook
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SystemBarsTest {
    @Test
    fun navigationKeysAlwaysReadOnTheirFill() {
        for (dark in listOf(false, true)) for (scene in listOf(false, true)) {
            val look = systemBarLook(dark, scene)
            assertEquals("图标跟着页面，不跟系统深浅色", dark, look.lightNavIcons)
            assertEquals(dark || scene, look.lightStatusIcons)
            val icons = if (look.lightNavIcons) Color.White else Color.Black
            assertTrue(contrastRatio(icons, look.navFill) >= 7)
        }
    }
}
