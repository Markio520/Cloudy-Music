package com.markio520.cloudymusic.data.discovery

import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.mediaStoreAlbumId
import com.markio520.cloudymusic.model.UNKNOWN_ARTIST
import com.markio520.cloudymusic.model.isUnknownArtist
import org.json.JSONArray
import org.json.JSONObject
import java.nio.charset.Charset
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import kotlin.math.max
import kotlin.random.Random

/**
 * Storage key in `kv_state` for user-created custom smart playlists.
 */
const val CUSTOM_SMART_PLAYLISTS_KV_KEY = "custom_smart_playlists_v1"

/**
 * Optional per-track playback & library metadata supplied to the discovery engine.
 * All fields have safe defaults so callers can pass partial or empty maps.
 */
data class TrackListeningStats(
    val playCount: Int = 0,
    val lastPlayedAtMs: Long = 0L,
    val favoritedAtMs: Long = 0L,
    val recentRepeatCount: Int = 0,
    val isDownloaded: Boolean = false,
    val folderPath: String = "",
    val discNumber: Int = 1,
    val trackNumber: Int = 0,
    val albumArtist: String = "",
    val year: Int = 0,
    val bitDepth: Int = 0,
)

/**
 * Unified read-only snapshot used by I01-I05 offline smart discovery algorithms.
 */
data class DiscoveryContext(
    val tracks: List<TrackItem>,
    val favoriteIds: Set<String> = emptySet(),
    val statsByTrackId: Map<String, TrackListeningStats> = emptyMap(),
    val downloadedIds: Set<String> = emptySet(),
    val playlists: List<PlaylistItem> = emptyList(),
    val nowMs: Long = System.currentTimeMillis(),
    val daily: List<TrackItem>? = null,
) {
    // A new library snapshot (including copy()) gets its own index. No global
    // references to tracks, results or queries survive the snapshot.
    private var index = lazy { SmartDiscoveryEngine.SearchIndex(this) }
    internal val searchIndex get() = index.value

    /** Play counts and hearts change all the time but are not in the index, so it moves on to the next snapshot. */
    internal fun keepingIndexOf(previous: DiscoveryContext): DiscoveryContext {
        if (tracks !== previous.tracks || playlists.map { it.name } != previous.playlists.map { it.name }) return this
        val same = tracks.all {
            val now = statsOf(it)
            val before = previous.statsOf(it)
            now.folderPath == before.folderPath && now.albumArtist == before.albumArtist &&
                now.discNumber == before.discNumber && now.trackNumber == before.trackNumber && now.year == before.year
        }
        if (same) index = previous.index
        return this
    }

    private val emptyStats = TrackListeningStats()

    fun statsOf(track: TrackItem): TrackListeningStats {
        val stats = statsByTrackId[track.identityKey] ?: emptyStats
        // Some snapshots contain just listening counts. Those must not erase the file tags.
        val untagged = stats.discNumber == 1 && stats.trackNumber == 0 && stats.albumArtist.isBlank() && stats.year == 0
        val disc = if (untagged) track.discNumber else stats.discNumber
        val number = stats.trackNumber.takeIf { it > 0 } ?: track.trackNumber
        val artist = stats.albumArtist.ifBlank { track.albumArtist }
        val year = stats.year.takeIf { it > 0 } ?: track.year
        if (disc == stats.discNumber && number == stats.trackNumber && artist == stats.albumArtist && year == stats.year) return stats
        return stats.copy(discNumber = disc, trackNumber = number, albumArtist = artist, year = year)
    }

    fun isFavorite(track: TrackItem): Boolean =
        track.identityKey in favoriteIds || statsOf(track).favoritedAtMs > 0L

    fun isDownloaded(track: TrackItem): Boolean =
        track.identityKey in downloadedIds ||
            statsOf(track).isDownloaded ||
            track.identityKey.startsWith("local:dl:") || track.sourceId.equals("download", ignoreCase = true)

    fun folderOf(track: TrackItem): String {
        val explicit = statsOf(track).folderPath.trim()
        if (explicit.isNotEmpty()) return explicit
        return extractFolderFromUri(track.uri)
    }
}

/**
 * I01: 12 built-in offline automatic smart playlists.
 */
enum class AutoSmartPlaylistType(
    val id: String,
    val title: String,
    val subtitle: String,
    val badgeText: String,
) {
    RECENT_ADDED("auto:recent_added", "最近添加", "按入库时间从新到旧", "新入库"),
    RECENT_PLAYED("auto:recent_played", "最近播放", "按最近聆听时间排序", "常回听"),
    MOST_PLAYED("auto:most_played", "最常播放", "按累计播放次数排序", "高频"),
    RECENT_FAVORITED("auto:recent_favorited", "最近喜欢", "按最近喜欢时间排序", "红心"),
    LONG_UNPLAYED("auto:long_unplayed", "长期未听", "超过 30 天未播放的老朋友", "拾遗"),
    NEVER_PLAYED("auto:never_played", "从未播放", "尚未播放过的曲库珍藏", "待发现"),
    LOSSLESS("auto:lossless", "无损音乐", "FLAC / WAV / ALAC 等无损品质", "SQ+"),
    HI_RES("auto:hi_res", "Hi-Res 音乐", "高解析度采样率或高比特深度", "Hi-Res"),
    DOWNLOADED("auto:downloaded", "已下载音乐", "已缓存到本地可离线畅听", "离线"),
    LOCAL("auto:local", "本地音乐", "来自本机存储与手动导入", "本地"),
    RECENT_REPEATED("auto:recent_repeated", "最近循环", "近期反复聆听的心头好", "单曲循环"),
    TODAY_RECOMMEND("auto:today_recommend", "今日推荐", "基于本地曲库的每日稳定精选", "每日精选"),
}

/**
 * I02: Rule fields supported by custom smart playlists.
 */
enum class SmartRuleField(
    val label: String,
    val hint: String,
) {
    ARTIST("歌手", "包含歌手名，例如 周杰伦"),
    ALBUM("专辑", "包含专辑名"),
    FOLDER("文件夹", "包含文件夹路径或目录名"),
    SOURCE("来源", "local / download / cloud 或来源 ID"),
    FORMAT_QUALITY("音质/格式", "Hi-Res / SQ / HQ / FLAC / MP3"),
    ADDED_WITHIN_DAYS("最近入库天数", "例如 30（近 30 天内入库）"),
    PLAY_COUNT_MIN("最少播放次数", "例如 5"),
    PLAY_COUNT_MAX("最多播放次数", "例如 2"),
    LAST_PLAYED_DAYS("未播放天数至少", "例如 30（超过 30 天未播）"),
    FAVORITE("是否喜欢", "true 或 false"),
    DURATION_MIN_SEC("最小时长(秒)", "例如 180"),
    DURATION_MAX_SEC("最大时长(秒)", "例如 300"),
    KEYWORD_INCLUDE("包含关键词", "歌名/歌手/专辑/歌词包含"),
    KEYWORD_EXCLUDE("排除关键词", "歌名/歌手/专辑/歌词不包含"),
}

enum class SmartMatchMode(val label: String) {
    ALL("满足全部条件"),
    ANY("满足任一条件"),
}

enum class SmartSortBy(val label: String) {
    TITLE("按歌名"),
    ARTIST("按歌手"),
    PLAY_COUNT_DESC("按播放次数"),
    ADDED_DESC("按入库时间"),
    DURATION_DESC("按时长"),
    RANDOM("随机排序"),
}

data class SmartRule(
    val field: SmartRuleField,
    val value: String,
)

data class CustomSmartPlaylist(
    val id: String,
    val name: String,
    val matchMode: SmartMatchMode = SmartMatchMode.ALL,
    val rules: List<SmartRule> = emptyList(),
    val sortBy: SmartSortBy = SmartSortBy.ADDED_DESC,
    val maxCount: Int = 100,
    val createdAtMs: Long = System.currentTimeMillis(),
)

/**
 * I03: Aggregated offline artist detail model.
 */
data class ArtistDetailModel(
    val name: String,
    val coverUri: String,
    val tracks: List<TrackItem>,
    val albums: List<AlbumDetailModel>,
    val favoriteTracks: List<TrackItem>,
    val recentTracks: List<TrackItem>,
    val mostPlayedTracks: List<TrackItem>,
)

/**
 * I04: Aggregated offline album detail model supporting multi-disc grouping,
 * compilation detection, unknown album handling, and same-title disambiguation.
 */
data class AlbumDetailModel(
    val key: String,
    val title: String,
    val albumArtist: String,
    val year: Int,
    val coverUri: String,
    val totalDurationMs: Long,
    val discGroups: Map<Int, List<TrackItem>>,
    val isCompilation: Boolean,
    val isUnknown: Boolean,
    val relatedAlbums: List<AlbumDetailModel> = emptyList(),
) {
    val allTracks: List<TrackItem>
        get() = discGroups.entries.sortedBy { it.key }.flatMap { it.value }

    val trackCount: Int
        get() = discGroups.values.sumOf { it.size }
}

/**
 * I05: Search sort and filter options.
 */
enum class SearchSortBy(val label: String) {
    RELEVANCE("相关度"),
    TITLE("歌名"),
    ARTIST("歌手"),
    DURATION("时长"),
    QUALITY("音质"),
}

enum class SearchQualityFilter(val label: String) {
    ALL("全部音质"),
    HI_RES("Hi-Res"),
    LOSSLESS("无损 SQ+"),
    HIGH_QUALITY("高品质 HQ+"),
}

enum class SearchSourceFilter(val label: String) {
    ALL("全部来源"),
    LOCAL("本地"),
    DOWNLOADED("已下载"),
    CLOUD("云端/在线"),
}

