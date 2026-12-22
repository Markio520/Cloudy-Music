package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.Logout
import androidx.compose.material.icons.rounded.AddLink
import androidx.compose.material.icons.rounded.CloudDone
import androidx.compose.material.icons.rounded.CloudOff
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material.icons.rounded.Key
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material.icons.rounded.WarningAmber
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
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

@Composable
fun PrivateCloudScreen(
    ui: MainUiState,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
    onOpenQrScanner: () -> Unit,
    onPair: (String) -> Unit,
    onLogin: (String, String, String) -> Unit,
    onResetPassword: (String, String, String, String) -> Unit,
    onSyncNow: () -> Unit,
    onRefreshProfile: () -> Unit,
    onUpdateNickname: (String) -> Unit,
    onSetInitialPassword: (String, String, String) -> Unit,
    onDismissFirstJoin: () -> Unit,
    onChangePassword: (String, String) -> Unit,
    onRenameDevice: (String, String) -> Unit,
    onRemoveDevice: (String) -> Unit,
    onGenerateDeviceInvite: () -> Unit,
    onDismissDeviceInvite: () -> Unit,
    onResolveApproval: (String, Boolean) -> Unit,
    onSubmitQuotaRequest: (Int, String) -> Unit,
    onCancelPendingLogin: () -> Unit,
    onLogout: () -> Unit,
    onDismissConflict: (Long) -> Unit,
) {
    val c = CloudyTheme.colors
    var loginTab by remember { mutableIntStateOf(0) } // 0: 扫码/6位码 1: 账号密码
    var inviteInput by remember { mutableStateOf("") }
    var baseUrlInput by remember { mutableStateOf("https://") }
    var usernameInput by remember { mutableStateOf("") }
    var passwordInput by remember { mutableStateOf("") }

    var showResetDialog by remember { mutableStateOf(false) }
    var showNicknameDialog by remember { mutableStateOf(false) }
    var showPasswordDialog by remember { mutableStateOf(false) }
    var showQuotaDialog by remember { mutableStateOf(false) }
    var showLogoutConfirm by remember { mutableStateOf(false) }
    var confirmRemoveHash by remember { mutableStateOf<String?>(null) }
    var renameDeviceTarget by remember { mutableStateOf<Pair<String, String>?>(null) }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 10.dp, bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column {
                        Text("私人云", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = c.inkPrimary)
                        Text(
                            text = if (ui.cloudDevice != null) "已接入个人私人云 · 与 Windows 端双向同步" else "完全可选 · 离线本地播放不受影响",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            }

            if (ui.cloudDevice == null) {
                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                modifier = Modifier
                                    .size(44.dp)
                                    .clip(CircleShape)
                                    .background(c.accentSoft),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Rounded.CloudOff, contentDescription = null, tint = c.accent, modifier = Modifier.size(22.dp))
                            }
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text("本地离线模式", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                                Text("凭据由 Android Keystore 硬件加密保护", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                            }
                        }
                        Spacer(Modifier.height(14.dp))
                        CloudyPrimaryButton(
                            label = "扫描私人云配对二维码",
                            icon = Icons.Rounded.QrCodeScanner,
                            onClick = onOpenQrScanner,
                            modifier = Modifier.fillMaxWidth().height(44.dp),
                        )
                    }
                }

                item {
                    DesktopSegmentedControl(
                        items = listOf(0 to "配对链接 / 6 位码", 1 to "账号密码登录"),
                        selected = loginTab,
                        onSelect = { loginTab = it },
                    )
                }

                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        if (loginTab == 0) {
                            Text("粘贴邀请链接或 6 位短期码", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                            Spacer(Modifier.height(4.dp))
                            Text(
                                "支持完整配对链接（https://...#token）或服务器地址加 6 位短期码（https://...#123456）。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                            Spacer(Modifier.height(12.dp))
                            CloudyTextField(
                                value = inviteInput,
                                onValueChange = { inviteInput = it },
                                placeholder = "粘贴邀请链接或 6 位码",
                            )
                            Spacer(Modifier.height(12.dp))
                            CloudyPrimaryButton(
                                label = if (ui.isCloudBusy) "连接中..." else "确认配对",
                                enabled = !ui.isCloudBusy && inviteInput.isNotBlank(),
                                onClick = { onPair(inviteInput) },
                                modifier = Modifier.fillMaxWidth().height(42.dp),
                            )
                        } else {
                            Text("家庭账号密码登录", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                            Spacer(Modifier.height(10.dp))
                            CloudyTextField(
                                value = baseUrlInput,
                                onValueChange = { baseUrlInput = it },
                                placeholder = "私人云地址（https://...）",
                            )
                            Spacer(Modifier.height(8.dp))
                            CloudyTextField(
                                value = usernameInput,
                                onValueChange = { usernameInput = it },
                                placeholder = "用户名",
                            )
                            Spacer(Modifier.height(8.dp))
                            CloudyTextField(
                                value = passwordInput,
                                onValueChange = { passwordInput = it },
                                placeholder = "个人密码（至少 8 位）",
                                visualTransformation = PasswordVisualTransformation(),
                            )
                            Spacer(Modifier.height(12.dp))
                            CloudyPrimaryButton(
                                label = if (ui.isCloudBusy) "登录中..." else "登录并授权此设备",
                                enabled = !ui.isCloudBusy,
                                onClick = { onLogin(baseUrlInput, usernameInput, passwordInput) },
                                modifier = Modifier.fillMaxWidth().height(42.dp),
                            )
                            Spacer(Modifier.height(10.dp))
                            Text(
                                text = "使用管理员一次性重置码重置密码 →",
                                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                color = c.accent,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable { showResetDialog = true }
                                    .padding(vertical = 4.dp),
                            )
                        }
                    }
                }
            } else {
                val profile = ui.accountProfile
                item {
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
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        text = profile?.nickname?.ifBlank { profile.username }?.ifBlank { "已配对设备" } ?: "已连接私人云",
                                        style = MaterialTheme.typography.titleLarge,
                                        color = c.inkPrimary,
                                    )
                                    if (profile?.admin == true) {
                                        Spacer(Modifier.width(8.dp))
                                        Box(
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(c.accentSoft)
                                                .padding(horizontal = 8.dp, vertical = 2.dp),
                                        ) {
                                            Text("管理员", style = MaterialTheme.typography.labelSmall, color = c.accent)
                                        }
                                    }
                                }
                                Text(ui.cloudDevice.base, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                            }
                        }
                        Spacer(Modifier.height(10.dp))
                        val syncLabel = if (ui.lastSyncAt > 0L) {
                            "上次同步：${SimpleDateFormat("MM-dd HH:mm", Locale.getDefault()).format(Date(ui.lastSyncAt))}"
                        } else "尚未同步"
                        Text(syncLabel, style = MaterialTheme.typography.labelMedium, color = c.inkMuted)
                        Spacer(Modifier.height(12.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            CloudyPrimaryButton(
                                label = if (ui.isSyncing) "同步中..." else "立即双向同步",
                                icon = Icons.Rounded.Sync,
                                enabled = !ui.isSyncing,
                                onClick = onSyncNow,
                                modifier = Modifier.weight(1f),
                            )
                            CloudySecondaryButton(
                                label = "刷新状态",
                                onClick = onRefreshProfile,
                            )
                        }
                    }
                }

                if (ui.syncConflicts.isNotEmpty()) {
                    items(ui.syncConflicts, key = { it.id }) { notice ->
                        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(Icons.Rounded.WarningAmber, contentDescription = null, tint = c.warn, modifier = Modifier.size(20.dp))
                                Spacer(Modifier.width(8.dp))
                                Text(notice.summary, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, modifier = Modifier.weight(1f))
                                Text(
                                    text = "知道了",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                    color = c.accent,
                                    modifier = Modifier.clickable { onDismissConflict(notice.id) }.padding(4.dp),
                                )
                            }
                            Spacer(Modifier.height(4.dp))
                            Text(notice.detail, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                        }
                    }
                }

                val pendingApprovals = profile?.pendingApprovals.orEmpty()
                if (pendingApprovals.isNotEmpty()) {
                    item {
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
                                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                        CloudyPrimaryButton(
                                            label = "允许",
                                            onClick = { onResolveApproval(req.id, true) },
                                            modifier = Modifier.weight(1f),
                                        )
                                        CloudySecondaryButton(
                                            label = "拒绝",
                                            isDanger = true,
                                            onClick = { onResolveApproval(req.id, false) },
                                            modifier = Modifier.weight(1f),
                                        )
                                    }
                                }
                                Spacer(Modifier.height(8.dp))
                            }
                        }
                    }
                }

                item {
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
                                    "已超出当前上限（降额保护中），不影响现有设备使用，新增设备需先移除旧设备或申请提额。",
                                    style = MaterialTheme.typography.labelMedium,
                                    color = c.warn,
                                )
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            CloudySecondaryButton(label = "修改昵称", onClick = { showNicknameDialog = true }, modifier = Modifier.weight(1f))
                            CloudySecondaryButton(
                                label = if (profile?.hasPassword == true) "修改密码" else "补设密码",
                                icon = Icons.Rounded.Key,
                                onClick = { showPasswordDialog = true },
                                modifier = Modifier.weight(1f),
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            CloudySecondaryButton(
                                label = "添加新设备",
                                icon = Icons.Rounded.AddLink,
                                onClick = onGenerateDeviceInvite,
                                modifier = Modifier.weight(1f),
                            )
                            CloudySecondaryButton(label = "申请提额", onClick = { showQuotaDialog = true }, modifier = Modifier.weight(1f))
                        }
                    }
                }

                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(Icons.Rounded.Devices, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
                            Spacer(Modifier.width(8.dp))
                            Text("我的设备 (${ui.myDevices.size})", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
                        }
                        Spacer(Modifier.height(10.dp))
                        if (ui.myDevices.isEmpty()) {
                            Text("暂无已授权设备信息，轻触上方「刷新状态」获取。", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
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
                                        Box(
                                            modifier = Modifier
                                                .size(8.dp)
                                                .clip(CircleShape)
                                                .background(if (dev.online) c.emerald else c.inkMuted),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                        Text(
                                            text = dev.name.ifBlank { "未命名设备" },
                                            style = MaterialTheme.typography.titleMedium,
                                            color = c.inkPrimary,
                                            modifier = Modifier.weight(1f),
                                        )
                                        if (dev.current) {
                                            Text("本机", style = MaterialTheme.typography.labelSmall, color = c.accent)
                                        }
                                    }
                                    Spacer(Modifier.height(4.dp))
                                    Text(
                                        text = "${dev.platform.ifBlank { "通用设备" }} · ${if (dev.online) "在线" else "离线"}",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = c.inkSecondary,
                                    )
                                    Spacer(Modifier.height(8.dp))
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        CloudySecondaryButton(
                                            label = "改名",
                                            onClick = { renameDeviceTarget = dev.hash to dev.name },
                                        )
                                        if (!dev.current && (profile?.allowSelfRemove != false)) {
                                            if (confirmRemoveHash == dev.hash) {
                                                CloudyPrimaryButton(
                                                    label = "确认移除",
                                                    isDanger = true,
                                                    onClick = {
                                                        confirmRemoveHash = null
                                                        onRemoveDevice(dev.hash)
                                                    },
                                                )
                                                CloudySecondaryButton(label = "取消", onClick = { confirmRemoveHash = null })
                                            } else {
                                                CloudySecondaryButton(
                                                    label = "移除授权",
                                                    isDanger = true,
                                                    onClick = { confirmRemoveHash = dev.hash },
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        CloudySecondaryButton(
                            label = "退出私人云并释放本机名额",
                            icon = Icons.AutoMirrored.Rounded.Logout,
                            isDanger = true,
                            onClick = { showLogoutConfirm = true },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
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
                            "已提交设备授权申请，请等待家庭管理员审批。批准后将自动完成登录。"
                        } else {
                            "已发送登录请求，请在已授权的电脑或手机上点击「允许」。"
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
            }
        } else if (pending.limitMeta != null) {
            var reqLimit by remember { mutableStateOf("${(pending.limitMeta.limit + 1).coerceAtLeast(3)}") }
            var reqReason by remember { mutableStateOf("新增 Android 手机") }
            CloudyDialog(
                title = "已达设备数量上限",
                subtitle = "当前已授权 ${pending.limitMeta.current} / ${pending.limitMeta.limit} 台设备",
                onDismissRequest = onCancelPendingLogin,
                confirmLabel = "提交提额申请",
                onConfirm = {
                    onSubmitQuotaRequest(reqLimit.toIntOrNull() ?: (pending.limitMeta.limit + 1), reqReason)
                },
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("你可以在旧设备上移除闲置设备，或直接向管理员申请增加额度。", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                    CloudyTextField(value = reqLimit, onValueChange = { reqLimit = it.filter(Char::isDigit) }, placeholder = "申请上限（台）")
                    CloudyTextField(value = reqReason, onValueChange = { reqReason = it }, placeholder = "申请说明")
                }
            }
        }
    }

    ui.firstJoinPrompt?.let { first ->
        var user by remember { mutableStateOf(first.username) }
        var pw by remember { mutableStateOf("") }
        var nick by remember { mutableStateOf(first.nickname) }
        CloudyDialog(
            title = "欢迎加入私人云",
            subtitle = "可为家庭账号设置用户名与至少 8 位密码，也可暂时跳过。",
            onDismissRequest = onDismissFirstJoin,
            confirmLabel = "设置密码",
            dismissLabel = "暂时跳过",
            onConfirm = { onSetInitialPassword(user, pw, nick) },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = nick, onValueChange = { nick = it }, placeholder = "昵称（可选）")
                CloudyTextField(value = user, onValueChange = { user = it }, placeholder = "用户名")
                CloudyTextField(value = pw, onValueChange = { pw = it }, placeholder = "个人密码（≥8位）", visualTransformation = PasswordVisualTransformation())
            }
        }
    }

    ui.deviceInvite?.let { inv ->
        CloudyDialog(
            title = "新设备配对码",
            subtitle = "有效期 5 分钟，单次使用后即失效。",
            onDismissRequest = onDismissDeviceInvite,
            confirmLabel = "完成",
            dismissLabel = null,
            onConfirm = onDismissDeviceInvite,
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("6 位短期码：${inv.code}", style = MaterialTheme.typography.headlineMedium, color = c.accent)
                Text("配对链接：${inv.link}", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            }
        }
    }

    if (showResetDialog) {
        var rBase by remember { mutableStateOf(baseUrlInput) }
        var rUser by remember { mutableStateOf(usernameInput) }
        var rCode by remember { mutableStateOf("") }
        var rNewPw by remember { mutableStateOf("") }
        CloudyDialog(
            title = "一次性重置码改密",
            onDismissRequest = { showResetDialog = false },
            confirmLabel = "确认重置",
            onConfirm = {
                onResetPassword(rBase, rUser, rCode, rNewPw)
                showResetDialog = false
            },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = rBase, onValueChange = { rBase = it }, placeholder = "服务器地址")
                CloudyTextField(value = rUser, onValueChange = { rUser = it }, placeholder = "用户名")
                CloudyTextField(value = rCode, onValueChange = { rCode = it }, placeholder = "重置码（RST-XXXXXX）")
                CloudyTextField(value = rNewPw, onValueChange = { rNewPw = it }, placeholder = "新密码（≥8位）", visualTransformation = PasswordVisualTransformation())
            }
        }
    }

    if (showNicknameDialog) {
        var nick by remember { mutableStateOf(ui.accountProfile?.nickname.orEmpty()) }
        CloudyDialog(
            title = "修改昵称",
            onDismissRequest = { showNicknameDialog = false },
            confirmLabel = "保存",
            onConfirm = {
                onUpdateNickname(nick)
                showNicknameDialog = false
            },
        ) {
            CloudyTextField(value = nick, onValueChange = { nick = it }, placeholder = "输入新昵称")
        }
    }

    if (showPasswordDialog) {
        val hasPw = ui.accountProfile?.hasPassword == true
        var curPw by remember { mutableStateOf("") }
        var user by remember { mutableStateOf(ui.accountProfile?.username.orEmpty()) }
        var newPw by remember { mutableStateOf("") }
        CloudyDialog(
            title = if (hasPw) "修改个人密码" else "补设个人密码",
            onDismissRequest = { showPasswordDialog = false },
            confirmLabel = "保存",
            onConfirm = {
                if (hasPw) onChangePassword(curPw, newPw) else onSetInitialPassword(user, newPw, ui.accountProfile?.nickname.orEmpty())
                showPasswordDialog = false
            },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (hasPw) {
                    CloudyTextField(value = curPw, onValueChange = { curPw = it }, placeholder = "当前密码", visualTransformation = PasswordVisualTransformation())
                } else {
                    CloudyTextField(value = user, onValueChange = { user = it }, placeholder = "用户名")
                }
                CloudyTextField(value = newPw, onValueChange = { newPw = it }, placeholder = "新密码（≥8位）", visualTransformation = PasswordVisualTransformation())
            }
        }
    }

    if (showQuotaDialog) {
        var targetLimit by remember { mutableStateOf("${((ui.accountProfile?.deviceLimit ?: 2) + 1)}") }
        var reason by remember { mutableStateOf("") }
        CloudyDialog(
            title = "申请增加设备上限",
            onDismissRequest = { showQuotaDialog = false },
            confirmLabel = "提交申请",
            onConfirm = {
                onSubmitQuotaRequest(targetLimit.toIntOrNull() ?: 3, reason)
                showQuotaDialog = false
            },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(value = targetLimit, onValueChange = { targetLimit = it.filter(Char::isDigit) }, placeholder = "期望设备上限（台）")
                CloudyTextField(value = reason, onValueChange = { reason = it }, placeholder = "申请理由（可选）")
            }
        }
    }

    if (showLogoutConfirm) {
        CloudyDialog(
            title = "确认退出私人云",
            onDismissRequest = { showLogoutConfirm = false },
            confirmLabel = "退出并释放名额",
            isDanger = true,
            onConfirm = {
                showLogoutConfirm = false
                onLogout()
            },
        ) {
            Text(
                "退出后将释放本机设备授权名额；你的本地音乐、收藏与离线歌单仍会完整保留在手机上。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }

    renameDeviceTarget?.let { (hash, oldName) ->
        var devName by remember { mutableStateOf(oldName) }
        CloudyDialog(
            title = "重命名设备",
            onDismissRequest = { renameDeviceTarget = null },
            confirmLabel = "保存",
            onConfirm = {
                onRenameDevice(hash, devName)
                renameDeviceTarget = null
            },
        ) {
            CloudyTextField(value = devName, onValueChange = { devName = it }, placeholder = "设备名称")
        }
    }
}
