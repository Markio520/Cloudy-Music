package com.markio520.cloudymusic.core

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/**
 * High-level Kotlin facade over the Cloudy Music Go shared core (`libcloudycore.so`).
 * All I/O and CPU-heavy parsing runs on [Dispatchers.IO].
 */
object CloudyCore {

    internal var invoker: (String, String) -> String = { method, payload ->
        NativeBridge.invoke(method, payload)
    }

    private fun <T> parseEnvelope(raw: String, parser: (JSONObject) -> T): CoreResult<T> {
        return try {
            val env = JSONObject(raw)
            val ok = env.optBoolean("ok", false)
            if (ok) {
                val dataObj = env.optJSONObject("data") ?: JSONObject()
                CoreResult(ok = true, data = parser(dataObj))
            } else {
                val code = env.optString("code", "error")
                val err = env.optString("error", "操作失败")
                val meta = env.optJSONObject("meta")
                val limitMeta = if (code == "device_limit_reached" && meta != null) {
                    DeviceLimitMeta(
                        current = meta.optInt("current", 0),
                        limit = meta.optInt("limit", 0),
                        user = meta.optString("user", ""),
                    )
                } else null
                val pendingMeta = if (code == "pending_approval" && meta != null) {
                    PendingApprovalMeta(
                        approvalId = meta.optString("approvalId", ""),
                        approvalMode = meta.optString("approvalMode", "device"),
                        pollToken = meta.optString("pollToken", ""),
                        expires = meta.optLong("expires", 0L),
                        current = meta.optInt("current", 0),
                        limit = meta.optInt("limit", 0),
                    )
                } else null
                CoreResult(
                    ok = false,
                    error = err,
                    code = code,
                    deviceLimit = limitMeta,
                    pendingApproval = pendingMeta,
                )
            }
        } catch (t: Throwable) {
            CoreResult(ok = false, error = "解析核心返回失败: ${t.message}", code = "parse_error")
        }
    }

    private suspend fun <T> call(
        method: String,
        payload: JSONObject = JSONObject(),
        parser: (JSONObject) -> T,
    ): CoreResult<T> = withContext(Dispatchers.IO) {
        try {
            val raw = invoker(method, payload.toString())
            parseEnvelope(raw, parser)
        } catch (t: Throwable) {
            CoreResult(ok = false, error = t.message ?: "核心调用失败", code = "bridge_error")
        }
    }

    private fun CloudDevice.toJson(): JSONObject = JSONObject().apply {
        put("base", base)
        put("token", token)
        put("library", library)
    }

    suspend fun version(): CoreResult<String> = call("version") {
        it.optString("version", "1.0.0")
    }

    suspend fun parseLyrics(
        lrc: String = "",
        translation: String = "",
        yrc: String = "",
    ): CoreResult<List<LyricLine>> {
        val req = JSONObject().apply {
            put("lrc", lrc)
            put("translation", translation)
            put("yrc", yrc)
        }
        return call("lyrics.parse", req) { data ->
            val arr = data.optJSONArray("lines") ?: JSONArray()
            List(arr.length()) { i ->
                val obj = arr.getJSONObject(i)
                val wordsArr = obj.optJSONArray("words")
                val words = if (wordsArr != null) {
                    List(wordsArr.length()) { j ->
                        val w = wordsArr.getJSONObject(j)
                        LyricWord(
                            text = w.optString("text", ""),
                            startMs = w.optLong("startMs", 0L),
                            endMs = w.optLong("endMs", 0L),
                        )
                    }
                } else emptyList()
                LyricLine(
                    startMs = obj.optLong("startMs", 0L),
                    endMs = obj.optLong("endMs", 0L),
                    text = obj.optString("text", ""),
                    translation = obj.optString("translation", ""),
                    roman = obj.optString("roman", ""),
                    timed = obj.optBoolean("timed", false),
                    words = words,
                )
            }
        }
    }

    suspend fun trackIdentity(
        sourceId: String = "",
        sourceKey: String = "",
        localPath: String = "",
    ): CoreResult<String> {
        val req = JSONObject().apply {
            put("sourceId", sourceId)
            put("sourceKey", sourceKey)
            put("localPath", localPath)
        }
        return call("track.identity", req) { it.optString("identityKey", "") }
    }

