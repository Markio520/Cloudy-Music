package com.markio520.cloudymusic.core

import java.util.Base64
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject

data class OrderSong(val source: String, val key: String)
data class OrderUpdate(val id: String, val list: String, val songs: List<OrderSong>)
data class OrderRecord(val list: String, val songs: List<OrderSong>)
/** An order the cloud cannot take, with the reason. */
data class BlockedOrder(val id: String, val reason: String)

/** [used] is how many of the given updates went out or were blocked, null when it was all of them. */
data class OrderExchange(
    val supported: Boolean,
    val after: Long,
    val records: List<OrderRecord>,
    val used: Int? = null,
    val blocked: List<BlockedOrder> = emptyList(),
)

/** [change] as it can be uploaded, or the [reason] why it cannot. */
data class CheckedChange(val change: CloudChange, val reason: String = "")

/**
 * High-level Kotlin facade over the Cloudy Music Go shared core (`libcloudycore.so`).
 * Every call runs off the caller's thread and can be cancelled.
 */
object CloudyCore {

    /** Replaced in tests; the app always goes through [NativeBridge]. */
    @Volatile
    var transport: CoreTransport = NativeBridge

    private val callIds = AtomicLong()

    // Separate local and network pools so slow cloud sync or remote source HTTP calls
    // never starve fast local JNI work (lyrics, text decoding, tag read/write, playlist matching).
    @OptIn(ExperimentalCoroutinesApi::class)
    private val localDispatcher = Dispatchers.IO.limitedParallelism(4)

    @OptIn(ExperimentalCoroutinesApi::class)
    private val networkDispatcher = Dispatchers.IO.limitedParallelism(8)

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

    /**
     * One call to the core. Cancelling the coroutine returns at once and ends the
     * work behind it, network requests included.
     */
    private suspend fun <T> callLocal(
        method: String,
        payload: JSONObject.() -> Unit = {},
        parser: (JSONObject) -> T,
    ): CoreResult<T> = call(localDispatcher, method, payload, parser)

    private suspend fun <T> callNetwork(
        method: String,
        payload: JSONObject.() -> Unit = {},
        parser: (JSONObject) -> T,
    ): CoreResult<T> = call(networkDispatcher, method, payload, parser)

    private suspend fun <T> call(
        dispatcher: CoroutineDispatcher,
        method: String,
        payload: JSONObject.() -> Unit = {},
        parser: (JSONObject) -> T,
    ): CoreResult<T> = withContext(dispatcher) {
        val body = try {
            JSONObject().apply(payload).toString().toByteArray()
        } catch (e: JSONException) {
            return@withContext CoreResult(ok = false, error = "请求内容有误", code = "bad_request")
        }
        val raw = try {
            send(dispatcher, method, body)
        } catch (e: CancellationException) {
            throw e
        } catch (t: Throwable) {
            return@withContext CoreResult(ok = false, error = t.message ?: "核心调用失败", code = "bridge_error")
        }
        parseEnvelope(raw.decodeToString(), parser)
    }

    private suspend fun send(dispatcher: CoroutineDispatcher, method: String, body: ByteArray): ByteArray {
        val carrier = transport
        val id = callIds.incrementAndGet()
        return suspendCancellableCoroutine { waiting ->
            // The core is blocking, so it runs on a thread of its own while this
            // coroutine stays free to be cancelled.
            val work = Runnable {
                if (!waiting.isActive) return@Runnable
                val reply = runCatching { carrier.invoke(id, method, body) }
                waiting.resumeWith(reply)
            }
            waiting.invokeOnCancellation { carrier.cancel(id) }
            dispatcher.dispatch(waiting.context, work)
        }
    }

    private fun CloudDevice.toJson(): JSONObject = JSONObject().apply {
        put("base", base)
        put("token", token)
        put("library", library)
    }

    suspend fun version(): CoreResult<String> = callLocal("version") {
        it.optString("version", "1.0.0")
    }

    /** The HTTP proxy of the current network as host:port, empty for none. */
    suspend fun setProxy(address: String, bypass: List<String>): CoreResult<Boolean> =
        callLocal("net.set_proxy", { put("proxy", address).put("bypass", JSONArray(bypass)) }) { true }

    /** The text of a file, whether it is UTF-8, UTF-16 or GBK. */
    suspend fun decodeText(bytes: ByteArray): CoreResult<String> =
        callLocal("text.decode", { put("base64", bytes.toBase64()) }) { it.optString("text") }

