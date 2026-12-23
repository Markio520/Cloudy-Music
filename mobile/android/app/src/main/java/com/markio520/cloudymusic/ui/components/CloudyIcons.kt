package com.markio520.cloudymusic.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

/**
 * Line icons drawn in the final design (24 viewport, 1.8 stroke, round caps) that have no
 * close equivalent in material-icons-extended, e.g. the 音乐库 "three bars and a slash".
 */
object CloudyIcons {
    val Home: ImageVector by lazy {
        strokeIcon("Home", "M3.5 10.2 12 3.5l8.5 6.7V19a1.5 1.5 0 0 1-1.5 1.5h-4.2v-6h-5.6v6H5A1.5 1.5 0 0 1 3.5 19z")
    }
    val Library: ImageVector by lazy { strokeIcon("Library", "M5 4v16M9.5 4v16M14 5.5l5 14.5") }
    val Search: ImageVector by lazy { strokeIcon("Search", "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20.5 20.5 16 16") }
    val Mine: ImageVector by lazy { strokeIcon("Mine", "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4.5 20.5a7.5 7.5 0 0 1 15 0") }
    val Add: ImageVector by lazy { strokeIcon("Add", "M12 5v14M5 12h14") }
    val Play: ImageVector by lazy {
        fillIcon("Play", "M8 5.2v13.6a1 1 0 0 0 1.5.86l11-6.8a1 1 0 0 0 0-1.72l-11-6.8A1 1 0 0 0 8 5.2z")
    }

    private fun strokeIcon(name: String, path: String): ImageVector =
        ImageVector.Builder(name = "Cloudy.$name", defaultWidth = 24.dp, defaultHeight = 24.dp, viewportWidth = 24f, viewportHeight = 24f)
            .addPath(
                pathData = addPathNodes(path),
                fill = null,
                stroke = SolidColor(Color.Black),
                strokeLineWidth = 1.8f,
                strokeLineCap = StrokeCap.Round,
                strokeLineJoin = StrokeJoin.Round,
            )
            .build()

    private fun fillIcon(name: String, path: String): ImageVector =
        ImageVector.Builder(name = "Cloudy.$name", defaultWidth = 24.dp, defaultHeight = 24.dp, viewportWidth = 24f, viewportHeight = 24f)
            .addPath(pathData = addPathNodes(path), fill = SolidColor(Color.Black))
            .build()
}