data class TrackSearchHit(
    val track: TrackItem,
    val score: Int,
    val matchedInLyrics: Boolean,
    val lyricsSnippet: String = "",
    val titleHighlights: List<IntRange> = emptyList(),
    val artistHighlights: List<IntRange> = emptyList(),
    val albumHighlights: List<IntRange> = emptyList(),
)

data class ArtistSearchHit(
    val artist: ArtistDetailModel,
    val score: Int,
    val nameHighlights: List<IntRange> = emptyList(),
)

data class AlbumSearchHit(
    val album: AlbumDetailModel,
    val score: Int,
    val titleHighlights: List<IntRange> = emptyList(),
    val artistHighlights: List<IntRange> = emptyList(),
)

data class PlaylistSearchHit(
    val playlist: PlaylistItem,
    val score: Int,
    val nameHighlights: List<IntRange> = emptyList(),
)

data class FolderSearchHit(
    val folderPath: String,
    val folderName: String,
    val trackCount: Int,
    val score: Int,
    val nameHighlights: List<IntRange> = emptyList(),
)

data class EnhancedSearchResult(
    val query: String,
    val tracks: List<TrackSearchHit>,
    val artists: List<ArtistSearchHit>,
    val albums: List<AlbumSearchHit>,
    val playlists: List<PlaylistSearchHit>,
    val folders: List<FolderSearchHit>,
    val suggestions: List<String>,
) {
    val isEmpty: Boolean
        get() = tracks.isEmpty() &&
            artists.isEmpty() &&
            albums.isEmpty() &&
            playlists.isEmpty() &&
            folders.isEmpty()
}

/**
 * I05: Text normalizer with full-width/half-width conversion, symbol normalization,
 * built-in 500+ music/high-frequency Hanzi full-pinyin dictionary + GB2312 range
 * initial resolver (zero external library dependency), and highlight range computation.
 */
object SearchNormalizer {

    private val gb2312Charset: Charset? = runCatching { Charset.forName("GB2312") }.getOrNull()
        ?: runCatching { Charset.forName("GBK") }.getOrNull()

    // Standard GB2312 Level-1 Hanzi boundary code points for pinyin initials (A..Z, excluding I/U/V).
    private val gbInitialBoundaries = intArrayOf(
        1601, 1637, 1833, 2078, 2274, 2302, 2433, 2594, 2787,
        3106, 3212, 3472, 3635, 3722, 3730, 3858, 4027, 4086,
        4390, 4558, 4684, 4925, 5249,
    )
    private val gbInitialLetters = charArrayOf(
        'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'j',
        'k', 'l', 'm', 'n', 'o', 'p', 'q', 'r', 's',
        't', 'w', 'x', 'y', 'z',
    )

    // Built-in 500+ high-frequency music & Chinese character full-pinyin table.
    private val hanziPinyinTable: Map<Char, String> = buildHanziPinyinTable()

    fun normalizeChar(ch: Char): Char = when (ch) {
        '\u3000' -> ' '
        in '\uFF01'..'\uFF5E' -> (ch.code - 0xFEE0).toChar().lowercaseChar()
        '‘', '’', '＇' -> '\''
        '“', '”' -> '"'
        '—', '–', '－', '‐', '‑' -> '-'
        '·', '・', '•' -> ' '
        '（' -> '('
        '）' -> ')'
        '【', '「' -> '['
        '】', '」' -> ']'
        '，', '、' -> ','
        '。' -> '.'
        '：' -> ':'
        '；' -> ';'
        '！' -> '!'
        '？' -> '?'
        in 'A'..'Z' -> (ch.code + 32).toChar()
        in '\u3400'..'\u9FFF', in ' '..'~' -> ch
        else -> ch.lowercaseChar()
    }

    fun normalize(input: String): String {
        if (input.isEmpty()) return ""
        // Most titles are already canonical. Keep the original String when possible.
        var canonical = true
        for (i in input.indices) {
            val ch = input[i]
            if (normalizeChar(ch) != ch || (ch.isWhitespace() &&
                    (ch != ' ' || i == 0 || i == input.lastIndex || input[i - 1] == ' '))) {
                canonical = false
                break
            }
        }
        if (canonical) return input
        val sb = StringBuilder(input.length)
        var prevSpace = false
        for (ch in input) {
            val mapped = normalizeChar(ch)
            if (mapped.isWhitespace()) {
                if (!prevSpace && sb.isNotEmpty()) {
                    sb.append(' ')
                    prevSpace = true
                }
            } else {
                sb.append(mapped)
                prevSpace = false
            }
        }
        if (sb.isNotEmpty() && sb[sb.length - 1] == ' ') {
            sb.setLength(sb.length - 1)
        }
        return sb.toString()
    }

    fun tokenize(query: String): List<String> =
        normalize(query)
            .split(' ', ',', '/', ';')
            .map { it.trim() }
            .filter { it.isNotEmpty() }

    fun charToPinyinFull(ch: Char): String {
        val exact = hanziPinyinTable[ch]
        if (exact != null) return exact
        if (isCjkIdeograph(ch)) {
            val initial = resolveGb2312Initial(ch)
            if (initial != null) return initial.toString()
        }
        val norm = normalizeChar(ch)
        return if (norm.isLetterOrDigit()) norm.toString() else ""
    }

    fun charToPinyinInitial(ch: Char): Char? {
        val exact = hanziPinyinTable[ch]
        if (exact != null && exact.isNotEmpty()) return exact[0]
        if (isCjkIdeograph(ch)) {
            return resolveGb2312Initial(ch)
        }
        val norm = normalizeChar(ch)
        return if (norm.isLetterOrDigit()) norm else null
    }

    fun toPinyinInitials(text: String): String {
        if (text.isEmpty()) return ""
        val sb = StringBuilder(text.length)
        for (ch in text) {
            val initial = charToPinyinInitial(ch)
            if (initial != null) sb.append(initial)
        }
        return sb.toString()
    }

    fun toPinyinFull(text: String): String {
        if (text.isEmpty()) return ""
        val sb = StringBuilder(text.length * 3)
        for (ch in text) {
            val py = charToPinyinFull(ch)
            if (py.isNotEmpty()) sb.append(py)
        }
        return sb.toString()
    }

    /**
     * Computes character index ranges in [text] matching [query].
     * Supports:
     * 1. Direct normalized substring match (case-insensitive, full-width/half-width tolerant)
     * 2. Multi-keyword matching
     * 3. Pinyin initials & full-pinyin reverse mapping back to original Hanzi character ranges
     */
    fun highlightRanges(text: String, query: String): List<IntRange> =
        highlightRanges(SearchText(text), tokenize(query).map(::SearchToken))

    internal fun highlightRanges(field: SearchText, tokens: List<SearchToken>): List<IntRange> {
        val text = field.text
        if (text.isEmpty() || tokens.isEmpty()) return emptyList()
        // Preserve original offsets when canonical whitespace was collapsed.
        val norm = if (field.normalized.length == text.length && text.none { it != ' ' && it.isWhitespace() }) field.normalized
            else buildString(text.length) { for (ch in text) append(normalizeChar(ch)) }
        val ranges = mutableListOf<IntRange>()
        for (token in tokens) {
            var at = norm.indexOf(token.value)
            if (at >= 0) {
                while (at >= 0) {
                    ranges.add(at until at + token.value.length)
                    at = norm.indexOf(token.value, at + 1)
                }
                continue
            }
            if (token.ascii.isEmpty()) continue
            val (full, initials) = field.pinyin()
            var offset = full.indexOf(token.ascii)
            val useInitials = offset < 0
            if (useInitials) offset = initials.indexOf(token.ascii)
            if (offset < 0) continue
            // Only a real pinyin hit needs reverse mapping. Walk the matched
            // prefix instead of allocating two boxed index arrays per field.
            var begin = -1
            var count = 0
            for (i in text.indices) {
                count += if (useInitials) {
                    if (charToPinyinInitial(text[i]) == null) 0 else 1
                } else charToPinyinFull(text[i]).length
                if (begin < 0 && count > offset) begin = i
                if (count >= offset + token.ascii.length) {
                    ranges.add(begin..i)
                    break
                }
            }
        }
        return mergeRanges(ranges)
    }

    private fun mergeRanges(ranges: List<IntRange>): List<IntRange> {
        if (ranges.size <= 1) return ranges
        val sorted = ranges.sortedWith(compareBy<IntRange> { it.first }.thenBy { it.last })
        val merged = ArrayList<IntRange>(sorted.size)
        var current = sorted[0]
        for (i in 1 until sorted.size) {
            val next = sorted[i]
            if (next.first <= current.last + 1) {
                current = current.first..max(current.last, next.last)
            } else {
                merged.add(current)
                current = next
            }
        }
        merged.add(current)
        return merged
    }

    private fun isCjkIdeograph(ch: Char): Boolean {
        val code = ch.code
        return code in 0x4E00..0x9FFF || code in 0x3400..0x4DBF
    }

    // This fixed-size table holds only per-character dictionary results. It
    // avoids allocating a charset encoder for every occurrence of a Hanzi.
    private val gbInitialCache = CharArray(0xA000 - 0x3400)
    private fun resolveGb2312Initial(ch: Char): Char? {
        val slot = ch.code - 0x3400
        val cached = gbInitialCache[slot]
        if (cached != '\u0000') return cached.takeUnless { it == ' ' }
        return computeGbInitial(ch).also { gbInitialCache[slot] = it ?: ' ' }
    }

