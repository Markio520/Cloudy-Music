package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.data.scene.BuiltinScenes
import com.markio520.cloudymusic.data.scene.SceneKind
import com.markio520.cloudymusic.data.scene.SceneSelection
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.data.scene.SceneStore
import com.markio520.cloudymusic.data.scene.resolveSceneSource
import com.markio520.cloudymusic.data.scene.scaledToLongEdge
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class SceneStoreTest {
    private class InMemoryKvStore : KeyValueStore {
        val map = mutableMapOf<String, String>()
        override fun get(key: String, default: String): String = map[key] ?: default
        override fun put(key: String, value: String) {
            map[key] = value
        }
    }

    private lateinit var dir: File
    private lateinit var kv: InMemoryKvStore

    @Before fun setUp() {
        dir = Files.createTempDirectory("scene-store").toFile()
        kv = InMemoryKvStore()
    }

    @After fun tearDown() {
        dir.deleteRecursively()
    }

    private fun store(max: Int = SceneStore.MAX_USER_IMAGES) = SceneStore(kv, dir, max)

    private fun SceneStore.addFake(bytes: String = "webp") = addUserImage { it.writeText(bytes) }

    @Test fun selectionJsonRoundTrips() {
        for (sel in listOf(
            SceneSelection.DEFAULT,
            SceneSelection(SceneKind.COVER, "", dynamic = true),
            SceneSelection(SceneKind.USER, "0b6c-uuid", dynamic = false),
            SceneSelection(SceneKind.BUILTIN, "night", dynamic = true),
        )) {
            assertEquals(sel, SceneSelection.fromJson(sel.toJson()))
        }
        assertNull(SceneSelection.fromJson(""))
        assertNull(SceneSelection.fromJson("{not json"))
        assertNull(SceneSelection.fromJson("""{"kind":"PHOTO","id":"x"}"""))
        assertEquals(SceneSelection(SceneKind.BUILTIN, "rain"), SceneSelection.fromJson("""{"kind":"BUILTIN","id":"rain"}"""))
    }

    @Test fun defaultsToBuiltinClearSkyAndPersistsInKvState() {
        val s = store()
        assertEquals(SceneSelection(SceneKind.BUILTIN, "sunny", false), s.load())
        assertEquals("晴空", BuiltinScenes.byId(BuiltinScenes.DEFAULT_ID)?.name)
        s.select(SceneSelection(SceneKind.BUILTIN, "sunset", dynamic = true))
        assertTrue(kv.map.getValue(SceneStore.KEY_SELECTION).contains("sunset"))
        assertEquals(SceneSelection(SceneKind.BUILTIN, "sunset", true), store().load())
        s.setDynamic(false)
        assertEquals(SceneSelection(SceneKind.BUILTIN, "sunset", false), store().load())
    }

    @Test fun unknownBuiltinFallsBackToDefault() {
        kv.put(SceneStore.KEY_SELECTION, SceneSelection(SceneKind.BUILTIN, "snow-mountain", true).toJson())
        assertEquals(SceneSelection(SceneKind.BUILTIN, BuiltinScenes.DEFAULT_ID, true), store().load())
    }

    @Test fun missingUserFileFallsBackToCoverThenBuiltin() {
        val s = store()
        val id = s.addFake()
        assertEquals(SceneSelection(SceneKind.USER, id), s.selection.value)
        assertTrue(s.userFile(id).isFile)
        assertFalse(File(s.userDir, "$id.tmp").exists())

        s.userFile(id).delete()
        val reloaded = store().load()
        assertEquals(SceneKind.COVER, reloaded.kind)
        assertTrue(store().apply { load() }.userImages.value.isEmpty())

        val withCover = resolveSceneSource(SceneSelection(SceneKind.USER, id), { null }, "content://cover/1")
        assertEquals(SceneSource.Cover("content://cover/1"), withCover)
        val noCover = resolveSceneSource(SceneSelection(SceneKind.USER, id), { null }, "")
        assertEquals(SceneSource.Builtin(BuiltinScenes.DEFAULT_ID), noCover)
        assertEquals(SceneSource.Builtin(BuiltinScenes.DEFAULT_ID), resolveSceneSource(SceneSelection(SceneKind.COVER), { null }, null))
        val file = File(dir, "x.webp")
        assertEquals(SceneSource.User(file), resolveSceneSource(SceneSelection(SceneKind.USER, "x"), { file }, "content://cover/1"))
        assertEquals(SceneSource.Builtin("night"), resolveSceneSource(SceneSelection(SceneKind.BUILTIN, "night"), { null }, "content://cover/1"))
    }

    @Test fun keepsAtMostCapUserImagesAndDeletesExtras() {
        val s = store(max = 3)
        val ids = (1..5).map { s.addFake("img$it") }
        val kept = ids.takeLast(3).reversed()
        assertEquals(kept, s.userImages.value)
        assertEquals(kept.toSet(), s.userDir.listFiles()!!.map { it.nameWithoutExtension }.toSet())
        ids.take(2).forEach { assertFalse(s.userFile(it).exists()) }
        // The newest stays selected.
        assertEquals(SceneSelection(SceneKind.USER, ids.last()), s.selection.value)
    }

    @Test fun reselectingAnOldImageProtectsItFromPruning() {
        val s = store(max = 2)
        val first = s.addFake()
        s.addFake()
        s.select(SceneSelection(SceneKind.USER, first))
        val third = s.addFake()
        assertEquals(listOf(third, first), s.userImages.value)
    }

    @Test fun pruneRemovesStrayFiles() {
        val s = store()
        val id = s.addFake()
        File(s.userDir, "stray.webp").writeText("x")
        File(s.userDir, "leftover.tmp").writeText("x")
        val deleted = s.pruneUserImages()
        assertEquals(listOf("stray"), deleted)
        assertEquals(listOf("$id.webp"), s.userDir.list()!!.toList())
    }

    @Test fun deletingTheSelectedImageFallsBackToCover() {
        val s = store()
        val keep = s.addFake()
        val gone = s.addFake()
        s.deleteUserImage(gone)
        assertEquals(listOf(keep), s.userImages.value)
        assertEquals(SceneKind.COVER, s.selection.value.kind)
    }

    @Test fun failedWritesLeaveNoFiles() {
        val s = store()
        runCatching { s.addUserImage { error("decode failed") } }
        runCatching { s.addUserImage { /* writes nothing */ } }
        assertTrue(s.userDir.listFiles().isNullOrEmpty())
        assertEquals(SceneSelection.DEFAULT, s.selection.value)
    }

    @Test fun avatarIsReplacedAtomically() {
        val s = store()
        assertFalse(s.hasAvatar())
        s.saveAvatar { it.writeText("one") }
        s.saveAvatar { it.writeText("two") }
        assertEquals("two", s.avatarFile.readText())
        assertEquals(File(dir, "avatar.webp"), s.avatarFile)
        runCatching { s.saveAvatar { error("bad image") } }
        assertEquals("two", s.avatarFile.readText())
        s.clearAvatar()
        assertFalse(s.hasAvatar())
    }

    @Test fun importScalingLimitsTheLongEdge() {
        assertEquals(2400 to 1350, scaledToLongEdge(4000, 2250, 2400))
        assertEquals(1350 to 2400, scaledToLongEdge(3024, 5376, 2400))
        assertEquals(800 to 600, scaledToLongEdge(800, 600, 2400))
        assertEquals(2400 to 1, scaledToLongEdge(10000, 2, 2400))
    }

    @Test fun everyBuiltinSceneShipsAPhotoAndThumbnail() {
        // Unit tests run from the app module directory.
        val assets = File("src/main/assets")
        assertEquals(6, BuiltinScenes.all.size)
        for (scene in BuiltinScenes.all) {
            for (path in listOf(BuiltinScenes.assetPath(scene.id), BuiltinScenes.thumbAssetPath(scene.id))) {
                val f = File(assets, path)
                assertTrue("missing $path", f.isFile)
                // RIFF....WEBP header, and within the size budget (≤ 300 KB).
                val head = f.inputStream().use { it.readNBytes(12) }
                assertEquals("RIFF", String(head, 0, 4, Charsets.US_ASCII))
                assertEquals("WEBP", String(head, 8, 4, Charsets.US_ASCII))
                assertTrue("$path too large", f.length() <= 300 * 1024)
            }
        }
        assertEquals("scenes/sunny.webp", BuiltinScenes.assetPath("sunny"))
        assertEquals("scenes/sunny_thumb.webp", BuiltinScenes.thumbAssetPath("sunny"))
    }
}
