package com.preferans.game

import android.content.Context
import android.content.Intent
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.speech.tts.Voice
import mobile.SystemSpeech
import java.io.File
import java.util.Locale
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import org.json.JSONObject

/**
 * Voices bot remarks with the speech engine of the phone, into a WAV file that the game plays itself.
 * With RHVoice enabled the engine is bound by package name, because one TextToSpeech instance only
 * sees the voices of the engine it is connected to. Missing RHVoice falls back to the system engine.
 */
class AndroidSpeech(context: Context) : SystemSpeech {
    private val appContext = context.applicationContext
    private val cache = appContext.cacheDir
    private val catalogs by lazy {
        val russian = readCatalog("ru")
        mapOf("ru" to russian) + listOf("uk", "en").associateWith { readCatalog(it) }
    }
    private val waiting = ConcurrentHashMap<String, CountDownLatch>()
    private val failed = ConcurrentHashMap.newKeySet<String>()
    private val progressListener = object : UtteranceProgressListener() {
        override fun onStart(id: String) {}
        override fun onDone(id: String) { waiting[id]?.countDown() }
        @Deprecated("Deprecated in Java")
        override fun onError(id: String) { failed.add(id); waiting[id]?.countDown() }
        override fun onError(id: String, errorCode: Int) { failed.add(id); waiting[id]?.countDown() }
    }
    @Volatile private var rhVoice = true
    private val defaultEngine: SpeechEngine?
    private val rhEngine: SpeechEngine?

    private class SpeechEngine {
        val ready = CountDownLatch(1)
        @Volatile var ok = false
        @Volatile var tts: TextToSpeech? = null
    }

    init {
        defaultEngine = createEngine(null)
        val rhPackage = findRHVoicePackage()
        rhEngine = if (rhPackage != null) createEngine(rhPackage) else null
    }

    private fun findRHVoicePackage(): String? {
        val services = try {
            appContext.packageManager.queryIntentServices(
                Intent(TextToSpeech.Engine.INTENT_ACTION_TTS_SERVICE), 0,
            )
        } catch (_: Exception) {
            emptyList()
        }
        val packages = services.mapNotNull { it.serviceInfo?.packageName }.distinct()
        return packages.firstOrNull { it == RHVOICE_PACKAGE }
            ?: packages.firstOrNull { it.contains("rhvoice", ignoreCase = true) }
    }

    private fun createEngine(packageName: String?): SpeechEngine? {
        val engine = SpeechEngine()
        val success = AtomicBoolean(false)
        val listener = TextToSpeech.OnInitListener { status ->
            if (status == TextToSpeech.SUCCESS) {
                success.set(true)
                val tts = engine.tts
                if (tts != null) {
                    try {
                        tts.setOnUtteranceProgressListener(progressListener)
                        engine.ok = true
                    } catch (_: Exception) {}
                }
            }
            engine.ready.countDown()
        }
        return try {
            val tts = if (packageName == null) {
                TextToSpeech(appContext, listener)
            } else {
                TextToSpeech(appContext, listener, packageName)
            }
            engine.tts = tts
            if (success.get() && !engine.ok) {
                try {
                    tts.setOnUtteranceProgressListener(progressListener)
                    engine.ok = true
                } catch (_: Exception) {}
            }
            engine
        } catch (_: Exception) {
            engine.ready.countDown()
            null
        }
    }

    private fun readyEngine(engine: SpeechEngine?, timeoutMs: Long): SpeechEngine? {
        if (engine == null) return null
        return try {
            if (engine.ready.await(timeoutMs, TimeUnit.MILLISECONDS) && engine.ok) engine else null
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            null
        }
    }

