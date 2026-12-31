package com.markio520.cloudymusic.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

/**
 * Shared line icons (24 viewport, 1.8 stroke, round caps) and solid playback controls.
 */
object CloudyIcons {
    val Home: ImageVector by lazy {
        strokeIcon("Home", "M3.5 10.2 12 3.5l8.5 6.7V19a1.5 1.5 0 0 1-1.5 1.5h-4.2v-6h-5.6v6H5A1.5 1.5 0 0 1 3.5 19z")
    }
    val Library: ImageVector by lazy { strokeIcon("Library", "M5 4v16M9.5 4v16M14 5.5l5 14.5") }
    val Search: ImageVector by lazy { strokeIcon("Search", "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20.5 20.5 16 16") }
    val Mine: ImageVector by lazy { strokeIcon("Mine", "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4.5 20.5a7.5 7.5 0 0 1 15 0") }
    val Add: ImageVector by lazy { strokeIcon("Add", "M12 5v14M5 12h14") }
    val Copy: ImageVector by lazy { strokeIcon("Copy", "M9 9h11v11H9zM5.5 15H4V4h11v1.5") }
    val Play: ImageVector by lazy {
        fillIcon("Play", "M8 5.2v13.6a1 1 0 0 0 1.5.86l11-6.8a1 1 0 0 0 0-1.72l-11-6.8A1 1 0 0 0 8 5.2z")
    }

