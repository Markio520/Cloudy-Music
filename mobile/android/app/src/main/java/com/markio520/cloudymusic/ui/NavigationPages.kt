package com.markio520.cloudymusic.ui

import androidx.activity.BackEventCompat
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.MotionPolicy
import com.markio520.cloudymusic.ui.components.navTransform
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlin.math.abs

@Composable
internal fun NavigationPages(
    state: MainUiState,
    backEnabled: Boolean,
    onBack: (String) -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable (MainUiState) -> Unit,
) {
    val pages = rememberSaveableStateHolder()
    var retained by rememberSaveable { mutableStateOf<List<String>>(emptyList()) }
    LaunchedEffect(state.overlayKeys) {
        // Keep covered entries and primary tabs. An outgoing animation may still own a popped entry.
        val live = state.overlayKeys.toSet()
        retained.filterNot(live::contains).forEach(pages::removeState)
        retained = ArrayList(state.overlayKeys)
    }

    val reduce = LocalReduceMotion.current
    val scope = rememberCoroutineScope()
    val key = state.pageKey
    val preview = remember(key) { Animatable(0f) }
    val enabled = backEnabled && state.activeOverlay != AppOverlay.NONE
    val current by rememberUpdatedState(if (enabled) key else null)
    // Register before the page so that its search, selection and nested screens get first refusal.
    PredictiveBackHandler(enabled = enabled) { events ->
        try {
            events.collect { event ->
                if (!reduce) {
                    val direction = if (event.swipeEdge == BackEventCompat.EDGE_LEFT) 1f else -1f
                    preview.snapTo(event.progress.coerceIn(0f, 1f) * direction)
                }
            }
            if (current == key) onBack(key) else preview.snapTo(0f)
        } catch (cancelled: CancellationException) {
            scope.launch { preview.animateTo(0f, Motion.tween(Motion.SHORT)) }
            throw cancelled
        }
    }

    AnimatedContent(
        targetState = state,
        contentKey = { it.pageKey },
        transitionSpec = {
            navTransform(
                MotionPolicy.navDirection(
                    initialState.selectedTab, initialState.overlayStack.size,
                    targetState.selectedTab, targetState.overlayStack.size,
                ),
                reduce,
            )
        },
        modifier = modifier,
        label = "pages",
    ) { page ->
        pages.SaveableStateProvider(page.pageKey) {
            // The leaving page keeps its own preview until its normal exit animation completes.
            val gesture = remember(page.pageKey) { preview }
            Box(Modifier.fillMaxSize().graphicsLayer {
                val amount = abs(gesture.value)
                scaleX = 1f - amount * 0.08f
                scaleY = scaleX
                translationX = gesture.value * size.width * 0.035f
                clip = amount > 0f
                if (clip) shape = RoundedCornerShape((amount * 24f).dp)
            }) {
                content(page)
            }
        }
    }
}
