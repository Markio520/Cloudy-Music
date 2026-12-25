package android.os

import java.io.File

/** 本机单元测试用的 Environment：下载和缓存在同一个存储上，见 SqliteHost。 */
object Environment {
    const val DIRECTORY_MUSIC = "Music"

    @JvmStatic
    fun isExternalStorageEmulated(): Boolean = true

    @JvmStatic
    fun getExternalStorageDirectory(): File = File("/")
}
