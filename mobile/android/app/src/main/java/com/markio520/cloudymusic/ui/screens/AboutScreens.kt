package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.progressSemantics
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.getValue
import com.markio520.cloudymusic.ui.rememberLoaded
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.CloudyBrandIcon
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.docs.BundledDoc
import com.markio520.cloudymusic.data.docs.BundledDocs
import com.markio520.cloudymusic.data.docs.Changelog
import com.markio520.cloudymusic.data.docs.ChangelogEntry
import com.markio520.cloudymusic.data.docs.DocBlock
import com.markio520.cloudymusic.data.docs.DocText
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateInstallProgress
import com.markio520.cloudymusic.data.update.UpdateRules
import com.markio520.cloudymusic.ui.UpdateUiState
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CssShadow
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.cssShadow
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

const val FEEDBACK_URL = "https://github.com/Markio520/Cloudy-Music/issues"
const val WEBSITE_URL = "https://github.com/Markio520/Cloudy-Music"

/** Sub-page frame shared by the 关于 pages: page colour, top mist, status-bar inset. */
@Composable
private fun AboutFrame(content: @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit) {
    Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
        TopMistWash()
        Box(Modifier.fillMaxSize().statusBarsPadding().sideInsets()) { content() }
    }
}

/**
 * 关于 (preview b1): launcher icon, name, version; cards [检查更新, 更新日志] / [隐私政策, 用户协议, 开源许可] /
 * [意见反馈, 官网]; copyright pinned to the bottom. Nothing else.
 */
@Composable
fun AboutScreen(
    versionName: String,
    updateState: UpdateUiState,
    onBack: () -> Unit,
    onCheckUpdate: () -> Unit,
    onOpenChangelog: () -> Unit,
    onOpenPrivacy: () -> Unit,
    onOpenTerms: () -> Unit,
    onOpenLicenses: () -> Unit,
    onOpenFeedback: () -> Unit,
    onOpenWebsite: () -> Unit,
) {
    val c = CloudyTheme.colors
    AboutFrame {
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(bottom = 26.dp),
        ) {
            PageTopBar(onBack = onBack)
            Column(
                Modifier.fillMaxWidth().padding(top = 36.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                CloudyBrandIcon(
                    size = 84.dp,
                    cornerRadius = 21.dp,
                    modifier = Modifier
                        .clearAndSetSemantics {}
                        .cssShadow(RoundedCornerShape(21.dp), CssShadow(Color.Black.copy(alpha = 0.14f), 8.dp, 24.dp)),
                )
                Text(
                    "Cloudy",
                    modifier = Modifier.padding(top = 14.dp),
                    fontSize = CloudyType.DetailTitle,
                    lineHeight = 27.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = c.inkPrimary,
                )
                Text(
                    "版本 $versionName",
                    modifier = Modifier.padding(top = 4.dp),
                    fontSize = CloudyType.Control,
                    lineHeight = 18.sp,
                    color = c.inkSecondary,
                )
            }
            GroupCard(Modifier.padding(top = 36.dp)) {
                UpdateRow(updateState, onCheckUpdate)
                GroupRow(title = "更新日志", onClick = onOpenChangelog, divider = true, dividerStart = 0.dp)
            }
            GroupCard(Modifier.padding(top = 16.dp)) {
                GroupRow(title = "隐私政策", onClick = onOpenPrivacy)
                GroupRow(title = "用户协议", onClick = onOpenTerms, divider = true, dividerStart = 0.dp)
                GroupRow(title = "开源许可", onClick = onOpenLicenses, divider = true, dividerStart = 0.dp)
            }
            GroupCard(Modifier.padding(top = 16.dp)) {
                GroupRow(title = "意见反馈", onClick = onOpenFeedback)
                GroupRow(title = "官网", value = "GitHub", onClick = onOpenWebsite, divider = true, dividerStart = 0.dp)
            }
            // Follows the last group, so it can never lie on top of it.
            Text(
                "© 2026 Cloudy Music",
                modifier = Modifier.fillMaxWidth().padding(top = 36.dp),
                fontSize = CloudyType.Small,
                lineHeight = 18.sp,
                textAlign = TextAlign.Center,
                color = c.inkMuted,
            )
        }
    }
}

