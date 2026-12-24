# gomobile 生成的 Java 绑定与 Go 反射代理（go.Seq）必须全量保留
-keep class go.** { *; }
-keep class api.** { *; }
-dontwarn go.**
-dontwarn api.**

# JNI native 方法与回调入口：R8 不得重命名 native 方法或 JNI 回调实现的接口方法
-keepclasseswithmembernames class * {
    native <methods>;
}
-keep class * implements api.Callback { *; }
-keep class * implements api.Listener { *; }
-keep class * implements api.TokenProvider { *; }
-keep class * implements api.HTTPDNSResolver { *; }
-keep class * implements api.UploadProgress { *; }

-keepattributes *Annotation*, Signature, InnerClasses, EnclosingMethod, SourceFile, LineNumberTable
-renamesourcefileattribute SourceFile

# FCM 服务与反射调用的类保留；宿主未集成 FCM 时不因可选类报错
-keep public class com.xiaofeng.imkit.IMFCMService { public *; }
-dontwarn com.google.firebase.**
-dontwarn com.google.android.gms.**
-dontwarn com.huawei.**
-dontwarn com.hihonor.**
-dontwarn com.xiaomi.**
-dontwarn com.heytap.**
-dontwarn com.vivo.**
-dontwarn com.meizu.**
