package com.markio520.cloudymusic.ui.screens

import android.os.SystemClock
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.automirrored.rounded.Logout
import com.markio520.cloudymusic.ui.icons.rounded.AddLink
import com.markio520.cloudymusic.ui.icons.rounded.CloudDone
import com.markio520.cloudymusic.ui.icons.rounded.Devices
import com.markio520.cloudymusic.ui.icons.rounded.Key
import com.markio520.cloudymusic.ui.icons.rounded.Restore
import com.markio520.cloudymusic.ui.icons.rounded.Sync
import com.markio520.cloudymusic.ui.icons.rounded.WarningAmber
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalViewConfiguration
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.material3.HorizontalDivider
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.IconTile
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import com.markio520.cloudymusic.ui.player.formatPlayerTime
import androidx.compose.ui.text.style.TextOverflow
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

@Composable
fun PrivateCloudScreen(
    ui: MainUiState,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    onOpenQrScanner: () -> Unit,
    onPair: (String) -> Unit,
    onLogin: (String, String, String) -> Unit,
    onResetPassword: suspend (String, String, String, String) -> String?,
    onSyncNow: () -> Unit,
    onRefreshProfile: () -> Unit,
    onUpdateNickname: suspend (String) -> String?,
    onSetInitialPassword: suspend (String, String, String) -> String?,
    onDismissFirstJoin: () -> Unit,
    onChangePassword: suspend (String, String) -> String?,
    onRenameDevice: suspend (String, String) -> String?,
    onRemoveDevice: (String) -> Unit,
    onGenerateDeviceInvite: () -> Unit,
    onDismissDeviceInvite: () -> Unit,
    onResolveApproval: (String, Boolean) -> Unit,
    onSubmitQuotaRequest: suspend (Int, String) -> String?,
    onCancelPendingLogin: () -> Unit,
    onLogout: suspend () -> String?,
    onDismissConflict: (Long) -> Unit,
    cloud: CloudActions,
) {
    val conflictCopies = cloud.conflicts
    val syncAction = if (cloud.confirmed) onSyncNow else cloud::sync
    val c = CloudyTheme.colors
    var resetPrefill by rememberSaveable { mutableStateOf("" to "") } // server + user typed in the login form

    var showResetDialog by rememberSaveable { mutableStateOf(false) }
    var showNicknameDialog by rememberSaveable { mutableStateOf(false) }
    var showPasswordDialog by rememberSaveable { mutableStateOf(false) }
    var showQuotaDialog by rememberSaveable { mutableStateOf(false) }
    var showLogoutConfirm by rememberSaveable { mutableStateOf(false) }
    var renameDeviceTarget by rememberSaveable { mutableStateOf<Pair<String, String>?>(null) }
    var discardCopy by remember(cloud, ui.accountProfile?.userId, conflictCopies) { mutableStateOf<ConflictCopyRecord?>(null) }
    discardCopy?.let { record ->
        CloudyDialog(
            title = "不再保留「${record.title}」？",
            subtitle = "这份副本会从本机删除，歌单不受影响。",
            onDismissRequest = { if (discardCopy === record) discardCopy = null },
            confirmLabel = "不再保留",
            onConfirm = {
                if (discardCopy === record) {
                    discardCopy = null
                    cloud.discardCopy(record)
                }
            },
        ) {}
    }

    LaunchedEffect(cloud) {
        showResetDialog = false
        resetPrefill = "" to ""
        showNicknameDialog = false
        showPasswordDialog = false
        showQuotaDialog = false
        showLogoutConfirm = false
        renameDeviceTarget = null
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .navigationBarsPadding()
                .imePadding(),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 0.dp, bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item(key = "head") {
                Column {
                    Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).offset(x = (-12).dp), verticalAlignment = Alignment.CenterVertically) {
                        PlainIconButton(icon = CloudyIcons.Back, contentDescription = "返回", onClick = onBack)
                    }
                    if (ui.cloudDevice != null) {
                        Text("私人云", style = MaterialTheme.typography.displaySmall, color = c.inkPrimary)
                    }
                }
            }

            if (ui.cloudDevice == null) {
                item(key = "pairing") {
                    CloudPairingSection(
                        isBusy = ui.isCloudBusy,
                        onOpenQrScanner = onOpenQrScanner,
                        onPair = onPair,
                        onLogin = onLogin,
                        onOpenReset = { base, user ->
                            resetPrefill = base to user
                            showResetDialog = true
                        },
                    )
                }
            } else {
                val profile = ui.accountProfile
                item {
                    ConnectedCloudIdentity(ui, cloud.confirmed, cloud.busy, cloud.status.lastSyncAtMs, syncAction, onRefreshProfile)
                }

                cloud.continuation?.let { info ->
                    item(key = "cloud_continuation") {
                        ContinuationPrompt(
                            info = info,
                            busy = cloud.busy || ui.isSyncing,
                            onContinue = cloud::continuePlayback,
                            onSearch = { cloud.findSong(it.song) },
                            onDismiss = cloud::dismissContinuation,
                        )
                    }
                }

                // C01 / C03 / C06: Sync Scope, Auto-Sync Policy & Personal Backup Entry
                item(key = "cloud_sync_scope_and_auto") {
                    CloudSyncScopeAndAutoSection(
                        scopePrefs = cloud.prefs,
                        autoSyncStatus = cloud.status,
                        syncing = ui.isSyncing,
                        onUpdateScope = cloud::update,
                        onSyncNow = syncAction,
                        onRestartSync = cloud::restartSync,
                        onOpenBackupRestore = cloud::openBackup,
                    )
                }

                if (cloud.prefs.syncHistory && cloud.history.isNotEmpty()) {
                    item(key = "cloud_history") {
                        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                            Text("云端最近播放", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                            cloud.history.take(10).forEach { song ->
                                Text(
                                    text = listOf(song.title, song.artist).filter { it.isNotBlank() }.joinToString(" · "),
                                    modifier = Modifier.fillMaxWidth().clickable { cloud.findSong(song) }.padding(vertical = 12.dp),
                                    color = c.inkPrimary,
                                )
                            }
                        }
                    }
                }

                if (cloud.blocked.isNotEmpty()) {
                    item(key = "blocked") { BlockedSyncCard(cloud.blocked) }
                }

                // C05: Sync Conflict Copies (recoverable without data loss)
                if (conflictCopies.isNotEmpty()) {
                    item(key = "conflict_copies_card") {
                        ConnectedCloudCopies(conflictCopies, cloud::restoreCopy, { discardCopy = it })
                    }
                }

                if (ui.syncConflicts.isNotEmpty()) {
                    items(ui.syncConflicts, key = { it.id }) { notice ->
                        ConnectedConflictNotice(
                            notice = notice,
                            dismissing = notice.id in ui.dismissingConflicts,
                            onDismissConflict = onDismissConflict,
                        )
                    }
                }

                val pendingApprovals = profile?.pendingApprovals.orEmpty()
                if (pendingApprovals.isNotEmpty()) {
                    item {
                        ConnectedCloudApprovals(ui, onResolveApproval)
                    }
                }

                item {
                    ConnectedCloudAccount(
                        ui, { showNicknameDialog = true }, { showPasswordDialog = true },
                        onGenerateDeviceInvite, { showQuotaDialog = true },
                    )
                }

                item {
                    ConnectedCloudDevices(
                        ui, { hash, name -> renameDeviceTarget = hash to name }, onRemoveDevice,
                        { showLogoutConfirm = true },
                    )
                }
            }
        }
    }

    // --- Unified Refined Dialogs ---

    ui.pendingLoginContext?.let { pending ->
        if (pending.approvalMeta != null) {
            CloudyDialog(
                title = "等待新设备授权确认",
                onDismissRequest = onCancelPendingLogin,
                confirmLabel = "取消等待",
                dismissLabel = null,
                onConfirm = onCancelPendingLogin,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth()) {
                    CircularProgressIndicator(color = c.accent, modifier = Modifier.size(34.dp))
                    Spacer(Modifier.height(14.dp))
                    Text(
                        if (pending.approvalMeta.approvalMode == "admin") {
                            "等待管理员审批"
                        } else {
                            "请在已授权的设备上点「允许」"
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
            }
        } else if (pending.limitMeta != null) {
            var reqLimit by rememberSaveable { mutableStateOf("${(pending.limitMeta.limit + 1).coerceAtLeast(3)}") }
            var reqReason by rememberSaveable { mutableStateOf("新增 Android 手机") }
            CloudForm(
                title = "已达设备数量上限",
                subtitle = "当前已授权 ${pending.limitMeta.current} / ${pending.limitMeta.limit} 台设备",
                onDismissRequest = onCancelPendingLogin,
                confirmLabel = "提交提额申请",
                validation = if ((reqLimit.toIntOrNull() ?: 0) !in (pending.limitMeta.limit + 1)..1000) "申请上限须大于当前上限且不超过 1000" else null,
                submit = { onSubmitQuotaRequest(reqLimit.toInt(), reqReason) },
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    CloudyTextField(value = reqLimit, onValueChange = { reqLimit = it.filter(Char::isDigit) }, placeholder = "申请上限（台）")
                    CloudyTextField(value = reqReason, onValueChange = { reqReason = it }, placeholder = "申请说明")
                }
            }
        }
    }

    ui.firstJoinPrompt?.let { first ->
        var user by rememberSaveable { mutableStateOf(first.username) }
        var pw by remember { mutableStateOf("") }
        var nick by rememberSaveable { mutableStateOf(first.nickname) }
        CloudForm(
            title = "欢迎加入私人云",
            onDismissRequest = onDismissFirstJoin,
            confirmLabel = "设置密码",
            dismissLabel = "暂时跳过",
            validation = passwordError(user, pw),
            submit = { onSetInitialPassword(user, pw, nick) },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = nick, onValueChange = { nick = it }, placeholder = "昵称（可选）")
                CloudyTextField(value = user, onValueChange = { user = it }, placeholder = "用户名")
                CloudyTextField(value = pw, onValueChange = { pw = it }, placeholder = "个人密码（≥8位）", visualTransformation = PasswordVisualTransformation(), keyboardOptions = passwordKeyboard())
            }
        }
    }

    ui.deviceInvite?.let { inv ->
        @Suppress("DEPRECATION")
        val clipboard = LocalContext.current.getSystemService(android.content.ClipboardManager::class.java)
        var copied by remember(inv) { mutableStateOf("") }
        CloudyDialog(
            title = "新设备配对码",
            subtitle = "5 分钟内有效",
            onDismissRequest = onDismissDeviceInvite,
            confirmLabel = "完成",
            dismissLabel = null,
            onConfirm = onDismissDeviceInvite,
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("6 位短期码：${inv.code}", style = MaterialTheme.typography.headlineMedium, color = c.accent)
                Text("配对链接：${inv.link}", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("配对码" to inv.code, "链接" to inv.link).forEach { (label, text) ->
                        if (text.isNotBlank()) CloudySecondaryButton(
                            label = if (copied == label) "已复制" else "复制$label",
                            onClick = {
                                val clip = android.content.ClipData.newPlainText(label, text)
                                clip.description.extras = android.os.PersistableBundle().apply {
                                    putBoolean("android.content.extra.IS_SENSITIVE", true)
                                }
                                clipboard?.setPrimaryClip(clip) ?: return@CloudySecondaryButton
                                copied = label
                            },
                        )
                    }
                }
            }
        }
    }

    if (showResetDialog) {
        var rBase by rememberSaveable { mutableStateOf(resetPrefill.first) }
        var rUser by rememberSaveable { mutableStateOf(resetPrefill.second) }
        var rCode by remember { mutableStateOf("") }
        var rNewPw by remember { mutableStateOf("") }
        CloudForm(
            title = "一次性重置码改密",
            onDismissRequest = { showResetDialog = false },
            confirmLabel = "确认重置",
            validation = when {
                rBase.isBlank() -> "请输入服务器地址"
                !rCode.trim().matches(Regex("(?i)(RST-)?[0-9]{6}")) -> "请输入管理员提供的重置码"
                else -> passwordError(rUser, rNewPw)
            },
            submit = { onResetPassword(rBase, rUser, rCode, rNewPw) },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = rBase, onValueChange = { rBase = it }, placeholder = "服务器地址")
                CloudyTextField(value = rUser, onValueChange = { rUser = it }, placeholder = "用户名")
                CloudyTextField(value = rCode, onValueChange = { rCode = it }, placeholder = "重置码（RST-XXXXXX）")
                CloudyTextField(value = rNewPw, onValueChange = { rNewPw = it }, placeholder = "新密码（≥8位）", visualTransformation = PasswordVisualTransformation(), keyboardOptions = passwordKeyboard())
            }
        }
    }

    if (showNicknameDialog) {
        var nick by rememberSaveable { mutableStateOf(ui.accountProfile?.nickname.orEmpty()) }
        CloudForm(
            title = "修改昵称",
            onDismissRequest = { showNicknameDialog = false },
            confirmLabel = "保存",
            validation = if (nick.isBlank()) "请输入昵称" else null,
            submit = { onUpdateNickname(nick) },
        ) {
            CloudyTextField(value = nick, onValueChange = { nick = it }, placeholder = "输入新昵称")
        }
    }

    if (showPasswordDialog) {
        val hasPw = ui.accountProfile?.hasPassword == true
        var curPw by remember { mutableStateOf("") }
        var user by rememberSaveable { mutableStateOf(ui.accountProfile?.username.orEmpty()) }
        var newPw by remember { mutableStateOf("") }
        CloudForm(
            title = if (hasPw) "修改个人密码" else "补设个人密码",
            onDismissRequest = { showPasswordDialog = false },
            confirmLabel = "保存",
            validation = when {
                hasPw && curPw.isBlank() -> "请输入当前密码"
                hasPw && curPw == newPw -> "新密码不能与当前密码相同"
                else -> passwordError(if (hasPw) null else user, newPw)
            },
            submit = { if (hasPw) onChangePassword(curPw, newPw) else onSetInitialPassword(user, newPw, ui.accountProfile?.nickname.orEmpty()) },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (hasPw) {
                    CloudyTextField(value = curPw, onValueChange = { curPw = it }, placeholder = "当前密码", visualTransformation = PasswordVisualTransformation(), keyboardOptions = passwordKeyboard(ImeAction.Next))
                } else {
                    CloudyTextField(value = user, onValueChange = { user = it }, placeholder = "用户名")
                }
                CloudyTextField(value = newPw, onValueChange = { newPw = it }, placeholder = "新密码（≥8位）", visualTransformation = PasswordVisualTransformation(), keyboardOptions = passwordKeyboard())
            }
        }
    }

    if (showQuotaDialog) {
        var targetLimit by rememberSaveable { mutableStateOf("${((ui.accountProfile?.deviceLimit ?: 2) + 1)}") }
        var reason by rememberSaveable { mutableStateOf("") }
        CloudForm(
            title = "申请增加设备上限",
            onDismissRequest = { showQuotaDialog = false },
            confirmLabel = "提交申请",
            validation = if ((targetLimit.toIntOrNull() ?: 0) !in ((ui.accountProfile?.deviceLimit ?: 2) + 1)..1000) "申请上限须大于当前上限且不超过 1000" else null,
            submit = { onSubmitQuotaRequest(targetLimit.toInt(), reason) },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = targetLimit, onValueChange = { targetLimit = it.filter(Char::isDigit) }, placeholder = "期望设备上限（台）")
                CloudyTextField(value = reason, onValueChange = { reason = it }, placeholder = "申请理由（可选）")
            }
        }
    }

    if (showLogoutConfirm) {
        CloudForm(
            title = "确认退出私人云",
            onDismissRequest = { showLogoutConfirm = false },
            confirmLabel = "确认退出",
            isDanger = true,
            validation = null,
            submit = { onLogout() },
        ) {
            Text(
                "本地音乐、收藏与歌单会保留。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }

    renameDeviceTarget?.let { (hash, oldName) ->
        var devName by rememberSaveable { mutableStateOf(oldName) }
        CloudForm(
            title = "重命名设备",
            onDismissRequest = { renameDeviceTarget = null },
            confirmLabel = "保存",
            validation = if (devName.isBlank() || devName.trim().length > 48) "请输入 1 到 48 个字符的设备名称" else null,
            submit = { onRenameDevice(hash, devName) },
        ) {
            CloudyTextField(value = devName, onValueChange = { devName = it }, placeholder = "设备名称")
        }
    }
}

/** A confirmation belongs to this exact offer, never to a later sync result. */
@Composable
internal fun ContinuationPrompt(
    info: RemoteContinuationInfo,
    busy: Boolean,
    onContinue: (RemoteContinuationInfo) -> Unit,
    onSearch: (RemoteContinuationInfo) -> Unit,
    onDismiss: (RemoteContinuationInfo) -> Unit,
) {
    val c = CloudyTheme.colors
    var confirm by remember(info) { mutableStateOf(false) }
    val title = info.song.title.ifBlank { "未知歌曲" }
    val position = formatPlayerTime(info.positionMs)
    Column(Modifier.fillMaxWidth().padding(horizontal = 4.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("跨设备续播 · $position", style = MaterialTheme.typography.labelLarge, color = c.inkSecondary)
        Text(
            listOf(title, info.song.artist).filter { it.isNotBlank() }.joinToString(" · "),
            style = MaterialTheme.typography.titleMedium, color = c.inkPrimary,
            maxLines = 2, overflow = TextOverflow.Ellipsis,
        )
        if (info.needsRematch) {
            Text("本机未找到这首歌，搜索不会改动当前队列。", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            CloudyPrimaryButton(
                label = if (info.needsRematch) "搜索歌曲" else "在本机续播",
                onClick = { if (info.needsRematch) onSearch(info) else confirm = true },
                modifier = Modifier.weight(1f), enabled = !busy,
            )
            CloudySecondaryButton("忽略", { onDismiss(info) }, enabled = !busy)
        }
    }
    if (confirm) {
        CloudyDialog(
            title = "替换队列并续播？",
            onDismissRequest = { confirm = false },
            confirmLabel = "确认续播",
            confirmEnabled = !busy,
            onConfirm = {
                if (confirm && !busy) {
                    confirm = false
                    onContinue(info)
                }
            },
        ) {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text(
                    "从 $position 继续播放《$title》。使用本机可播放的曲目替换当前队列，找不到当前歌曲时保留原队列。",
                    style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary,
                )
            }
        }
    }
}

/** Password keyboard: no suggestions, no learning. */
internal fun passwordKeyboard(imeAction: ImeAction = ImeAction.Done) =
    KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Password, imeAction = imeAction)

private fun loginKeyboard(keyboardType: KeyboardType, imeAction: ImeAction = ImeAction.Next) =
    KeyboardOptions(autoCorrectEnabled = false, keyboardType = keyboardType, imeAction = imeAction)

internal fun passwordError(user: String?, password: String): String? = when {
    user != null && user.isBlank() -> "请输入用户名"
    password.isBlank() || password.length < 8 -> "请输入至少 8 位密码"
    else -> null
}

@Composable
private fun CloudForm(
    title: String,
    subtitle: String? = null,
    onDismissRequest: () -> Unit,
    confirmLabel: String,
    dismissLabel: String = "取消",
    isDanger: Boolean = false,
    validation: String?,
    submit: suspend () -> String?,
    content: @Composable () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var sending by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    CloudyDialog(
        title = title,
        subtitle = subtitle,
        onDismissRequest = onDismissRequest,
        canDismiss = { !sending },
        confirmLabel = if (sending) "提交中…" else confirmLabel,
        confirmEnabled = !sending,
        dismissLabel = if (sending) null else dismissLabel,
        isDanger = isDanger,
        onConfirm = {
            if (!sending) {
                error = validation
                if (validation == null) {
                    sending = true
                    scope.launch {
                        try {
                            error = submit()
                            if (error == null) onDismissRequest()
                        } catch (e: CancellationException) {
                            throw e
                        } catch (_: Exception) {
                            error = "提交失败，请检查网络后重试"
                        } finally {
                            sending = false
                        }
                    }
                }
            }
        },
    ) {
        Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
            content()
            error?.let { Text(it, color = CloudyTheme.colors.danger, modifier = Modifier.padding(top = 8.dp)) }
        }
    }
}

/** The pairing link or 6-digit code in copied text, which may be a whole message. Empty without one. */
/** A LAN server's address carries its certificate fingerprint, which means nothing to a reader. */
internal fun displayBase(base: String): String = base.substringBefore("/pin/")

internal fun pairingInvite(text: String): String =
    Regex("https?://[^\\s#]+#[0-9A-Za-z-]+").find(text)?.value
        ?: Regex("(?<![0-9])[0-9]{6}(?![0-9])").find(text)?.value.orEmpty()

/**
 * 6-digit pairing code drawn as six 52dp boxes (mock 24). A pasted invite link (contains "://")
 * switches the field to a plain one-line input so links keep working.
 */
@Composable
private fun PairCodeField(value: String, imeAction: ImeAction, onDone: () -> Unit, onValueChange: (String) -> Unit) {
    val c = CloudyTheme.colors
    val digitsOnly = value.all { it.isDigit() } && value.length <= 6
    if (!digitsOnly) {
        CloudyTextField(value = value, onValueChange = onValueChange, placeholder = "粘贴邀请链接或 6 位码", leadingIcon = CloudyIcons.Link,
            keyboardOptions = loginKeyboard(KeyboardType.Uri, imeAction), keyboardActions = KeyboardActions(onDone = { onDone() }))
        return
    }
    var focused by remember { mutableStateOf(false) }
    androidx.compose.foundation.text.BasicTextField(
        value = value,
        onValueChange = { input -> onValueChange(if (input.contains("://")) input.trim() else input.filter { it.isDigit() }.take(6)) },
        singleLine = true,
        keyboardOptions = loginKeyboard(KeyboardType.Number, imeAction),
        modifier = Modifier.fillMaxWidth().onFocusChanged { focused = it.isFocused }
            .semantics { contentDescription = "6 位配对码" },
        decorationBox = { input ->
            Box(Modifier.fillMaxWidth()) {
                // Keep the real editor mounted for focus, IME and accessibility. The cells draw its value.
                Box(Modifier.matchParentSize().alpha(0f)) { input() }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    repeat(6) { i ->
                        val active = focused && i == value.length.coerceAtMost(5)
                        val shape = RoundedCornerShape(CloudyCorners.Card)
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = 52.dp)
                                .clip(shape)
                                .background(c.surface)
                                .border(if (active) 1.5.dp else 0.5.dp, if (active) c.accent else c.hairline, shape),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = value.getOrNull(i)?.toString().orEmpty(),
                                fontSize = CloudyType.PageTitle,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                            )
                        }
                    }
                }
            }
        },
    )
}