@Composable
private fun UpdateRow(state: UpdateUiState, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    val value = when (state) {
        UpdateUiState.Idle -> null
        UpdateUiState.Checking -> "检查中…"
        UpdateUiState.UpToDate -> "已是最新版本"
        is UpdateUiState.Failed -> state.step.label
        is UpdateUiState.Available -> "发现新版本 ${state.result.manifest.versionName}"
    }
    GroupRow(
        title = "检查更新",
        onClick = onClick,
        chevron = false,
        trailing = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (state is UpdateUiState.Available) {
                    Box(Modifier.size(8.dp).clip(CircleShape).background(c.accent))
                    Spacer(Modifier.width(6.dp))
                }
                if (value != null) Text(value, fontSize = CloudyType.Value, color = c.inkSecondary, maxLines = 1)
                Spacer(Modifier.width(2.dp))
                Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
            }
        },
    )
}

/**
 * 发现新版本 (preview b2): size of the whole package, release-note bullets, 以后再说 / 立即更新. Without a
 * verified signature nothing is installed here, so the button only says it leads to the download page.
 */
@Composable
fun UpdateAvailableDialog(
    result: UpdateCheckResult.Available,
    onLater: () -> Unit,
    onUpdate: () -> Unit,
) {
    val c = CloudyTheme.colors
    val m = result.manifest
    CloudyDialog(
        title = "发现新版本 ${m.versionName}",
        subtitle = "完整包 ${UpdateRules.formatMb(m.size)}",
        onDismissRequest = onLater,
        confirmLabel = if (result.verified) "立即更新" else "前往下载",
        onConfirm = onUpdate,
        dismissLabel = "以后再说",
    ) {
        if (m.notes.isNotEmpty()) {
            Column(Modifier.padding(top = 2.dp).verticalScroll(rememberScrollState())) {
                m.notes.forEach { note ->
                    NoteLine(note)
                }
            }
        }
    }
}

/** One release-note bullet; wrapped lines line up with the text, not under the dot. */
@Composable
private fun NoteLine(text: String) {
    val c = CloudyTheme.colors
    Row(Modifier.semantics(mergeDescendants = true) {}) {
        Text("· ", Modifier.alignByBaseline(), fontSize = CloudyType.Value, lineHeight = 22.sp, color = c.inkPrimary)
        Text(text, Modifier.alignByBaseline(), fontSize = CloudyType.Value, lineHeight = 22.sp, color = c.inkPrimary)
    }
}

/** 正在更新 (preview b3): download, check and hand-over; can be cancelled until the system installer asks. */
@Composable
fun UpdateProgressDialog(progress: UpdateInstallProgress, onClose: () -> Unit) {
    val c = CloudyTheme.colors
    val failed = progress as? UpdateInstallProgress.Failed
    val text = when (progress) {
        is UpdateInstallProgress.Downloading -> "${UpdateRules.formatMb(progress.bytes)} / ${UpdateRules.formatMb(progress.total)}"
        UpdateInstallProgress.Verifying -> "正在校验安装包…"
        UpdateInstallProgress.HandedToInstaller -> "请在系统安装窗口里确认"
        is UpdateInstallProgress.Failed -> progress.reason
    }
    CloudyDialog(
        title = if (failed == null) "正在更新" else "更新没有完成",
        subtitle = text,
        onDismissRequest = onClose,
        canDismiss = { failed != null },
        confirmLabel = if (failed == null) "取消" else "关闭",
        quietConfirm = true,
        dismissLabel = null,
        onConfirm = onClose,
    ) {
        if (failed == null) {
            val done = (progress as? UpdateInstallProgress.Downloading)?.let { it.bytes.toFloat() / it.total } ?: 1f
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f))
                    .progressSemantics(done),
            ) {
                Box(Modifier.fillMaxWidth(done).height(4.dp).clip(CircleShape).background(c.accent))
            }
        }
    }
}

/** Reads a bundled document once (cached), off the main thread. Null while loading. */
@Composable
private fun rememberDoc(doc: BundledDoc): String? {
    val context = LocalContext.current
    val text by rememberLoaded<String?>(null, context, doc) { BundledDocs.read(context, doc) }
    return text
}