    // Tool pages (我的 / 设置 / 下载 …), paths copied from the final mocks.
    val Back: ImageVector by lazy { strokeIcon("Back", "m15 18-6-6 6-6") }
    val ChevronRight: ImageVector by lazy { strokeIcon("ChevronRight", "m9 18 6-6-6-6") }
    val ChevronDown: ImageVector by lazy { strokeIcon("ChevronDown", "m6 9 6 6 6-6") }
    val More: ImageVector by lazy {
        fillIcon("More", "M5.5 10.4a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2zM12 10.4a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2zM18.5 10.4a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2z")
    }
    val Scan: ImageVector by lazy {
        strokeIcon("Scan", "M3.5 8V5.5a2 2 0 0 1 2-2H8M16 3.5h2.5a2 2 0 0 1 2 2V8M20.5 16v2.5a2 2 0 0 1-2 2H16M8 20.5H5.5a2 2 0 0 1-2-2V16M7 12h10")
    }
    val Sliders: ImageVector by lazy {
        strokeIcon("Sliders", "M4 7h9M19 7h1M4 17h1M11 17h9M16 4.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM8 14.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z")
    }
    val Download: ImageVector by lazy { strokeIcon("Download", "M12 4v11M7 10.5l5 5 5-5M5 20h14") }
    val Folder: ImageVector by lazy {
        strokeIcon("Folder", "M3.5 7.5a2 2 0 0 1 2-2h4l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z")
    }
    val Globe: ImageVector by lazy {
        strokeIcon("Globe", "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM3.5 12h17M12 3.5c2.4 2.4 3.5 5.2 3.5 8.5s-1.1 6.1-3.5 8.5c-2.4-2.4-3.5-5.2-3.5-8.5s1.1-6.1 3.5-8.5z")
    }
    val Cloud: ImageVector by lazy { strokeIcon("Cloud", "M17.5 19H7.5a4.5 4.5 0 1 1 .9-8.9A6 6 0 0 1 19.6 11.3 3.9 3.9 0 0 1 17.5 19z") }
    val Archive: ImageVector by lazy { strokeIcon("Archive", "M4 4.5h16v4H4zM5.5 8.5V19a1 1 0 0 0 1 1h11a1 1 0 0 0 1-1V8.5M10 12.5h4") }
    val Heart: ImageVector by lazy {
        strokeIcon("Heart", "M12 20s-7.5-4.6-7.5-10.2A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.6C19.5 15.4 12 20 12 20z")
    }
    val HeartFilled: ImageVector by lazy {
        fillIcon("HeartFilled", "M12 20s-7.5-4.6-7.5-10.2A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.6C19.5 15.4 12 20 12 20z")
    }
    val Clock: ImageVector by lazy { strokeIcon("Clock", "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 7.5V12l3 2") }
    val Phone: ImageVector by lazy {
        strokeIcon("Phone", "M7.5 3h9a1.5 1.5 0 0 1 1.5 1.5v15a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 6 19.5v-15A1.5 1.5 0 0 1 7.5 3zM11 17.5h2")
    }
    val Refresh: ImageVector by lazy { strokeIcon("Refresh", "M20 12a8 8 0 1 1-2.4-5.7L20 8.5M20 4v4.5h-4.5") }
    val Link: ImageVector by lazy {
        strokeIcon("Link", "M10 14a4 4 0 0 0 5.7 0l3-3A4 4 0 0 0 13 5.3l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3A4 4 0 0 0 11 18.7l1-1")
    }
    val Shield: ImageVector by lazy {
        strokeIcon("Shield", "M12 3.5l7.5 3v5.5c0 4.6-3.2 7.6-7.5 8.5-4.3-.9-7.5-3.9-7.5-8.5V6.5zM8.8 12l2.2 2.2 4.2-4.4")
    }
    val Trash: ImageVector by lazy {
        strokeIcon("Trash", "M4 6.5h16M9 6.5V4.5h6v2M6.5 6.5l1 13.5h9l1-13.5M10.5 10.5v6M13.5 10.5v6")
    }
    val Info: ImageVector by lazy { strokeIcon("Info", "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 11v5.5M12 7.8v.2") }
    val Disc: ImageVector by lazy { strokeIcon("Disc", "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z") }
    val Share: ImageVector by lazy {
        strokeIcon("Share", "M12 4v11M7.5 8.5 12 4l4.5 4.5M5 13.5V18a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4.5")
    }
    val PlayNext: ImageVector by lazy { strokeIcon("PlayNext", "M3.5 6h11M3.5 11.5h7M3.5 17h7M14 12.5v7.5l6.5-3.75z") }
    val QueueEnd: ImageVector by lazy { strokeIcon("QueueEnd", "M3.5 6h17M3.5 11.5h17M3.5 17h9M15.5 17h5M18 14.5l2.5 2.5-2.5 2.5") }
    val PlaylistAdd: ImageVector by lazy { strokeIcon("PlaylistAdd", "M3.5 6h13M3.5 11.5h13M3.5 17h8M18 14v7M14.5 17.5h7") }
    val Playlist: ImageVector by lazy {
        strokeIcon("Playlist", "M3.5 6h12M3.5 11.5h12M3.5 17h7M20.5 15.5V7M18 20a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z")
    }
    val Note: ImageVector by lazy {
        strokeIcon("Note", "M9 18V5.5l11-2V16M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM20 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z")
    }
    val Pause: ImageVector by lazy {
        fillIcon("Pause", "M7 4.5h3a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1zM14 4.5h3a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1z")
    }