/** Not-connected state of 私人云 (mock 24): hero, 扫码配对 and manual pairing by code or account. */
@Composable
internal fun CloudPairingSection(
    isBusy: Boolean,
    onOpenQrScanner: () -> Unit,
    onPair: (String) -> Unit,
    onLogin: (String, String, String) -> Unit,
    onOpenReset: (server: String, user: String) -> Unit,
) {
    val c = CloudyTheme.colors
    val keyboard = androidx.compose.ui.platform.LocalSoftwareKeyboardController.current
    var loginTab by rememberSaveable { mutableIntStateOf(0) }
    var inviteInput by remember { mutableStateOf("") }
    var baseUrlInput by rememberSaveable { mutableStateOf("") }
    var usernameInput by rememberSaveable { mutableStateOf("") }
    var passwordInput by remember { mutableStateOf("") }
    Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, top = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(
                modifier = Modifier.size(72.dp).clip(CircleShape).background(c.accentSoft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Cloud, contentDescription = null, tint = c.accent, modifier = Modifier.size(32.dp))
            }
            Spacer(Modifier.height(16.dp))
            Text("连接私人云", style = MaterialTheme.typography.headlineMedium, color = c.inkPrimary)
            Spacer(Modifier.height(6.dp))
            Text(
                text = "在手机和电脑间同步收藏、歌单和排序。\n不连接也能完整离线使用。",
                fontSize = CloudyType.Value,
                lineHeight = 21.sp,
                color = c.inkSecondary,
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(22.dp))
            CloudyPrimaryButton(label = "扫码配对", icon = CloudyIcons.Scan, enabled = !isBusy, onClick = onOpenQrScanner,
                modifier = Modifier.heightIn(min = 48.dp))
            Row(
                modifier = Modifier.fillMaxWidth().padding(top = 24.dp, bottom = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                HorizontalDivider(Modifier.weight(1f), thickness = 1.dp, color = c.hairline)
                Text("或手动配对", style = MaterialTheme.typography.bodyMedium, color = c.inkMuted)
                HorizontalDivider(Modifier.weight(1f), thickness = 1.dp, color = c.hairline)
            }
        }
        DesktopSegmentedControl(
            items = listOf(0 to "配对码", 1 to "账号登录"),
            selected = loginTab,
            onSelect = {
                if (!isBusy && loginTab != it) {
                    keyboard?.hide()
                    loginTab = it
                }
            },
            fill = true,
        )

        val serverUrl = baseUrlInput.trim().let { url ->
            if (url.isEmpty() || url.contains("://")) url else "https://$url"
        }
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            if (loginTab == 0) {
                var nothingToPaste by remember { mutableStateOf(false) }
                val shortCode = inviteInput.trim().matches(Regex("[0-9]{6}"))
                val isLink = inviteInput.contains("://")
                val canPair = !isBusy && (isLink || (shortCode && serverUrl.isNotBlank()))
                val pair = {
                    keyboard?.hide()
                    onPair(if (shortCode) "$serverUrl#${inviteInput.trim()}" else inviteInput.trim())
                }
                val submitPair = { if (canPair) pair() }
                PairCodeField(value = inviteInput, imeAction = if (isLink) ImeAction.Done else ImeAction.Next, onDone = submitPair) {
                    nothingToPaste = false
                    inviteInput = it
                }
                val clipboard = LocalContext.current.getSystemService(android.content.ClipboardManager::class.java)
                Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                    Text(
                        text = if (nothingToPaste) "剪贴板里没有配对码或链接" else "",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.dangerInk,
                        modifier = Modifier.weight(1f),
                    )
                    CloudySecondaryButton(label = "粘贴", modifier = Modifier.heightIn(min = 48.dp), enabled = !isBusy, onClick = {
                        val copied = clipboard?.primaryClip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.text
                        val invite = pairingInvite(copied?.toString().orEmpty())
                        nothingToPaste = invite.isEmpty()
                        if (invite.isNotEmpty()) inviteInput = invite
                    })
                }
                if (!isLink) {
                    CloudyTextField(
                        value = baseUrlInput,
                        onValueChange = { baseUrlInput = it },
                        placeholder = "服务器地址",
                        leadingIcon = CloudyIcons.Globe,
                        keyboardOptions = loginKeyboard(KeyboardType.Uri, ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitPair() }),
                    )
                }
                CloudyPrimaryButton(
                    label = if (isBusy) "连接中…" else "确认配对",
                    enabled = canPair,
                    onClick = pair,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                )
            } else {
                val canLogin = !isBusy && serverUrl.isNotBlank() && passwordError(usernameInput, passwordInput) == null
                val login = {
                    keyboard?.hide()
                    onLogin(serverUrl, usernameInput, passwordInput)
                }
                CloudyTextField(
                    value = baseUrlInput,
                    onValueChange = { baseUrlInput = it },
                    placeholder = "服务器地址",
                    leadingIcon = CloudyIcons.Globe,
                    keyboardOptions = loginKeyboard(KeyboardType.Uri),
                )
                CloudyTextField(
                    value = usernameInput,
                    onValueChange = { usernameInput = it },
                    placeholder = "用户名",
                    leadingIcon = CloudyIcons.Mine,
                    keyboardOptions = loginKeyboard(KeyboardType.Text),
                )
                CloudyTextField(
                    value = passwordInput,
                    onValueChange = { passwordInput = it },
                    placeholder = "个人密码（至少 8 位）",
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = passwordKeyboard(),
                    keyboardActions = KeyboardActions(onDone = { if (canLogin) login() }),
                )
                if (passwordInput.isNotEmpty() && passwordError(null, passwordInput) != null) {
                    Text("请输入至少 8 位密码", style = MaterialTheme.typography.bodyMedium, color = c.dangerInk)
                }
                CloudyPrimaryButton(
                    label = if (isBusy) "登录中…" else "登录并授权此设备",
                    enabled = canLogin,
                    onClick = login,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                )
                Text(
                    text = "忘记密码…",
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = c.accentInk,
                    modifier = Modifier
                        .align(Alignment.CenterHorizontally)
                        .clip(RoundedCornerShape(8.dp))
                        .clickable(enabled = !isBusy) { onOpenReset(serverUrl, usernameInput) }
                        .padding(vertical = 16.dp, horizontal = 10.dp),
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(CloudyIcons.Shield, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(6.dp))
                Text("凭据加密保存在本机", style = MaterialTheme.typography.bodyMedium, color = c.inkMuted)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ConnectedCloudIdentity(
    ui: MainUiState,
    confirmed: Boolean,
    busy: Boolean,
    statusLastSync: Long,
    syncAction: () -> Unit,
    onRefreshProfile: () -> Unit,
) {
    val c = CloudyTheme.colors
    val profile = ui.accountProfile
    val device = ui.cloudDevice ?: return
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                modifier = Modifier
                    .size(46.dp)
                    .clip(CircleShape)
                    .background(c.emerald.copy(alpha = 0.16f)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.CloudDone, contentDescription = null, tint = c.emerald, modifier = Modifier.size(24.dp))
            }
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        text = profile?.nickname?.ifBlank { profile.username }?.ifBlank { "已配对设备" } ?: "已连接私人云",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                    if (profile?.admin == true) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.accentSoft)
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        ) {
                            Text("管理员", style = MaterialTheme.typography.labelSmall, color = c.accentInk)
                        }
                    }
                }
                Text(displayBase(device.base), style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            }
        }
        Spacer(Modifier.height(10.dp))
        val lastSync = maxOf(statusLastSync, ui.lastSyncAt)
        val syncLabel = if (!confirmed) "尚未同步" else if (lastSync > 0L) {
            "上次同步：${SimpleDateFormat("MM-dd HH:mm", Locale.getDefault()).format(Date(lastSync))}"
        } else "尚未同步"
        Text(syncLabel, style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
        Spacer(Modifier.height(12.dp))
        SyncActionRow(equalButtons = true, leading = { button ->
            CloudyPrimaryButton(
                label = if (ui.isSyncing || busy) "处理中…" else if (confirmed) "立即双向同步" else "预览合并",
                icon = Icons.Rounded.Sync,
                enabled = !ui.isSyncing && !busy,
                onClick = syncAction,
                modifier = button,
            )
        }, action = { button ->
            CloudySecondaryButton(label = "刷新状态", onClick = onRefreshProfile, modifier = button)
        })
    }
}

