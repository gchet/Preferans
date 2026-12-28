package com.preferans.game

/**
 * Android TextToSpeech exposes technical identifiers instead of display names for some engines
 * (for example Google TTS voices "ru-ru-x-dfc-local" and "ru-RU-language"). Such voices get
 * readable numbered labels, while voices that already carry real names (for example RHVoice)
 * keep them. The identifier itself is never changed: it is passed back to Synthesize.
 */
internal object AndroidVoiceNames {
    private val technical = Regex(
        "^(?:[a-z]{2,3}[-_][a-z]{2,4}[-_]" +
            "(?:x[-_][a-z0-9]{2,8}(?:[-_](?:local|network))?|language|default)" +
            "|[a-z]{2,3}[-_][a-z]{2})$",
        RegexOption.IGNORE_CASE,
    )

    fun isTechnical(id: String): Boolean = technical.matches(id)

    /** Formats voices as "id<TAB>name" lines, numbering only the technical identifiers. */
    fun lines(ids: List<String>, label: (number: Int) -> String): String {
        var number = 0
        return ids.joinToString("\n") { raw ->
            val id = sanitize(raw)
            val name = if (isTechnical(id)) {
                number += 1
                sanitize(label(number))
            } else {
                id
            }
            "$id\t$name"
        }
    }

    private fun sanitize(value: String): String =
        value.replace('\t', ' ').replace('\n', ' ').replace('\r', ' ')
}