    val Shuffle: ImageVector by lazy { strokeIcon("Shuffle", "M16 4h4v4M4 19 20 4M20 16v4h-4M15 15l5 5M4 5l5 5") }
    val Repeat: ImageVector by lazy { strokeIcon("Repeat", "M17 3l3 3-3 3M4 11v-1a4 4 0 0 1 4-4h12M7 21l-3-3 3-3M20 13v1a4 4 0 0 1-4 4H4") }
    val Next: ImageVector by lazy {
        fillIcon("Next", "M4.5 5.6v12.8a1 1 0 0 0 1.55.83l9.4-6.4a1 1 0 0 0 0-1.66l-9.4-6.4a1 1 0 0 0-1.55.83zM17.5 5h1.8a.7.7 0 0 1 .7.7v12.6a.7.7 0 0 1-.7.7h-1.8a.7.7 0 0 1-.7-.7V5.7a.7.7 0 0 1 .7-.7z")
    }
    val Previous: ImageVector by lazy {
        fillIcon("Previous", "M19.5 5.6v12.8a1 1 0 0 1-1.55.83l-9.4-6.4a1 1 0 0 1 0-1.66l9.4-6.4a1 1 0 0 1 1.55.83zM6.5 5H4.7a.7.7 0 0 0-.7.7v12.6a.7.7 0 0 0 .7.7h1.8a.7.7 0 0 0 .7-.7V5.7a.7.7 0 0 0-.7-.7z")
    }
    val Wave: ImageVector by lazy { strokeIcon("Wave", "M3 12h1.5M7 8.5v7M11 5v14M15 8v8M19 10.5v3M21 12h0") }
    val Timer: ImageVector by lazy { strokeIcon("Timer", "M12 7.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM12 11v3l2 1.5M9.5 3h5") }
    val Dislike: ImageVector by lazy {
        strokeIcon("Dislike", "M10 15.5v3.5a2.5 2.5 0 0 0 2.5 2.5l3.5-8V3.5H7.2a2 2 0 0 0-2 1.7l-1.3 8.2A2 2 0 0 0 5.9 15.5zM16 3.5h3.5v10H16")
    }

    val Funnel: ImageVector by lazy { strokeIcon("Funnel", "M3.5 5h17l-6.5 8v5.5l-4 2V13z") }
    val Sort: ImageVector by lazy { strokeIcon("Sort", "M7 4v16M3.5 16.5 7 20l3.5-3.5M17 20V4M13.5 7.5 17 4l3.5 3.5") }
    val Select: ImageVector by lazy { strokeIcon("Select", "M4.5 4.5h15v15h-15zM8.5 12l2.5 2.5 4.5-5") }
    val Close: ImageVector by lazy { strokeIcon("Close", "M6.5 6.5l11 11M17.5 6.5l-11 11") }
    val Check: ImageVector by lazy { strokeIcon("Check", "m5 12.5 4.5 4.5L19 7.5") }
    val MoreV: ImageVector by lazy {
        fillIcon("MoreV", "M12 4a1.6 1.6 0 1 0 0 3.2A1.6 1.6 0 0 0 12 4zM12 10.4a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2zM12 16.8a1.6 1.6 0 1 0 0 3.2 1.6 1.6 0 0 0 0-3.2z")
    }
    val Reorder: ImageVector by lazy { strokeIcon("Reorder", "M3.5 7h9M3.5 12h9M3.5 17h9M18 4.5v15M15.5 7 18 4.5 20.5 7M15.5 17 18 19.5 20.5 17") }
    val TextLines: ImageVector by lazy { strokeIcon("TextLines", "M4 6h16M4 11h16M4 16h9") }
    val Dedup: ImageVector by lazy { strokeIcon("Dedup", "M4 5h11v11H4zM9 20h11V9M7 10.5h5") }
    val Edit: ImageVector by lazy { strokeIcon("Edit", "M4 20h4L19.5 8.5l-4-4L4 16zM13.5 6.5l4 4") }
    val Locate: ImageVector by lazy { strokeIcon("Locate", "M12 6.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11M12 3v3.5M12 17.5V21M3 12h3.5M17.5 12H21") }
    val Grid: ImageVector by lazy { strokeIcon("Grid", "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z") }

    val Picture: ImageVector by lazy {
        strokeIcon("Picture", "M5.5 4.5h13a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM3.5 16.5l5-5 4.5 4.5 2.5-2.5 5 4.5M15.5 8.7v.1")
    }
    val Torch: ImageVector by lazy { strokeIcon("Torch", "M7 3.5h10v3l-2.5 4v10h-5v-10L7 6.5zM7 6.5h10M12 13v2") }

