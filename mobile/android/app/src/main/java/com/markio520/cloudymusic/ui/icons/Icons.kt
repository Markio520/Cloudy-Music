package com.markio520.cloudymusic.ui.icons

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

/**
 * The Material icons the app uses, copied as paths so the complete icon library is not a dependency
 * (Material Icons, Apache License 2.0). New ones go into the file of their style next to this one;
 * for the app's own line icons see `CloudyIcons`.
 */
object Icons {
    object Rounded
    object Outlined
    object AutoMirrored {
        object Rounded
    }
}

internal fun materialIcon(name: String, vararg paths: String, autoMirror: Boolean = false): Lazy<ImageVector> = lazy {
    ImageVector.Builder(
        name = name, defaultWidth = 24.dp, defaultHeight = 24.dp, viewportWidth = 24f, viewportHeight = 24f, autoMirror = autoMirror,
    ).apply {
        paths.forEach { addPath(pathData = addPathNodes(it), fill = SolidColor(Color.Black)) }
    }.build()
}