    private fun computeGbInitial(ch: Char): Char? {
        val cs = gb2312Charset ?: return null
        val bytes = ch.toString().toByteArray(cs)
        if (bytes.size != 2) return null
        val high = (bytes[0].toInt() and 0xFF) - 0xA0
        val low = (bytes[1].toInt() and 0xFF) - 0xA0
        if (high !in 16..55 || low !in 1..94) return null
        val secPos = high * 100 + low
        if (secPos < gbInitialBoundaries[0] || secPos >= 5590) return null
        for (i in gbInitialBoundaries.indices) {
            val next = if (i + 1 < gbInitialBoundaries.size) gbInitialBoundaries[i + 1] else 5590
            if (secPos in gbInitialBoundaries[i] until next) {
                return gbInitialLetters[i]
            }
        }
        return null
    }

    private fun buildHanziPinyinTable(): Map<Char, String> {
        val grouped = listOf(
            "a" to "阿啊",
            "ai" to "爱哀埃艾蔼",
            "an" to "安暗岸按案",
            "ao" to "奥傲澳",
            "ba" to "八巴吧把爸霸",
            "bai" to "白百拜柏摆败",
            "ban" to "半伴班版办斑搬",
            "bang" to "帮榜棒",
            "bao" to "宝包保抱报爆薄",
            "bei" to "北悲贝被背杯碑",
            "ben" to "本奔笨",
            "bi" to "比彼必碧笔闭避壁",
            "bian" to "边变编便遍辨",
            "biao" to "表标飙",
            "bie" to "别",
            "bin" to "滨宾彬",
            "bing" to "冰兵并病",
            "bo" to "波博播泊伯勃",
            "bu" to "不步布补部捕",
            "ca" to "擦",
            "cai" to "彩才猜采菜财",
            "can" to "残灿餐参",
            "cang" to "藏苍沧仓",
            "cao" to "草曹操",
            "ce" to "策侧测",
            "ceng" to "曾层",
            "cha" to "茶查差刹",
            "chai" to "拆柴",
            "chan" to "蝉缠禅产",
            "chang" to "长唱常场肠昌偿",
            "chao" to "潮朝超吵炒",
            "che" to "车彻撤",
            "chen" to "陈晨尘沉辰臣趁",
            "cheng" to "城成程橙乘诚承称",
            "chi" to "痴迟持赤池驰尺吃",
            "chong" to "重冲虫宠崇",
            "chou" to "愁筹抽丑臭",
            "chu" to "初出楚处触除储",
            "chuan" to "川传船穿串",
            "chuang" to "窗创床闯",
            "chui" to "吹垂锤",
            "chun" to "春纯唇醇",
            "ci" to "词辞此慈次刺瓷",
            "cong" to "匆从聪葱丛",
            "cuo" to "错措",
            "da" to "大达打答搭",
            "dai" to "代带待戴袋呆",
            "dan" to "单淡但弹丹担胆蛋",
            "dang" to "当荡党挡档",
            "dao" to "道到岛倒导刀稻盗",
            "de" to "的得德",
            "deng" to "等灯邓登",
            "di" to "地低底笛滴第帝敌弟",
            "dian" to "电点典殿颠店",
            "diao" to "调雕掉吊",
            "die" to "蝶叠跌",
            "ding" to "定丁顶订叮",
            "dong" to "东冬懂动洞董冻",
            "dou" to "都斗豆抖",
            "du" to "独渡度都读毒赌杜",
            "duan" to "断短段端",
            "dui" to "对队堆兑",
            "dun" to "顿盾",
            "duo" to "多朵躲夺堕",
            "e" to "鹅恶饿额",
            "en" to "恩",
            "er" to "而儿二耳尔",
            "fa" to "发法罚乏阀",
            "fan" to "凡繁反翻范帆烦饭",
            "fang" to "方放芳房访防仿",
            "fei" to "飞菲非费废肥沸",
            "fen" to "分粉纷芬份奋愤",
            "feng" to "风枫峰逢封疯丰锋凤",
            "fo" to "佛",
            "fu" to "浮富福夫扶服负复副父付幅",
            "ga" to "咖",
            "gai" to "该改盖概",
            "gan" to "感甘干敢赶肝",
            "gang" to "港钢刚岗",
            "gao" to "高告歌稿糕",
            "ge" to "歌格各阁隔哥革割个",
            "gei" to "给",
            "gen" to "跟根",
            "geng" to "更耕",
            "gong" to "宫共公功工攻供",
            "gou" to "够沟构狗",
            "gu" to "孤古故谷鼓骨顾固姑",
            "gua" to "挂刮瓜",
            "guai" to "怪乖",
            "guan" to "关观冠官馆惯管",
            "guang" to "光广逛",
            "gui" to "归桂贵轨鬼规",
            "gun" to "滚",
            "guo" to "国过果郭锅",
            "hai" to "海还孩害亥",
            "han" to "寒含汉韩涵喊汗",
            "hang" to "航行杭",
            "hao" to "好浩豪号毫耗",
            "he" to "和河何合荷喝贺赫黑",
            "hei" to "黑嘿",
            "hen" to "很恨痕",
            "heng" to "恒横哼衡",
            "hong" to "红鸿虹宏洪哄",
            "hou" to "后候厚猴喉",
            "hu" to "湖狐呼胡护忽壶虎户",
            "hua" to "花华画话化滑划",
            "huai" to "怀坏淮",
            "huan" to "欢幻换还环缓唤",
            "huang" to "黄荒煌皇慌晃",
            "hui" to "回灰辉会挥毁慧绘",
            "hun" to "魂婚混昏",
            "huo" to "火活或惑获货",
            "ji" to "记寂季极迹际及急几集寄机基激吉击绩鸡",
            "jia" to "家佳加假嘉驾嫁甲",
            "jian" to "见间简剑渐坚建件检健减尖肩兼",
            "jiang" to "江将讲降姜奖酱",
            "jiao" to "交骄觉叫教焦角脚胶",
            "jie" to "杰界节解街接结借戒姐",
            "jin" to "金今尽近锦进紧禁津筋",
            "jing" to "静境经景京惊镜精净竞晶",
            "jiu" to "九久酒旧就救究",
            "ju" to "局聚句剧巨拒具居菊举",
            "juan" to "卷倦绢",
            "jue" to "觉绝决掘爵倔",
            "jun" to "君俊军均峻",
            "ka" to "卡",
            "kai" to "开凯慨",
            "kan" to "看堪刊砍",
            "kang" to "康抗",
            "kao" to "靠考烤",
            "ke" to "可刻客科颗渴课克壳",
            "ken" to "肯恳",
            "kong" to "空控恐孔",
            "kou" to "口扣",
            "ku" to "哭苦酷库枯",
            "kua" to "夸跨",
            "kuai" to "快块",
            "kuan" to "宽款",
            "kuang" to "狂旷框况矿",
            "kui" to "亏愧",
            "kun" to "困昆",
            "kuo" to "阔扩",
            "la" to "拉啦辣蜡",
            "lai" to "来莱赖",
            "lan" to "蓝兰岚烂懒栏揽",
            "lang" to "浪狼郎朗廊",
            "lao" to "老劳牢捞",
            "le" to "了乐",
            "lei" to "泪雷累类蕾",
            "leng" to "冷棱",
            "li" to "离李黎里理丽力立历礼利励粒璃荔",
            "lian" to "恋莲连脸练联怜链",
            "liang" to "亮凉良两量梁粮",
            "liao" to "了聊辽疗料寥",
            "lie" to "烈列裂猎",
            "lin" to "林临淋邻琳",
            "ling" to "灵零铃领凌龄令另",
            "liu" to "流留柳六刘溜",
            "long" to "龙隆笼胧",
            "lou" to "楼漏露",
            "lu" to "路露鹿录陆绿卢炉",
            "luan" to "乱峦",
            "lun" to "伦轮论",
            "luo" to "落洛罗螺裸",
            "lv" to "旅绿律虑缕",
            "ma" to "马妈吗码麻骂",
            "mai" to "麦埋买卖脉迈",
            "man" to "慢漫满曼蛮",
            "mang" to "茫忙盲芒",
            "mao" to "毛猫冒帽茂",
            "me" to "么",
            "mei" to "美每梅眉魅没媒妹",
            "men" to "门们闷",
            "meng" to "梦萌蒙猛盟",
            "mi" to "迷密秘蜜米觅弥",
            "mian" to "面眠绵免勉",
            "miao" to "秒妙描苗庙",
            "mie" to "灭",
            "min" to "民敏悯",
            "ming" to "明名命鸣铭冥",
            "mo" to "陌默莫魔墨模末磨沫",
            "mou" to "某谋",
            "mu" to "木目暮慕母幕牧",
            "na" to "那哪拿纳娜",
            "nai" to "耐奈奶",
            "nan" to "南难男楠",
            "nao" to "闹脑恼",
            "ne" to "呢",
            "nei" to "内",
            "neng" to "能",
            "ni" to "你泥逆匿尼妮拟",
            "nian" to "年念粘",
            "niang" to "娘酿",
            "niao" to "鸟袅",
            "nie" to "捏涅",
            "nin" to "您",
            "ning" to "宁凝柠",
            "niu" to "牛扭纽",
            "nong" to "浓农弄",
            "nu" to "怒努奴",
            "nuan" to "暖",
            "nuo" to "诺挪",
            "nv" to "女",
            "o" to "哦",
            "ou" to "偶欧",
            "pa" to "怕爬帕",
            "pai" to "拍派排牌徘",
            "pan" to "盼盘攀叛畔",
            "pang" to "旁庞胖",
            "pao" to "泡跑抛炮袍",
            "pei" to "陪配佩赔",
            "pen" to "喷盆",
            "peng" to "朋碰捧鹏蓬",
            "pi" to "疲批皮披匹辟",
            "pian" to "片偏骗篇翩",
            "piao" to "飘票漂瓢",
            "pie" to "撇",
            "pin" to "品拼频贫",
            "ping" to "平凭瓶评苹屏",
            "po" to "破坡迫泼魄",
            "pu" to "扑朴谱普铺瀑",
            "qi" to "起七期奇气齐启凄祈棋泣骑旗漆弃其",
            "qia" to "恰",
            "qian" to "千前牵浅签谦迁潜欠钱",
            "qiang" to "强墙枪抢呛",
            "qiao" to "桥悄巧敲翘乔",
            "qie" to "且切怯窃",
            "qin" to "琴亲秦沁勤侵",
            "qing" to "晴青清轻情倾请庆卿",
            "qiong" to "穷琼穹",
            "qiu" to "秋求球丘囚",
            "qu" to "曲去取趣驱渠区屈",
            "quan" to "全泉拳劝圈权",
            "que" to "却雀缺确",
            "qun" to "群裙",
            "ran" to "然燃染",
            "rang" to "让壤",
            "rao" to "绕扰饶",
            "re" to "热惹",
            "ren" to "人认任忍仁韧刃",
            "reng" to "仍扔",
            "ri" to "日",
            "rong" to "荣融容蓉溶熔",
            "rou" to "柔肉揉",
            "ru" to "如入儒乳辱",
            "ruan" to "软阮",
            "rui" to "瑞锐蕊",
            "run" to "润",
            "ruo" to "若弱",
            "sa" to "洒撒萨",
            "sai" to "赛塞",
            "san" to "三散伞",
            "sang" to "桑丧嗓",
            "sao" to "扫骚",
            "se" to "色涩瑟",
            "sen" to "森",
            "sha" to "沙纱刹傻杀厦",
            "shai" to "晒筛",
            "shan" to "山闪善删扇衫珊",
            "shang" to "上伤赏商尚裳",
            "shao" to "少烧梢哨韶",
            "she" to "舍射设涉蛇摄",
            "shen" to "深身神甚声申伸审",
            "sheng" to "声生升胜圣盛省剩",
            "shi" to "时世事是十失诗湿石实史使始试誓逝识市视释",
            "shou" to "手守首受收瘦售兽",
            "shu" to "书树舒熟输属数殊述束疏",
            "shua" to "刷耍",
            "shuai" to "衰帅甩",
            "shuang" to "双爽霜",
            "shui" to "水谁睡税",
            "shun" to "顺瞬",
            "shuo" to "说烁硕",
            "si" to "思四似丝死私司寺嘶",
            "song" to "送松颂宋",
            "sou" to "搜艘",
            "su" to "苏素诉速宿俗肃塑",
            "suan" to "酸算",
            "sui" to "岁碎随虽穗隧",
            "sun" to "孙损笋",
            "suo" to "所锁缩索",
            "ta" to "他她它踏塔塌",
            "tai" to "太台态抬泰",
            "tan" to "叹谈探弹贪滩坛潭",
            "tang" to "糖堂唐躺汤烫",
            "tao" to "逃陶桃涛讨套",
            "te" to "特",
            "teng" to "疼腾藤",
            "ti" to "提体题替梯踢啼",
            "tian" to "天甜田填添",
            "tiao" to "跳条挑眺",
            "tie" to "贴铁帖",
            "ting" to "听停庭亭挺厅",
            "tong" to "同痛童通统铜桐",
            "tou" to "偷头透投",
            "tu" to "图途土突涂吐徒",
            "tuan" to "团",
            "tui" to "退推腿颓",
            "tun" to "吞屯",
            "tuo" to "脱托拖妥",
            "wa" to "娃瓦挖哇",
            "wai" to "外歪",
            "wan" to "晚万完弯玩湾挽顽碗",
            "wang" to "望忘王往网亡旺汪",
            "wei" to "微未为味唯维围伟尾委慰危威魏",
            "wen" to "温文问吻闻稳纹",
            "weng" to "翁嗡",
            "wo" to "我握窝卧沃",
            "wu" to "无五午舞雾物屋乌吴武误悟污",
            "xi" to "西夕惜希溪喜细戏息洗袭席习吸悉稀",
            "xia" to "下夏霞峡狭瞎吓",
            "xian" to "先仙现线弦限闲显鲜险陷县献",
            "xiang" to "想香相向象像乡响享项巷翔",
            "xiao" to "小笑消宵晓萧校效销肖",
            "xie" to "写谢些鞋斜歇协邪血泄",
            "xin" to "心新信星欣辛薪馨",
            "xing" to "星行醒幸兴形性姓杏",
            "xiong" to "兄胸雄熊",
            "xiu" to "修休秀袖羞绣",
            "xu" to "许虚序须徐续绪蓄需",
            "xuan" to "旋选宣悬轩绚",
            "xue" to "雪学血薛靴",
            "xun" to "寻巡讯迅勋循",
            "ya" to "雅呀亚压芽崖鸦",
            "yan" to "眼烟言颜演炎严延沿掩宴研验盐燕",
            "yang" to "阳洋扬养央样仰羊",
            "yao" to "要遥摇药耀邀妖咬腰",
            "ye" to "夜也叶野业页爷耶",
            "yi" to "一以已忆意依易移遗艺义亿议异翼伊仪医疑",
            "yin" to "音银阴引隐印饮因吟",
            "ying" to "影迎映英应樱盈营鹰硬",
            "yong" to "永勇拥用泳咏涌",
            "you" to "有又游由友优忧悠幽邮右油幼诱",
            "yu" to "雨语遇与于余宇羽玉欲预愈域渔愚愉育",
            "yuan" to "远原愿圆园缘源怨院元",
            "yue" to "月越乐约悦阅跃",
            "yun" to "云韵运晕允匀",
            "za" to "杂砸",
            "zai" to "在再载灾仔",
            "zan" to "赞暂咱",
            "zang" to "葬脏藏",
            "zao" to "早造遭噪枣",
            "ze" to "则责泽择",
            "zen" to "怎",
            "zeng" to "增赠曾",
            "zha" to "扎炸眨",
            "zhai" to "摘窄债宅",
            "zhan" to "站战展占暂沾盏",
            "zhang" to "张章长掌丈障账",
            "zhao" to "照找招朝兆赵",
            "zhe" to "这着折遮哲者",
            "zhen" to "真珍阵镇震针枕振",
            "zheng" to "正争整征证政郑挣",
            "zhi" to "之知只执止纸指至志致治值织直植智质",
            "zhong" to "中终钟重众忠种",
            "zhou" to "周洲舟昼骤",
            "zhu" to "逐住主注祝竹珠烛柱助著筑",
            "zhua" to "抓",
            "zhuan" to "转专传砖赚",
            "zhuang" to "装壮撞妆状庄",
            "zhui" to "追坠缀",
            "zhun" to "准",
            "zhuo" to "捉桌灼卓浊",
            "zi" to "自紫字子姿滋资仔",
            "zong" to "总纵踪宗棕",
            "zou" to "走奏骤",
            "zu" to "足阻组族祖租",
            "zuan" to "钻",
            "zui" to "最醉罪嘴",
            "zun" to "尊遵",
            "zuo" to "做作坐左座昨",
        )
        val map = HashMap<Char, String>(1200)
        for ((pinyin, chars) in grouped) {
            for (ch in chars) {
                map.putIfAbsent(ch, pinyin)
            }
        }
        return map
    }
}