@Composable
internal fun ConnectedCloudCopies(
    conflictCopies: List<ConflictCopyRecord>,
    onRestore: (ConflictCopyRecord) -> Unit,
    onDiscard: (ConflictCopyRecord) -> Unit,
) {
    val c = CloudyTheme.colors
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.WarningAmber, contentDescription = null, tint = c.warn, modifier = Modifier.size(19.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                text = "同步冲突副本 (${conflictCopies.size})",
                style = MaterialTheme.typography.titleMedium,
                color = c.inkPrimary,
            )
        }
        Spacer(Modifier.height(10.dp))
        conflictCopies.forEach { record ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 4.dp)
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .background(c.surfaceElevated)
                    .padding(12.dp),
            ) {
                Text(
                    text = record.title.ifBlank { "冲突副本" },
                    style = MaterialTheme.typography.titleMedium,
                    color = c.inkPrimary,
                )
                if (record.summary.isNotBlank()) {
                    Text(
                        text = record.summary,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }
                if (record.createdAtMs > 0L) {
                    Text(
                        text = SimpleDateFormat("MM-dd HH:mm", Locale.getDefault()).format(Date(record.createdAtMs)),
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }
                Spacer(Modifier.height(8.dp))
                SyncActionRow(equalButtons = true, leading = { button ->
                    CloudySecondaryButton(
                        label = if (record.resolved) "再次恢复" else "恢复为新歌单",
                        icon = Icons.Rounded.Restore,
                        onClick = { onRestore(record) },
                        modifier = button,
                    )
                }, action = { button ->
                    CloudySecondaryButton(label = "不再保留", onClick = { onDiscard(record) }, modifier = button)
                })
            }
        }
    }
}

