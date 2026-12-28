package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.ReorderState
import com.markio520.cloudymusic.ui.components.moved
import com.markio520.cloudymusic.ui.components.rememberReorderState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h640dp-mdpi")
class ReorderStateTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val initial = listOf("a", "b", "c", "d", "e")
    private val order = mutableStateOf(initial)
    private val moves = mutableListOf<Pair<Int, Int>>()
    private lateinit var reorder: ReorderState<String>

    private fun show() {
        compose.setContent {
            val list = rememberLazyListState()
            val snapshot = order.value
            reorder = rememberReorderState(snapshot, list, { it }) { from, to ->
                moves += from to to
                order.value = snapshot.moved(from, to)
            }
            LazyColumn(Modifier.height(320.dp), state = list) {
                items(reorder.items, key = { it }) {
                    Box(Modifier.fillMaxWidth().height(64.dp))
                }
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
    }

    private fun dragDown(key: String) {
        compose.runOnIdle {
            assertTrue(reorder.start(key))
            reorder.dragBy(64f)
        }
        compose.mainClock.advanceTimeBy(96)
    }

    @Test
    fun cancellingOrReplacingTheSourceNeverCommitsThePreview() {
        show()
        dragDown("b")
        compose.runOnIdle {
            assertEquals(initial.moved(1, 2), reorder.items)
            reorder.finish("b", completed = false)
            assertEquals(initial, reorder.items)
            assertNull(reorder.draggedKey)
        }
        compose.mainClock.advanceTimeBy(96)
        dragDown("b")
        compose.runOnIdle { order.value = initial.reversed() }
        compose.mainClock.advanceTimeBy(96)
        compose.runOnIdle {
            reorder.finish("b", completed = true)
            assertEquals(initial.reversed(), reorder.items)
            assertTrue(moves.isEmpty())
        }
    }

    @Test
    fun acknowledgedMoveCanBeDraggedAgainAndOldTimerCannotUndoIt() {
        show()
        dragDown("b")
        compose.runOnIdle {
            reorder.finish("b", completed = true)
            assertFalse(reorder.moveBy("c", 1))
        }
        compose.mainClock.advanceTimeBy(96)
        dragDown("b")
        compose.mainClock.advanceTimeBy(1_300)
        compose.runOnIdle {
            assertEquals(initial.moved(1, 3), reorder.items)
            reorder.finish("b", completed = true)
        }
        compose.mainClock.advanceTimeBy(1_300)
        compose.runOnIdle {
            assertEquals(listOf(1 to 2, 2 to 3), moves)
            assertEquals(initial.moved(1, 3), order.value)
            assertEquals(order.value, reorder.items)
        }
    }
}
