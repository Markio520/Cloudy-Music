package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.consent.CONSENT_VERSION
import com.markio520.cloudymusic.data.consent.ConsentGate
import com.markio520.cloudymusic.data.consent.ConsentStorage
import com.markio520.cloudymusic.data.docs.Changelog
import com.markio520.cloudymusic.data.docs.DocBlock
import com.markio520.cloudymusic.data.docs.DocText
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ConsentAndDocsTest {

    private class MemoryStorage(var version: Int = 0) : ConsentStorage {
        var writes = 0
        override fun acceptedVersion() = version
        override fun saveAcceptedVersion(version: Int) {
            this.version = version
            writes++
        }
    }

    // ---- consent gate ----

    @Test
    fun firstRunDefersGatedWorkUntilAccepted() {
        val storage = MemoryStorage()
        val gate = ConsentGate(storage)
        val started = mutableListOf<String>()
        gate.whenAccepted { started += "scan" }
        gate.whenAccepted { started += "network" }
        assertFalse(gate.isAccepted)
        assertTrue(started.isEmpty())

        gate.accept()
        assertTrue(gate.isAccepted)
        assertTrue(gate.accepted.value)
        assertEquals(listOf("scan", "network"), started)
        assertEquals(CONSENT_VERSION, storage.version)

        gate.accept() // second tap does nothing
        assertEquals(listOf("scan", "network"), started)
        assertEquals(1, storage.writes)
    }

    @Test
    fun alreadyAcceptedRunsImmediately() {
        val gate = ConsentGate(MemoryStorage(CONSENT_VERSION))
        assertTrue(gate.isAccepted)
        var ran = 0
        gate.whenAccepted { ran++ }
        assertEquals(1, ran)
    }

    @Test
    fun bumpedVersionPromptsAgain() {
        val storage = MemoryStorage(1)
        assertTrue(ConsentGate(storage, currentVersion = 1).isAccepted)
        val bumped = ConsentGate(storage, currentVersion = 2)
        assertFalse(bumped.isAccepted)
        var ran = false
        bumped.whenAccepted { ran = true }
        assertFalse(ran)
        bumped.accept()
        assertTrue(ran)
        assertEquals(2, storage.version)
        assertTrue(ConsentGate(storage, currentVersion = 2).isAccepted)
    }

    // ---- bundled documents ----

    private fun repoFile(path: String): File =
        listOf("../../../$path", "../../$path", path).map(::File).first { it.isFile }

    @Test
    fun legalMarkdownParses() {
        val blocks = DocText.parseMarkdown(repoFile("docs/legal/隐私政策.md").readText())
        assertEquals(DocBlock.Heading(1, "Cloudy Music 隐私政策"), blocks.first())
        val table = blocks.filterIsInstance<DocBlock.Table>().single()
        assertEquals(listOf("权限", "用途"), table.header)
        assertEquals(7, table.rows.size)
        assertEquals(listOf("读取音频", "扫描并播放设备上的音乐"), table.rows.first())
        assertTrue(blocks.filterIsInstance<DocBlock.ListItem>().any { it.marker == "1." && it.text.contains("**没有开发者运营的账号系统或服务器**") })
        assertTrue(blocks.filterIsInstance<DocBlock.Heading>().any { it.level == 2 && it.text == "四、权限说明" })
        val terms = DocText.parseMarkdown(repoFile("docs/legal/用户协议.md").readText())
        assertTrue(terms.filterIsInstance<DocBlock.Heading>().count { it.level == 2 } >= 7)
    }

    @Test
    fun markdownInlineAndReflow() {
        val blocks = DocText.parseMarkdown(
            """
            # T

            First line
            continues [here](https://x.y) with `code`.

            - item one
              wraps
            ~~~~text
            Licence line one
            line two

            Next para
            ~~~~
            """.trimIndent(),
        )
        assertEquals(
            listOf(
                DocBlock.Heading(1, "T"),
                DocBlock.Paragraph("First line continues here with code."),
                DocBlock.ListItem("•", "item one wraps"),
                DocBlock.Paragraph("Licence line one line two"),
                DocBlock.Paragraph("Next para"),
            ),
            blocks,
        )
        assertEquals(listOf("a b", "c"), DocText.reflowPlain("a\n  b\n\n\nc\n"))
    }

    @Test
    fun creditsAndLicenceAreReadable() {
        val credits = DocText.parseMarkdown(repoFile("docs/credits.md").readText())
        assertTrue(credits.size > 100)
        assertTrue(credits.none { it is DocBlock.Paragraph && it.text.contains("](") })
        val licence = DocText.reflowPlain(repoFile("LICENSE").readText())
        assertTrue(licence.first().startsWith("GNU AFFERO GENERAL PUBLIC LICENSE Version 3, 19 November 2007"))
    }

    @Test
    fun changelogParses() {
        val entries = Changelog.parse(repoFile("docs/mobile/android-changelog.md").readText())
        assertEquals("1.0.0", entries.first().version)
        assertTrue(entries.first().items.isNotEmpty())
        assertEquals(
            listOf("2.0" to listOf("a", "b"), "1.0" to listOf("c")),
            Changelog.parse("# x\n\n## 2.0\n\n- a\n- b\n\n## 1.0\n- c\n").map { it.version to it.items },
        )
    }
}
