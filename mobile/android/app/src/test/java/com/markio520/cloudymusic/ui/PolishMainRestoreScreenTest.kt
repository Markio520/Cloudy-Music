package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.activity.ComponentDialog
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.CloudExtrasOutcome
import com.markio520.cloudymusic.core.CloudProfile
import com.markio520.cloudymusic.core.CloudProfilePreferences
import com.markio520.cloudymusic.core.CloudProfileSource
import com.markio520.cloudymusic.core.CloudRestorePreview
import com.markio520.cloudymusic.data.cloud.AutoSyncStatus
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.data.cloud.LocalBackupEntry
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.screens.CloudBackupRestoreScreen
import com.markio520.cloudymusic.ui.screens.CloudSyncScopeAndAutoSection
import com.markio520.cloudymusic.ui.screens.CloudSyncContentScreen
import com.markio520.cloudymusic.ui.screens.SyncErrorRow
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.contrastRatio
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** A preview is not an instruction to restore an absent part of a backup. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishMainRestoreScreenTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val file = LocalBackupEntry("test.json", "/test.json", 1_700_000_000_000, 2048, "手动备份", 1)
    private val callbacks = mutableListOf<BackupRestoreScope>()
    private val chosenFiles = mutableListOf<LocalBackupEntry>()
    private val exported = mutableListOf<LocalBackupEntry>()
    private val deleted = mutableListOf<LocalBackupEntry>()
    private var imports = 0
    private val restoredLists = mutableListOf<ConflictCopyRecord>()
    private var dismissals = 0
    private var connected by mutableStateOf(true)
    private var working by mutableStateOf(false)
    private var message by mutableStateOf<String?>(null)
    private var preview by mutableStateOf<CloudRestorePreview?>(null)
    private val prefs = CloudProfilePreferences(appearance = "light")
    private fun remote(profile: CloudProfile?, failed: Boolean = false) =
        CloudRestorePreview("模拟库", false, failed, CloudExtrasOutcome(true, 0L), profile)

    private fun page(
        local: Boolean = false,
        dark: Boolean = false,
        copies: List<ConflictCopyRecord> = emptyList(),
        files: List<LocalBackupEntry> = listOf(file),
    ) {
        val data = PersonalBackupSnapshot(createdAtMs = file.createdAtMs)
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
                CloudBackupRestoreScreen(
                    cloudConnected = connected, cloudRestorePreview = preview, busy = working, statusMessage = message,
                    localBackups = files, preMergeCopies = copies, onRestorePreMerge = { restoredLists += it },
                    selectedBackupEntry = if (local) file else null, selectedBackupPreview = if (local) data else null,
                    onBack = {}, onCreateLocalBackup = {}, onSyncCloudProfileNow = {}, onPreviewCloudRestore = {},
                    onImportBackup = { imports++ }, onExportBackup = { exported += it }, onDeleteBackup = { deleted += it },
                    onSelectLocalBackup = { chosenFiles += it }, onConfirmRestoreLocal = { _, chosen -> callbacks += chosen },
                    onConfirmRestoreCloud = { callbacks += it }, onDismissPreview = { dismissals++ },
                )
            }
        }
        screen.settle()
    }

    private fun buttonFits(label: String) {
        val result = mutableListOf<TextLayoutResult>()
        val text = ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
        text.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(result) }
        val layout = result.single()
        val bounds = text.fetchSemanticsNode().boundsInRoot
        // A paragraph can contain unused horizontal space outside the Text node. Check ink and clipping directly.
        val metrics = "$label bounds=$bounds layout=${layout.size} paragraph=${layout.multiParagraph.width} " +
            "line=${layout.getLineLeft(0)}..${layout.getLineRight(0)} flag=${layout.hasVisualOverflow}"
        println(metrics)
        assertEquals(metrics, 1, layout.lineCount)
        assertEquals(metrics, label.length, layout.getLineEnd(0, visibleEnd = true))
        assertFalse(metrics, layout.isLineEllipsized(0))
        assertFalse(metrics, layout.multiParagraph.didExceedMaxLines)
        assertTrue(metrics, layout.getLineLeft(0) >= -1f && layout.getLineRight(0) <= bounds.width + 1f)
        assertTrue(metrics, layout.getLineTop(0) >= -1f && layout.getLineBottom(0) <= bounds.height + 1f)
        ui.onNodeWithText(label).assertIsDisplayed().assertHeightIsAtLeast(48.dp)
    }

    @Test fun bothCloudActionsAndLocalBackupRemainLegible() {
        page()
        screen.shot("M-backup-320-light-140")
        for (label in listOf("手动备份 · v1", "立即备份", "同步配置到云端", "预览云端恢复")) {
            // 立即备份 sits in the top bar, outside the scrolling list.
            if (label != "立即备份") ui.onNodeWithText(label).performScrollTo()
            buttonFits(label)
        }
    }

    @Test fun unavailableRemoteFieldsCannotBeSubmitted() {
        preview = remote(null)
        page(dark = true)
        screen.shot("M-backup-empty-320-dark-140")
        val restore = ui.onNodeWithText("从云端恢复")
        restore.assertIsNotEnabled()
        for (none in listOf(remote(CloudProfile()), remote(CloudProfile(sources = emptyList())), remote(CloudProfile(preferences = prefs), true))) {
            ui.runOnIdle { preview = none }
            restore.assertIsNotEnabled()
        }
        assertTrue(callbacks.isEmpty())
    }

    @Test fun oneAvailableGroupAndOneAccessibleSwitchPerRow() {
        preview = remote(CloudProfile(preferences = prefs))
        page()
        screen.shot("M-backup-prefs-320-light-140")
        val apply = ui.onNodeWithText("从云端恢复")
        val label = ui.onNodeWithText("恢复外观与播放偏好")
        label.assertIsOn().assertHeightIsAtLeast(48.dp).performClick()
        apply.assertIsNotEnabled()
        label.performClick()
        apply.performScrollTo().performClick()
        assertEquals(listOf(BackupRestoreScope(restoreSyncScope = false, restoreSources = false, restoreLibrary = false)), callbacks)
        ui.runOnIdle { connected = false }
        apply.assertIsNotEnabled()
        ui.runOnIdle {
            connected = true
            preview = remote(CloudProfile(sources = listOf(CloudProfileSource("sample", "test", true))))
        }
        label.assertIsNotEnabled()
        ui.onNodeWithText("恢复可移植音源清单").assertIsOn()
        apply.performScrollTo().performClick()
        assertEquals(BackupRestoreScope(restorePreferences = false, restoreSyncScope = false, restoreLibrary = false), callbacks.last())
    }

    @Test fun settingsOnlyBackupCannotBeAppliedAfterClearingEveryAvailableOption() {
        page(local = true)
        val window = ShadowDialog.getLatestDialog().window!!.decorView
        screen.shot("M-backup-local-320-light-140", window)
        buttonFits("取消")
        buttonFits("保存当前状态并恢复")
        ui.onNodeWithText("外观与播放偏好").performScrollTo().performClick()
        ui.onNodeWithText("同步范围配置").performScrollTo().performClick()
        ui.onNodeWithText("保存当前状态并恢复").assertIsNotEnabled()
        ui.onNodeWithText("外观与播放偏好").performScrollTo().performClick()
        ui.onNodeWithText("保存当前状态并恢复").assertIsEnabled()
        assertTrue(callbacks.isEmpty())
    }

    @Test fun aFailedRestoreStaysInThePreviewWithTheOptionToRetry() {
        page(local = true)
        ui.onNodeWithText("同步范围配置").performScrollTo().performClick()
        ui.runOnIdle { working = true }
        ui.onNodeWithText("保存当前状态并恢复").assertIsNotEnabled()
        ui.onNodeWithText("外观与播放偏好").assertIsNotEnabled()
        ui.onNodeWithText("取消").assertDoesNotExist()
        val sheet = ShadowDialog.getLatestDialog() as ComponentDialog
        ui.runOnUiThread { sheet.onBackPressedDispatcher.onBackPressed() }
        screen.settle()
        assertEquals(0, dismissals)
        ui.runOnIdle {
            working = false
            message = "无法保存恢复点，请检查存储空间"
        }
        val dialog = hasAnyAncestor(isDialog())
        ui.onNode(hasText(message!!) and dialog).assertIsDisplayed()
        ui.onNodeWithText("同步范围配置").assertIsOff()
        ui.onNodeWithText("保存当前状态并恢复").assertIsEnabled().performClick()
        assertFalse(callbacks.single().restoreSyncScope)
        assertFalse(callbacks.single().restoreLibrary)
    }

    @Test fun narrowSyncSettingsSeparateRestartAndContentFromAutomaticSync() {
        var settings by mutableStateOf(CloudSyncScopePrefs())
        var editing by mutableStateOf(false)
        var confirmed = 0
        var syncs = 0
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                if (editing) {
                    CloudSyncContentScreen(settings, { settings = it }, 20.dp) { editing = false }
                } else Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background).padding(20.dp).verticalScroll(rememberScrollState())) {
                    SyncErrorRow(
                        AutoSyncStatus(lastError = "云端已恢复到更早的备份", errorCode = "cursor_rollback"), false,
                        onSyncNow = { syncs++ }, onRestartSync = { confirmed++ },
                    )
                    CloudSyncScopeAndAutoSection(
                        settings, AutoSyncStatus(), onUpdateScope = { settings = it }, onOpenScope = { editing = true },
                    )
                }
            }
        }
        screen.settle()
        screen.shot("M-sync-retry-320-dark-140")
        buttonFits("重新开始同步")
        ui.onNodeWithText("立即同步").assertDoesNotExist()
        ui.onNodeWithText("最近播放历史").assertDoesNotExist()
        ui.onNodeWithText("重新开始同步").performClick()
        ui.onNodeWithText("取消").performClick()
        assertEquals(0, confirmed)
        ui.onNodeWithText("重新开始同步").performClick()
        ui.onNodeWithText("重新开始").performClick()
        assertEquals(1, confirmed)
        assertEquals(0, syncs)
        ui.onNodeWithText("自动同步").performScrollTo().assertIsOn().performClick()
        ui.onNodeWithText("自动同步").assertIsOff()
        assertFalse(settings.autoSyncEnabled)
        ui.onNodeWithText("同步内容").performScrollTo().performClick()
        screen.settle()
        listOf(
            "我喜欢的音乐", "自建歌单", "曲目排序", "最近播放历史", "跨设备播放进度",
            "播放队列", "歌词时间轴偏移", "可移植音源列表", "外观与播放偏好",
        ).forEach { ui.onNodeWithText(it).performScrollTo().assertIsDisplayed() }
        ui.onNodeWithText("最近播放历史").performScrollTo().assertIsOff().performClick()
        ui.onNodeWithContentDescription("返回").assertHeightIsAtLeast(48.dp).performClick()
        screen.settle()
        assertTrue(settings.syncHistory)
        assertFalse(settings.autoSyncEnabled)
        ui.onNodeWithText("已选 4 项").performScrollTo().assertIsDisplayed()
        ui.onNodeWithText("最近播放历史").assertDoesNotExist()
    }

    @Test fun failedRestoreIsVisibleInTheSheet() {
        message = "恢复未完成，已保留恢复点。请检查存储空间后重试"
        page(local = true)
        val sheet = ShadowDialog.getLatestDialog() as ComponentDialog
        screen.shot("M-backup-error-320-light-140", sheet.window!!.decorView)
        ui.onNode(hasText(message!!) and hasAnyAncestor(isDialog())).assertIsDisplayed()
        ui.onNodeWithText("取消").performClick()
        assertEquals(1, dismissals)
    }

    @Test fun preMergeCopyKeepsTheFullNameSeparateFromItsAction() {
        val list = ConflictCopyRecord("copy", "冬夜散步与远行录音收藏（下）", "", "pre_merge", "", "{}", "{}", 1)
        page(copies = listOf(list))
        screen.shot("M-merge-copy-320-light-140")
        ui.onNodeWithText(list.title).performScrollTo().assertIsDisplayed()
        buttonFits("恢复为新歌单")
        ui.onNodeWithText("恢复为新歌单").performClick()
        assertEquals(listOf(list), restoredLists)
    }

    private fun openBackupMenu() {
        ui.onNodeWithContentDescription("手动备份的更多操作").performScrollTo().performClick()
        screen.settle()
    }

    @Test fun fileActionsAreIndependentAndDeletingRequiresConfirmation() {
        page()
        ui.onNodeWithText("导入 JSON").performScrollTo().performClick()
        assertEquals(1, imports)
        openBackupMenu()
        ui.onNodeWithText("导出备份").performClick()
        screen.settle()
        assertEquals(listOf(file), exported)
        openBackupMenu()
        ui.onNodeWithText("删除…").performClick()
        screen.settle()
        assertTrue(deleted.isEmpty())
        ui.onNodeWithText("删除").performClick()
        assertEquals(listOf(file), deleted)
        assertTrue(chosenFiles.isEmpty())
        assertTrue(callbacks.isEmpty())
    }

    @Test fun aBackupRowPreviewsOnTapAndBlocksInputWhenBusy() {
        page()
        val row = ui.onNode(hasText("手动备份 · v1") and hasClickAction())
        row.performScrollTo().assertIsEnabled().performClick()
        assertEquals(listOf(file), chosenFiles)
        ui.runOnIdle { working = true }
        row.assertIsNotEnabled()
        ui.runOnIdle { working = false }
        openBackupMenu()
        // The row itself previews, so the menu only keeps what a tap cannot do.
        ui.onNodeWithText("导出备份").assertIsDisplayed()
        ui.onNodeWithText("预览恢复").assertDoesNotExist()
        assertEquals(listOf(file), chosenFiles)
    }

    @Test fun aResultFromTheLastBackupDoesNotStayOffscreen() {
        val files = List(15) { file.copy(filePath = "/$it.json", label = "本地记录 $it") }
        page(files = files)
        ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("本地记录 14 · v1"))
        ui.onNodeWithText("本地记录 14 · v1").performClick()
        assertEquals(files.last(), chosenFiles.single())
        ui.runOnIdle { message = "备份已改变，请重新预览" }
        screen.settle()
        screen.shot("M-backup-scroll-result-320-light-140")
        ui.onNodeWithText(message!!).assertIsDisplayed()
    }

    @Test
    @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.4f)
    fun landscapeBackupKeepsConfirmationAndLastToggleReachable() {
        page(local = true, dark = true)
        val sheet = ShadowDialog.getLatestDialog() as ComponentDialog
        screen.shot("M-backup-landscape-640-dark-140", sheet.window!!.decorView)
        buttonFits("取消")
        buttonFits("保存当前状态并恢复")
        ui.onNodeWithText("可移植音源列表").performScrollTo().assertIsDisplayed().assertIsNotEnabled()
        ui.onNodeWithText("同步范围配置").performScrollTo().performClick()
        ui.onNodeWithText("保存当前状态并恢复").performClick()
        assertFalse(callbacks.single().restoreSyncScope)
    }

    @Test fun dangerTextIsReadableOnBothTheDeviceRowAndTheAccountCard() {
        var dark by mutableStateOf(false)
        var material by mutableStateOf(SurfaceMaterial.LIQUID)
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT, material = material) {
                CloudySecondaryButton("移除授权", {}, isDanger = true)
            }
        }
        val values = mutableListOf<Double>()
        for (night in listOf(false, true)) for (finish in SurfaceMaterial.entries) {
            ui.runOnIdle { dark = night; material = finish }
            val c = buildCloudyColors(night, material = finish)
            val result = mutableListOf<TextLayoutResult>()
            ui.onNodeWithText("移除授权", useUnmergedTree = true).performSemanticsAction(
                SemanticsActions.GetTextLayoutResult,
            ) { it(result) }
            val ink = result.single().layoutInput.style.color
            for (bg in listOf(c.surface.compositeOver(c.background), c.surfaceElevated)) {
                val behind = c.dangerSoft.compositeOver(bg)
                values += contrastRatio(ink.compositeOver(behind), behind)
            }
        }
        println("Danger secondary on actual tints: $values")
        assertTrue(values.toString(), values.all { it >= 4.5 })
    }

    @Test fun localThemeUsesTheLabelsShownInSettings() {
        page(local = true)
        ui.onNodeWithText("主题：系统 · 材质：通透玻璃").performScrollTo().assertIsDisplayed()
    }
}
