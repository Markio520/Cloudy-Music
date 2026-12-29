package com.markio520.cloudymusic

import androidx.compose.ui.geometry.Rect
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.MotionPolicy
import com.markio520.cloudymusic.ui.components.NavDirection
import com.markio520.cloudymusic.ui.player.PlayerMotionMath
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MotionPolicyTest {
    @Test
    fun discStartsGraduallyAndCoastsToRestEvenIfPlayIsInterrupted() {
        val halfway = MotionPolicy.discSpeed(0f, 210_000_000L, playing = true)
        assertEquals(0.5f, halfway, 0.001f)
        val slowing = MotionPolicy.discSpeed(halfway, 190_000_000L, playing = false)
        assertEquals(0.25f, slowing, 0.001f)
        val resumed = MotionPolicy.discSpeed(slowing, 210_000_000L, playing = true)
        assertEquals(0.75f, resumed, 0.001f)
        assertEquals(1f, MotionPolicy.discSpeed(resumed, 420_000_000L, true), 0f)
        assertEquals(0f, MotionPolicy.discSpeed(1f, 800_000_000L, false), 0f)
        assertEquals(resumed, MotionPolicy.discSpeed(resumed, -1L, false), 0f)
    }

    @Test
    fun reduceMotionFollowsAnimatorScale() {
        assertTrue(MotionPolicy.reduceMotion(0f))
        assertTrue(MotionPolicy.reduceMotion(Float.NaN))
        assertFalse(MotionPolicy.reduceMotion(0.5f))
        assertFalse(MotionPolicy.reduceMotion(1f))
        assertEquals(0, MotionPolicy.duration(Motion.LONG, reduce = true))
        assertEquals(Motion.LONG, MotionPolicy.duration(Motion.LONG, reduce = false))
    }

    @Test
    fun sharedDurationsStayQuick() {
        listOf(Motion.QUICK, Motion.SHORT, Motion.MEDIUM, Motion.LONG, Motion.PLAYER).forEach {
            assertTrue("$it ms", it in 150..350)
        }
    }

    @Test
    fun staggerOnlyOnFirstAppearanceAndCapped() {
        assertEquals(0, MotionPolicy.staggerDelayMs(0, reduce = false, windowOpen = true))
        assertEquals(3 * Motion.STAGGER_STEP_MS, MotionPolicy.staggerDelayMs(3, reduce = false, windowOpen = true))
        // Long lists: everything past the cap shares the last delay instead of trickling in.
        assertEquals(
            Motion.STAGGER_MAX_INDEX * Motion.STAGGER_STEP_MS,
            MotionPolicy.staggerDelayMs(40, reduce = false, windowOpen = true),
        )
        // Composed later by scrolling, or with animations off: no stagger.
        assertNull(MotionPolicy.staggerDelayMs(2, reduce = false, windowOpen = false))
        assertNull(MotionPolicy.staggerDelayMs(2, reduce = true, windowOpen = true))
    }

    @Test
    fun discTurnsOncePerTwentySeconds() {
        assertEquals(18f, MotionPolicy.advanceDiscAngle(0f, 1_000_000_000L), 0.001f)
        assertEquals(0f, MotionPolicy.advanceDiscAngle(0f, 20_000_000_000L), 0.01f)
        assertEquals(10f, MotionPolicy.advanceDiscAngle(355f, 833_333_333L), 0.01f)
        assertEquals(42f, MotionPolicy.advanceDiscAngle(42f, -5L), 0.001f)
    }

    @Test
    fun navDirectionFromDepthAndTab() {
        assertEquals(NavDirection.FORWARD, MotionPolicy.navDirection(MainTab.HOME, 0, MainTab.HOME, 1))
        assertEquals(NavDirection.FORWARD, MotionPolicy.navDirection(MainTab.MINE, 1, MainTab.MINE, 2))
        assertEquals(NavDirection.BACK, MotionPolicy.navDirection(MainTab.MINE, 2, MainTab.MINE, 1))
        assertEquals(NavDirection.SWITCH, MotionPolicy.navDirection(MainTab.HOME, 0, MainTab.LIBRARY, 0))
        // 搜索 sub-page → 浏览曲库 jumps to the 音乐库 tab: a tab switch, not a back slide.
        assertEquals(NavDirection.SWITCH, MotionPolicy.navDirection(MainTab.HOME, 1, MainTab.LIBRARY, 0))
    }

    @Test
    fun dragDismissThresholdAndFling() {
        val density = 2f
        val height = 1830f
        assertFalse(PlayerMotionMath.shouldDismiss(0f, 5000f, height, density))
        assertFalse(PlayerMotionMath.shouldDismiss(200f, 0f, height, density))
        assertTrue(PlayerMotionMath.shouldDismiss(height * PlayerMotionMath.DISMISS_FRACTION, 0f, height, density))
        // A quick flick closes it after a short drag, but not a tiny twitch.
        assertTrue(PlayerMotionMath.shouldDismiss(60f, 2400f, height, density))
        assertFalse(PlayerMotionMath.shouldDismiss(20f, 4000f, height, density))
        assertFalse(PlayerMotionMath.shouldDismiss(60f, 1000f, height, density))
        // The player never moves above its resting place.
        assertEquals(0f, PlayerMotionMath.dragTo(10f, -30f), 0f)
        assertEquals(40f, PlayerMotionMath.dragTo(10f, 30f), 0f)
    }

    @Test
    fun playerContentFadesInDuringSecondHalf() {
        assertEquals(0f, PlayerMotionMath.contentAlpha(0f), 0f)
        assertEquals(0f, PlayerMotionMath.contentAlpha(0.5f), 0f)
        assertEquals(0.5f, PlayerMotionMath.contentAlpha(0.75f), 0f)
        assertEquals(1f, PlayerMotionMath.contentAlpha(1f), 0f)
    }

    @Test
    fun stageSwipeRequiresThresholdAndExitsTowardFinger() {
        for (direction in listOf(-1f, 1f)) {
            assertEquals(0f, PlayerMotionMath.swipeTarget(direction * 56f, 56f, 360f), 0f)
            assertEquals(direction * 360f, PlayerMotionMath.swipeTarget(direction * 57f, 56f, 360f), 0f)
        }
    }

    @Test
    fun coverMorphStartsOnSourceAndEndsInArtworkSlot() {
        val w = 824f
        val h = 1830f
        val disc = Rect(left = 385f, top = 1700f, right = 439f, bottom = 1754f)
        val start = PlayerMotionMath.frame(0f, disc, w, h, dragY = 0f)
        assertEquals(disc.width / w, start.scale, 0.0001f)
        assertEquals(disc.left, start.translationX, 0.001f)
        assertEquals(disc.top, start.translationY, 0.001f)
        // Clip height and radius are in the player's own coordinates: scaled back they match the disc.
        assertEquals(disc.height, start.clipHeight * start.scale, 0.01f)
        assertEquals(disc.width / 2f, start.cornerRadius * start.scale, 0.01f)
        assertEquals(0f, start.alpha, 0f)

        val end = PlayerMotionMath.frame(1f, disc, w, h, dragY = 0f)
        assertEquals(1f, end.scale, 0f)
        assertEquals(0f, end.translationX, 0f)
        assertEquals(0f, end.translationY, 0f)
        assertEquals(h, end.clipHeight, 0f)
        assertEquals(0f, end.cornerRadius, 0f)
        assertEquals(1f, end.alpha, 0f)

        // Closing from a drag: the drag offset fades out as the player shrinks into the disc.
        val dragged = PlayerMotionMath.frame(1f, disc, w, h, dragY = 300f)
        assertEquals(300f, dragged.translationY, 0.001f)
        val half = PlayerMotionMath.frame(0.5f, disc, w, h, dragY = 300f)
        assertEquals(disc.top / 2f + 150f, half.translationY, 0.01f)

        // Without a source it slides up from the bottom edge.
        val noSource = PlayerMotionMath.frame(0.25f, null, w, h, dragY = 0f)
        assertEquals(1f, noSource.scale, 0f)
        assertEquals(h * 0.75f, noSource.translationY, 0.01f)
    }
}
