package com.preferans.game

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVoiceNamesTest {
    @Test
    fun detectsGoogleTechnicalNames() {
        assertTrue(AndroidVoiceNames.isTechnical("ru-RU-language"))
        assertTrue(AndroidVoiceNames.isTechnical("ru-ru-x-dfc-local"))
        assertTrue(AndroidVoiceNames.isTechnical("ru-ru-x-ruc-local"))
        assertTrue(AndroidVoiceNames.isTechnical("uk-ua-x-hfd-local"))
        assertTrue(AndroidVoiceNames.isTechnical("en-us-x-sfg-network"))
        assertTrue(AndroidVoiceNames.isTechnical("ru-ru-x-dfc"))
        assertTrue(AndroidVoiceNames.isTechnical("ru-RU"))
    }

    @Test
    fun keepsRealVoiceNames() {
        assertFalse(AndroidVoiceNames.isTechnical("Aleksandr"))
        assertFalse(AndroidVoiceNames.isTechnical("Mia"))
        assertFalse(AndroidVoiceNames.isTechnical("Russian"))
        assertFalse(AndroidVoiceNames.isTechnical("Microsoft Irina Desktop"))
        assertFalse(AndroidVoiceNames.isTechnical("aleksandr-hq"))
        assertFalse(AndroidVoiceNames.isTechnical("Li-ming"))
    }

    @Test
    fun numbersOnlyTechnicalVoicesAndKeepsIds() {
        val raw = AndroidVoiceNames.lines(
            listOf("ru-RU-language", "Aleksandr", "ru-ru-x-dfc-local", "ru-ru-x-rud-local"),
        ) { number -> "Русский голос $number" }
        assertEquals(
            "ru-RU-language\tРусский голос 1\n" +
                "Aleksandr\tAleksandr\n" +
                "ru-ru-x-dfc-local\tРусский голос 2\n" +
                "ru-ru-x-rud-local\tРусский голос 3",
            raw,
        )
    }

    @Test
    fun sanitizesProtocolCharacters() {
        val raw = AndroidVoiceNames.lines(listOf("name\twith\nbreaks")) { "unused" }
        assertEquals("name with breaks\tname with breaks", raw)
    }
}
