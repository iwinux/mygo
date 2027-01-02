package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TextFamilyTest {
    @Test fun picksFirstResolvedFamily() {
        val available = setOf("JetBrains Mono", "monospace", "serif-monospace")
        assertEquals("JetBrains Mono", pickFamily("JetBrains Mono, monospace") { it.takeIf(available::contains) })
        assertEquals("monospace", pickFamily("Missing Font, monospace") { it.takeIf(available::contains) })
        assertEquals("serif-monospace", pickFamily("Missing, 'serif-monospace', monospace") { it.takeIf(available::contains) })
    }

    @Test fun skipsEmptyEntriesAndQuotes() {
        val available = setOf("monospace")
        assertEquals("monospace", pickFamily(", monospace") { it.takeIf(available::contains) })
        assertEquals("monospace", pickFamily("Missing, , \"monospace\"") { it.takeIf(available::contains) })
        assertNull(pickFamily(" , ") { it })
    }
}