internal class SearchToken(val value: String) {
    val ascii = value.filter { it in 'a'..'z' || it in '0'..'9' }
    val roman = value.length == ascii.length
}

internal class SearchText(val text: String) {
    val normalized = SearchNormalizer.normalize(text)
    @Volatile private var romanization: Pair<String, String>? = null

    fun pinyin(): Pair<String, String> {
        romanization?.let { return it }
        val full = StringBuilder(text.length)
        val initials = StringBuilder(text.length)
        for (ch in text) {
            when {
                ch in 'a'..'z' || ch in 'A'..'Z' || ch in '0'..'9' -> {
                    val lower = SearchNormalizer.normalizeChar(ch)
                    full.append(lower)
                    initials.append(lower)
                }
                ch.code > 127 -> {
                    full.append(SearchNormalizer.charToPinyinFull(ch))
                    SearchNormalizer.charToPinyinInitial(ch)?.let(initials::append)
                }
            }
        }
        val result = full.toString() to initials.toString()
        // Long imported display values must not permanently grow the index.
        if (text.length <= 256) romanization = result
        return result
    }

    fun score(token: SearchToken, base: Int): Int {
        if (normalized.isEmpty()) return 0
        val term = token.value
        val direct = normalized.indexOf(term)
        if (direct >= 0) return base + when {
            direct != 0 -> 15
            term.length == normalized.length -> 60
            else -> 35
        }
        if (!token.roman) return 0
        val (full, initials) = pinyin()
        val py = full.indexOf(term)
        if (py >= 0) return base + when {
            py != 0 -> 10
            full.length == term.length -> 30
            else -> 20
        }
        val first = initials.indexOf(term)
        if (first < 0) return 0
        return base + when {
            first != 0 -> 5
            initials.length == term.length -> 25
            else -> 15
        }
    }

    fun scoreAll(tokens: List<SearchToken>, base: Int): Int {
        var sum = 0
        for (token in tokens) {
            val score = score(token, base)
            if (score == 0) return 0
            sum += score
        }
        return sum
    }

    fun highlights(tokens: List<SearchToken>) = SearchNormalizer.highlightRanges(this, tokens)
}

