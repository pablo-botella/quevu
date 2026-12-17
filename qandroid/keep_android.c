//go:build cgo

/* The way to and from Background.java, in qui/android/java. */
#include <jni.h>
#include <stdint.h>

extern void quevuKeepAnswer(int32_t code);
extern void quevuKeepStopped(void);

#define WORDS 6

static JavaVM   *vm;
static jclass    java;
static jmethodID j_request, j_release;

/* Called before the program starts, on the main thread. */
JNIEXPORT void JNICALL Java_com_quevu_Background_attach(JNIEnv *e, jclass cls)
{
    (*e)->GetJavaVM(e, &vm);
    java = (*e)->NewGlobalRef(e, cls);
    j_request = (*e)->GetStaticMethodID(e, cls, "request", "([Ljava/lang/String;Z)V");
    j_release = (*e)->GetStaticMethodID(e, cls, "release", "()V");
}

JNIEXPORT void JNICALL Java_com_quevu_Background_answer(JNIEnv *e, jclass cls, jint code)
{
    (void)e, (void)cls;
    quevuKeepAnswer(code);
}

JNIEXPORT void JNICALL Java_com_quevu_Background_stopped(JNIEnv *e, jclass cls)
{
    (void)e, (void)cls;
    quevuKeepStopped();
}

/* Any thread. Returns the environment of this one, and whether it has to be
 * detached again. */
static JNIEnv *enter(int *attached)
{
    JNIEnv *e = NULL;
    *attached = 0;
    if (!vm || !j_request || !j_release)
        return NULL;
    if ((*vm)->GetEnv(vm, (void **)&e, JNI_VERSION_1_6) == JNI_OK)
        return e;
    if ((*vm)->AttachCurrentThread(vm, &e, NULL) != JNI_OK)
        return NULL;
    *attached = 1;
    return e;
}

static int leave(JNIEnv *e, int attached)
{
    int ok = !(*e)->ExceptionCheck(e);
    if (!ok) {
        (*e)->ExceptionDescribe(e);
        (*e)->ExceptionClear(e);
    }
    if (attached)
        (*vm)->DetachCurrentThread(vm);
    return ok;
}

/* Text in UTF-8 to a Java string. NewStringUTF wants a UTF-8 of its own and
 * does not take every character, so it goes through UTF-16. */
static jstring text(JNIEnv *e, const char *s)
{
    const unsigned char *p = (const unsigned char *)s;
    jchar                buf[1024];
    jsize                n = 0;

    while (*p && n < (jsize)(sizeof buf / sizeof *buf) - 1) {
        uint32_t c = *p++;
        int      more = c >= 0xf0 ? 3 : c >= 0xe0 ? 2 : c >= 0xc0 ? 1 : 0;
        if (more)
            c &= 0x3fu >> more;
        while (more-- && (*p & 0xc0) == 0x80)
            c = c << 6 | (*p++ & 0x3f);
        if (c >= 0x10000) {
            c -= 0x10000;
            buf[n++] = (jchar)(0xd800 | (c >> 10 & 0x3ff));
            c = 0xdc00 | (c & 0x3ff);
        }
        buf[n++] = (jchar)c;
    }
    return (*e)->NewString(e, buf, n);
}

int qa_keep(const char **words, int32_t awake)
{
    int          attached, i;
    JNIEnv      *e = enter(&attached);
    jobjectArray a;

    if (!e)
        return 0;
    a = (*e)->NewObjectArray(e, WORDS, (*e)->FindClass(e, "java/lang/String"), NULL);
    for (i = 0; a && i < WORDS; i++)
        (*e)->SetObjectArrayElement(e, a, i, text(e, words[i]));
    if (a)
        (*e)->CallStaticVoidMethod(e, java, j_request, a, (jboolean)(awake != 0));
    return leave(e, attached);
}

void qa_release(void)
{
    int     attached;
    JNIEnv *e = enter(&attached);
    if (!e)
        return;
    (*e)->CallStaticVoidMethod(e, java, j_release);
    leave(e, attached);
}
