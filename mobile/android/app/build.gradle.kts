import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

/**
 * Copies the documents the app shows in 关于 (licence, credits, 隐私政策, 用户协议, 更新日志) from the repo's
 * single sources into generated assets, so they are never duplicated in git.
 */
abstract class BundleDocsTask : DefaultTask() {
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val sources: ConfigurableFileCollection

    @get:Input
    abstract val targets: ListProperty<String>

    @get:OutputDirectory
    abstract val outputDir: DirectoryProperty

    @TaskAction
    fun copy() {
        val out = outputDir.get().asFile
        out.deleteRecursively()
        sources.files.toList().zip(targets.get()).forEach { (src, target) ->
            val dest = File(out, target)
            dest.parentFile.mkdirs()
            src.copyTo(dest, overwrite = true)
        }
    }
}

val repoRoot = rootDir.resolve("../..")
val bundledDocs = linkedMapOf(
    "LICENSE" to "licenses/LICENSE.txt",
    "docs/credits.md" to "licenses/credits.md",
    "docs/legal/隐私政策.md" to "legal/privacy.md",
    "docs/legal/用户协议.md" to "legal/terms.md",
    "docs/mobile/android-changelog.md" to "changelog.md",
)
val bundleDocs = tasks.register<BundleDocsTask>("bundleDocs") {
    sources.from(bundledDocs.keys.map { repoRoot.resolve(it) })
    targets.set(bundledDocs.values.toList())
}

// Interface tests run on the JVM against Robolectric's Android 15 image (test only, never packaged).
// ROBOLECTRIC_DEPS points at a directory that already holds the jar; otherwise Gradle fetches it once.
val robolectricImage: Configuration by configurations.creating
val localRobolectric: String? = providers.environmentVariable("ROBOLECTRIC_DEPS").orNull
val robolectricSdk = tasks.register<Sync>("robolectricSdk") {
    from(robolectricImage)
    into(layout.buildDirectory.dir("robolectric-sdk"))
}
val robolectricDir: Provider<Directory> =
    if (localRobolectric != null) provider { layout.projectDirectory.dir(localRobolectric) }
    else layout.buildDirectory.dir("robolectric-sdk")

// What only the owner has. Each value comes from the environment or from mobile/android/release.properties
// (ignored by git); nothing here is ever generated or committed.
val releaseFile = rootDir.resolve("release.properties")
val releaseProperties = Properties().apply { if (releaseFile.isFile) releaseFile.inputStream().use(::load) }
fun releaseSetting(name: String): String =
    (providers.environmentVariable(name).orNull ?: releaseProperties.getProperty(name)).orEmpty().trim()

val signingNames = listOf("CLOUDY_KEYSTORE", "CLOUDY_KEYSTORE_PASSWORD", "CLOUDY_KEY_ALIAS", "CLOUDY_KEY_PASSWORD")
// Ed25519 public key (base64, 32 raw bytes) for update-android.json.sig; empty = updates open the release page.
val updateKeyName = "CLOUDY_UPDATE_PUBLIC_KEY"
val canSign = signingNames.all { releaseSetting(it).isNotEmpty() }

/** Stops a release package before any work when something it needs is missing. */
val checkReleaseSettings = tasks.register("checkReleaseSettings") {
    val missing = (signingNames + updateKeyName).filter { releaseSetting(it).isEmpty() }
    val keystore = releaseSetting("CLOUDY_KEYSTORE")
    val file = releaseFile.path
    doLast {
        if (missing.isNotEmpty()) {
            throw GradleException("正式包缺少：${missing.joinToString("、")}。请设为环境变量，或写进 $file（不入库）。")
        }
        if (!File(keystore).isFile) throw GradleException("找不到签名密钥文件：$keystore（要写绝对路径）")
    }
}
tasks.matching { it.name == "preReleaseBuild" }.configureEach { dependsOn(checkReleaseSettings) }

android {
    namespace = "com.markio520.cloudymusic"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.markio520.cloudymusic"
        minSdk = 28
        targetSdk = 35
        versionCode = 1
        versionName = "1.0.0"

        buildConfigField("String", "UPDATE_PUBLIC_KEY", "\"${releaseSetting(updateKeyName)}\"")
    }

    if (canSign) {
        signingConfigs.create("release") {
            storeFile = File(releaseSetting("CLOUDY_KEYSTORE"))
            storePassword = releaseSetting("CLOUDY_KEYSTORE_PASSWORD")
            keyAlias = releaseSetting("CLOUDY_KEY_ALIAS")
            keyPassword = releaseSetting("CLOUDY_KEY_PASSWORD")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            signingConfig = signingConfigs.findByName("release")
            ndk { abiFilters += "arm64-v8a" }
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
        }
        debug {
            isDebuggable = true
            // x86_64 is only for the emulator.
            ndk { abiFilters += listOf("arm64-v8a", "x86_64") }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    testOptions.unitTests {
        isIncludeAndroidResources = true
        all {
            it.maxHeapSize = "1536m"
            it.systemProperty("robolectric.graphicsMode", "NATIVE")
            it.systemProperty("robolectric.offline", "true")
            it.systemProperty("robolectric.dependency.dir", robolectricDir.get().asFile.path)
            it.systemProperty("cloudy.shots", providers.environmentVariable("CLOUDY_SHOTS").getOrElse(""))
            if (localRobolectric == null) it.dependsOn(robolectricSdk)
        }
    }
    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
    lint {
        // 正式包仅面向 ARM64 手机设备（arm64-v8a），不面向 ChromeOS x86_64 分发。
        disable += "ChromeOsAbiSupport"
    }
}

androidComponents {
    onVariants { variant ->
        variant.sources.assets?.addGeneratedSourceDirectory(bundleDocs, BundleDocsTask::outputDir)
    }
}

dependencies {
    implementation(project(":cloudycore"))

    // Jetpack Compose BOM + Material 3
    val composeBom = platform("androidx.compose:compose-bom:2025.01.00")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.animation:animation")
    implementation("androidx.compose.foundation:foundation")

    // Core & Lifecycle & Edge-to-Edge Activity
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-compose:1.10.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.7")

    // Coroutines
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-guava:1.9.0")

    // AndroidX Media3 (ExoPlayer + MediaSessionService + Notification/Lockscreen)
    val media3Version = "1.5.1"
    implementation("androidx.media3:media3-exoplayer:$media3Version")
    implementation("androidx.media3:media3-session:$media3Version")
    implementation("androidx.media3:media3-common:$media3Version")

    // Image loading (Album covers & local artwork)
    implementation("io.coil-kt:coil-compose:2.7.0")

    // CameraX + ZXing core for offline Private Cloud QR code scanning
    val cameraXVersion = "1.4.1"
    implementation("androidx.camera:camera-core:$cameraXVersion")
    implementation("androidx.camera:camera-camera2:$cameraXVersion")
    implementation("androidx.camera:camera-lifecycle:$cameraXVersion")
    implementation("androidx.camera:camera-view:$cameraXVersion")
    implementation("com.google.zxing:core:3.5.3")

    // Unit Testing
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.9.0")
    testImplementation("org.json:json:20240303")
    testImplementation(composeBom)
    testImplementation("org.robolectric:robolectric:4.14.1")
    testImplementation("androidx.compose.ui:ui-test-junit4")
    robolectricImage("org.robolectric:android-all-instrumented:15-robolectric-12650502-i7") { isTransitive = false }
}