/**
 * Core pure-Kotlin offline smart playlist, artist/album aggregation & enhanced search engine.
 */
object SmartDiscoveryEngine {

    private const val DAY_MS = 24L * 60L * 60L * 1000L
    private const val LONG_UNPLAYED_DAYS = 30L
    private const val RECENT_REPEAT_WINDOW_DAYS = 14L

    private val compilationMarkers = setOf("various artists", "va", "群星", "合辑", "compilation")
    private val unknownAlbumMarkers = setOf("", "未知专辑", "unknown album", "unknown")

    private val artistSplitRegex = Regex(
        pattern = """\s*(?:(?<!\bAC)/|/(?!DC\b)|、|(?<=\s)&(?=\s)|(?<=[^\x00-\x7F])&|&(?=[^\x00-\x7F])|,|，|×|;|\bfeat(?:\.|\b)|\bft(?:\.|\b)|\bfeaturing\b|\bwith\b)\s*""",
        option = RegexOption.IGNORE_CASE,
    )

    // ==================== Quality Helpers ====================

    fun isHiResTrack(track: TrackItem, stats: TrackListeningStats? = null): Boolean =
        track.isHiRes || (track.isLossless && (stats?.bitDepth ?: 0) > 16)

    fun isLosslessTrack(track: TrackItem, stats: TrackListeningStats? = null): Boolean = track.isLossless

    fun qualityRank(track: TrackItem, stats: TrackListeningStats? = null): Int = when {
        isHiResTrack(track, stats) -> 4
        isLosslessTrack(track, stats) -> 3
        track.bitrateKbps >= 320 -> 2
        track.playable -> 1
        else -> 0
    }

    // ==================== I01: Auto Smart Playlists (12 types) ====================