    suspend fun parsePlaylistImport(input: String, name: String = ""): CoreResult<PlaylistImportPreview> {
        val req = JSONObject().apply {
            put("input", input)
            put("name", name)
        }
        return call("playlist.parse", req) { data ->
            val entriesArr = data.optJSONArray("entries") ?: JSONArray()
            val entries = List(entriesArr.length()) { i ->
                val e = entriesArr.getJSONObject(i)
                val artArr = e.optJSONArray("artists") ?: JSONArray()
                val artists = List(artArr.length()) { j -> artArr.optString(j, "") }.filter { it.isNotBlank() }
                PlaylistImportEntry(
                    pos = e.optInt("pos", i + 1),
                    title = e.optString("title", ""),
                    artists = artists,
                    album = e.optString("album", ""),
                    durationMs = e.optLong("durationMs", 0L),
                    sourceId = e.optString("sourceId", ""),
                    sourceKey = e.optString("sourceKey", ""),
                )
            }
            val dupArr = data.optJSONArray("duplicates") ?: JSONArray()
            var dupCount = 0
            for (i in 0 until dupArr.length()) {
                dupCount += dupArr.getJSONObject(i).optInt("count", 0)
            }
            val missArr = data.optJSONArray("missing") ?: JSONArray()
            val warnArr = data.optJSONArray("warnings") ?: JSONArray()
            val warnings = List(warnArr.length()) { i -> warnArr.optString(i, "") }.filter { it.isNotBlank() }
            PlaylistImportPreview(
                name = data.optString("name", name.ifBlank { "导入歌单" }),
                format = data.optString("format", "txt"),
                entries = entries,
                duplicateCount = dupCount,
                missingCount = missArr.length(),
                warnings = warnings,
            )
        }
    }

    suspend fun newCloudId(): CoreResult<String> = call("cloud.new_id") { it.optString("id", "") }

    suspend fun pair(invite: String, deviceName: String): CoreResult<PairOutcome> {
        val req = JSONObject().apply {
            put("invite", invite)
            put("deviceName", deviceName)
            put("platform", "android")
        }
        return call("cloud.pair", req) { data ->
            PairOutcome(
                device = CloudDevice(
                    base = data.optString("base", ""),
                    token = data.optString("token", ""),
                    library = data.optString("library", ""),
                ),
                firstJoin = data.optBoolean("firstJoin", false),
                canSetPassword = data.optBoolean("canSetPassword", false),
                hasPassword = data.optBoolean("hasPassword", false),
                nickname = data.optString("nickname", ""),
                username = data.optString("username", ""),
            )
        }
    }

    suspend fun login(
        base: String,
        username: String,
        password: String,
        deviceName: String,
    ): CoreResult<CloudDevice> {
        val req = JSONObject().apply {
            put("base", base)
            put("username", username)
            put("password", password)
            put("deviceName", deviceName)
            put("platform", "android")
        }
        return call("cloud.login", req) { data ->
            CloudDevice(
                base = data.optString("base", base),
                token = data.optString("token", ""),
                library = data.optString("library", ""),
            )
        }
    }

    suspend fun pollApproval(base: String, pollToken: String): CoreResult<ApprovalPollOutcome> {
        val req = JSONObject().apply {
            put("base", base)
            put("pollToken", pollToken)
        }
        return call("cloud.poll_approval", req) { data ->
            ApprovalPollOutcome(
                status = data.optString("status", "pending"),
                approvalMode = data.optString("approvalMode", ""),
                expires = data.optLong("expires", 0L),
                token = data.optString("token", ""),
                library = data.optString("library", ""),
            )
        }
    }

    private fun parseApproval(obj: JSONObject): ApprovalRequestInfo = ApprovalRequestInfo(
        id = obj.optString("id", ""),
        kind = obj.optString("kind", ""),
        owner = obj.optString("owner", ""),
        userName = obj.optString("userName", ""),
        nickname = obj.optString("nickname", ""),
        status = obj.optString("status", ""),
        approverScope = obj.optString("approverScope", ""),
        deviceName = obj.optString("deviceName", ""),
        platform = obj.optString("platform", ""),
        currentDevices = obj.optInt("currentDevices", 0),
        deviceLimit = obj.optInt("deviceLimit", 0),
        requestedLimit = obj.optInt("requestedLimit", 0),
        reason = obj.optString("reason", ""),
        createdAt = obj.optLong("createdAt", 0L),
        expiresAt = obj.optLong("expiresAt", 0L),
    )

    suspend fun accountInfo(device: CloudDevice): CoreResult<AccountProfile> {
        val req = JSONObject().apply { put("device", device.toJson()) }
        return call("cloud.account_info", req) { data ->
            val pendArr = data.optJSONArray("pendingApprovals") ?: JSONArray()
            val pending = List(pendArr.length()) { i -> parseApproval(pendArr.getJSONObject(i)) }
            AccountProfile(
                userId = data.optString("userId", ""),
                nickname = data.optString("nickname", ""),
                username = data.optString("username", ""),
                hasPassword = data.optBoolean("hasPassword", false),
                admin = data.optBoolean("admin", false),
                joinedAt = data.optLong("joinedAt", 0L),
                deviceLimit = data.optInt("deviceLimit", 2),
                deviceCount = data.optInt("deviceCount", 0),
                onlineCount = data.optInt("onlineCount", 0),
                approvalMode = data.optString("approvalMode", "device"),
                allowSelfRemove = data.optBoolean("allowSelfRemove", true),
                allowPassword = data.optBoolean("allowPassword", true),
                currentDeviceHash = data.optString("currentDeviceHash", ""),
                currentDeviceName = data.optString("currentDeviceName", ""),
                pendingApprovals = pending,
            )
        }
    }

