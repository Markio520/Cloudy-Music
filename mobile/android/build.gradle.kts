plugins {
    id("com.android.application") version "8.7.3" apply false
    id("com.android.library") version "8.7.3" apply false
    id("org.jetbrains.kotlin.android") version "2.0.21" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.0.21" apply false
}

// Keep all Gradle build outputs inside D:\Cloudy-Music\build\mobile\android\gradle-out
// to honor directory-standard.md and keep C: drive untouched.
val sharedBuildRoot = file("${rootDir}/../../build/mobile/android/gradle-out")
layout.buildDirectory.set(file("$sharedBuildRoot/root"))
subprojects {
    layout.buildDirectory.set(file("$sharedBuildRoot/${project.name}"))
}
