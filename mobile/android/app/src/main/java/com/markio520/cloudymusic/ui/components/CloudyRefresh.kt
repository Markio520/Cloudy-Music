package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.pullToRefresh
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme

/** Runs the page's existing operation when its scrollable content is pulled past the top. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal inline fun CloudyRefresh(
    refreshing: Boolean,
    noinline onRefresh: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    indicatorTop: Dp = 0.dp,
    content: @Composable BoxScope.() -> Unit,
) {
    val state = rememberPullToRefreshState()
    val c = CloudyTheme.colors
    Box(
        modifier.fillMaxSize().pullToRefresh(
            isRefreshing = refreshing,
            state = state,
            enabled = enabled && !refreshing,
            onRefresh = { if (enabled && !refreshing) onRefresh() },
        ),
    ) {
        content()
        PullToRefreshDefaults.Indicator(
            state = state,
            isRefreshing = refreshing,
            modifier = Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = indicatorTop),
            containerColor = c.surface,
            color = c.accent,
        )
    }
}
