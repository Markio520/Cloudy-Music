package com.markio520.cloudymusic.ui.player

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.data.scene.BuiltinScenes
import com.markio520.cloudymusic.data.scene.SceneKind
import com.markio520.cloudymusic.data.scene.SceneSelection
import com.markio520.cloudymusic.ui.components.BuiltinSceneArt
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private const val CHIP_ALL = "all"
private const val CHIP_MINE = "mine"

/** Display name of the current scene, for menu / settings trailing labels. */
fun sceneLabel(selection: SceneSelection): String = when (selection.kind) {
    SceneKind.BUILTIN -> BuiltinScenes.byId(selection.id)?.name ?: "晴空"
    SceneKind.COVER -> "跟随封面"
    SceneKind.USER -> "自己的图"
}

/**
 * 08d 换场景: one sheet shared by the player ⋯ menu, Settings → 外观 and the home long-press.
 * Category chips filter the grid; 跟随封面 / built-ins / 自己的图 (history + upload) are tiles;
 * 动态效果 toggles the Ken Burns motion. Long-press one of your own images to remove it.
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun ScenePickerSheet(
    selection: SceneSelection,
    userImages: List<Pair<String, File>>,
    coverUri: String?,
    onSelect: (SceneSelection) -> Unit,
    onToggleDynamic: (Boolean) -> Unit,
    onPickImage: () -> Unit,
    onDeleteUserImage: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val c = CloudyTheme.colors
    var chip by rememberSaveable { mutableStateOf(CHIP_ALL) }
    var deleteTarget by rememberSaveable { mutableStateOf<String?>(null) }
    val sheetColor = if (c.isDark) Color(0xF22C2629) else Color(0xF2FAF7F8)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = sheetColor,
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(bottom = 18.dp),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(start = 20.dp, end = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("换场景", fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary, modifier = Modifier.weight(1f))
                Text("动态效果", fontSize = CloudyType.Control, color = c.inkSecondary)
                Spacer(Modifier.width(8.dp))
                CloudySwitch(checked = selection.dynamic, onCheckedChange = onToggleDynamic)
            }

            val chips = listOf(CHIP_ALL to "全部") + BuiltinScenes.all.map { it.id to it.name } + (CHIP_MINE to "我的图")
            Row(
                Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState())
                    .padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                chips.forEach { (key, label) ->
                    val on = chip == key
                    Box(
                        Modifier
                            .height(30.dp)
                            .clip(CircleShape)
                            .background(if (on) c.inkPrimary else c.segTrack)
                            .combinedClickable(onClick = { chip = key })
                            .padding(horizontal = 14.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            label,
                            fontSize = CloudyType.Control,
                            fontWeight = if (on) FontWeight.SemiBold else FontWeight.Normal,
                            color = if (on) c.background else c.inkPrimary,
                        )
                    }
                }
            }

            val tiles = buildList<@Composable (Modifier) -> Unit> {
                if (chip == CHIP_ALL) add { m ->
                    SceneTile(
                        label = "跟随封面",
                        selected = selection.kind == SceneKind.COVER,
                        onClick = { onSelect(SceneSelection(SceneKind.COVER, "", selection.dynamic)) },
                        modifier = m,
                    ) { CoverFollowThumb(coverUri) }
                }
                BuiltinScenes.all.filter { chip == CHIP_ALL || chip == it.id }.forEach { scene ->
                    add { m ->
                        SceneTile(
                            label = scene.name,
                            selected = selection.kind == SceneKind.BUILTIN && selection.id == scene.id,
                            onClick = { onSelect(SceneSelection(SceneKind.BUILTIN, scene.id, selection.dynamic)) },
                            modifier = m,
                        ) { BuiltinThumb(scene.id) }
                    }
                }
                if (chip == CHIP_ALL || chip == CHIP_MINE) {
                    userImages.forEach { (id, file) ->
                        add { m ->
                            SceneTile(
                                label = "我的图",
                                selected = selection.kind == SceneKind.USER && selection.id == id,
                                onClick = { onSelect(SceneSelection(SceneKind.USER, id, selection.dynamic)) },
                                onLongClick = { deleteTarget = id },
                                modifier = m,
                            ) {
                                AsyncImage(model = file, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                            }
                        }
                    }
                    add { m ->
                        SceneTile(label = "自己的图…", selected = false, onClick = onPickImage, modifier = m) {
                            Box(Modifier.fillMaxSize().background(c.segTrack), contentAlignment = Alignment.Center) {
                                Icon(CloudyIcons.Add, contentDescription = "选择自己的图片", tint = c.inkSecondary, modifier = Modifier.size(26.dp))
                            }
                        }
                    }
                }
            }

            Column(
                Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                tiles.chunked(3).forEach { row ->
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        row.forEach { tile -> tile(Modifier.weight(1f)) }
                        repeat(3 - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
            Text(
                text = "内置场景为程序绘制的插画；自己的图只保存在本机，最多保留 6 张，长按可移除。",
                style = MaterialTheme.typography.labelMedium,
                color = c.inkMuted,
                modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 14.dp),
            )
        }
    }

    deleteTarget?.let { id ->
        CloudyDialog(
            title = "移除这张场景图？",
            onDismissRequest = { deleteTarget = null },
            confirmLabel = "移除",
            isDanger = true,
            onConfirm = {
                onDeleteUserImage(id)
                deleteTarget = null
            },
        ) {
            Text(
                "只删除应用内保存的副本，相册里的原图不受影响。正在使用时会改为跟随封面。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun SceneTile(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    onLongClick: (() -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Card)
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .fillMaxWidth()
                .aspectRatio(3f / 4f)
                .then(if (selected) Modifier.border(2.5.dp, c.accent, shape) else Modifier)
                .padding(if (selected) 2.5.dp else 0.dp)
                .clip(shape)
                .combinedClickable(onClick = onClick, onLongClick = onLongClick, onClickLabel = label),
        ) {
            content()
            if (selected) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .padding(6.dp)
                        .size(20.dp)
                        .clip(CircleShape)
                        .background(c.accent),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Rounded.Check, contentDescription = "已选", tint = c.accentOnSolid, modifier = Modifier.size(13.dp))
                }
            }
        }
        Text(
            label,
            fontSize = CloudyType.Secondary,
            color = c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 6.dp),
        )
    }
}

@Composable
private fun BuiltinThumb(id: String) {
    val bitmap by produceState<ImageBitmap?>(null, id) {
        value = withContext(Dispatchers.Default) { BuiltinSceneArt.render(id, 216, 288) }
    }
    bitmap?.let { Image(it, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize()) }
}

@Composable
private fun CoverFollowThumb(coverUri: String?) {
    Box(Modifier.fillMaxSize().background(Color(0xFF2A2C38)), contentAlignment = Alignment.Center) {
        if (!coverUri.isNullOrBlank()) {
            // Modifier.blur is a no-op below API 31; the dim scrim keeps the tile readable there too.
            AsyncImage(
                model = coverUri,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize().blur(14.dp),
            )
            Box(Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.25f)))
        }
        CoverArt(coverUri = coverUri.orEmpty(), size = 44.dp, cornerRadius = CloudyCorners.Small, seed = "cover")
    }
}