    // Secondary screens share the same 24-unit grid and round line ends as the navigation bar.
    val Volume: ImageVector by lazy { strokeIcon("Volume", "M3 9h4l5-4v14l-5-4H3zM16 9a4 4 0 0 1 0 6M19 6a8 8 0 0 1 0 12") }
    val Speaker: ImageVector by lazy { strokeIcon("Speaker", "M6 3h12v18H6zM12 7v.1M12 11a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 1 0 0-6.4") }
    val Lock: ImageVector by lazy { strokeIcon("Lock", "M5 10h14v10H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v2") }
    val LockOpen: ImageVector by lazy { strokeIcon("LockOpen", "M5 10h14v10H5zM8 10V7a4 4 0 0 1 8 0M12 14v2") }
    val UploadFile: ImageVector by lazy { strokeIcon("UploadFile", "M14 3H5v18h14V8zM14 3v5h5M12 17v-6M9 14l3-3 3 3") }
    val AudioFile: ImageVector by lazy { strokeIcon("AudioFile", "M13 3H5v18h14V9zM13 3v6h6M13 16v-5l2 1M13 16a2 1.5 0 1 1-4 0 2 1.5 0 1 1 4 0") }
    val CloudDone: ImageVector by lazy { strokeIcon("CloudDone", "M18 18a4 4 0 0 0 .5-8A6.5 6.5 0 0 0 6 9a4.5 4.5 0 0 0 0 9M9 16l2.5 2.5L16 13") }
    val CloudDownload: ImageVector by lazy { strokeIcon("CloudDownload", "M18 18a4 4 0 0 0 .5-8A6.5 6.5 0 0 0 6 9a4.5 4.5 0 0 0 0 9M12 12v9M9 18l3 3 3-3") }
    val CloudSync: ImageVector by lazy { strokeIcon("CloudSync", "M5 17a4.5 4.5 0 0 1 1-8 6.5 6.5 0 0 1 12.5 1 4 4 0 0 1 .5 7M8 14h8l-2-2M16 19H8l2 2") }
    val Circle: ImageVector by lazy { strokeIcon("Circle", "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 1 0 0-17z") }
    val Square: ImageVector by lazy { strokeIcon("Square", "M4.5 4.5h15v15h-15z") }
    val CheckCircle: ImageVector by lazy { strokeIcon("CheckCircle", "M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18zM8 12l3 3 5-6") }
    val Checklist: ImageVector by lazy { strokeIcon("Checklist", "M4 7l1.5 1.5L9 5M4 16l1.5 1.5L9 14M12 7h8M12 16h8") }
    val ClearOthers: ImageVector by lazy { strokeIcon("ClearOthers", "M3.5 6h13M3.5 11.5h13M3.5 17h7M15 15l5 5M20 15l-5 5") }
    val Clean: ImageVector by lazy { strokeIcon("Clean", "M14 10l6-7M4 17l6-8 6 5-3 7H3l1-4zM7 14l7 5M8 18l-1 3") }
    val Bluetooth: ImageVector by lazy { strokeIcon("Bluetooth", "M5 6l14 11-7 5V2l7 5L5 18") }
    val Devices: ImageVector by lazy { strokeIcon("Devices", "M11 17H3V5h16v3M8 17v3M5 20h6M15 11h6v10h-6z") }
    val DoneAll: ImageVector by lazy { strokeIcon("DoneAll", "M2 13l4 4L16 7M10 15l2 2L22 7") }
    val Headphones: ImageVector by lazy { strokeIcon("Headphones", "M4 14v-3a8 8 0 0 1 16 0v3M4 13h4v7H6a2 2 0 0 1-2-2zM20 13h-4v7h2a2 2 0 0 0 2-2z") }
    val HourglassEmpty: ImageVector by lazy { strokeIcon("HourglassEmpty", "M6 3h12M6 21h12M7 3v5l10 8v5M17 3v5L7 16v5") }
    val Key: ImageVector by lazy { strokeIcon("Key", "M15 4a5 5 0 1 1-3 9L5 20H3v-4l7-7a5 5 0 0 1 5-5zM16 8h.1") }
    val Logout: ImageVector by lazy { strokeIcon("Logout", "M11 4H4v16h7M10 12h11M17 8l4 4-4 4") }
    val Lyrics: ImageVector by lazy { strokeIcon("Lyrics", "M4 5h16v12H9l-5 4zM8 9h8M8 13h5") }
    val MusicOff: ImageVector by lazy { strokeIcon("MusicOff", "M3 3l18 18M10 10v7a3 2.5 0 1 1-3-2.5h3M10 5l9-2v11") }
    val PersonOff: ImageVector by lazy { strokeIcon("PersonOff", "M4 4l16 16M9 5a4 4 0 0 1 6 5M4 20a8 8 0 0 1 10-6") }
    val PlaylistPlay: ImageVector by lazy { strokeIcon("PlaylistPlay", "M4 6h16M4 12h8M4 18h6M15 12l6 4-6 4z") }
    val PushPin: ImageVector by lazy { strokeIcon("PushPin", "M8 4h8M9 4v6l-4 5h14l-4-5V4M12 15v6") }
    val RepeatOne: ImageVector by lazy { strokeIcon("RepeatOne", "M16 3l3 3-3 3M4 11V9a3 3 0 0 1 3-3h12M8 21l-3-3 3-3M20 13v2a3 3 0 0 1-3 3H5M10.5 11l2-1.5V15") }
    val Restore: ImageVector by lazy { strokeIcon("Restore", "M4 5v5h5M4 10a8.5 8.5 0 1 1 1 7M12 8v5l3 2") }
    val Sparkle: ImageVector by lazy { strokeIcon("Sparkle", "M10 4l2.4 6.6L19 13l-6.6 2.4L10 22l-2.4-6.6L1 13l6.6-2.4zM19 2v6M16 5h6") }
    val Star: ImageVector by lazy { strokeIcon("Star", "M12 3l2.9 5.9 6.5 1-4.7 4.6 1.1 6.4-5.8-3-5.8 3 1.1-6.4-4.7-4.6 6.5-1z") }
    val Storage: ImageVector by lazy { strokeIcon("Storage", "M4 4h16v6H4zM4 14h16v6H4zM7 7h.1M7 17h.1") }
    val ToggleOff: ImageVector by lazy { strokeIcon("ToggleOff", "M8 6h8a6 6 0 0 1 0 12H8A6 6 0 0 1 8 6zM8 10a2 2 0 1 0 0 4 2 2 0 1 0 0-4") }
    val ToggleOn: ImageVector by lazy { strokeIcon("ToggleOn", "M8 6h8a6 6 0 0 1 0 12H8A6 6 0 0 1 8 6zM16 10a2 2 0 1 0 0 4 2 2 0 1 0 0-4") }
    val ArrowRight: ImageVector by lazy { strokeIcon("ArrowRight", "M4 12h16M15 7l5 5-5 5") }
    val TrendingUp: ImageVector by lazy { strokeIcon("TrendingUp", "M3 17l6-6 4 4 8-9M15 6h6v6") }
    val Undo: ImageVector by lazy { strokeIcon("Undo", "M9 5l-6 6 6 6M3 11h10a7 7 0 0 1 7 7") }
    val Cube: ImageVector by lazy { strokeIcon("Cube", "M12 2l9 5v10l-9 5-9-5V7zM3 7l9 5 9-5M12 12v10") }
    val Warning: ImageVector by lazy { strokeIcon("Warning", "M12 3L2 20h20zM12 9v5M12 17h.1") }
    val Wifi: ImageVector by lazy { strokeIcon("Wifi", "M3 9a14 14 0 0 1 18 0M6 12.5a9 9 0 0 1 12 0M9 16a4.5 4.5 0 0 1 6 0M12 19h.1") }
    val Camera: ImageVector by lazy {
        strokeIcon("Camera", "M4 8h3l1.8-2.5h6.4L17 8h3a1.5 1.5 0 0 1 1.5 1.5v9A1.5 1.5 0 0 1 20 20H4a1.5 1.5 0 0 1-1.5-1.5v-9A1.5 1.5 0 0 1 4 8zM12 17a4 4 0 1 0 0-8 4 4 0 0 0 0 8z")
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
