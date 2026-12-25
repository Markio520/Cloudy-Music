//go:build cgo && (android || jnihost)

// The jnihost tag builds the same bridge for a desktop JVM, to check it
// without a device.
package main

/*
#include <jni.h>

// Any call below can leave an exception pending, out of memory above all.
// Nothing else may be called then; returning to Java throws it.
static jsize lengthOf(JNIEnv* env, jbyteArray a) {
    return a == NULL ? 0 : (*env)->GetArrayLength(env, a);
}

static int copyIn(JNIEnv* env, jbyteArray a, jsize n, void* out) {
    (*env)->GetByteArrayRegion(env, a, 0, n, (jbyte*)out);
    return !(*env)->ExceptionCheck(env);
}

static jbyteArray copyOut(JNIEnv* env, const void* data, jsize n) {
    jbyteArray a = (*env)->NewByteArray(env, n);
    if (a == NULL) return NULL;
    (*env)->SetByteArrayRegion(env, a, 0, n, (const jbyte*)data);
    return (*env)->ExceptionCheck(env) ? NULL : a;
}
*/
import "C"
import (
	"unsafe"

	"github.com/Markio520/Cloudy-Music/mobile/core"
)

func bytesOf(env *C.JNIEnv, a C.jbyteArray) ([]byte, bool) {
	n := C.lengthOf(env, a)
	if n == 0 {
		return nil, true
	}
	b := make([]byte, int(n))
	return b, C.copyIn(env, a, n, unsafe.Pointer(&b[0])) != 0
}

//export Java_com_markio520_cloudymusic_core_NativeBridge_nativeInvoke
func Java_com_markio520_cloudymusic_core_NativeBridge_nativeInvoke(
	env *C.JNIEnv,
	cls C.jclass,
	id C.jlong,
	jMethod C.jbyteArray,
	jPayload C.jbyteArray,
) C.jbyteArray {
	var none C.jbyteArray
	method, ok := bytesOf(env, jMethod)
	if !ok {
		return none
	}
	payload, ok := bytesOf(env, jPayload)
	if !ok {
		return none
	}
	// Never empty: InvokeCall always answers with an envelope.
	out := core.InvokeCall(int64(id), string(method), payload)
	return C.copyOut(env, unsafe.Pointer(&out[0]), C.jsize(len(out)))
}

//export Java_com_markio520_cloudymusic_core_NativeBridge_nativeCancel
func Java_com_markio520_cloudymusic_core_NativeBridge_nativeCancel(env *C.JNIEnv, cls C.jclass, id C.jlong) {
	core.Cancel(int64(id))
}

func main() {}
