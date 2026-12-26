package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.io.File
import kotlin.io.path.createTempDirectory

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

    @Test fun picksNearestStaticWeightAndItalic() {
        val regular = SystemFontFace("/system/fonts/Inter-Regular.ttf", 0, 400, false)
        val bold = SystemFontFace("/system/fonts/Inter-Bold.ttf", 0, 700, false)
        val italic = SystemFontFace("/system/fonts/Inter-Italic.ttf", 0, 400, true)
        val boldItalic = SystemFontFace("/system/fonts/Inter-BoldItalic.ttf", 0, 700, true)
        val faces = listOf(regular, bold, italic, boldItalic)

        assertEquals(regular, pickSystemFace(faces, 400, false))
        assertEquals(bold, pickSystemFace(faces, 700, false))
        assertEquals(italic, pickSystemFace(faces, 400, true))
        assertEquals(boldItalic, pickSystemFace(faces, 700, true))
        // Fallback when italic is missing: picks upright face with matching weight.
        assertEquals(bold, pickSystemFace(listOf(regular, bold), 700, true))
    }

    @Test fun prefersNormalWidthAndVariableWeightCoverage() {
        val condensedBold = SystemFontFace(
            path = "/system/fonts/Roboto-Regular.ttf",
            ttcIndex = 0,
            weight = 700,
            italic = false,
            variations = "'wght' 700, 'wdth' 75",
            wghtMin = 100,
            wghtMax = 900,
        )
        val normalRegular = SystemFontFace(
            path = "/system/fonts/Roboto-Regular.ttf",
            ttcIndex = 0,
            weight = 400,
            italic = false,
            variations = "'wght' 400, 'wdth' 100",
            wghtMin = 100,
            wghtMax = 900,
        )
        val normalBold = SystemFontFace(
            path = "/system/fonts/Roboto-Regular.ttf",
            ttcIndex = 0,
            weight = 700,
            italic = false,
            variations = "'wght' 700, 'wdth' 100",
            wghtMin = 100,
            wghtMax = 900,
        )

        // Normal width beats condensed even when condensed matches weight.
        assertEquals(normalRegular, pickSystemFace(listOf(condensedBold, normalRegular), 700, false))
        // Exact weight preset beats another preset on the same variable font.
        assertEquals(normalBold, pickSystemFace(listOf(condensedBold, normalRegular, normalBold), 700, false))

        // Variable font covering requested weight beats static face at a different weight.
        val staticRegular = SystemFontFace("/product/fonts/NType82-Regular.ttf", 0, 400, false)
        val variable = SystemFontFace("/product/fonts/NType82-VF.ttf", 0, 400, false, wghtMin = 100, wghtMax = 900)
        assertEquals(variable, pickSystemFace(listOf(staticRegular, variable), 700, false))
    }

    @Test fun buildsVariationSettingsForVariableAndStaticFaces() {
        val staticFace = SystemFontFace("/product/fonts/Ndot-55.otf", 0, 400, false)
        assertEquals("" to 400, variationSettingsFor(staticFace, 700))

        val vf = SystemFontFace("/system/fonts/RobotoFlex.ttf", 0, 400, false, wghtMin = 100, wghtMax = 900)
        assertEquals("'wght' 700" to 700, variationSettingsFor(vf, 700))
        // Clamps out-of-range weight to the axis bounds.
        assertEquals("'wght' 900" to 900, variationSettingsFor(vf, 1000))

        // Preserves existing axes while updating wght.
        val vfWithWdth = SystemFontFace(
            path = "/system/fonts/Roboto-Regular.ttf",
            ttcIndex = 0,
            weight = 400,
            italic = false,
            variations = "'wght' 400, 'wdth' 87.5",
            wghtMin = 100,
            wghtMax = 900,
        )
        assertEquals("'wght' 600, 'wdth' 87.5" to 600, variationSettingsFor(vfWithWdth, 600))
    }

    @Test fun listsFontDirectoryFilesFilteredAndSorted() {
        val root = createTempDirectory("mygo-fonts").toFile()
        try {
            val sys = File(root, "system").apply { mkdirs() }
            val prod = File(root, "product").apply { mkdirs() }
            val missing = File(root, "missing")
            File(sys, "Roboto.ttf").writeBytes(byteArrayOf(0))
            File(sys, "NotoCJK.TTC").writeBytes(byteArrayOf(0))
            File(sys, "fonts.xml").writeText("<familyset/>")
            File(sys, "subdir.ttf").mkdirs()
            File(prod, "Ndot55.otf").writeBytes(byteArrayOf(0))
            File(prod, "Collection.otc").writeBytes(byteArrayOf(0))
            File(prod, "README.txt").writeText("ignore")

            val got = listFontDirectoryFiles(listOf(sys, prod, missing))
            val names = got.map { File(it).name }
            assertEquals(listOf("Collection.otc", "Ndot55.otf", "NotoCJK.TTC", "Roboto.ttf"), names.sorted())
            assertEquals(got.sorted(), got)
        } finally {
            root.deleteRecursively()
        }
    }

    @Test fun checkFamilyAndTypefaceShareCacheAndSurviveRegisterFont() {
        val cache = TypefaceCache<String>()
        val registered = HashMap<String, String>()
        val systemAvailable = setOf("Inter", "Ndot 55")
        val buildCounts = HashMap<String, Int>()
        val styleCounts = HashMap<String, Int>()

        val buildSystem: (String, Int, Boolean) -> ResolvedTypeface<String>? = { name, weight, italic ->
            val key = "${name.lowercase()}|$weight|$italic"
            buildCounts[key] = (buildCounts[key] ?: 0) + 1
            if (systemAvailable.any { it.equals(name, ignoreCase = true) }) {
                ResolvedTypeface("sys:$name:$weight:$italic")
            } else {
                null
            }
        }
        val style: (String?, Int, Boolean, Boolean) -> String = { base, weight, italic, _ ->
            val out = "${base ?: "sans-serif"}@$weight:$italic"
            styleCounts[out] = (styleCounts[out] ?: 0) + 1
            out
        }
        val resolveGeneric: (String) -> String? = { null }
        val resolveRegistered: (String, Long, Boolean) -> String? = { f, _, _ -> registered[f.lowercase()] }
        val hasRegistered: (String) -> Boolean = { registered.containsKey(it.lowercase()) }

        // First listing builds each resolved family once and caches misses too.
        assertEquals("sys:Inter:400:false@400:false", cache.checkFamily("Inter", hasRegistered, resolveGeneric, buildSystem, style))
        assertNull(cache.checkFamily("Missing", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals(1, buildCounts["inter|400|false"])
        assertEquals(1, buildCounts["missing|400|false"])
        assertEquals(1, styleCounts["sys:Inter:400:false@400:false"])

        // Rendering Inter at 400 upright hits the same faces cache entry directly.
        assertEquals(
            "sys:Inter:400:false@400:false",
            cache.typeface("Inter", 400L, false, resolveRegistered, resolveGeneric, buildSystem, style),
        )
        assertEquals(1, buildCounts["inter|400|false"])
        assertEquals(1, styleCounts["sys:Inter:400:false@400:false"])

        // Second listing does not rebuild either resolved or missing families.
        assertEquals("sys:Inter:400:false@400:false", cache.checkFamily("Inter", hasRegistered, resolveGeneric, buildSystem, style))
        assertNull(cache.checkFamily("Missing", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals(1, buildCounts["inter|400|false"])
        assertEquals(1, buildCounts["missing|400|false"])
        assertEquals(1, styleCounts["sys:Inter:400:false@400:false"])

        // Rendering a family before listing populates the cache for checkFamily.
        assertEquals(
            "sys:Ndot 55:400:false@400:false",
            cache.typeface("Ndot 55", 400L, false, resolveRegistered, resolveGeneric, buildSystem, style),
        )
        assertEquals("sys:Ndot 55:400:false@400:false", cache.checkFamily("Ndot 55", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals(1, buildCounts["ndot 55|400|false"])
        assertEquals(1, styleCounts["sys:Ndot 55:400:false@400:false"])

        // RegisterFont clears faces (not systemFaces): re-listing does not rebuild system typefaces,
        // and an app-registered family shadowing a system family still resolves to the app font.
        registered["inter"] = "app:Inter"
        cache.clearFaces()
        assertEquals("sys:Inter:400:false@400:false", cache.checkFamily("Inter", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals("sys:Ndot 55:400:false@400:false", cache.checkFamily("Ndot 55", hasRegistered, resolveGeneric, buildSystem, style))
        assertNull(cache.checkFamily("Missing", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals(1, buildCounts["inter|400|false"])
        assertEquals(1, buildCounts["ndot 55|400|false"])
        assertEquals(1, buildCounts["missing|400|false"])
        assertEquals(
            "app:Inter@400:false",
            cache.typeface("Inter", 400L, false, resolveRegistered, resolveGeneric, buildSystem, style),
        )

        // clearAll (trim / registerSystemFonts) drops cached system typefaces too.
        cache.clearAll()
        assertEquals("sys:Ndot 55:400:false@400:false", cache.checkFamily("Ndot 55", hasRegistered, resolveGeneric, buildSystem, style))
        assertEquals(2, buildCounts["ndot 55|400|false"])
    }
}
