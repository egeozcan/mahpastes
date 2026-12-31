# JNI entry points called from native Go/C bridge
-keep class com.mahpastes.android.core.NativeBridge { *; }

# Keep kotlinx.serialization DTOs, serializers, and companion objects
-keep class com.mahpastes.android.data.** { *; }
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt

# Keep Android manifest components (Activities, Services, Receivers, Providers)
-keep class com.mahpastes.android.MainActivity { *; }
-keep class com.mahpastes.android.QuickActionTrampolineActivity { *; }
-keep class com.mahpastes.android.InternalQuickActionActivity { *; }
-keep class com.mahpastes.android.ShareReceiveActivity { *; }
-keep class com.mahpastes.android.core.SyncForegroundService { *; }
-keep class com.mahpastes.android.quick.MahpastesQuickPasteTileService { *; }
-keep class com.mahpastes.android.widget.MahpastesWidgetProvider { *; }
-keep class com.mahpastes.android.widget.WidgetRefreshReceiver { *; }
-keep class com.mahpastes.android.ui.share.ShareReceiveViewModel { *; }
-keep class com.mahpastes.android.ui.MahpastesDraftViewModel { *; }

# OkHttp optional platform / conscrypt / brotli references
-dontwarn okhttp3.**
-dontwarn okio.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