@Composable
internal fun ConnectedCloudApprovals(
    ui: MainUiState,
    onResolveApproval: (String, Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    val pendingApprovals = ui.accountProfile?.pendingApprovals.orEmpty()
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
        Text("待确认的新设备登录 (${pendingApprovals.size})", style = MaterialTheme.typography.titleMedium, color = c.warn)
        Spacer(Modifier.height(10.dp))
        pendingApprovals.forEach { req ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .background(c.surfaceElevated)
                    .padding(12.dp),
            ) {
                Text(
                    "${req.deviceName.ifBlank { "新设备" }} · ${req.platform.ifBlank { "未知平台" }}",
                    style = MaterialTheme.typography.titleMedium,
                    color = c.inkPrimary,
                )
                Spacer(Modifier.height(10.dp))
                val resolving = req.id in ui.resolvingApprovals
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    CloudyPrimaryButton(
                        label = "允许",
                        enabled = !resolving,
                        onClick = { onResolveApproval(req.id, true) },
                        modifier = Modifier.weight(1f).heightIn(min = 48.dp),
                    )
                    CloudySecondaryButton(
                        label = "拒绝",
                        enabled = !resolving,
                        isDanger = true,
                        onClick = { onResolveApproval(req.id, false) },
                        modifier = Modifier.weight(1f).heightIn(min = 48.dp),
                    )
                }
                if (resolving) Text("处理中…", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
internal fun ConnectedCloudAccount(
    ui: MainUiState,
    onNickname: () -> Unit,
    onPassword: () -> Unit,
    onGenerateDeviceInvite: () -> Unit,
    onQuota: () -> Unit,
) {
    val c = CloudyTheme.colors
    val profile = ui.accountProfile
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
        Text("我的账号", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
        Spacer(Modifier.height(8.dp))
        if (profile != null) {
            val quotaText = if (profile.deviceLimit > 0) {
                "${profile.deviceCount} / ${profile.deviceLimit} 台已授权（当前在线 ${profile.onlineCount} 台）"
            } else {
                "${profile.deviceCount} 台已授权（不限额度）"
            }
            Text("设备额度：$quotaText", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            if (profile.deviceLimit > 0 && profile.deviceCount > profile.deviceLimit) {
                Spacer(Modifier.height(4.dp))
                Text(
                    "已超出设备上限",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.warn,
                )
            }
        }
        Spacer(Modifier.height(12.dp))
        SyncActionRow(equalButtons = true, leading = { button ->
            CloudySecondaryButton(label = "修改昵称", onClick = onNickname, modifier = button)
        }, action = { button ->
            CloudySecondaryButton(
                label = if (profile?.hasPassword == true) "修改密码" else "补设密码",
                icon = Icons.Rounded.Key,
                onClick = onPassword,
                modifier = button,
            )
        })
        Spacer(Modifier.height(8.dp))
        SyncActionRow(equalButtons = true, leading = { button ->
            CloudySecondaryButton(
                label = "添加新设备",
                icon = Icons.Rounded.AddLink,
                onClick = onGenerateDeviceInvite,
                modifier = button,
            )
        }, action = { button ->
            CloudySecondaryButton(label = "申请提额", onClick = onQuota, modifier = button)
        })
    }
}

/** A confirmation belongs to a single press and a single authorization, not just a device hash. */
private class DeviceRemoval(val device: AuthorizedDevice) {
    fun matches(current: AuthorizedDevice) =
        current.hash == device.hash && current.createdAt == device.createdAt && current.name == device.name
}

@Composable
internal fun ConnectedCloudDevices(
    ui: MainUiState,
    onRename: (String, String) -> Unit,
    onRemoveDevice: (String) -> Unit,
    onLogoutRequest: () -> Unit,
) {
    val c = CloudyTheme.colors
    val profile = ui.accountProfile
    val removalState = remember(ui.cloudDevice, ui.cloudVersion, profile?.userId, profile?.currentDeviceHash) {
        mutableStateOf<DeviceRemoval?>(null)
    }
    var removal by removalState
    DisposableEffect(removalState) {
        onDispose { removalState.value = null }
    }
    // An authorization can change in the same frame as the first tap, before a confirmation
    // button has even entered composition. Invalidate the request at the card, not the button.
    val pending = removal
    if (pending != null && (profile?.allowSelfRemove == false ||
        pending.device.hash in ui.removingDevices || ui.myDevices.none { !it.current && pending.matches(it) })
    ) {
        SideEffect { if (removal === pending) removal = null }
    }
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.Devices, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(8.dp))
            Text("我的设备 (${ui.myDevices.size})", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
        }
        Spacer(Modifier.height(10.dp))
        if (ui.myDevices.isEmpty()) {
            Text("暂无设备", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        } else {
            ui.myDevices.forEach { dev ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 5.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(c.surfaceElevated)
                        .padding(12.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = dev.name.ifBlank { "未命名设备" },
                            style = MaterialTheme.typography.titleMedium.copy(lineBreak = LineBreak.Heading),
                            color = c.inkPrimary,
                            modifier = Modifier.weight(1f),
                        )
                        if (dev.current) {
                            Text("本机", style = MaterialTheme.typography.labelSmall, color = c.accentInk)
                        }
                    }
                    Spacer(Modifier.height(4.dp))
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Box(
                            modifier = Modifier.size(8.dp).clip(CircleShape)
                                .background(if (dev.online) c.emerald else c.inkMuted),
                        )
                        Text(
                            text = "${dev.platform.ifBlank { "通用设备" }} · ${if (dev.online) "在线" else "离线"}",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkSecondary,
                        )
                    }
                    Spacer(Modifier.height(8.dp))
                    val removing = dev.hash in ui.removingDevices
                    val canRemove = !dev.current && profile?.allowSelfRemove != false
                    val request = removal?.takeIf { !removing && canRemove && it.matches(dev) }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CloudySecondaryButton(
                            label = "改名",
                            enabled = !removing,
                            onClick = {
                                removal = null
                                onRename(dev.hash, dev.name)
                            },
                            modifier = Modifier.heightIn(min = 48.dp),
                        )
                        if (canRemove) {
                            // A repeated tap hits Cancel. The destructive action has its own row.
                            CloudySecondaryButton(
                                label = if (request == null) "移除授权" else "取消",
                                enabled = !removing,
                                isDanger = request == null,
                                onClick = {
                                    if (request == null) removal = DeviceRemoval(dev)
                                    else if (removal === request) removal = null
                                },
                                modifier = Modifier.weight(1f).heightIn(min = 48.dp),
                            )
                        }
                    }
                    if (removing) Text("处理中…", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                    if (request != null) {
                        Spacer(Modifier.height(8.dp))
                        CloudyPrimaryButton(
                            label = "确认移除",
                            isDanger = true,
                            onClick = {
                                if (removal === request) {
                                    removal = null
                                    onRemoveDevice(dev.hash)
                                }
                            },
                            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                        )
                    }
                }
            }
        }
        Spacer(Modifier.height(12.dp))
        CloudySecondaryButton(
            label = "退出私人云",
            icon = Icons.AutoMirrored.Rounded.Logout,
            isDanger = true,
            onClick = {
                removal = null
                onLogoutRequest()
            },
            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
        )
    }
}