    /**
     * Reads lyrics of any kind: LRC, word-timed LRC, YRC or plain text, with a
     * translation on the same time stamps. What kind [text] is, is told here only.
     */
    suspend fun parseLyrics(text: String): CoreResult<ParsedLyrics> =
        callLocal("lyrics.parse", { put("text", text) }, ::parseLyricsReply)

    /** For a source that sends the original, the translation and the word times apart. */
    suspend fun parseLyrics(lrc: String, translation: String, yrc: String): CoreResult<ParsedLyrics> {
        val req: JSONObject.() -> Unit = {
            put("lrc", lrc)
            put("translation", translation)
            put("yrc", yrc)
        }
        return callLocal("lyrics.parse", req, ::parseLyricsReply)
    }

    private fun parseLyricsReply(data: JSONObject): ParsedLyrics {
        val arr = data.optJSONArray("lines") ?: JSONArray()
        val lines = List(arr.length()) { i ->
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
        return ParsedLyrics(lines, data.optBoolean("plain"))
    }

    /** The tags of an open file. [fd] stays open and stays the caller's. */
    suspend fun readTrackTags(fd: Int, fileName: String): CoreResult<TrackTags> {
        val req: JSONObject.() -> Unit = {
            put("fd", fd)
            put("fileName", fileName)
        }
        return callLocal("track.read_tags", req) { data ->
            TrackTags(
                title = data.optString("title"),
                artist = data.optString("artist"),
                albumArtist = data.optString("albumArtist"),
                album = data.optString("album"),
                durationMs = data.optLong("durationMs"),
                track = data.optInt("track"),
                disc = data.optInt("disc"),
                lyrics = data.optString("lyrics"),
            )
        }
    }

    suspend fun trackIdentity(
        sourceId: String = "",
        sourceKey: String = "",
        localPath: String = "",
    ): CoreResult<String> {
        val req: JSONObject.() -> Unit = {
            put("sourceId", sourceId)
            put("sourceKey", sourceKey)
            put("localPath", localPath)
        }
        return callLocal("track.identity", req) { it.optString("identityKey", "") }
    }

    /** Edit mode keeps unrelated metadata and the original artwork unless a new cover is supplied. */
    suspend fun writeTrackTags(
        path: String, extension: String, title: String, artist: String, album: String,
        lyrics: String = "", coverPath: String = "", year: Int = 0, trackNumber: Int = 0,
        edit: Boolean = false, totalTrackCount: Int = 0,
        preserveYear: Boolean = false, preserveTrack: Boolean = false,
    ): CoreResult<Unit> {
        val req: JSONObject.() -> Unit = {
            put("path", path)
            put("extension", extension)
            put("title", title)
            put("artist", artist)
            put("album", album)
            put("lyrics", lyrics)
            put("coverPath", coverPath)
            put("year", year)
            put("trackNumber", trackNumber)
            put("totalTrackCount", totalTrackCount)
            put("edit", edit)
            put("preserveYear", preserveYear)
            put("preserveTrack", preserveTrack)
        }
        return callLocal("track.write_tags", req) { }
    }

    private fun parseImportEntries(rows: JSONArray?): List<PlaylistImportEntry> = rows.mapObjects { e ->
        PlaylistImportEntry(
            pos = e.optInt("pos"),
            title = e.optString("title"),
            artists = e.optJSONArray("artists").strings(),
            album = e.optString("album"),
            durationMs = e.optLong("durationMs"),
            sourceId = e.optString("sourceId"),
            sourceKey = e.optString("sourceKey"),
            path = e.optString("path"),
            raw = e.optString("raw"),
            alternates = e.optJSONArray("alternates").mapObjects {
                TitleReading(it.optString("title"), it.optJSONArray("artists").strings())
            },
        )
    }

    suspend fun parsePlaylistImport(input: String, name: String = ""): CoreResult<PlaylistImportPreview> {
        val req: JSONObject.() -> Unit = {
            put("input", input)
            put("name", name)
        }
        return callLocal("playlist.parse", req) { parsePlaylistReply(it, name) }
    }

    /** Reads a playlist file as it is on disk, xlsx and GBK text included. */
    suspend fun parsePlaylistFile(bytes: ByteArray, fileName: String, name: String = ""): CoreResult<PlaylistImportPreview> {
        val req: JSONObject.() -> Unit = {
            put("base64", bytes.toBase64())
            put("fileName", fileName)
            put("name", name)
        }
        return callLocal("playlist.parse", req) { parsePlaylistReply(it, name) }
    }

    private fun parsePlaylistReply(data: JSONObject, name: String): PlaylistImportPreview {
        val entries = parseImportEntries(data.optJSONArray("entries"))
        val repeated = data.optJSONArray("duplicates").mapObjects { d ->
            val at = d.optJSONArray("positions") ?: JSONArray()
            List(at.length()) { at.getInt(it) }
        }
        val missing = data.optJSONArray("missing").mapObjects { it.optInt("pos") }
        return PlaylistImportPreview(
            name = data.optString("name").ifBlank { name.ifBlank { "导入歌单" } },
            format = data.optString("format", "txt"),
            entries = entries,
            duplicateCount = data.optJSONArray("duplicates").mapObjects { it.optInt("count") }.sum(),
            missingCount = missing.size,
            warnings = data.optJSONArray("warnings").strings(),
            repeatedPositions = repeated,
            missingPositions = missing,
        )
    }

    /**
     * Finds each entry of an import among [tracks], by one set of rules for title,
     * artists, versions, length and file name. The result has one item per entry.
     */
    suspend fun matchPlaylist(
        entries: List<PlaylistImportEntry>,
        tracks: List<LibrarySong>,
    ): CoreResult<List<PlaylistMatch>> {
        val req: JSONObject.() -> Unit = {
            put("entries", JSONArray().apply {
                for (e in entries) put(JSONObject().apply {
                    put("title", e.title)
                    put("artists", JSONArray(e.artists))
                    put("album", e.album)
                    put("durationMs", e.durationMs)
                    put("sourceId", e.sourceId)
                    put("sourceKey", e.sourceKey)
                    put("path", e.path)
                    put("alternates", JSONArray().apply {
                        for (r in e.alternates) put(JSONObject().put("title", r.title).put("artists", JSONArray(r.artists)))
                    })
                })
            })
            put("tracks", JSONArray().apply {
                for (t in tracks) put(JSONObject().apply {
                    put("sourceId", t.sourceId)
                    put("sourceKey", t.sourceKey)
                    put("title", t.title)
                    put("artist", t.artist)
                    put("album", t.album)
                    put("durationMs", t.durationMs)
                    put("path", t.path)
                })
            })
        }
        return callLocal("playlist.match", req) { data ->
            data.optJSONArray("matches").mapObjects { m ->
                val found = m.optJSONArray("tracks") ?: JSONArray()
                PlaylistMatch(m.optString("status"), List(found.length()) { found.getInt(it) }, m.optInt("reading"))
            }
        }
    }

    private fun ByteArray.toBase64(): String = Base64.getEncoder().encodeToString(this)

    private fun JSONArray?.strings(): List<String> =
        if (this == null) emptyList() else List(length()) { optString(it) }.filter { it.isNotBlank() }

    private fun <T> JSONArray?.mapObjects(read: (JSONObject) -> T): List<T> =
        if (this == null) emptyList() else List(length()) { read(getJSONObject(it)) }

    /** [count] new ids at once, for changes that belong together. */
    suspend fun newCloudIds(count: Int): CoreResult<List<String>> =
        callLocal("cloud.new_ids", { put("count", count) }) { it.optJSONArray("ids").strings() }

    suspend fun pair(invite: String, deviceName: String): CoreResult<PairOutcome> {
        val req: JSONObject.() -> Unit = {
            put("invite", invite)
            put("deviceName", deviceName)
            put("platform", "android")
        }
        return callNetwork("cloud.pair", req) { data ->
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
        val req: JSONObject.() -> Unit = {
            put("base", base)
            put("username", username)
            put("password", password)
            put("deviceName", deviceName)
            put("platform", "android")
        }
        return callNetwork("cloud.login", req) { data ->
            CloudDevice(
                base = data.optString("base", base),
                token = data.optString("token", ""),
                library = data.optString("library", ""),
            )
        }
    }

    suspend fun pollApproval(base: String, pollToken: String): CoreResult<ApprovalPollOutcome> {
        val req: JSONObject.() -> Unit = {
            put("base", base)
            put("pollToken", pollToken)
        }
        return callNetwork("cloud.poll_approval", req) { data ->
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
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.account_info", req) { data ->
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
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("nickname", nickname)
        }
        return callNetwork("cloud.update_nickname", req) { it.optBoolean("updated", true) }
    }

    suspend fun setInitialPassword(
        device: CloudDevice,
        username: String,
        password: String,
        nickname: String = "",
    ): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("username", username)
            put("password", password)
            put("nickname", nickname)
        }
        return callNetwork("cloud.set_initial_password", req) { it.optBoolean("updated", true) }
    }

