package io.github.evansleesin.openplayer

import android.media.AudioManager
import android.os.Build
import android.provider.Settings
import android.view.WindowManager
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

// FlutterFragmentActivity: required by local_auth (BiometricPrompt).
class MainActivity : FlutterFragmentActivity() {
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "openplayer/platform")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "info" -> result.success(
                        mapOf(
                            "sdkInt" to Build.VERSION.SDK_INT,
                            "model" to "${Build.MANUFACTURER} ${Build.MODEL}",
                            "soc" to if (Build.VERSION.SDK_INT >= 31) "${Build.SOC_MANUFACTURER} ${Build.SOC_MODEL}" else Build.HARDWARE,
                        )
                    )
                    "filesDir" -> result.success(filesDir.absolutePath)
                    "version" -> result.success(packageManager.getPackageInfo(packageName, 0).versionName)
                    // Private libraries: no screenshots, blank recents preview.
                    "secure" -> {
                        if (call.arguments == true) {
                            window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
                        } else {
                            window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
                        }
                        result.success(null)
                    }
                    // Player gestures: window brightness (-1 = follow system).
                    "brightness.get" -> {
                        val b = window.attributes.screenBrightness
                        result.success(
                            if (b >= 0) b.toDouble() else
                                Settings.System.getInt(contentResolver, Settings.System.SCREEN_BRIGHTNESS, 128) / 255.0
                        )
                    }
                    "brightness.set" -> {
                        val attrs = window.attributes
                        attrs.screenBrightness = (call.arguments as Double).toFloat()
                        window.attributes = attrs
                        result.success(null)
                    }
                    // Player gestures: media volume.
                    "volume.get" -> {
                        val am = getSystemService(AUDIO_SERVICE) as AudioManager
                        val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
                        result.success(am.getStreamVolume(AudioManager.STREAM_MUSIC).toDouble() / max)
                    }
                    "volume.set" -> {
                        val am = getSystemService(AUDIO_SERVICE) as AudioManager
                        val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
                        val v = Math.round((call.arguments as Double) * max).toInt().coerceIn(0, max)
                        am.setStreamVolume(AudioManager.STREAM_MUSIC, v, 0)
                        result.success(v.toDouble() / max)
                    }
                    else -> result.notImplemented()
                }
            }
    }
}