@Composable
internal fun ConnectedConflictNotice(
    notice: SyncConflictNotice,
    dismissing: Boolean = false,
    onDismissConflict: (Long) -> Unit,
) {
    val c = CloudyTheme.colors
    val doubleTapTimeout = LocalViewConfiguration.current.doubleTapTimeoutMillis
    // Block a second tap before the parent publishes its in-flight state. A failed request
    // returning to idle resets this interval immediately, independently of every other id.
    var nextTapAt by remember(notice.id, dismissing) { mutableLongStateOf(0L) }
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.WarningAmber, contentDescription = null, tint = c.warn, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                notice.summary, style = MaterialTheme.typography.titleMedium.copy(lineBreak = LineBreak.Heading),
                color = c.inkPrimary, modifier = Modifier.weight(1f),
            )
            Box(
                modifier = Modifier
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp)
                    .clip(CircleShape)
                    .semantics { if (dismissing) stateDescription = "处理中" }
                    .clickable(enabled = !dismissing, role = Role.Button, onClickLabel = "关闭「${notice.summary}」通知") {
                        val now = SystemClock.uptimeMillis()
                        if (now >= nextTapAt) {
                            nextTapAt = now + doubleTapTimeout
                            onDismissConflict(notice.id)
                        }
                    }
                    .padding(horizontal = 8.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = "知道了",
                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                    color = if (dismissing) c.inkSecondary else c.accentInk,
                )
            }
        }
        Spacer(Modifier.height(4.dp))
        Text(notice.detail, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
    }
}
