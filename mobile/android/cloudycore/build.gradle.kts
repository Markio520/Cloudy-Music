plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

// The Go core is built outside Gradle. Without it a package installs and then cannot work.
val jniLibsDir = rootDir.resolve("../../build/mobile/android/jniLibs")

android {
    namespace = "com.markio520.cloudymusic.core"
    compileSdk = 35

    defaultConfig {
        minSdk = 28
        consumerProguardFiles("consumer-rules.pro")
    }

    sourceSets {
        getByName("main") {
            jniLibs.srcDirs(jniLibsDir)
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

// Only what packs the libraries asks for them; unit tests run without.
for ((variant, abis) in listOf("Debug" to listOf("arm64-v8a", "x86_64"), "Release" to listOf("arm64-v8a"))) {
    val check = tasks.register("check${variant}CoreLibrary") {
        val libraries = abis.map { jniLibsDir.resolve("$it/libcloudycore.so") }
        doLast {
            val missing = libraries.filterNot { it.isFile }
            if (missing.isNotEmpty()) {
                throw GradleException(
                    "缺少 Go 核心库：${missing.joinToString("、") { it.canonicalPath }}。先用 scripts/mobile/build-android.ps1 编译。",
                )
            }
        }
    }
    tasks.matching { it.name == "merge${variant}JniLibFolders" }.configureEach { dependsOn(check) }
}

dependencies {
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
