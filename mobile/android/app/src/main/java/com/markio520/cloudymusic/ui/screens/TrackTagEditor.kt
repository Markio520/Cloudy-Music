package com.markio520.cloudymusic.ui.screens

import android.app.Activity
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.TagDraft
import com.markio520.cloudymusic.data.audio.TagWriteFailure
import com.markio520.cloudymusic.data.audio.TagWritePermission
import com.markio520.cloudymusic.data.audio.saveTrackTags
import com.markio520.cloudymusic.data.audio.tagExtension
import com.markio520.cloudymusic.data.local.TrackAudioDetails
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

private val draftSaver = listSaver<TagDraft, String>(
    save = { listOf(it.title, it.artist, it.album, it.year, it.number, it.cover) },
    restore = { TagDraft(it[0], it[1], it[2], it[3], it[4], it[5]) },
)

@Composable
internal fun TrackTagEditor(
    track: TrackItem,
    details: TrackAudioDetails,
    saving: Boolean,
    onSaving: (Boolean) -> Unit,
    onCancel: () -> Unit,
    onSaved: (TrackItem, Boolean) -> Unit,
) {
    val context = LocalContext.current
    val c = CloudyTheme.colors
    val scope = rememberCoroutineScope()
    val initial = remember(track.identityKey) {
        val number = details.trackNumber?.takeIf { it > 0 }?.let {
            if (track.totalTrackCount >= it) "$it/${track.totalTrackCount}" else it.toString()
        }.orEmpty()
        TagDraft(track.title, track.artist, track.album, details.year.orEmpty().take(4), number)
    }
    var draft by rememberSaveable(track.identityKey, stateSaver = draftSaver) { mutableStateOf(initial) }
    var message by remember { mutableStateOf("") }
    var retry by remember { mutableStateOf<Uri?>(null) }
    var requestDocument by remember { mutableStateOf(false) }
    val coverPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) draft = draft.copy(cover = uri.toString())
    }
    val documentPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) retry = uri else message = "没有获得写入权限，未修改文件"
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.StartIntentSenderForResult()) {
        if (it.resultCode == Activity.RESULT_OK) retry = Uri.parse(track.uri)
        else message = "没有获得写入权限，未修改文件"
    }
    fun save(file: Boolean, selected: Uri? = null) {
        if (saving) return
        draft.error()?.let { message = it; return }
        message = ""
        onSaving(true)
        scope.launch {
            val result = try {
                saveTrackTags(context.applicationContext as CloudyApp, track, initial, draft, file, selected)
            } catch (e: CancellationException) {
                throw e
            } catch (e: TagWritePermission) {
                message = "没有写入权限，可重新授权或仅在 Cloudy 保存"
                if (e.sender != null && selected == null) {
                    runCatching { permission.launch(IntentSenderRequest.Builder(e.sender).build()) }
                } else requestDocument = track.uri.startsWith("content://") && Uri.parse(track.uri).authority != "media"
                null
            } catch (e: TagWriteFailure) {
                message = e.message.orEmpty()
                null
            } catch (_: Exception) {
                message = "无法保存，请检查文件是否可读写以及设备剩余空间"
                null
            } finally {
                onSaving(false)
            }
            if (result != null) onSaved(result, file)
        }
    }
    LaunchedEffect(retry) {
        retry?.let { retry = null; save(true, it) }
    }
    val writableFormat = track.tagExtension() != null
    Column(
        Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text("编辑标签与封面", color = c.inkPrimary, fontWeight = FontWeight.Bold, fontSize = 19.sp)
        Text(
            when {
                writableFormat -> "写入原文件会修改这首歌的标签。未更换的封面与歌词会保留。"
                !track.isLocal -> "在线歌曲只能在 Cloudy 内修改显示信息。"
                track.startMs != 0L || track.endMs != 0L -> "分轨歌曲共用音频文件，仅在 Cloudy 内保存修改。"
                else -> "目前只支持写入本地 MP3 和 FLAC。这首歌只能在 Cloudy 内保存修改。"
            },
            color = c.inkSecondary, fontSize = 13.sp,
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            CoverArt(coverUri = draft.cover.ifBlank { track.coverUri }, size = 68.dp, cornerRadius = 12.dp, seed = draft.title)
            CloudySecondaryButton("更换封面", {
                runCatching { coverPicker.launch(arrayOf("image/*")) }.onFailure { message = "无法打开图片选择器" }
            }, Modifier.weight(1f), enabled = !saving)
        }
        @Composable
        fun field(label: String, value: String, change: (String) -> Unit) {
            Text(label, color = c.inkSecondary, fontSize = 13.sp)
            CloudyTextField(value, { if (!saving) { change(it); message = "" } }, label, Modifier.fillMaxWidth())
        }
        field("歌曲名称", draft.title) { draft = draft.copy(title = it) }
        field("歌手", draft.artist) { draft = draft.copy(artist = it) }
        field("专辑", draft.album) { draft = draft.copy(album = it) }
        field("年份", draft.year) { draft = draft.copy(year = it.trim()) }
        field("曲目编号", draft.number) { draft = draft.copy(number = it.trim()) }
        if (message.isNotEmpty()) Text(message, color = c.dangerInk, fontSize = 13.sp)
        if (saving) Text("正在保存，请稍候…", color = c.inkSecondary)
        if (requestDocument) CloudySecondaryButton("重新选择原文件授权", {
            runCatching { documentPicker.launch(arrayOf("audio/*")) }.onFailure { message = "无法打开文件选择器" }
        }, Modifier.fillMaxWidth(), enabled = !saving)
        if (writableFormat) CloudyPrimaryButton("写入原文件", { save(true) }, Modifier.fillMaxWidth(), enabled = !saving)
        CloudySecondaryButton("仅在 Cloudy 保存", { save(false) }, Modifier.fillMaxWidth(), enabled = !saving)
        CloudySecondaryButton("取消", onCancel, Modifier.fillMaxWidth(), enabled = !saving)
    }
}