    suspend fun changePassword(
        device: CloudDevice,
        currentPassword: String,
        newPassword: String,
    ): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("currentPassword", currentPassword)
            put("newPassword", newPassword)
        }
        return callNetwork("cloud.change_password", req) { it.optBoolean("updated", true) }
    }

    suspend fun resetPasswordWithCode(
        base: String,
        username: String,
        resetCode: String,
        newPassword: String,
    ): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = {
            put("base", base)
            put("username", username)
            put("resetCode", resetCode)
            put("newPassword", newPassword)
        }
        return callNetwork("cloud.reset_password", req) { it.optBoolean("reset", true) }
    }

    suspend fun myDevices(device: CloudDevice): CoreResult<List<AuthorizedDevice>> {
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.my_devices", req) { data ->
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
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("hash", hash)
            put("name", name)
        }
        return callNetwork("cloud.rename_device", req) { it.optBoolean("renamed", true) }
    }

    suspend fun removeDevice(device: CloudDevice, hash: String): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("hash", hash)
        }
        return callNetwork("cloud.remove_device", req) { it.optBoolean("removed", true) }
    }

    suspend fun inviteDevice(device: CloudDevice): CoreResult<DevicePairingInvite> {
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.invite_device", req) { data ->
            DevicePairingInvite(
                link = data.optString("Link", data.optString("link", "")),
                code = data.optString("Code", data.optString("code", "")),
                expires = data.optLong("Expires", data.optLong("expires", 0L)),
            )
        }
    }

    suspend fun logout(device: CloudDevice): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.logout", req) { it.optBoolean("loggedOut", true) }
    }

    suspend fun resolveApproval(device: CloudDevice, approvalId: String, approve: Boolean): CoreResult<Boolean> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("approvalId", approvalId)
            put("approve", approve)
        }
        return callNetwork("cloud.resolve_approval", req) { it.optBoolean("resolved", true) }
    }

    suspend fun requestQuotaIncrease(
        device: CloudDevice,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("requestedLimit", requestedLimit)
            put("reason", reason)
        }
        return callNetwork("cloud.request_quota", req) { parseApproval(it) }
    }

    suspend fun requestQuotaWithLogin(
        base: String,
        username: String,
        password: String,
        requestedLimit: Int,
        reason: String,
    ): CoreResult<ApprovalRequestInfo> {
        val req: JSONObject.() -> Unit = {
            put("base", base)
            put("username", username)
            put("password", password)
            put("requestedLimit", requestedLimit)
            put("reason", reason)
        }
        return callNetwork("cloud.request_quota_login", req) { parseApproval(it) }
    }

    suspend fun exchange(
        device: CloudDevice,
        after: Long,
        changes: List<CloudChange>,
    ): CoreResult<ExchangeOutcome> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("after", after)
            put("changes", changesToJson(changes))
        }
        return callNetwork("cloud.exchange", req) { data ->
            val changes = data.optJSONArray("Changes") ?: JSONArray()
            ExchangeOutcome(data.optLong("After", after), List(changes.length()) { parseChange(changes.getJSONObject(it)) })
        }
    }

    /** Repairs what can be repaired in the names of songs and says why the cloud would refuse the rest. */
    suspend fun checkChanges(changes: List<CloudChange>): CoreResult<List<CheckedChange>> =
        callLocal("cloud.check_changes", { put("changes", changesToJson(changes)) }) { data ->
            val results = data.getJSONArray("results")
            List(results.length()) { i ->
                val r = results.getJSONObject(i)
                CheckedChange(parseChange(r.getJSONObject("change")), r.optString("reason"))
            }
        }

    private fun changesToJson(changes: List<CloudChange>) = JSONArray().apply {
        for (c in changes) {
            put(JSONObject().apply {
                put("ID", c.id)
                put("Kind", c.kind)
                put("List", c.list)
                if (c.name.isNotEmpty()) put("Name", c.name)
                c.song?.let { song ->
                    put("Song", JSONObject().apply {
                        put("Source", song.source)
                        put("Key", song.key)
                        put("Title", song.title)
                        put("Artist", song.artist)
                        put("Album", song.album)
                        put("Duration", song.duration)
                    })
                }
            })
        }
    }

    private fun parseChange(c: JSONObject) = CloudChange(
        id = c.optString("ID", ""),
        kind = c.optString("Kind", ""),
        list = c.optString("List", ""),
        name = c.optString("Name", ""),
        song = parseCloudSong(c.optJSONObject("Song")),
    )

    suspend fun exchangeOrder(
        device: CloudDevice,
        after: Long,
        updates: List<OrderUpdate>,
    ): CoreResult<OrderExchange> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("after", after)
            put("updates", JSONArray().apply {
                for (update in updates) {
                    val songs = JSONArray()
                    for (song in update.songs) {
                        songs.put(JSONObject().put("source", song.source).put("key", song.key))
                    }
                    put(JSONObject().put("id", update.id).put("list", update.list)
                        .put("baseVersion", after).put("songs", songs))
                }
            })
        }
        return callNetwork("cloud.exchange_order", req) { data ->
            val records = data.optJSONArray("records") ?: JSONArray()
            val blocked = data.optJSONArray("blocked") ?: JSONArray()
            val exchanged = OrderExchange(data.getBoolean("supported"), data.optLong("after", after), List(records.length()) { i ->
                val rec = records.getJSONObject(i)
                val songs = rec.optJSONArray("songs") ?: JSONArray()
                OrderRecord(rec.getString("list"), List(songs.length()) { j ->
                    val s = songs.getJSONObject(j)
                    OrderSong(s.getString("source"), s.getString("key"))
                })
            })
            exchanged.copy(used = data.optInt("used", updates.size), blocked = List(blocked.length()) { i ->
                blocked.getJSONObject(i).let { BlockedOrder(it.getString("id"), it.getString("reason")) }
            })
        }
    }

    private fun parseCloudSong(obj: JSONObject?): CloudSong? {
        if (obj == null) return null
        val key = obj.optString("Key", obj.optString("key", ""))
        if (key.isBlank()) return null
        return CloudSong(
            source = obj.optString("Source", obj.optString("source", "")),
            key = key,
            title = obj.optString("Title", obj.optString("title", "")),
            artist = obj.optString("Artist", obj.optString("artist", "")),
            album = obj.optString("Album", obj.optString("album", "")),
            duration = obj.optLong("Duration", obj.optLong("duration", 0L)),
        )
    }

    private fun parseExtrasOutcome(data: JSONObject, fallbackAfter: Long): CloudExtrasOutcome {
        val histObj = data.optJSONObject("history")
        val history = histObj?.let { h ->
            val arr = h.optJSONArray("songs") ?: JSONArray()
            val songs = buildList {
                for (i in 0 until arr.length()) {
                    parseCloudSong(arr.optJSONObject(i))?.let { add(it) }
                }
            }
            CloudHistoryExtra(songs = songs, updatedAt = h.optLong("updatedAt", 0L))
        }
        val progObj = data.optJSONObject("progress")
        val progress = progObj?.let { p ->
            parseCloudSong(p.optJSONObject("song"))?.let { song ->
                CloudProgressExtra(
                    song = song,
                    positionMs = p.optLong("positionMs", 0L),
                    updatedAt = p.optLong("updatedAt", 0L),
                    deviceName = p.optString("deviceName", ""),
                )
            }
        }
        val queueObj = data.optJSONObject("queue")
        val queue = queueObj?.let { q ->
            val arr = q.optJSONArray("songs") ?: JSONArray()
            val songs = buildList {
                for (i in 0 until arr.length()) {
                    parseCloudSong(arr.optJSONObject(i))?.let { add(it) }
                }
            }
            CloudQueueExtra(
                songs = songs,
                index = q.optInt("index", 0),
                positionMs = q.optLong("positionMs", 0L),
                updatedAt = q.optLong("updatedAt", 0L),
            )
        }
        val offObj = data.optJSONObject("lyricOffset")
        val lyricOffset = offObj?.let { l ->
            val mapObj = l.optJSONObject("offsets") ?: JSONObject()
            val map = linkedMapOf<String, Int>()
            val it = mapObj.keys()
            while (it.hasNext()) {
                val k = it.next()
                map[k] = mapObj.optInt(k, 0)
            }
            CloudLyricOffsetExtra(offsets = map, updatedAt = l.optLong("updatedAt", 0L))
        }
        return CloudExtrasOutcome(
            supported = data.optBoolean("supported", false),
            after = data.optLong("after", fallbackAfter),
            history = history,
            progress = progress,
            queue = queue,
            lyricOffset = lyricOffset,
            origin = data.optJSONObject("origin")?.let { o ->
                o.keys().asSequence().associateWith { kind ->
                    o.getJSONObject(kind).let { CloudExtraOrigin(it.optLong("age"), it.optBoolean("own")) }
                }
            }.orEmpty(),
        )
    }

    private fun parseProfile(obj: JSONObject?): CloudProfile? {
        if (obj == null) return null
        val prefsObj = obj.optJSONObject("Preferences") ?: obj.optJSONObject("preferences")
        val prefs = prefsObj?.let { p ->
            CloudProfilePreferences(
                appearance = p.optString("Appearance", p.optString("appearance", "")),
                motion = p.optString("Motion", p.optString("motion", "")),
                liquidGlass = p.optBoolean("LiquidGlass", p.optBoolean("liquidGlass", false)),
                globalGlass = p.optBoolean("GlobalGlass", p.optBoolean("globalGlass", false)),
                sidebarGlass = p.optBoolean("SidebarGlass", p.optBoolean("sidebarGlass", false)),
                mainGlass = p.optBoolean("MainGlass", p.optBoolean("mainGlass", false)),
                glassPanels = p.optBoolean("GlassPanels", p.optBoolean("glassPanels", false)),
                lyricTrans = p.optBoolean("LyricTrans", p.optBoolean("lyricTrans", true)),
                lyricBlur = p.optBoolean("LyricBlur", p.optBoolean("lyricBlur", false)),
                lyricDisplayMode = p.optString("LyricDisplayMode"),
            )
        }
        val srcArr = obj.optJSONArray("Sources") ?: obj.optJSONArray("sources")
        val sources = srcArr?.let { arr ->
            List(arr.length()) { i ->
                val s = arr.getJSONObject(i)
                val chArr = s.optJSONArray("Children") ?: s.optJSONArray("children") ?: JSONArray()
                val children = List(chArr.length()) { j ->
                    val c = chArr.getJSONObject(j)
                    CloudProfileChild(
                        id = c.optString("ID", c.optString("id", "")),
                        enabled = c.optBoolean("Enabled", c.optBoolean("enabled", false)),
                    )
                }
                CloudProfileSource(
                    id = s.optString("ID", s.optString("id", "")),
                    fingerprint = s.optString("Fingerprint", s.optString("fingerprint", "")),
                    enabled = s.optBoolean("Enabled", s.optBoolean("enabled", false)),
                    children = children,
                )
            }
        }
        return CloudProfile(
            version = obj.optLong("Version", obj.optLong("version", 0L)),
            preferences = prefs,
            sources = sources,
        )
    }

    suspend fun exchangeExtras(
        device: CloudDevice,
        after: Long,
        items: List<CloudExtraUploadItem> = emptyList(),
        cursors: Map<String, Long> = emptyMap(),
    ): CoreResult<CloudExtrasOutcome> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("after", after)
            put("items", JSONArray().apply {
                for (item in items) {
                    put(JSONObject().apply {
                        put("kind", item.kind)
                        put("updatedAt", item.updatedAt)
                        if (item.clear) put("clear", true)
                        put("payload", JSONObject(item.payloadJson))
                    })
                }
            })
            if (cursors.isNotEmpty()) {
                put("cursors", JSONObject().apply {
                    for ((k, v) in cursors) put(k, v)
                })
            }
        }
        return callNetwork("cloud.exchange_extras", req) { parseExtrasOutcome(it, after) }
    }

    suspend fun syncImports(
        device: CloudDevice,
        playlists: List<String>,
        lists: Map<String, ImportManifest>,
        cursorJson: String,
    ): CoreResult<ImportsOutcome> {
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("playlists", JSONArray(playlists))
            put("lists", JSONObject().apply {
                for ((id, li) in lists) put(id, JSONObject().put("kind", li.kind).put("platform", li.platform)
                    .put("originId", li.originId).put("rev", li.rev).put("hash", li.hash)
                    .put("entries", JSONArray().apply {
                        for (e in li.entries) put(JSONObject().put("pos", e.pos).put("title", e.title)
                            .put("artists", JSONArray(e.artists)).put("album", e.album).put("durationMs", e.durationMs)
                            .put("sourceId", e.sourceId).put("sourceKey", e.sourceKey))
                    }))
            })
            if (cursorJson.isNotEmpty()) put("cursor", JSONObject(cursorJson))
        }
        return callNetwork("cloud.sync_imports", req) { data ->
            val revisions = data.getJSONObject("revisions")
            val newer = data.getJSONObject("lists")
            ImportsOutcome(
                lists = newer.keys().asSequence().associateWith { id ->
                    val li = newer.getJSONObject(id)
                    ImportManifest(
                        li.optString("kind"), li.optString("platform"), li.optString("originId"),
                        li.optLong("rev"), li.optString("hash"), parseImportEntries(li.optJSONArray("entries")),
                    )
                },
                revisions = revisions.keys().asSequence().associateWith { id ->
                    revisions.getJSONObject(id).let { it.getLong("rev") to it.getString("hash") }
                },
                notice = data.optString("notice"),
                cursorJson = data.optJSONObject("cursor")?.toString().orEmpty(),
            )
        }
    }

    suspend fun loadProfile(device: CloudDevice): CoreResult<CloudProfileOutcome> {
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.load_profile", req) { data ->
            CloudProfileOutcome(
                supported = data.optBoolean("supported", false),
                profile = parseProfile(data.optJSONObject("profile")),
            )
        }
    }

    suspend fun saveProfile(device: CloudDevice, profile: CloudProfile): CoreResult<CloudProfileOutcome> {
        val profileJson = JSONObject().apply {
            put("Version", profile.version)
            profile.preferences?.let { p ->
                put("Preferences", JSONObject().apply {
                    put("Appearance", p.appearance)
                    put("Motion", p.motion)
                    put("LiquidGlass", p.liquidGlass)
                    put("GlobalGlass", p.globalGlass)
                    put("SidebarGlass", p.sidebarGlass)
                    put("MainGlass", p.mainGlass)
                    put("GlassPanels", p.glassPanels)
                    put("LyricTrans", p.lyricTrans)
                    put("LyricBlur", p.lyricBlur)
                    if (p.lyricDisplayMode.isNotEmpty()) put("LyricDisplayMode", p.lyricDisplayMode)
                })
            }
            profile.sources?.let { list ->
                put("Sources", JSONArray().apply {
                    for (s in list) {
                        put(JSONObject().apply {
                            put("ID", s.id)
                            put("Fingerprint", s.fingerprint)
                            put("Enabled", s.enabled)
                            put("Children", JSONArray().apply {
                                for (c in s.children) {
                                    put(JSONObject().put("ID", c.id).put("Enabled", c.enabled))
                                }
                            })
                        })
                    }
                })
            }
        }
        val req: JSONObject.() -> Unit = {
            put("device", device.toJson())
            put("profile", profileJson)
        }
        return callNetwork("cloud.save_profile", req) { data ->
            CloudProfileOutcome(
                supported = data.optBoolean("supported", true),
                profile = parseProfile(data.optJSONObject("profile")),
            )
        }
    }

    suspend fun previewRestore(device: CloudDevice): CoreResult<CloudRestorePreview> {
        val req: JSONObject.() -> Unit = { put("device", device.toJson()) }
        return callNetwork("cloud.preview_restore", req) { data ->
            CloudRestorePreview(
                library = data.optString("library", device.library),
                extraFailed = data.optBoolean("extraFailed", false),
                profileFailed = data.optBoolean("profileFailed", false),
                extras = parseExtrasOutcome(data.optJSONObject("extras") ?: JSONObject(), 0L),
                profile = parseProfile(data.optJSONObject("profile")),
            )
        }
    }

    private fun parseSourcePreview(data: JSONObject) = SourcePackPreview(
        id = data.optString("id"),
        version = data.optString("version"),
        format = data.optInt("format", 1),
        origin = data.optString("origin"),
        permissions = data.optJSONArray("permissions").strings(),
        fingerprint = data.optString("fingerprint"),
        subscription = data.optString("subscription"),
        document = data.getString("raw"),
        children = data.optJSONArray("sources").mapObjects { c ->
            SourcePackChild(
                id = c.optString("id"),
                sourceId = c.optString("sourceId"),
                name = c.optString("name").ifBlank { "未命名音源" },
                origin = c.optString("origin"),
                permissions = c.optJSONArray("permissions").strings(),
                codecs = c.optJSONArray("codecs").strings(),
            )
        },
    )

    suspend fun previewSourceUrl(url: String): CoreResult<SourcePackPreview> =
        callNetwork("source.preview_url", { put("url", url) }, ::parseSourcePreview)

    /** Also what checks a stored package again: pass its [SourcePackPreview.document]. */
    suspend fun previewSourceBytes(content: String): CoreResult<SourcePackPreview> =
        callLocal("source.preview_bytes", { put("content", content) }, ::parseSourcePreview)

    private fun packsJson(packs: List<SourcePackSpec>) = JSONArray().apply {
        for (p in packs) put(JSONObject().put("raw", p.document).put("children", JSONArray(p.children)))
    }

    suspend fun searchSources(query: String, packs: List<SourcePackSpec>): CoreResult<List<RemoteTrack>> {
        val req: JSONObject.() -> Unit = {
            put("query", query)
            put("packs", packsJson(packs))
        }
        return callNetwork("source.search", req) { data ->
            data.optJSONArray("tracks").mapObjects { tr ->
                RemoteTrack(
                    id = tr.optLong("id"),
                    sourceId = tr.optString("sourceId"),
                    key = tr.optString("key"),
                    title = tr.optString("title"),
                    artists = tr.optJSONArray("artists").strings(),
                    album = tr.optString("album"),
                    durationMs = tr.optLong("durationMs"),
                    coverUrl = tr.optString("coverUrl"),
                    codec = tr.optString("codec"),
                    bitrate = tr.optInt("bitrate"),
                    downloadable = tr.optBoolean("downloadable"),
                    rawJson = tr.toString(),
                )
            }
        }
    }

    /** An address to play [trackJson] from, of another source when its own has none. */
    suspend fun resolveSourceStream(
        trackJson: String,
        packs: List<SourcePackSpec>,
        quality: String = "lossless",
        failover: Boolean = true,
        exclude: Set<String> = emptySet(),
    ): CoreResult<ResolvedStream> = resolveSource("source.resolve", trackJson, packs, quality) {
        if (!failover) put("noFailover", true)
        if (exclude.isNotEmpty()) put("exclude", JSONArray(exclude.toList()))
    }

    /**
     * An address to save [trackJson] from, always the recording itself. Codes:
     * `download_denied` the source does not allow it, `source_unavailable` try
     * later, `not_found` the source has no file for it.
     */
    suspend fun resolveSourceDownload(
        trackJson: String,
        packs: List<SourcePackSpec>,
        quality: String = "lossless",
    ): CoreResult<ResolvedStream> = resolveSource("source.resolve_download", trackJson, packs, quality)

    private suspend fun resolveSource(
        method: String,
        trackJson: String,
        packs: List<SourcePackSpec>,
        quality: String,
        options: JSONObject.() -> Unit = {},
    ): CoreResult<ResolvedStream> {
        val req: JSONObject.() -> Unit = {
            put("track", JSONObject(trackJson).put("quality", quality))
            put("packs", packsJson(packs))
            options()
        }
        return callNetwork(method, req) { data ->
            ResolvedStream(
                url = data.optString("url"),
                format = data.optString("format"),
                size = data.optLong("size"),
                durationMs = data.optLong("durationMs"),
                sourceName = data.optString("sourceName"),
                downloadable = data.optBoolean("downloadable"),
                sourceId = data.optString("sourceId"),
            )
        }
    }

    suspend fun fetchSourceLyrics(trackJson: String, packs: List<SourcePackSpec>): CoreResult<String> {
        val req: JSONObject.() -> Unit = {
            put("track", JSONObject(trackJson))
            put("packs", packsJson(packs))
        }
        return callNetwork("source.lyrics", req) { it.optString("lrc") }
    }

    /** Which sources are being left alone after failing, and until when. */
    suspend fun sourceStatus(packs: List<SourcePackSpec>): CoreResult<List<SourceStatus>> =
        callLocal("source.status", { put("packs", packsJson(packs)) }) { data ->
            data.optJSONArray("sources").mapObjects { s ->
                SourceStatus(s.optString("id"), s.optString("name"), s.optLong("retryAt"))
            }
        }

    /** Asks every source again at once, for when this device's own network is back. */
    suspend fun resetSourceStatus(): CoreResult<Unit> = callLocal("source.reset_status") { }

    suspend fun safeDownloadFilename(
        title: String,
        artist: String,
        album: String = "",
        ext: String = "mp3",
    ): CoreResult<String> {
        val req: JSONObject.() -> Unit = {
            put("title", title)
            put("artist", artist)
            put("album", album)
            put("ext", ext)
        }
        return callLocal("download.safe_filename", req) { it.optString("filename", "") }
    }

    suspend fun validateAudioHeader(headerBase64: String): CoreResult<AudioHeaderValidation> {
        val req: JSONObject.() -> Unit = { put("headerBase64", headerBase64) }
        return callLocal("download.validate_header", req) { data ->
            AudioHeaderValidation(
                valid = data.optBoolean("valid", false),
                format = data.optString("format", ""),
                reason = data.optString("reason", ""),
            )
        }
    }

    suspend fun exportPlaylist(
        name: String,
        format: String,
        tracks: List<ExportTrackPayload>,
    ): CoreResult<PlaylistExportResult> {
        val req: JSONObject.() -> Unit = {
            put("name", name)
            put("format", format)
            put("tracks", JSONArray().apply {
                tracks.forEach { t ->
                    put(JSONObject().apply {
                        put("title", t.title)
                        put("artist", t.artist)
                        put("album", t.album)
                        put("durationMs", t.durationMs)
                        put("path", t.path)
                        put("sourceId", t.sourceId)
                        put("sourceKey", t.sourceKey)
                    })
                }
            })
        }
        return callLocal("playlist.export", req) { data ->
            PlaylistExportResult(
                content = data.optString("content", ""),
                mimeType = data.optString("mimeType", "text/plain"),
                extension = data.optString("extension", format),
                count = data.optInt("count", 0),
                skipped = data.optInt("skipped", 0),
            )
        }
    }
}
