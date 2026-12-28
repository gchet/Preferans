package com.preferans.game

import android.content.Context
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

/** Voices bot remarks with the speech engine of the phone, into a WAV file that the game plays itself. */
class AndroidSpeech(context: Context) : SystemSpeech {
    private val cache = context.cacheDir
    @Volatile private var ready = false
    private val waiting = ConcurrentHashMap<String, CountDownLatch>()
    private val failed = ConcurrentHashMap.newKeySet<String>()
    private lateinit var tts: TextToSpeech

    init {
        tts = TextToSpeech(context.applicationContext) { status ->
            if (status == TextToSpeech.SUCCESS) {
                tts.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(id: String) {}
                    override fun onDone(id: String) { waiting[id]?.countDown() }
                    @Deprecated("Deprecated in Java")
                    override fun onError(id: String) { failed.add(id); waiting[id]?.countDown() }
                })
                ready = true
            }
        }
    }

    /** Installed voices of the language that work without a network. */
    private fun availableVoices(language: String): List<Voice> {
        if (!ready) return emptyList()
        val wanted = Locale(language).isO3Language
        return try {
            tts.voices.orEmpty().filter {
                runCatching { it.locale.isO3Language }.getOrNull() == wanted &&
                    !it.isNetworkConnectionRequired &&
                    TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features
            }.sortedBy { it.name }
        } catch (_: Exception) { emptyList() }
    }

    private fun voiceID(voice: Voice): String = voice.name.replace('\t', ' ').replace('\n', ' ').replace('\r', ' ')

    @Synchronized
    override fun hasVoice(language: String): Boolean = availableVoices(language).isNotEmpty()

    @Synchronized
    override fun voices(language: String): String =
        availableVoices(language).joinToString("\n") { "${voiceID(it)}\t${voiceID(it)}" }

    @Synchronized
    override fun synthesize(text: String, language: String, voice: String, variant: Long): ByteArray {
        val list = availableVoices(language)
        check(list.isNotEmpty()) { "no system voice for $language" }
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
}