    suspend fun updateNickname(device: CloudDevice, nickname: String): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("nickname", nickname)
        }
        return call("cloud.update_nickname", req) { it.optBoolean("updated", true) }
    }

    suspend fun setInitialPassword(
        device: CloudDevice,
        username: String,
        password: String,
        nickname: String = "",
    ): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("username", username)
            put("password", password)
            put("nickname", nickname)
        }
        return call("cloud.set_initial_password", req) { it.optBoolean("updated", true) }
    }

    suspend fun changePassword(
        device: CloudDevice,
        currentPassword: String,
        newPassword: String,
    ): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("currentPassword", currentPassword)
            put("newPassword", newPassword)
        }
        return call("cloud.change_password", req) { it.optBoolean("updated", true) }
    }

    suspend fun resetPasswordWithCode(
        base: String,
        username: String,
        resetCode: String,
        newPassword: String,
    ): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("base", base)
            put("username", username)
            put("resetCode", resetCode)
            put("newPassword", newPassword)
        }
        return call("cloud.reset_password", req) { it.optBoolean("reset", true) }
    }

    suspend fun myDevices(device: CloudDevice): CoreResult<List<AuthorizedDevice>> {
        val req = JSONObject().apply { put("device", device.toJson()) }
        return call("cloud.my_devices", req) { data ->
            val arr = data.optJSONArray("devices") ?: JSONArray()
            List(arr.length()) { i ->
                val d = arr.getJSONObject(i)
                AuthorizedDevice(
                    hash = d.optString("Hash", d.optString("hash", "")),
                    name = d.optString("Name", d.optString("name", "")),
                    current = d.optBoolean("Current", d.optBoolean("current", false)),
                    platform = d.optString("platform", ""),
                    createdAt = d.optLong("createdAt", 0L),
                    lastSeenAt = d.optLong("lastSeenAt", 0L),
                    online = d.optBoolean("online", false),
                )
            }
        }
    }

    suspend fun renameDevice(device: CloudDevice, hash: String, name: String): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("hash", hash)
            put("name", name)
        }
        return call("cloud.rename_device", req) { it.optBoolean("renamed", true) }
    }

    suspend fun removeDevice(device: CloudDevice, hash: String): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("hash", hash)
        }
        return call("cloud.remove_device", req) { it.optBoolean("removed", true) }
    }

    suspend fun inviteDevice(device: CloudDevice): CoreResult<DevicePairingInvite> {
        val req = JSONObject().apply { put("device", device.toJson()) }
        return call("cloud.invite_device", req) { data ->
            DevicePairingInvite(
                link = data.optString("Link", data.optString("link", "")),
                code = data.optString("Code", data.optString("code", "")),
                expires = data.optLong("Expires", data.optLong("expires", 0L)),
            )
        }
    }

    suspend fun logout(device: CloudDevice): CoreResult<Boolean> {
        val req = JSONObject().apply { put("device", device.toJson()) }
        return call("cloud.logout", req) { it.optBoolean("loggedOut", true) }
    }

    suspend fun resolveApproval(device: CloudDevice, approvalId: String, approve: Boolean): CoreResult<Boolean> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("approvalId", approvalId)
            put("approve", approve)
        }
        return call("cloud.resolve_approval", req) { it.optBoolean("resolved", true) }
    }

    suspend fun requestQuotaIncrease(
        device: CloudDevice,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> {
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("requestedLimit", requestedLimit)
            put("reason", reason)
        }
        return call("cloud.request_quota", req) { parseApproval(it) }
    }

    suspend fun requestQuotaWithLogin(
        base: String,
        username: String,
        password: String,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> {
        val req = JSONObject().apply {
            put("base", base)
            put("username", username)
            put("password", password)
            put("requestedLimit", requestedLimit)
            put("reason", reason)
        }
        return call("cloud.request_quota_login", req) { parseApproval(it) }
    }

    suspend fun exchange(
        device: CloudDevice,
        after: Long,
        changes: List<CloudChange>,
    ): CoreResult<ExchangeOutcome> {
        val arr = JSONArray()
        for (c in changes) {
            arr.put(JSONObject().apply {
                put("ID", c.id)
                put("Kind", c.kind)
                put("List", c.list)
                if (c.name.isNotEmpty()) put("Name", c.name)
                if (c.song != null) {
                    put("Song", JSONObject().apply {
                        put("Source", c.song.source)
                        put("Key", c.song.key)
                        put("Title", c.song.title)
                        put("Artist", c.song.artist)
                        put("Album", c.song.album)
                        put("Duration", c.song.duration)
                    })
                }
            })
        }
        val req = JSONObject().apply {
            put("device", device.toJson())
            put("after", after)
            put("changes", arr)
        }
        return call("cloud.exchange", req) { data ->
            val outArr = data.optJSONArray("Changes") ?: JSONArray()
            val list = List(outArr.length()) { i ->
                val c = outArr.getJSONObject(i)
                val s = c.optJSONObject("Song")
                val song = if (s != null && s.optString("Key", "").isNotEmpty()) {
                    CloudSong(
                        source = s.optString("Source", ""),
                        key = s.optString("Key", ""),
                        title = s.optString("Title", ""),
                        artist = s.optString("Artist", ""),
                        album = s.optString("Album", ""),
                        duration = s.optLong("Duration", 0L),
                    )
                } else null
                CloudChange(
                    id = c.optString("ID", ""),
                    kind = c.optString("Kind", ""),
                    list = c.optString("List", ""),
                    name = c.optString("Name", ""),
                    song = song,
                )
            }
            ExchangeOutcome(
                after = data.optLong("After", after),
                changes = list,
            )
        }
    }

    private fun parseSourcePreview(data: JSONObject): SourcePackPreview {
        val permsArr = data.optJSONArray("permissions") ?: JSONArray()
        val perms = List(permsArr.length()) { i -> permsArr.optString(i, "") }.filter { it.isNotBlank() }
        val sourcesArr = data.optJSONArray("sources") ?: JSONArray()
        val names = List(sourcesArr.length()) { i ->
            sourcesArr.getJSONObject(i).optString("name", "未命名音源")
        }
        return SourcePackPreview(
            id = data.optString("id", ""),
            version = data.optString("version", ""),
            format = data.optInt("format", 1),
            origin = data.optString("origin", ""),
            permissions = perms,
            fingerprint = data.optString("fingerprint", ""),
            subscription = data.optString("subscription", ""),
            sourcesJson = sourcesArr.toString(),
            sourceNames = names,
        )
    }

    suspend fun previewSourceUrl(url: String): CoreResult<SourcePackPreview> {
        val req = JSONObject().apply { put("url", url) }
        return call("source.preview_url", req) { parseSourcePreview(it) }
    }

    suspend fun previewSourceBytes(content: String): CoreResult<SourcePackPreview> {
        val req = JSONObject().apply { put("content", content) }
        return call("source.preview_bytes", req) { parseSourcePreview(it) }
    }

    suspend fun searchDeclarativeSources(
        query: String,
        sourcesJsonArray: String,
    ): CoreResult<List<RemoteTrack>> {
        val req = JSONObject().apply {
            put("query", query)
            put("sources", JSONArray(sourcesJsonArray))
        }
        return call("source.search", req) { data ->
            val arr = data.optJSONArray("tracks") ?: JSONArray()
            List(arr.length()) { i ->
                val tr = arr.getJSONObject(i)
                val artArr = tr.optJSONArray("artists") ?: JSONArray()
                val artists = List(artArr.length()) { j -> artArr.optString(j, "") }.filter { it.isNotBlank() }
                RemoteTrack(
                    id = tr.optLong("id", 0L),
                    sourceId = tr.optString("sourceId", ""),
                    key = tr.optString("key", ""),
                    title = tr.optString("title", ""),
                    artists = artists,
                    album = tr.optString("album", ""),
                    durationMs = tr.optLong("durationMs", 0L),
                    coverUrl = tr.optString("coverUrl", ""),
                    codec = tr.optString("codec", ""),
                    bitrate = tr.optInt("bitrate", 0),
                    rawJson = tr.toString(),
                )
            }
        }
    }

    suspend fun resolveDeclarativeStream(
        trackJson: String,
        sourcesJsonArray: String,
    ): CoreResult<ResolvedStream> {
        val req = JSONObject().apply {
            put("track", JSONObject(trackJson))
            put("sources", JSONArray(sourcesJsonArray))
        }
        return call("source.resolve", req) { data ->
            ResolvedStream(
                url = data.optString("url", ""),
                format = data.optString("format", ""),
                size = data.optLong("size", 0L),
                durationMs = data.optLong("durationMs", 0L),
                sourceName = data.optString("sourceName", ""),
                downloadable = data.optBoolean("downloadable", false),
            )
        }
    }

    suspend fun fetchDeclarativeLyrics(
        trackJson: String,
        sourcesJsonArray: String,
    ): CoreResult<String> {
        val req = JSONObject().apply {
            put("track", JSONObject(trackJson))
            put("sources", JSONArray(sourcesJsonArray))
        }
        return call("source.lyrics", req) { it.optString("lrc", "") }
    }
}