    fun resolveAutoSmartPlaylist(
        type: AutoSmartPlaylistType,
        context: DiscoveryContext,
        limit: Int = 100,
    ): List<TrackItem> {
        val safeLimit = limit.coerceAtLeast(1)
        val tracks = context.tracks
        if (tracks.isEmpty()) return emptyList()

        val result = when (type) {
            AutoSmartPlaylistType.RECENT_ADDED ->
                tracks.sortedWith(
                    compareByDescending<TrackItem> { it.addedAt }
                        .thenBy { it.identityKey },
                )

            AutoSmartPlaylistType.RECENT_PLAYED ->
                tracks
                    .filter { context.statsOf(it).lastPlayedAtMs > 0L }
                    .sortedWith(
                        compareByDescending<TrackItem> { context.statsOf(it).lastPlayedAtMs }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.MOST_PLAYED ->
                tracks
                    .filter { context.statsOf(it).playCount > 0 }
                    .sortedWith(
                        compareByDescending<TrackItem> { context.statsOf(it).playCount }
                            .thenByDescending { context.statsOf(it).lastPlayedAtMs }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.RECENT_FAVORITED ->
                tracks
                    .filter { context.isFavorite(it) }
                    .sortedWith(
                        compareByDescending<TrackItem> {
                            val favAt = context.statsOf(it).favoritedAtMs
                            if (favAt > 0L) favAt else it.addedAt
                        }.thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.LONG_UNPLAYED -> {
                val threshold = context.nowMs - LONG_UNPLAYED_DAYS * DAY_MS
                tracks
                    .filter { track ->
                        val stats = context.statsOf(track)
                        val playedLongAgo = stats.lastPlayedAtMs in 1L..threshold
                        val addedLongAgoNeverPlayed = stats.lastPlayedAtMs == 0L && track.addedAt in 1L..threshold
                        playedLongAgo || addedLongAgoNeverPlayed
                    }
                    .sortedWith(
                        compareBy<TrackItem> {
                            val last = context.statsOf(it).lastPlayedAtMs
                            if (last > 0L) last else it.addedAt
                        }.thenBy { it.identityKey },
                    )
            }

            AutoSmartPlaylistType.NEVER_PLAYED ->
                tracks
                    .filter { track ->
                        val stats = context.statsOf(track)
                        stats.playCount <= 0 && stats.lastPlayedAtMs <= 0L
                    }
                    .sortedWith(
                        compareByDescending<TrackItem> { it.addedAt }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.LOSSLESS ->
                tracks
                    .filter { isLosslessTrack(it, context.statsOf(it)) }
                    .sortedWith(
                        compareByDescending<TrackItem> { isHiResTrack(it, context.statsOf(it)) }
                            .thenByDescending { it.sampleRateHz }
                            .thenByDescending { it.addedAt }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.HI_RES ->
                tracks
                    .filter { isHiResTrack(it, context.statsOf(it)) }
                    .sortedWith(
                        compareByDescending<TrackItem> { it.sampleRateHz }
                            .thenByDescending { context.statsOf(it).bitDepth }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.DOWNLOADED ->
                tracks
                    .filter { context.isDownloaded(it) }
                    .sortedWith(
                        compareByDescending<TrackItem> { it.addedAt }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.LOCAL ->
                tracks
                    .filter { it.isLocal }
                    .sortedWith(
                        compareByDescending<TrackItem> { it.addedAt }
                            .thenBy { it.identityKey },
                    )

            AutoSmartPlaylistType.RECENT_REPEATED -> {
                val windowStart = context.nowMs - RECENT_REPEAT_WINDOW_DAYS * DAY_MS
                tracks
                    .filter { track ->
                        val stats = context.statsOf(track)
                        stats.recentRepeatCount >= 2 ||
                            (stats.lastPlayedAtMs >= windowStart && stats.playCount >= 3)
                    }
                    .sortedWith(
                        compareByDescending<TrackItem> { context.statsOf(it).recentRepeatCount }
                            .thenByDescending { context.statsOf(it).playCount }
                            .thenByDescending { context.statsOf(it).lastPlayedAtMs }
                            .thenBy { it.identityKey },
                    )
            }

            AutoSmartPlaylistType.TODAY_RECOMMEND -> {
                context.daily?.let { return it.take(safeLimit) }
                val epochDay = Instant.ofEpochMilli(context.nowMs)
                    .atZone(ZoneId.systemDefault())
                    .toLocalDate()
                    .toEpochDay()
                val playable = tracks.filter { it.playable }.ifEmpty { tracks }
                val stablePool = playable.sortedBy { it.identityKey }
                // Give a gentle boost to favorites & high-quality tracks while keeping daily determinism.
                val rng = Random(epochDay * 31L + 7L)
                stablePool
                    .map { track ->
                        val stats = context.statsOf(track)
                        val prefBonus = (if (context.isFavorite(track)) 0.25 else 0.0) +
                            (if (isLosslessTrack(track, stats)) 0.10 else 0.0) +
                            (if (stats.playCount == 0) 0.08 else 0.0)
                        track to (rng.nextDouble() + prefBonus)
                    }
                    .sortedByDescending { it.second }
                    .map { it.first }
                    .take(minOf(20, safeLimit))
            }
        }
        return result.take(safeLimit)
    }

    fun resolveAllAutoSmartPlaylists(
        context: DiscoveryContext,
        limit: Int = 100,
    ): Map<AutoSmartPlaylistType, List<TrackItem>> =
        AutoSmartPlaylistType.entries.associateWith { type ->
            resolveAutoSmartPlaylist(type, context, limit)
        }

    // ==================== I02: Custom Smart Playlists ====================

    fun evaluateCustomSmartPlaylist(
        playlist: CustomSmartPlaylist,
        context: DiscoveryContext,
        randomSeed: Long = 0L,
    ): List<TrackItem> {
        val activeRules = playlist.rules.filter { it.value.isNotBlank() }
        val matched = if (activeRules.isEmpty()) {
            context.tracks
        } else {
            context.tracks.filter { track ->
                when (playlist.matchMode) {
                    SmartMatchMode.ALL -> activeRules.all { rule -> matchesRule(track, rule, context) }
                    SmartMatchMode.ANY -> activeRules.any { rule -> matchesRule(track, rule, context) }
                }
            }
        }

        val sorted = when (playlist.sortBy) {
            SmartSortBy.TITLE ->
                matched.sortedWith(
                    compareBy<TrackItem> { SearchNormalizer.normalize(it.title) }
                        .thenBy { it.identityKey },
                )

            SmartSortBy.ARTIST ->
                matched.sortedWith(
                    compareBy<TrackItem> { SearchNormalizer.normalize(it.artist) }
                        .thenBy { SearchNormalizer.normalize(it.title) }
                        .thenBy { it.identityKey },
                )

            SmartSortBy.PLAY_COUNT_DESC ->
                matched.sortedWith(
                    compareByDescending<TrackItem> { context.statsOf(it).playCount }
                        .thenByDescending { context.statsOf(it).lastPlayedAtMs }
                        .thenBy { it.identityKey },
                )

            SmartSortBy.ADDED_DESC ->
                matched.sortedWith(
                    compareByDescending<TrackItem> { it.addedAt }
                        .thenBy { it.identityKey },
                )

            SmartSortBy.DURATION_DESC ->
                matched.sortedWith(
                    compareByDescending<TrackItem> { it.durationMs }
                        .thenBy { it.identityKey },
                )

            SmartSortBy.RANDOM -> {
                val seed = if (randomSeed != 0L) randomSeed else playlist.id.hashCode().toLong()
                matched.sortedBy { it.identityKey }.shuffled(Random(seed))
            }
        }

        return if (playlist.maxCount > 0) sorted.take(playlist.maxCount) else sorted
    }

    private fun matchesRule(
        track: TrackItem,
        rule: SmartRule,
        context: DiscoveryContext,
    ): Boolean {
        val rawVal = rule.value.trim()
        val normVal = SearchNormalizer.normalize(rawVal)
        val stats = context.statsOf(track)
        return when (rule.field) {
            SmartRuleField.ARTIST ->
                SearchNormalizer.normalize(track.artist).contains(normVal) ||
                    splitArtists(track.artist).any { SearchNormalizer.normalize(it).contains(normVal) }

            SmartRuleField.ALBUM ->
                SearchNormalizer.normalize(track.album).contains(normVal)

            SmartRuleField.FOLDER ->
                SearchNormalizer.normalize(context.folderOf(track)).contains(normVal)

            SmartRuleField.SOURCE -> {
                when (normVal) {
                    "local", "本地" -> track.isLocal
                    "download", "downloaded", "已下载" -> context.isDownloaded(track)
                    "cloud", "remote", "在线", "云端" -> !track.isLocal
                    else -> SearchNormalizer.normalize(track.sourceId).contains(normVal)
                }
            }

            SmartRuleField.FORMAT_QUALITY -> {
                val upper = rawVal.uppercase(Locale.ROOT)
                when (upper) {
                    "HI-RES", "HIRES" -> isHiResTrack(track, stats)
                    "SQ", "LOSSLESS", "无损" -> isLosslessTrack(track, stats)
                    "HQ", "高品质" -> track.bitrateKbps >= 320 || isLosslessTrack(track, stats)
                    else -> track.format.equals(rawVal, ignoreCase = true) ||
                        track.qualityBadge.equals(rawVal, ignoreCase = true)
                }
            }

            SmartRuleField.ADDED_WITHIN_DAYS -> {
                val days = rawVal.toLongOrNull() ?: return false
                val cutoff = context.nowMs - days.coerceAtLeast(0L) * DAY_MS
                track.addedAt >= cutoff
            }

            SmartRuleField.PLAY_COUNT_MIN -> {
                val minCount = rawVal.toIntOrNull() ?: return false
                stats.playCount >= minCount
            }

            SmartRuleField.PLAY_COUNT_MAX -> {
                val maxCount = rawVal.toIntOrNull() ?: return false
                stats.playCount <= maxCount
            }

            SmartRuleField.LAST_PLAYED_DAYS -> {
                val days = rawVal.toLongOrNull() ?: return false
                val cutoff = context.nowMs - days.coerceAtLeast(0L) * DAY_MS
                stats.lastPlayedAtMs in 1L..cutoff
            }

            SmartRuleField.FAVORITE -> {
                val wantFav = rawVal.equals("true", ignoreCase = true) ||
                    rawVal == "1" ||
                    rawVal == "是" ||
                    rawVal == "已收藏" || rawVal == "已喜欢"
                context.isFavorite(track) == wantFav
            }

            SmartRuleField.DURATION_MIN_SEC -> {
                val minSec = rawVal.toLongOrNull() ?: return false
                track.durationMs >= minSec * 1000L
            }

            SmartRuleField.DURATION_MAX_SEC -> {
                val maxSec = rawVal.toLongOrNull() ?: return false
                track.durationMs in 1L..(maxSec * 1000L)
            }

            SmartRuleField.KEYWORD_INCLUDE ->
                containsKeyword(track, normVal)

            SmartRuleField.KEYWORD_EXCLUDE ->
                !containsKeyword(track, normVal)
        }
    }

    private fun containsKeyword(track: TrackItem, normalizedKeyword: String): Boolean {
        if (normalizedKeyword.isEmpty()) return true
        val haystack = SearchNormalizer.normalize(
            "${track.title} ${track.artist} ${track.album} ${track.lyricsText}",
        )
        return haystack.contains(normalizedKeyword)
    }

    fun serializeCustomSmartPlaylists(playlists: List<CustomSmartPlaylist>): String {
        val array = JSONArray()
        for (item in playlists) {
            val obj = JSONObject()
            obj.put("id", item.id)
            obj.put("name", item.name)
            obj.put("matchMode", item.matchMode.name)
            obj.put("sortBy", item.sortBy.name)
            obj.put("maxCount", item.maxCount)
            obj.put("createdAtMs", item.createdAtMs)
            val rulesArr = JSONArray()
            for (rule in item.rules) {
                val rObj = JSONObject()
                rObj.put("field", rule.field.name)
                rObj.put("value", rule.value)
                rulesArr.put(rObj)
            }
            obj.put("rules", rulesArr)
            array.put(obj)
        }
        return array.toString()
    }

    fun deserializeCustomSmartPlaylists(json: String): List<CustomSmartPlaylist> {
        if (json.isBlank()) return emptyList()
        return runCatching {
            val array = JSONArray(json)
            val result = ArrayList<CustomSmartPlaylist>(array.length())
            for (i in 0 until array.length()) {
                val obj = array.optJSONObject(i) ?: continue
                val id = obj.optString("id", "").trim()
                val name = obj.optString("name", "").trim()
                if (id.isEmpty() || name.isEmpty()) continue
                val matchMode = SmartMatchMode.entries.firstOrNull {
                    it.name.equals(obj.optString("matchMode"), ignoreCase = true)
                } ?: SmartMatchMode.ALL
                val sortBy = SmartSortBy.entries.firstOrNull {
                    it.name.equals(obj.optString("sortBy"), ignoreCase = true)
                } ?: SmartSortBy.ADDED_DESC
                val maxCount = obj.optInt("maxCount", 100).coerceAtLeast(1)
                val createdAtMs = obj.optLong("createdAtMs", 0L)
                val rulesArr = obj.optJSONArray("rules")
                val rules = mutableListOf<SmartRule>()
                if (rulesArr != null) {
                    for (r in 0 until rulesArr.length()) {
                        val rObj = rulesArr.optJSONObject(r) ?: continue
                        val field = SmartRuleField.entries.firstOrNull {
                            it.name.equals(rObj.optString("field"), ignoreCase = true)
                        } ?: continue
                        val value = rObj.optString("value", "")
                        rules.add(SmartRule(field = field, value = value))
                    }
                }
                result.add(
                    CustomSmartPlaylist(
                        id = id,
                        name = name,
                        matchMode = matchMode,
                        rules = rules,
                        sortBy = sortBy,
                        maxCount = maxCount,
                        createdAtMs = createdAtMs,
                    ),
                )
            }
            result
        }.getOrDefault(emptyList())
    }

    // ==================== I03: Artist Aggregation ====================

    /** Names that contain a separator themselves. */
    private val wholeArtistNames = setOf(
        "ac/dc", "simon & garfunkel", "earth, wind & fire", "tyler, the creator", "hall & oates",
        "daryl hall & john oates", "mumford & sons", "crosby, stills & nash", "crosby, stills, nash & young",
        "emerson, lake & palmer", "blood, sweat & tears", "peter, paul & mary", "peter, paul and mary",
        "above & beyond", "florence + the machine",
    )

    fun splitArtists(rawArtist: String): List<String> {
        if (rawArtist.trim().isUnknownArtist()) return listOf(UNKNOWN_ARTIST)
        if (rawArtist.trim().lowercase() in wholeArtistNames) return listOf(rawArtist.trim())
        val parts = artistSplitRegex.split(rawArtist)
            .map { it.trim().trim('(', ')', '（', '）') }
            .filterNot { it.isUnknownArtist() }
            .distinctBy { SearchNormalizer.normalize(it) }
        return parts.ifEmpty { listOf(UNKNOWN_ARTIST) }
    }

    fun buildArtistDetail(
        artistName: String,
        context: DiscoveryContext,
    ): ArtistDetailModel {
        val targetNorm = SearchNormalizer.normalize(if (artistName.trim().isUnknownArtist()) UNKNOWN_ARTIST else artistName)
        val matchedTracks = context.tracks.filter { track ->
            splitArtists(track.artist).any { SearchNormalizer.normalize(it) == targetNorm }
        }
        val displayName = matchedTracks
            .flatMap { splitArtists(it.artist) }
            .firstOrNull { SearchNormalizer.normalize(it) == targetNorm }
            ?: artistName.takeUnless { it.isUnknownArtist() } ?: UNKNOWN_ARTIST

        return artistDetail(displayName, matchedTracks, context)
    }

    private fun artistDetail(
        displayName: String, matchedTracks: List<TrackItem>, context: DiscoveryContext,
    ): ArtistDetailModel {
        val coverUri = matchedTracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty()
        val artistContext = context.copy(tracks = matchedTracks)
        val albums = buildAllAlbumsInternal(artistContext, includeRelated = false)
        val favoriteTracks = matchedTracks.filter { context.isFavorite(it) }
        val recentTracks = matchedTracks
            .filter { context.statsOf(it).lastPlayedAtMs > 0L }
            .sortedByDescending { context.statsOf(it).lastPlayedAtMs }
        val mostPlayedTracks = matchedTracks
            .filter { context.statsOf(it).playCount > 0 }
            .sortedWith(
                compareByDescending<TrackItem> { context.statsOf(it).playCount }
                    .thenByDescending { context.statsOf(it).lastPlayedAtMs },
            )

        return ArtistDetailModel(
            name = displayName,
            coverUri = coverUri,
            tracks = matchedTracks,
            albums = albums,
            favoriteTracks = favoriteTracks,
            recentTracks = recentTracks,
            mostPlayedTracks = mostPlayedTracks,
        )
    }

    fun buildAllArtists(context: DiscoveryContext): List<ArtistDetailModel> {
        val displayByNorm = LinkedHashMap<String, String>()
        val groups = mutableMapOf<String, MutableList<TrackItem>>()
        for (track in context.tracks) {
            for (artist in splitArtists(track.artist)) {
                val norm = SearchNormalizer.normalize(artist)
                displayByNorm.putIfAbsent(norm, artist)
                val group = groups.getOrPut(norm) { mutableListOf() }
                if (group.lastOrNull() !== track) group.add(track)
            }
        }
        return displayByNorm.map { (key, name) ->
            artistDetail(name, groups.getValue(key), context)
        }
            .sortedWith(
                compareByDescending<ArtistDetailModel> { it.tracks.size }
                    .thenBy { SearchNormalizer.normalize(it.name) },
            )
    }

    // ==================== I04: Album Aggregation ====================

    fun buildAllAlbums(context: DiscoveryContext): List<AlbumDetailModel> =
        buildAllAlbumsInternal(context, includeRelated = true)

    fun buildAlbumDetail(
        albumKey: String,
        context: DiscoveryContext,
    ): AlbumDetailModel? {
        val all = buildAllAlbumsInternal(context, includeRelated = false)
        return all.firstOrNull { it.key == albumKey }?.let { withRelatedAlbums(it, all) }
    }

    fun buildAlbumDetailByTitleAndArtist(
        albumTitle: String,
        albumArtist: String = "",
        context: DiscoveryContext,
        mediaAlbumId: Long? = null,
    ): AlbumDetailModel? {
        // If a specific edition disappeared, never silently open a different one with the same labels.
        if (mediaAlbumId != null) return buildAlbumDetail("album:media:$mediaAlbumId", context)
        val all = buildAllAlbumsInternal(context, includeRelated = false)
        val normTitle = SearchNormalizer.normalize(albumTitle)
        val normArtist = SearchNormalizer.normalize(albumArtist)
        val match = all.firstOrNull { album ->
            SearchNormalizer.normalize(album.title) == normTitle &&
                (normArtist.isEmpty() || SearchNormalizer.normalize(album.albumArtist) == normArtist)
        } ?: all.singleOrNull { SearchNormalizer.normalize(it.title) == normTitle } ?: return null
        return withRelatedAlbums(match, all)
    }

    private fun buildAllAlbumsInternal(
        context: DiscoveryContext,
        includeRelated: Boolean,
    ): List<AlbumDetailModel> {
        if (context.tracks.isEmpty()) return emptyList()

        // Group tracks by canonical album key distinguishing:
        // 1) Unknown albums
        // 2) Compilations (Various Artists / 群星 / 合辑)
        // 3) Same-title albums from different artists
        val grouped = LinkedHashMap<String, MutableList<TrackItem>>()
        for (track in context.tracks) {
            val key = resolveAlbumKey(track, context.statsOf(track))
            grouped.getOrPut(key) { mutableListOf() }.add(track)
        }

        val baseAlbums = grouped.map { (key, tracks) ->
            albumDetail(key, tracks, context)
        }.sortedWith(
            compareBy<AlbumDetailModel> { it.isUnknown }
                .thenByDescending { it.year }
                .thenBy { SearchNormalizer.normalize(it.title) },
        )

        if (!includeRelated) return baseAlbums

        return baseAlbums.map { withRelatedAlbums(it, baseAlbums) }
    }

    private fun albumLabels(key: String, tracks: List<TrackItem>, context: DiscoveryContext): Triple<String, String, Boolean> {
        val isUnknown = key == "album:unknown"
        val explicit = tracks.firstNotNullOfOrNull {
            context.statsOf(it).albumArtist.trim().takeUnless { s -> s.isUnknownArtist() }
        }
        val isCompilation = key.startsWith("album:compilation:") || (key.startsWith("album:media:") &&
            (SearchNormalizer.normalize(explicit ?: tracks.first().artist) in compilationMarkers ||
                (explicit == null && tracks.any { splitArtists(it.artist).first() != splitArtists(tracks.first().artist).first() })))
        val title = if (isUnknown) {
            "未知专辑"
        } else {
            tracks.firstOrNull { it.album.isNotBlank() }?.album?.trim().orEmpty().ifBlank { "未知专辑" }
        }
        val albumArtist = when {
            isUnknown -> UNKNOWN_ARTIST
            explicit != null -> explicit
            isCompilation -> "群星"
            else -> splitArtists(tracks.first().artist).first()
        }
        return Triple(title, albumArtist, isCompilation)
    }

    private fun albumDetail(key: String, tracks: List<TrackItem>, context: DiscoveryContext): AlbumDetailModel {
        val (title, albumArtist, isCompilation) = albumLabels(key, tracks, context)
        val isUnknown = key == "album:unknown"
        val year = tracks.maxOf { context.statsOf(it).year }.coerceAtLeast(0)
        val coverUri = tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty()
        val totalDurationMs = tracks.sumOf { it.durationMs.coerceAtLeast(0L) }

        val discGroups = tracks
            .groupBy { context.statsOf(it).discNumber.let { d -> if (d > 0) d else 1 } }
            .toSortedMap()
            .mapValues { (_, discTracks) ->
                discTracks.sortedWith(
                    compareBy<TrackItem> {
                        val num = context.statsOf(it).trackNumber
                        if (num > 0) num else Int.MAX_VALUE
                    }
                        .thenBy { SearchNormalizer.normalize(it.title) }
                        .thenBy { it.identityKey },
                )
            }

        return AlbumDetailModel(
            key = key,
            title = title,
            albumArtist = albumArtist,
            year = year,
            coverUri = coverUri,
            totalDurationMs = totalDurationMs,
            discGroups = discGroups,
            isCompilation = isCompilation,
            isUnknown = isUnknown,
        )
    }

    private fun withRelatedAlbums(album: AlbumDetailModel, baseAlbums: List<AlbumDetailModel>): AlbumDetailModel {
        val albumArtists = splitArtists(album.albumArtist)
            .map { SearchNormalizer.normalize(it) }
            .toSet()
        val trackArtists = album.allTracks
            .flatMap { splitArtists(it.artist) }
            .map { SearchNormalizer.normalize(it) }
            .toSet()
        val related = baseAlbums
            .asSequence()
            .filter { other -> other.key != album.key && !other.isUnknown }
            .map { other ->
                val otherArtists = (
                    splitArtists(other.albumArtist) +
                        other.allTracks.flatMap { splitArtists(it.artist) }
                    ).map { SearchNormalizer.normalize(it) }.toSet()
                var relScore = 0
                if (albumArtists.any { it in otherArtists }) relScore += 50
                if (trackArtists.any { it in otherArtists }) relScore += 25
                if (album.year > 0 && other.year > 0 && kotlin.math.abs(album.year - other.year) <= 2) {
                    relScore += 10
                }
                other to relScore
            }
            .filter { it.second > 0 }
            .sortedWith(
                compareByDescending<Pair<AlbumDetailModel, Int>> { it.second }
                    .thenByDescending { it.first.year },
            )
            .take(6)
            .map { it.first }
            .toList()
        return album.copy(relatedAlbums = related)
    }

    fun resolveAlbumKey(track: TrackItem, stats: TrackListeningStats = TrackListeningStats()): String {
        return albumKey(track, SearchNormalizer.normalize(track.album), stats) {
            SearchNormalizer.normalize(splitArtists(track.artist).firstOrNull().orEmpty())
        }
    }

    private inline fun albumKey(track: TrackItem, normAlbum: String, stats: TrackListeningStats, primary: () -> String): String {
        if (normAlbum in unknownAlbumMarkers) return "album:unknown"
        val explicit = stats.albumArtist.ifBlank { track.albumArtist }.trim()
        // One compilation can span several MediaStore identifiers. Retain the edition ID
        // for legacy rows without an explicit credit, even when singers differ.
        val primaryArtist = if (explicit.isUnknownArtist()) {
            track.mediaStoreAlbumId()?.let { return "album:media:$it" }
            primary()
        } else SearchNormalizer.normalize(explicit)
        return if (primaryArtist in compilationMarkers) "album:compilation:$normAlbum"
            else "album:$normAlbum::$primaryArtist"
    }

    // ==================== I05: Enhanced Search ====================

    internal class SearchRow(
        val track: TrackItem, val title: SearchText, val artist: SearchText, val album: SearchText,
    )

    internal class ArtistGroup(val name: SearchText) {
        val tracks = mutableListOf<TrackItem>()
    }

    internal class AlbumGroup(
        val tracks: List<TrackItem>, val title: SearchText, val artist: SearchText,
    )

    internal class SearchIndex(context: DiscoveryContext) {
        val rows = ArrayList<SearchRow>(context.tracks.size)
        val artists = linkedMapOf<String, ArtistGroup>()
        val albums: Map<String, AlbumGroup>
        val folders = linkedMapOf<String, Int>()
        val suggestions = linkedMapOf<String, Pair<SearchText, Int>>()

        init {
            val fields = hashMapOf<String, SearchText>()
            val grouped = linkedMapOf<String, MutableList<TrackItem>>()
            val splits = hashMapOf<String, List<ArtistGroup>>()
            fun field(text: String) = fields.getOrPut(text) { SearchText(text) }
            fun suggest(text: String, weight: Int) {
                val key = text.trim()
                if (key.isNotEmpty() && (suggestions[key]?.second ?: 0) < weight) {
                    suggestions[key] = field(key) to weight
                }
            }
            for (track in context.tracks) {
                val groups = splits.getOrPut(track.artist) {
                    splitArtists(track.artist).map { name ->
                        val artist = field(name)
                        suggest(name, 90)
                        artists.getOrPut(artist.normalized) { ArtistGroup(artist) }
                    }
                }
                for (group in groups) {
                    if (group.tracks.lastOrNull() !== track) group.tracks.add(track)
                }
                val album = field(track.album)
                val key = albumKey(track, album.normalized, context.statsOf(track)) { groups.first().name.normalized }
                grouped.getOrPut(key) { ArrayList(1) }.add(track)
                suggest(track.album, 70)
                val path = context.folderOf(track)
                if (path.isNotBlank()) folders[path] = (folders[path] ?: 0) + 1
                rows.add(SearchRow(track, SearchText(track.title), field(track.artist), album))
            }
            albums = grouped.mapValues { (key, tracks) ->
                val (title, artist) = albumLabels(key, tracks, context)
                AlbumGroup(tracks, field(title), field(artist))
            }
            context.playlists.forEach { suggest(it.name, 65) }
        }
    }

    fun searchEnhanced(
        query: String,
        context: DiscoveryContext,
        sortBy: SearchSortBy = SearchSortBy.RELEVANCE,
        qualityFilter: SearchQualityFilter = SearchQualityFilter.ALL,
        sourceFilter: SearchSourceFilter = SearchSourceFilter.ALL,
    ): EnhancedSearchResult {
        val tokens = SearchNormalizer.tokenize(query).map(::SearchToken)
        val index = context.searchIndex
        val suggestions = suggestions(index, tokens, 8)
        if (tokens.isEmpty()) {
            return EnhancedSearchResult(query, emptyList(), emptyList(), emptyList(), emptyList(), emptyList(), suggestions)
        }
        val trackHits = index.rows.mapNotNull { row ->
            val track = row.track
            val passSource = when (sourceFilter) {
                SearchSourceFilter.ALL -> true
                SearchSourceFilter.LOCAL -> track.isLocal
                SearchSourceFilter.DOWNLOADED -> context.isDownloaded(track)
                SearchSourceFilter.CLOUD -> !track.isLocal
            }
            if (!passSource) return@mapNotNull null
            val passQuality = when (qualityFilter) {
                SearchQualityFilter.ALL -> true
                SearchQualityFilter.HI_RES -> isHiResTrack(track, context.statsOf(track))
                SearchQualityFilter.LOSSLESS -> isLosslessTrack(track, context.statsOf(track))
                SearchQualityFilter.HIGH_QUALITY -> track.bitrateKbps >= 320 || isLosslessTrack(track, context.statsOf(track))
            }
            if (!passQuality) return@mapNotNull null
            scoreTrack(row, tokens)?.let { RankedHit(row, it) }
        }.sortedWith(
            when (sortBy) {
                SearchSortBy.RELEVANCE -> compareByDescending<RankedHit> { it.hit.score }
                    .thenBy { it.row.title.normalized }
                SearchSortBy.TITLE -> compareBy<RankedHit> { it.row.title.normalized }.thenByDescending { it.hit.score }
                SearchSortBy.ARTIST -> compareBy<RankedHit> { it.row.artist.normalized }.thenByDescending { it.hit.score }
                SearchSortBy.DURATION -> compareByDescending<RankedHit> { it.row.track.durationMs }
                    .thenByDescending { it.hit.score }
                SearchSortBy.QUALITY -> compareByDescending<RankedHit> {
                    qualityRank(it.row.track, context.statsOf(it.row.track))
                }.thenByDescending { it.row.track.sampleRateHz }.thenByDescending { it.hit.score }
            },
        ).map { it.hit }

        // Only matching groups need the full, sorted artist or album details.
        val artistHits = index.artists.values.mapNotNull { group ->
            val score = group.name.scoreAll(tokens, 100)
            if (score == 0) return@mapNotNull null
            ArtistSearchHit(
                artistDetail(group.name.text, group.tracks, context),
                score + minOf(group.tracks.size, 20), group.name.highlights(tokens),
            )
        }.sortedWith(compareByDescending<ArtistSearchHit> { it.score }.thenByDescending { it.artist.tracks.size }
            .thenBy { SearchNormalizer.normalize(it.artist.name) })

        val albumHits = index.albums.mapNotNull { (key, group) ->
            var score = 0
            for (token in tokens) {
                val points = group.title.score(token, 100) + group.artist.score(token, 60)
                if (points == 0 && !(token.roman && tokens.size > 1 &&
                    spansFields(group.title, group.artist, null, null, token.value))) return@mapNotNull null
                score += points
            }
            if (score <= 0) return@mapNotNull null
            AlbumSearchHit(albumDetail(key, group.tracks, context), score,
                group.title.highlights(tokens), group.artist.highlights(tokens))
        }.sortedWith(compareByDescending<AlbumSearchHit> { it.score }.thenBy { it.album.isUnknown }
            .thenByDescending { it.album.year }.thenBy { SearchNormalizer.normalize(it.album.title) })

        val playlistHits = context.playlists.mapNotNull { pl ->
            val field = SearchText(pl.name)
            val score = field.scoreAll(tokens, 90)
            if (score > 0) PlaylistSearchHit(pl, score, field.highlights(tokens)) else null
        }.sortedByDescending { it.score }

        val folderHits = index.folders.mapNotNull { (path, count) ->
            val score = SearchText(path).scoreAll(tokens, 70)
            if (score == 0) return@mapNotNull null
            val name = path.substringAfterLast('/').substringAfterLast('\\').ifBlank { path }
            FolderSearchHit(path, name, count, score, SearchText(name).highlights(tokens))
        }.sortedByDescending { it.score }
        return EnhancedSearchResult(query, trackHits, artistHits, albumHits, playlistHits, folderHits, suggestions)
    }

    private class RankedHit(val row: SearchRow, val hit: TrackSearchHit)

    fun suggestQueries(prefix: String, context: DiscoveryContext, limit: Int = 8): List<String> =
        suggestions(context.searchIndex, SearchNormalizer.tokenize(prefix).map(::SearchToken), limit)

    private fun suggestions(index: SearchIndex, tokens: List<SearchToken>, limit: Int): List<String> {
        val cap = limit.coerceAtLeast(1)
        val selected = hashMapOf<String, Int>()
        val best = java.util.TreeSet(compareByDescending<Pair<String, Int>> { it.second }.thenBy { it.first })
        fun consider(field: SearchText, weight: Int) {
            val score = if (tokens.isEmpty()) weight else field.scoreAll(tokens, weight)
            if (score <= 0) return
            val key = field.text.trim()
            if (key.isEmpty()) return
            if (best.size == cap) {
                val last = best.last()
                if (score < last.second || (score == last.second && key >= last.first)) return
            }
            val previous = selected[key]
            if (previous != null) {
                if (previous >= score) return
                best.remove(key to previous)
            }
            selected[key] = score
            best.add(key to score)
            if (best.size > cap) selected.remove(best.pollLast()!!.first)
        }
        index.rows.forEach { consider(it.title, 100) }
        for ((field, weight) in index.suggestions.values) consider(field, weight)
        return best.map { it.first }
    }

    private fun scoreTrack(row: SearchRow, tokens: List<SearchToken>): TrackSearchHit? {
        // Never retain normalized lyrics or their two transliterations in the index.
        val lyrics = row.track.lyricsText.takeUnless { it.isBlank() }?.let(::SearchText)
        var total = 0
        var matchedLyrics = false
        for (token in tokens) {
            val lyric = lyrics?.score(token, 35) ?: 0
            val score = row.title.score(token, 120) + row.artist.score(token, 90) + row.album.score(token, 60) + lyric
            if (score == 0) {
                // The old combined pinyin form also allowed a token spanning
                // adjacent fields. It satisfied the filter but added no points.
                if (!token.roman || tokens.size == 1 || !spansFields(row.title, row.artist, row.album, lyrics, token.value)) return null
            }
            total += score
            if (lyric > 0) matchedLyrics = true
        }
        if (total <= 0) return null
        return TrackSearchHit(
            row.track, total, matchedLyrics,
            if (matchedLyrics) extractLyricsSnippet(row.track.lyricsText, tokens.map { it.value }) else "",
            row.title.highlights(tokens), row.artist.highlights(tokens), row.album.highlights(tokens),
        )
    }

    private fun spansFields(
        title: SearchText, artist: SearchText, album: SearchText?, lyrics: SearchText?, term: String,
    ): Boolean {
        if (term.length < 2) return false
        val a = title.pinyin()
        val b = artist.pinyin()
        val c = album?.pinyin()
        val d = lyrics?.pinyin()
        // An intra-field hit would already have scored. A cross-field match
        // cannot consume more than term.length - 1 characters of the lyrics.
        return (a.first + b.first + c?.first.orEmpty() + d?.first.orEmpty().take(term.length - 1)).contains(term) ||
            (a.second + b.second + c?.second.orEmpty() + d?.second.orEmpty().take(term.length - 1)).contains(term)
    }

    private val timeTag = Regex("""\[\d{1,2}:\d{2}(?:\.\d{1,3})?]""")

    private fun extractLyricsSnippet(lyrics: String, tokens: List<String>): String {
        val lines = lyrics.lineSequence()
            .map { line -> line.replace(timeTag, "").trim() }
            .filter { it.isNotEmpty() }
        val hitLine = lines.firstOrNull { line ->
            val norm = SearchNormalizer.normalize(line)
            val full = SearchNormalizer.toPinyinFull(line)
            val init = SearchNormalizer.toPinyinInitials(line)
            tokens.any { t -> norm.contains(t) || full.contains(t) || init.contains(t) }
        } ?: return ""
        return if (hitLine.length > 48) hitLine.take(48) + "…" else hitLine
    }
}

private fun extractFolderFromUri(uri: String): String {
    if (uri.isBlank()) return ""
    val cleaned = uri
        .removePrefix("file://")
        .substringBefore('?')
        .replace('\\', '/')
    val lastSlash = cleaned.lastIndexOf('/')
    return if (lastSlash > 0) cleaned.substring(0, lastSlash) else ""
}