    /** Installed voices of the language that work without a network. */
    private fun voicesOf(engine: SpeechEngine?, language: String): List<Voice> {
        val active = engine ?: return emptyList()
        if (!active.ok) return emptyList()
        val tts = active.tts ?: return emptyList()
        val wanted = Locale(language).isO3Language
        return try {
            tts.voices.orEmpty().filter {
                runCatching { it.locale.isO3Language }.getOrNull() == wanted &&
                    !it.isNetworkConnectionRequired &&
                    TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features
            }.sortedBy { it.name }
        } catch (_: Exception) { emptyList() }
    }

    private fun selectEngine(language: String, timeoutMs: Long): SpeechEngine? {
        if (rhVoice) {
            val rh = readyEngine(rhEngine, timeoutMs)
            if (rh != null && voicesOf(rh, language).isNotEmpty()) return rh
        }
        val system = readyEngine(defaultEngine, timeoutMs)
        if (system != null && voicesOf(system, language).isNotEmpty()) return system
        return null
    }

    private fun availableVoices(language: String): List<Voice> {
        val engine = selectEngine(language, LIST_WAIT_MS) ?: return emptyList()
        return voicesOf(engine, language)
    }

    override fun setRHVoice(enabled: Boolean) {
        rhVoice = enabled
    }

    private fun readCatalog(code: String): JSONObject =
        appContext.assets.open("locales/$code.json").bufferedReader(Charsets.UTF_8).use { JSONObject(it.readText()) }

    private fun text(key: String): String {
        val language = appContext.getSharedPreferences("interface", Context.MODE_PRIVATE)
            .getString("language", "uk")?.takeIf { it == "ru" || it == "uk" || it == "en" } ?: "uk"
        val fallback = catalogs.getValue("ru").optString(key, key)
        return catalogs[language]?.optString(key).orEmpty().ifEmpty { fallback }
    }

    private fun voiceLabel(language: String, number: Int): String {
        val key = "android.voice.$language"
        val template = text(key)
        return (if (template == key) "Voice {p0}" else template).replace("{p0}", number.toString())
    }

    private fun voiceID(voice: Voice): String = voice.name.replace('\t', ' ').replace('\n', ' ').replace('\r', ' ')

    @Synchronized
    override fun hasVoice(language: String): Boolean = availableVoices(language).isNotEmpty()

    @Synchronized
    override fun voices(language: String): String =
        AndroidVoiceNames.lines(availableVoices(language).map(::voiceID)) { number ->
            voiceLabel(language, number)
        }

    @Synchronized
    override fun synthesize(text: String, language: String, voice: String, variant: Long): ByteArray {
        val engine = selectEngine(language, SYNTH_WAIT_MS)
        val list = voicesOf(engine, language)
        check(list.isNotEmpty()) { "no system voice for $language" }
        val tts = engine?.tts ?: error("speech engine is not ready")
        val seat = variant.coerceAtLeast(0).toInt()
        val chosen = voice.takeIf { it.isNotEmpty() }?.let { id -> list.firstOrNull { voiceID(it) == id } }
        val index = if (chosen != null) list.indexOf(chosen) else ((if (seat > 0) seat - 1 else 0) % list.size)
        tts.voice = chosen ?: list[index]
        // Bots that share one voice differ by their pitch.
        tts.setPitch(floatArrayOf(1.0f, 0.85f, 1.15f, 0.95f)[seat % 4])
        val id = UUID.randomUUID().toString()
        val file = File.createTempFile("voice", ".wav", cache)
        val done = CountDownLatch(1)
        waiting[id] = done
        try {
            check(tts.synthesizeToFile(text, null, file, id) == TextToSpeech.SUCCESS) { "speech engine refused the text" }
            check(done.await(15, TimeUnit.SECONDS) && !failed.remove(id)) { "speech synthesis failed" }
            return file.readBytes()
        } finally {
            waiting.remove(id)
            file.delete()
        }
    }

    companion object {
        private const val RHVOICE_PACKAGE = "com.github.olga_yakovleva.rhvoice.android"
        private const val LIST_WAIT_MS = 2000L
        private const val SYNTH_WAIT_MS = 5000L
    }
}
