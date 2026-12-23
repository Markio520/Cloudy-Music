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

android {
    namespace = "com.markio520.cloudymusic"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.markio520.cloudymusic"
        minSdk = 28
        targetSdk = 35
        versionCode = 1
        versionName = "1.0.0"

        // Ed25519 public key (base64, 32 raw bytes) for update-android.json.sig. Empty until the release key
        // exists: manifests are then treated as unverified and never installed in-app (decisions 22–23).
        buildConfigField(
            "String",
            "UPDATE_PUBLIC_KEY",
            "\"${providers.gradleProperty("cloudy.updatePublicKey").getOrElse("")}\"",
        )

        ndk {
            abiFilters += listOf("arm64-v8a", "x86_64")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
        }
        debug {
            isDebuggable = true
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
    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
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
    implementation("androidx.compose.material:material-icons-extended")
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
}
