package com.markio520.cloudymusic.ui

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.CloudyRepository.Binding
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishMainConflictTransactionTest {
    @get:Rule val temp = TemporaryFolder()
    private val device = CloudDevice("https://example.invalid", "sample", "fixture")
    private val repo by lazy {
        CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(temp.root, name)
            override fun getFilesDir() = temp.root
            override fun getApplicationContext(): Context = this
        })
    }

    @After fun close() = repo.db.close()

    @Test fun matchingGenerationAloneDoesNotAuthorizeDeletingAnotherMembersNotice() = runBlocking {
        val owner = Binding(device, repo.cloud.connectionVersion)
        repo.db.putState("cloud_member", "other")
        repo.db.addConflictNotice("歌单顺序", "来自另一个测试成员")
        val notice = repo.getConflictNotices().single()
        repo.dismissConflictNotice(notice.id, owner)
        assertEquals(listOf(notice), repo.getConflictNotices())
    }

    @Test fun ignoredDeleteIsReportedAndTheSameNoticeCanBeRetried() = runBlocking {
        val owner = Binding(device, repo.cloud.connectionVersion)
        repo.db.putState("cloud_member", device.library)
        repo.db.addConflictNotice("不同版本", "保留本机")
        val notice = repo.getConflictNotices().single()
        val db = repo.db.writableDatabase
        db.execSQL("CREATE TEMP TRIGGER keep_notice BEFORE DELETE ON sync_conflicts BEGIN SELECT RAISE(IGNORE); END")
        val result = try {
            runCatching { repo.dismissConflictNotice(notice.id, owner) }
        } finally {
            db.execSQL("DROP TRIGGER keep_notice")
        }
        assertEquals(listOf(notice), repo.getConflictNotices())
        assertTrue("Ignoring a deletion is not a successful acknowledgement", result.isFailure)
        repo.dismissConflictNotice(notice.id, owner)
        assertTrue(repo.getConflictNotices().isEmpty())
    }

    @Test fun deletionOnAFullPageExposesTheNextNoticeAndNothingElse() = runBlocking {
        repo.db.putState("cloud_member", device.library)
        repeat(21) { repo.db.addConflictNotice("操作 $it", "合成事件") }
        val before = repo.getConflictNotices()
        assertEquals(20, before.size)
        val owner = Binding(device, repo.cloud.connectionVersion)
        repo.dismissConflictNotice(before.first().id, owner)
        val after = repo.getConflictNotices()
        assertEquals(20, after.size)
        assertFalse(before.first() in after)
        assertTrue(after.containsAll(before.drop(1)))
    }
}
