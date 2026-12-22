package com.markio520.cloudymusic.core

import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CloudyCoreTest {

    @After
    fun restoreInvoker() {
        CloudyCore.invoker = { method, payload -> NativeBridge.invoke(method, payload) }
    }

    @Test
    fun parseLyricsEnvelopeDecodesWordTimedLines() = runBlocking {
        CloudyCore.invoker = { method, _ ->
            assertEquals("lyrics.parse", method)
            """{"ok":true,"data":{"lines":[{"startMs":1000,"endMs":3000,"text":"云端音乐","translation":"Cloudy Music","timed":true,"words":[{"text":"云端","startMs":1000,"endMs":1800},{"text":"音乐","startMs":1800,"endMs":3000}]}]}}"""
        }
        val res = CloudyCore.parseLyrics(yrc = "[1000,2000](1000,800,0)云端(1800,1200,0)音乐")
        assertTrue(res.ok)
        val lines = res.data!!
        assertEquals(1, lines.size)
        assertTrue(lines[0].timed)
        assertEquals(2, lines[0].words.size)
        assertEquals("Cloudy Music", lines[0].translation)
    }

    @Test
    fun loginDeviceLimitStructuredErrorIsPreserved() = runBlocking {
        CloudyCore.invoker = { _, _ ->
            """{"ok":false,"code":"device_limit_reached","error":"已达到设备数量上限（2 / 2 台）","meta":{"current":2,"limit":2,"user":"alice"}}"""
        }
        val res = CloudyCore.login("https://cloud.example", "alice", "secret1234", "Pixel")
        assertFalse(res.ok)
        assertEquals("device_limit_reached", res.code)
        assertNotNull(res.deviceLimit)
        assertEquals(2, res.deviceLimit?.current)
        assertEquals(2, res.deviceLimit?.limit)
    }

    @Test
    fun loginPendingApprovalStructuredErrorIsPreserved() = runBlocking {
        CloudyCore.invoker = { _, _ ->
            """{"ok":false,"code":"pending_approval","error":"已发送登录请求","meta":{"approvalId":"ap-1","approvalMode":"device","pollToken":"pt-1","expires":999999,"current":1,"limit":2}}"""
        }
        val res = CloudyCore.login("https://cloud.example", "alice", "secret1234", "Pixel")
        assertFalse(res.ok)
        assertEquals("pending_approval", res.code)
        assertEquals("device", res.pendingApproval?.approvalMode)
        assertEquals("pt-1", res.pendingApproval?.pollToken)
    }
}