/** 开源许可 (preview a3): segmented 许可证 | 版权声明 over reflowed paragraphs (LICENSE / docs/credits.md). */
@Composable
fun LicensesRoute(onBack: () -> Unit) {
    val license = rememberDoc(BundledDoc.LICENSE)
    val credits = rememberDoc(BundledDoc.CREDITS)
    LicensesScreen(licenseText = license, creditsText = credits, onBack = onBack)
}

@Composable
fun LicensesScreen(licenseText: String?, creditsText: String?, onBack: () -> Unit) {
    val c = CloudyTheme.colors
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val licenseBlocks by rememberLoaded<List<DocBlock>>(emptyList(), licenseText) {
        licenseText?.let { t -> withContext(Dispatchers.Default) { DocText.reflowPlain(t).map { DocBlock.Paragraph(it) } } }.orEmpty()
    }
    val creditBlocks by rememberLoaded<List<DocBlock>>(emptyList(), creditsText) {
        creditsText?.let { t -> withContext(Dispatchers.Default) { DocText.parseMarkdown(t) } }.orEmpty()
    }
    AboutFrame {
        Column(Modifier.fillMaxSize()) {
            PageTopBar(onBack = onBack)
            PageTitle("开源许可")
            DesktopSegmentedControl(
                items = listOf(0 to "许可证", 1 to "版权声明"),
                selected = tab,
                onSelect = { tab = it },
                fill = true,
                modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp),
            )
            val blocks = if (tab == 0) licenseBlocks else creditBlocks
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 22.dp, end = 22.dp, top = 14.dp, bottom = 36.dp),
            ) {
                items(blocks.size, key = { "$tab-$it" }) { i ->
                    val b = blocks[i]
                    val (text, weight, color) = when (b) {
                        is DocBlock.Heading -> Triple(b.text, FontWeight.SemiBold, c.inkPrimary)
                        is DocBlock.Paragraph -> Triple(b.text, FontWeight.Normal, c.inkSecondary)
                        is DocBlock.ListItem -> Triple(b.text, FontWeight.Normal, c.inkSecondary)
                        is DocBlock.Table -> Triple(
                            (listOf(b.header) + b.rows).joinToString("\n") { it.joinToString("  ") },
                            FontWeight.Normal,
                            c.inkSecondary,
                        )
                    }
                    // List items hang-indent like those of 隐私政策 / 用户协议.
                    Row(Modifier.padding(bottom = 10.dp).semantics(mergeDescendants = true) {}) {
                        if (b is DocBlock.ListItem) {
                            Text("${b.marker} ", Modifier.alignByBaseline(), fontSize = CloudyType.Secondary, lineHeight = 20.sp, color = color)
                        }
                        Text(
                            rich(text),
                            modifier = Modifier.alignByBaseline(),
                            fontSize = CloudyType.Secondary,
                            lineHeight = 20.sp,
                            fontWeight = weight,
                            color = color,
                        )
                    }
                }
                item { Spacer(Modifier.navigationBarsPadding()) }
            }
        }
    }
}

/** 隐私政策 / 用户协议: the approved Markdown from docs/legal, rendered in-app. */
@Composable
fun LegalDocRoute(doc: BundledDoc, title: String, onBack: () -> Unit) {
    LegalDocScreen(title = title, markdown = rememberDoc(doc), onBack = onBack)
}

