//go:build android && cgo

#include <jni.h>
#include <stdlib.h>
#include <string.h>

extern char* MahpastesStartBytes(char* dataDir, int dataDirLen, int* outLen);
extern char* MahpastesStopBytes(int* outLen);
extern void MahpastesNotifyNetworkChanged(void);
extern void MahpastesFreeBytes(char* p);

static jbyteArray bytes_to_jbytearray_and_free(JNIEnv* env, char* data, int len) {
    if ((*env)->ExceptionCheck(env)) {
        MahpastesFreeBytes(data);
        return NULL;
    }
    if (data == NULL || len < 0) {
        static const char fallback[] = "{\"error\":\"null native response\"}";
        int flen = (int)(sizeof(fallback) - 1);
        jbyteArray arr = (*env)->NewByteArray(env, flen);
        if (arr != NULL && !(*env)->ExceptionCheck(env)) {
            (*env)->SetByteArrayRegion(env, arr, 0, flen, (const jbyte*)fallback);
        }
        return arr;
    }
    jbyteArray arr = (*env)->NewByteArray(env, len);
    if (arr != NULL && !(*env)->ExceptionCheck(env) && len > 0) {
        (*env)->SetByteArrayRegion(env, arr, 0, len, (const jbyte*)data);
    }
    MahpastesFreeBytes(data);
    return arr;
}

JNIEXPORT jbyteArray JNICALL
Java_com_mahpastes_android_core_NativeBridge_nativeStart(
    JNIEnv* env,
    jobject thiz,
    jbyteArray dataDirUtf8
) {
    (void)thiz;
    if (dataDirUtf8 == NULL) {
        return bytes_to_jbytearray_and_free(env, NULL, -1);
    }
    jsize len = (*env)->GetArrayLength(env, dataDirUtf8);
    if ((*env)->ExceptionCheck(env)) {
        return NULL;
    }
    jbyte* elems = (*env)->GetByteArrayElements(env, dataDirUtf8, NULL);
    if (elems == NULL || (*env)->ExceptionCheck(env)) {
        return NULL;
    }
    int outLen = 0;
    char* res = MahpastesStartBytes((char*)elems, (int)len, &outLen);
    (*env)->ReleaseByteArrayElements(env, dataDirUtf8, elems, JNI_ABORT);
    return bytes_to_jbytearray_and_free(env, res, outLen);
}

JNIEXPORT jbyteArray JNICALL
Java_com_mahpastes_android_core_NativeBridge_nativeStop(
    JNIEnv* env,
    jobject thiz
) {
    (void)thiz;
    int outLen = 0;
    char* res = MahpastesStopBytes(&outLen);
    return bytes_to_jbytearray_and_free(env, res, outLen);
}

JNIEXPORT void JNICALL
Java_com_mahpastes_android_core_NativeBridge_nativeNotifyNetworkChanged(
    JNIEnv* env,
    jobject thiz
) {
    (void)env;
    (void)thiz;
    MahpastesNotifyNetworkChanged();
}
