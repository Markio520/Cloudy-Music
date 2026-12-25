# JNI: `NativeBridge` is kept by the cloudycore module itself (consumer-rules.pro).

# Crash reports stay readable: line numbers are kept, file names are hidden, and mapping.txt (archived by
# scripts/mobile/build-android.ps1 -Release) turns the short names back.
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile
