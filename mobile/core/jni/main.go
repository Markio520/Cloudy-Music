//go:build android && cgo

package main

/*
#include <jni.h>
#include <stdlib.h>

static const char* jniGetUTF(JNIEnv* env, jstring s) {
    if (s == NULL) return NULL;
    return (*env)->GetStringUTFChars(env, s, NULL);
}

static void jniReleaseUTF(JNIEnv* env, jstring s, const char* c) {
    if (s != NULL && c != NULL) {
        (*env)->ReleaseStringUTFChars(env, s, c);
    }
}

static jstring jniNewUTF(JNIEnv* env, const char* c) {
    if (c == NULL) return (*env)->NewStringUTF(env, "");
    return (*env)->NewStringUTF(env, c);
}
*/
import "C"
import (
	"unsafe"

	"github.com/Markio520/Cloudy-Music/mobile/core"
)

//export Java_com_markio520_cloudymusic_core_NativeBridge_nativeInvoke
func Java_com_markio520_cloudymusic_core_NativeBridge_nativeInvoke(
	env *C.JNIEnv,
	_ C.jclass,
	jMethod C.jstring,
	jPayload C.jstring,
) C.jstring {
	cMethod := C.jniGetUTF(env, jMethod)
	cPayload := C.jniGetUTF(env, jPayload)
	method := ""
	if cMethod != nil {
		method = C.GoString(cMethod)
		C.jniReleaseUTF(env, jMethod, cMethod)
	}
	payload := ""
	if cPayload != nil {
		payload = C.GoString(cPayload)
		C.jniReleaseUTF(env, jPayload, cPayload)
	}
	out := core.Invoke(method, payload)
	cOut := C.CString(out)
	defer C.free(unsafe.Pointer(cOut))
	return C.jniNewUTF(env, cOut)
}

func main() {}
