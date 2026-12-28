package com.markio520.cloudymusic.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember

/**
 * Clear the displayed value in the same composition that selects a different input.
 * A delayed result from a cancelled request can only write into its retired state.
 * The caller chooses the dispatcher for any blocking or expensive work.
 */
@Composable
internal fun <T> rememberLoaded(initial: T, vararg keys: Any?, load: suspend () -> T): State<T> {
    val state = remember(*keys) { mutableStateOf(initial) }
    LaunchedEffect(state) { state.value = load() }
    return state
}