@Composable
fun LegalDocScreen(title: String, markdown: String?, onBack: () -> Unit) {
    val c = CloudyTheme.colors
    val blocks = remember(markdown) {
        // The document's own H1 repeats the page title.
        markdown?.let { DocText.parseMarkdown(it) }.orEmpty().filterNot { it is DocBlock.Heading && it.level == 1 }
    }
    AboutFrame {
        Column(Modifier.fillMaxSize()) {
            PageTopBar(onBack = onBack)
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = 36.dp),
            ) {
                item { PageTitle(title) }
                items(blocks.size) { i ->
                    val mod = Modifier.padding(horizontal = 22.dp)
                    when (val b = blocks[i]) {
                        is DocBlock.Heading -> Text(
                            b.text,
                            modifier = mod.padding(top = 22.dp, bottom = 6.dp),
                            fontSize = CloudyType.Section,
                            lineHeight = 22.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                        is DocBlock.Paragraph -> Text(
                            rich(b.text),
                            modifier = mod.padding(top = if (i == 0) 10.dp else 4.dp, bottom = 4.dp),
                            fontSize = if (i == 0) CloudyType.Secondary else CloudyType.Value,
                            lineHeight = if (i == 0) 18.sp else 22.sp,
                            color = if (i == 0) c.inkMuted else c.inkSecondary,
                        )
                        is DocBlock.ListItem -> Row(mod.padding(vertical = 3.dp)) {
                            Text(
                                b.marker,
                                modifier = Modifier.width(20.dp).alignByBaseline(),
                                fontSize = CloudyType.Value,
                                lineHeight = 22.sp,
                                color = c.inkSecondary,
                            )
                            Text(rich(b.text), Modifier.alignByBaseline(), fontSize = CloudyType.Value, lineHeight = 22.sp, color = c.inkSecondary)
                        }
                        is DocBlock.Table -> DocTable(b, mod.padding(vertical = 8.dp))
                    }
                }
                item { Spacer(Modifier.navigationBarsPadding()) }
            }
        }
    }
}

@Composable
private fun DocTable(table: DocBlock.Table, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(14.dp)
    Column(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(c.surface)
            .border(0.5.dp, c.hairline, shape),
    ) {
        (listOf(table.header) + table.rows).forEachIndexed { r, row ->
            if (r > 0) Box(Modifier.fillMaxWidth().height(0.5.dp).background(c.hairline))
            Row(Modifier.padding(horizontal = 14.dp, vertical = 9.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                row.forEachIndexed { col, cell ->
                    Text(
                        rich(cell),
                        modifier = Modifier.weight(if (col == 0) 0.38f else 0.62f),
                        fontSize = CloudyType.Control,
                        lineHeight = 19.sp,
                        fontWeight = if (r == 0) FontWeight.SemiBold else FontWeight.Normal,
                        color = if (r == 0) c.inkPrimary else c.inkSecondary,
                    )
                }
            }
        }
    }
}

/** 更新日志: bundled changelog, with the notes of a found update on top when its signature was verified. */
@Composable
fun ChangelogRoute(updateState: UpdateUiState, onBack: () -> Unit) {
    val text = rememberDoc(BundledDoc.CHANGELOG)
    val bundled = remember(text) { text?.let(Changelog::parse).orEmpty() }
    val fetched = (updateState as? UpdateUiState.Available)?.result
    val entries = remember(bundled, fetched) { withUpdateNotes(bundled, fetched) }
    ChangelogScreen(entries, onBack)
}

/** Only the release key's owner may add text to the changelog. */
fun withUpdateNotes(bundled: List<ChangelogEntry>, found: UpdateCheckResult.Available?): List<ChangelogEntry> {
    val update = found?.takeIf { it.verified }?.manifest ?: return bundled
    if (bundled.any { it.version == update.versionName }) return bundled
    return listOf(ChangelogEntry(update.versionName, update.notes)) + bundled
}

@Composable
fun ChangelogScreen(entries: List<ChangelogEntry>, onBack: () -> Unit) {
    val c = CloudyTheme.colors
    AboutFrame {
        // The back button stays put while the notes scroll, as on 隐私政策.
        Column(Modifier.fillMaxSize()) {
            PageTopBar(onBack = onBack)
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = 36.dp),
            ) {
                item { PageTitle("更新日志") }
                items(entries, key = { it.version }) { e ->
                    GroupHeader("版本 ${e.version}", topSpacing = 20.dp)
                    GroupCard {
                        Column(Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
                            e.items.forEach { item ->
                                NoteLine(item)
                            }
                        }
                    }
                }
                item { Spacer(Modifier.navigationBarsPadding()) }
            }
        }
    }
}

/** `**bold**` → bold spans; other Markdown is already stripped by [DocText.inline]. */
private fun rich(text: String): AnnotatedString = buildAnnotatedString {
    val parts = text.split("**")
    parts.forEachIndexed { i, part ->
        if (i % 2 == 1 && i < parts.lastIndex) withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(part) }
        else append(part)
    }
}
