package dev.mygo

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Typeface
import android.graphics.fonts.FontStyle
import android.graphics.fonts.FontVariationAxis
import android.graphics.fonts.SystemFonts
import android.os.Build
import java.io.File
import java.nio.ByteBuffer
import java.util.Locale
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.round

/**
 * Text of native UI, measured and drawn as a TextView measures and draws
 * it: Minikin lays it out, Skia draws it. Go breaks lines itself and asks
 * how wide words are (getTextRunAdvances) and what a cluster looks like
 * (drawText). A piece of a word whose letters join, where its style
 * changes, is measured and drawn within the word in its run's direction,
 * as TextLine measures and draws a span (getRunAdvance, drawTextRun).
 */
object Text {
    // The faces the app registered under each lowercased family, a weight and style each.
    private val registered = HashMap<String, ArrayList<Typeface>>()
    // File-backed system font faces indexed by lowercased family name.
    private val systemFonts = HashMap<String, ArrayList<SystemFontFace>>()
    private val typefaceCache = TypefaceCache<Typeface>()
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.SUBPIXEL_TEXT_FLAG)
    private val bounds = Rect()
    private val inkPath = Path()
    private val ink = RectF()
    private var bitmap: Bitmap? = null
    private var canvas: Canvas? = null
    private var pixelBuf: ByteBuffer? = null

    // The largest width and height the reused bitmap grows to: a larger
    // run draws into a bitmap of its own, let go of at once, so that one
    // large glyph does not keep megabytes for the app's life.
    private const val MAX_SCRATCH = 256

    /** Lets go of the scratch bitmap and the typefaces looked up, which
     * the next text makes again, as the system runs short of memory. */
    @Synchronized
    fun trim() {
        bitmap?.recycle()
        bitmap = null
        canvas = null
        pixelBuf = null
        typefaceCache.clearAll()
    }

    private val systemMono: Typeface by lazy {
        if (isMonospaced(Typeface.MONOSPACE)) return@lazy Typeface.MONOSPACE
        if (Build.VERSION.SDK_INT >= 29) {
            val candidates = try {
                SystemFonts.getAvailableFonts()
                    .filter { f ->
                        val name = f.file?.name?.lowercase() ?: return@filter false
                        name.contains("mono") && f.style.slant == FontStyle.FONT_SLANT_UPRIGHT
                    }
                    .sortedBy { abs(it.style.weight - FontStyle.FONT_WEIGHT_NORMAL) }
            } catch (_: Throwable) {
                emptyList()
            }
            for (font in candidates) {
                val file = font.file ?: continue
                try {
                    val tf = Typeface.createFromFile(file)
                    if (isMonospaced(tf)) return@lazy tf
                } catch (_: Throwable) {
                }
            }
        }
        for (path in arrayOf(
            "/system/fonts/DroidSansMono.ttf",
            "/system/fonts/RobotoMono-Regular.ttf",
            "/system/fonts/CutiveMono.ttf",
        )) {
            val file = File(path)
            if (file.isFile) {
                try {
                    val tf = Typeface.createFromFile(file)
                    if (isMonospaced(tf)) return@lazy tf
                } catch (_: Throwable) {
                }
            }
        }
        Typeface.MONOSPACE
    }

    private fun isMonospaced(tf: Typeface): Boolean {
        val p = Paint().apply {
            typeface = tf
            textSize = 100f
        }
        val wi = p.measureText("i")
        val ww = p.measureText("W")
        return wi > 0f && abs(ww - wi) < 0.5f
    }

    private fun resolveNamedSystem(name: String): Typeface? {
        Typeface.create(name, Typeface.NORMAL).takeIf { it != Typeface.DEFAULT }?.let { return it }
        val lower = name.lowercase(Locale.ROOT)
        if (lower != name) {
            Typeface.create(lower, Typeface.NORMAL).takeIf { it != Typeface.DEFAULT }?.let { return it }
        }
        return null
    }

    private fun resolveSystemFile(name: String, weight: Int, italic: Boolean): ResolvedTypeface<Typeface>? {
        val list = systemFonts[name.lowercase(Locale.ROOT)] ?: return null
        if (list.isEmpty()) return null
        val face = pickSystemFace(list, weight, italic)
        val (varSettings, builtWeight) = variationSettingsFor(face, weight)
        val tf = try {
            val b = Typeface.Builder(File(face.path))
            if (face.ttcIndex > 0) b.setTtcIndex(face.ttcIndex)
            if (varSettings.isNotEmpty()) b.setFontVariationSettings(varSettings)
            if (Build.VERSION.SDK_INT >= 28) {
                b.setWeight(builtWeight.coerceIn(1, 1000))
                b.setItalic(face.italic)
            }
            b.build()
        } catch (_: Throwable) {
            null
        } ?: return null
        return ResolvedTypeface(tf, variableWeightApplied = face.isVariableWeight && builtWeight >= 600)
    }

    private fun resolveSystem(name: String, weight: Int, italic: Boolean): ResolvedTypeface<Typeface>? = when (name.lowercase(Locale.ROOT)) {
        "sans-serif" -> ResolvedTypeface(Typeface.SANS_SERIF)
        "serif" -> ResolvedTypeface(Typeface.SERIF)
        "monospace" -> ResolvedTypeface(systemMono)
        else -> resolveNamedSystem(name)?.let { ResolvedTypeface(it) }
            ?: resolveSystemFile(name, weight, italic)
    }

    private fun resolveGeneric(name: String): Typeface? = when (name.lowercase(Locale.ROOT)) {
        "system-ui", "ui-sans-serif", "-apple-system" -> Typeface.SANS_SERIF
        "ui-serif" -> Typeface.SERIF
        "ui-monospace" -> systemMono
        else -> null
    }

    private fun styleTypeface(base: Typeface?, weight: Int, italic: Boolean, variableWeighted: Boolean): Typeface =
        if (Build.VERSION.SDK_INT >= 28) {
            Typeface.create(base ?: Typeface.SANS_SERIF, weight, italic)
        } else {
            val bold = if (weight >= 600 && !variableWeighted) Typeface.BOLD else 0
            val ital = if (italic) Typeface.ITALIC else 0
            Typeface.create(base ?: Typeface.SANS_SERIF, bold or ital)
        }

    /** The typeface of a CSS-like list of families, at a weight. */
    private fun typeface(families: String, weight: Long, italic: Boolean): Typeface =
        typefaceCache.typeface(
            families = families,
            weight = weight,
            italic = italic,
            resolveRegistered = { f, w, i -> registered[f.lowercase(Locale.ROOT)]?.let { nearest(it, w, i) } },
            resolveGeneric = ::resolveGeneric,
            buildSystem = ::resolveSystem,
            style = ::styleTypeface,
        )

    /**
     * The face of a family nearest a weight and style: Android makes it
     * heavier or slants it as the text asks, which a lighter face drawn
     * bold or a bold one drawn regular would get wrong.
     */
    private fun nearest(faces: List<Typeface>, weight: Long, italic: Boolean): Typeface =
        faces.minBy { (if (it.isItalic == italic) 0 else 10_000) + abs(weightOf(it) - weight.toInt()) }

    private fun weightOf(t: Typeface): Int =
        if (Build.VERSION.SDK_INT >= 28) t.weight else if (t.isBold) 700 else 400

    private fun set(family: String, size: Double, weight: Long, italic: Boolean, noKern: Boolean = false, run: Boolean = false): Paint {
        paint.typeface = typeface(family, weight, italic)
        paint.textSize = size.toFloat()
        // Go draws clusters alone, which ligatures would join: "fl" would
        // take the advance of both, and draw as an f before a gap. A run,
        // a word whose letters join laid out within the word, keeps them,
        // as a TextView's span does: fonts set Arabic with them, as
        // Scheherazade New puts an ayah's number inside its mark (U+06DD).
        val f = when {
            run && noKern -> "'kern' 0"
            run -> ""
            noKern -> "'liga' 0, 'clig' 0, 'kern' 0"
            else -> "'liga' 0, 'clig' 0"
        }
        if (paint.fontFeatureSettings.orEmpty() != f) paint.fontFeatureSettings = f
        paint.color = Color.WHITE
        return paint
    }

    @Synchronized
    fun metrics(c: TextMetricsCall): TextMetricsReply {
        val p = set(c.family, c.size, c.weight, c.italic)
        val m = p.fontMetrics
        val r = TextMetricsReply()
        r.ascent = -m.ascent.toDouble()
        r.descent = m.descent.toDouble()
        r.xHeight = inkTop(p, "x")
        r.capHeight = inkTop(p, "H")
        if (Build.VERSION.SDK_INT >= 29) {
            r.underlinePosition = p.underlinePosition.toDouble()
            r.underlineThickness = p.underlineThickness.toDouble()
            r.strikePosition = -p.strikeThruPosition.toDouble()
        } else {
            r.underlinePosition = c.size / 10
            r.underlineThickness = maxOf(c.size / 14, 1.0)
            r.strikePosition = r.xHeight / 2
        }
        return r
    }

    // How high a glyph's outline reaches above the baseline, unrounded,
    // as getTextBounds's whole pixels are not.
    private fun inkTop(p: Paint, s: String): Double {
        inkPath.reset()
        p.getTextPath(s, 0, s.length, 0f, 0f, inkPath)
        inkPath.computeBounds(ink, true)
        return -ink.top.toDouble()
    }

    @Synchronized
    fun measure(c: MeasureTextCall): MeasureTextReply {
        val p = set(c.family, c.size, c.weight, c.italic, c.noKern)
        val r = MeasureTextReply()
        r.widths = DoubleArray(c.texts.size) { i ->
            val t = c.texts[i]
            p.getRunAdvance(t, 0, t.length, 0, t.length, false, t.length).toDouble()
        }
        return r
    }

    @Synchronized
    fun measureRun(c: MeasureTextRunCall): MeasureTextRunReply {
        val p = set(c.family, c.size, c.weight, c.italic, c.noKern, run = true)
        val t = c.text
        val start = c.start.toInt().coerceIn(0, t.length)
        val end = c.end.toInt().coerceIn(start, t.length)
        val r = MeasureTextRunReply()
        r.width = p.getRunAdvance(t, start, end, 0, t.length, c.rtl, end).toDouble()
        return r
    }

    @Synchronized
    fun advances(c: TextAdvancesCall): TextAdvancesReply {
        val p = set(c.family, c.size, c.weight, c.italic, c.noKern)
        val chars = c.text.toCharArray()
        val out = FloatArray(chars.size)
        if (Build.VERSION.SDK_INT >= 29) {
            p.getTextRunAdvances(chars, 0, chars.size, 0, chars.size, c.rtl, out, 0)
        } else {
            // Before Android 10 only the pen at each offset of the run is
            // public: the advances are their differences, which sum to the
            // same pens at the clusters' bounds.
            var pen = 0f
            for (i in chars.indices) {
                val next = p.getRunAdvance(chars, 0, chars.size, 0, chars.size, c.rtl, i + 1)
                out[i] = next - pen
                pen = next
            }
        }
        val r = TextAdvancesReply()
        r.advances = DoubleArray(out.size) { out[it].toDouble() }
        return r
    }

    @Synchronized
    fun draw(c: DrawTextCall): DrawTextReply {
        val r = DrawTextReply()
        val t = c.text
        // A run: units [start, end) of the text, laid out within the whole.
        val run = c.end > 0
        val start = if (run) c.start.toInt().coerceIn(0, t.length) else 0
        val end = if (run) c.end.toInt().coerceIn(start, t.length) else t.length
        if (t.substring(start, end).isBlank()) return r
        // The font at the size text was measured at, the canvas scaled, as
        // the measurements were made.
        val p = set(c.family, c.size, c.weight, c.italic, run = run)
        p.getTextBounds(t, 0, t.length, bounds)
        if (run) {
            // The run draws from the pen at its left, where the whole
            // draws from its own: the whole's ink, moved there, and the
            // run's advance, hold the run's ink.
            val n = t.length
            val whole = p.getRunAdvance(t, 0, n, 0, n, c.rtl, n)
            val at = if (c.rtl) whole - p.getRunAdvance(t, 0, n, 0, n, true, end) else p.getRunAdvance(t, 0, n, 0, n, false, start)
            val adv = p.getRunAdvance(t, start, end, 0, n, c.rtl, end)
            bounds.left = minOf(floor(bounds.left - at).toInt(), 0)
            bounds.right = maxOf(ceil(bounds.right - at).toInt(), ceil(adv).toInt())
        }
        val s = c.scale
        val pad = 2
        var left = floor(bounds.left * s + c.dx).toInt() - pad
        val right = ceil(bounds.right * s + c.dx).toInt() + pad
        val top = floor(bounds.top * s).toInt() - pad
        val bottom = ceil(bounds.bottom * s).toInt() + pad
        var w = right - left
        val h = bottom - top
        if (w <= 2 * pad || h <= 2 * pad || w > 2048 || h > 2048) return r
        val reuse = w <= MAX_SCRATCH && h <= MAX_SCRATCH
        val bm: Bitmap
        val cv: Canvas
        val buf: ByteBuffer
        if (reuse) {
            var b = bitmap
            if (b == null || b.width < w || b.height < h) {
                b?.recycle()
                b = Bitmap.createBitmap(maxOf(w, b?.width ?: 0, 64), maxOf(h, b?.height ?: 0, 64), Bitmap.Config.ARGB_8888)
                bitmap = b
                canvas = Canvas(b)
                if (pixelBuf == null || pixelBuf!!.capacity() < b.byteCount) {
                    pixelBuf = ByteBuffer.allocate(b.byteCount)
                }
            }
            bm = b!!
            cv = canvas!!
            buf = pixelBuf!!
        } else {
            bm = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
            cv = Canvas(bm)
            buf = ByteBuffer.allocate(bm.byteCount)
        }
        try {
            cv.save()
            cv.clipRect(0, 0, w, h)
            cv.drawColor(Color.TRANSPARENT, PorterDuff.Mode.CLEAR)
            cv.translate((c.dx - left).toFloat(), (-top).toFloat())
            cv.scale(s.toFloat(), s.toFloat())
            if (run) cv.drawTextRun(t, start, end, 0, t.length, 0f, 0f, c.rtl, p) else cv.drawText(t, 0f, 0f, p)
            cv.restore()
            buf.clear()
            bm.copyPixelsToBuffer(buf)
            val px = buf.array()
            val stride = bm.width * 4
            // A run's box holds its whole word's room: only the columns it
            // inked are kept, with the pad around them.
            var x0 = 0
            if (run) {
                var lo = w
                var hi = -1
                for (y in 0 until h) for (x in 0 until w) {
                    if (px[y * stride + x * 4 + 3].toInt() != 0) {
                        if (x < lo) lo = x
                        if (x > hi) hi = x
                    }
                }
                if (hi < 0) return r
                x0 = maxOf(lo - pad, 0)
                w = minOf(hi + pad + 1, w) - x0
                left += x0
            }
            // White text is as covered as it is opaque; other colors are an
            // emoji's.
            var color = false
            loop@ for (y in 0 until h) for (x in 0 until w) {
                val i = y * stride + (x0 + x) * 4
                val a = px[i + 3].toInt() and 0xff
                if (a > 32) {
                    val lim = a - 24
                    if ((px[i].toInt() and 0xff) < lim || (px[i + 1].toInt() and 0xff) < lim || (px[i + 2].toInt() and 0xff) < lim) {
                        color = true
                        break@loop
                    }
                }
            }
            r.left = left.toLong()
            r.top = top.toLong()
            r.width = w.toLong()
            r.height = h.toLong()
            r.color = color
            r.pixels = if (color) {
                ByteArray(w * h * 4).also { out -> for (y in 0 until h) System.arraycopy(px, y * stride + x0 * 4, out, y * w * 4, w * 4) }
            } else {
                ByteArray(w * h) { k -> px[(k / w) * stride + (x0 + k % w) * 4 + 3] }
            }
            return r
        } finally {
            if (!reuse) bm.recycle()
        }
    }

    @Synchronized
    fun register(c: RegisterFontCall): RegisterFontReply {
        val r = RegisterFontReply()
        try {
            val f = File.createTempFile("font", ".ttf", HostImpl.app.cacheDir)
            f.writeBytes(c.data)
            val face = Typeface.createFromFile(f)
            f.delete()
            val family = c.family.ifEmpty { "font${registered.size + 1}" }
            registered.getOrPut(family.lowercase(Locale.ROOT)) { ArrayList() }.add(face)
            typefaceCache.clearFaces()
            r.family = family
        } catch (e: Exception) {
            r.error = "mygo: ${e.message}"
        }
        return r
    }

    @Synchronized
    fun checkFamilies(c: CheckFontFamiliesCall): CheckFontFamiliesReply {
        val r = CheckFontFamiliesReply()
        val names = ArrayList<String>(c.names.size)
        val mono = ArrayList<Boolean>(c.names.size)
        for (name in c.names) {
            val tf = typefaceCache.checkFamily(
                name = name,
                hasRegistered = { registered.containsKey(it.lowercase(Locale.ROOT)) },
                resolveGeneric = ::resolveGeneric,
                buildSystem = ::resolveSystem,
                style = ::styleTypeface,
            ) ?: continue
            names.add(name)
            mono.add(isMonospaced(tf))
        }
        r.names = names
        r.monospaced = mono.toBooleanArray()
        return r
    }

    private val systemFontDirs = arrayOf(
        "/system/fonts",
        "/product/fonts",
        "/system_ext/fonts",
        "/vendor/fonts",
    )

    @Synchronized
    fun systemFontFiles(): SystemFontFilesReply {
        val r = SystemFontFilesReply()
        val paths = ArrayList<String>()
        val ttcIndices = ArrayList<Long>()
        val weights = ArrayList<Long>()
        val italics = ArrayList<Boolean>()
        val variations = ArrayList<String>()

        var usedApi = false
        if (Build.VERSION.SDK_INT >= 29) {
            try {
                for (font in SystemFonts.getAvailableFonts()) {
                    val file = font.file ?: continue
                    paths.add(file.absolutePath)
                    ttcIndices.add(font.ttcIndex.toLong())
                    weights.add(font.style.weight.toLong())
                    italics.add(font.style.slant == FontStyle.FONT_SLANT_ITALIC)
                    val axes = font.axes
                    variations.add(
                        if (axes != null && axes.isNotEmpty()) {
                            FontVariationAxis.toFontVariationSettings(axes)
                        } else {
                            ""
                        },
                    )
                }
                usedApi = paths.isNotEmpty()
            } catch (_: Throwable) {
                paths.clear()
                ttcIndices.clear()
                weights.clear()
                italics.clear()
                variations.clear()
            }
        }
        if (!usedApi) {
            for (path in listFontDirectoryFiles(systemFontDirs.map(::File))) {
                paths.add(path)
                ttcIndices.add(-1L)
                weights.add(0L)
                italics.add(false)
                variations.add("")
            }
        }
        r.paths = paths
        r.ttcIndices = ttcIndices.toLongArray()
        r.weights = weights.toLongArray()
        r.italics = italics.toBooleanArray()
        r.variations = variations
        return r
    }

    @Synchronized
    fun registerSystemFonts(c: RegisterSystemFontsCall): RegisterSystemFontsReply {
        systemFonts.clear()
        typefaceCache.clearAll()
        val n = minOf(c.families.size, c.paths.size)
        for (i in 0 until n) {
            val family = c.families[i]
            val path = c.paths[i]
            if (family.isEmpty() || path.isEmpty()) continue
            val face = SystemFontFace(
                path = path,
                ttcIndex = c.ttcIndices.getOrElse(i) { 0L }.toInt(),
                weight = c.weights.getOrElse(i) { 400L }.toInt().coerceIn(1, 1000),
                italic = c.italics.getOrElse(i) { false },
                variations = c.variations.getOrElse(i) { "" },
                wghtMin = c.wghtMins.getOrElse(i) { 0L }.toInt(),
                wghtMax = c.wghtMaxs.getOrElse(i) { 0L }.toInt(),
            )
            systemFonts.getOrPut(family.lowercase(Locale.ROOT)) { ArrayList() }.add(face)
        }
        return RegisterSystemFontsReply()
    }
}

internal data class ResolvedTypeface<T>(
    val typeface: T,
    val variableWeightApplied: Boolean = false,
)

/**
 * Caches resolved system typefaces (which survive app font registration) and
 * composed family-list typefaces (cleared when app fonts change), so checking
 * families and rendering them share the same cached typeface path.
 */
internal class TypefaceCache<T : Any>(
    private val maxFaces: Int = 1024,
    private val maxSystemFaces: Int = 1024,
) {
    private val faces = object : LinkedHashMap<String, T>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, T>?): Boolean =
            size > maxFaces
    }
    private val systemFaces = object : LinkedHashMap<String, ResolvedTypeface<T>?>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ResolvedTypeface<T>?>?): Boolean =
            size > maxSystemFaces
    }

    fun clearFaces() {
        faces.clear()
    }

    fun clearAll() {
        faces.clear()
        systemFaces.clear()
    }

    fun resolveSystem(
        name: String,
        weight: Int,
        italic: Boolean,
        build: (String, Int, Boolean) -> ResolvedTypeface<T>?,
    ): ResolvedTypeface<T>? {
        val key = "${name.lowercase(Locale.ROOT)}|$weight|$italic"
        if (systemFaces.containsKey(key)) return systemFaces[key]
        val resolved = build(name, weight, italic)
        systemFaces[key] = resolved
        return resolved
    }

    fun typeface(
        families: String,
        weight: Long,
        italic: Boolean,
        resolveRegistered: (String, Long, Boolean) -> T?,
        resolveGeneric: (String) -> T?,
        buildSystem: (String, Int, Boolean) -> ResolvedTypeface<T>?,
        style: (T?, Int, Boolean, Boolean) -> T,
    ): T {
        val key = "$families|$weight|$italic"
        faces[key]?.let { return it }
        val w = weight.toInt().coerceIn(1, 1000)
        var variableWeighted = false
        val base = pickFamily(families) { f ->
            resolveRegistered(f, weight, italic)
                ?: resolveGeneric(f)
                ?: resolveSystem(f, w, italic, buildSystem)?.also { variableWeighted = it.variableWeightApplied }?.typeface
        }
        val face = style(base, w, italic, variableWeighted)
        faces[key] = face
        return face
    }

    fun checkFamily(
        name: String,
        hasRegistered: (String) -> Boolean,
        resolveGeneric: (String) -> T?,
        buildSystem: (String, Int, Boolean) -> ResolvedTypeface<T>?,
        style: (T?, Int, Boolean, Boolean) -> T,
    ): T? {
        val resolved = resolveSystem(name, 400, false, buildSystem) ?: return null
        if (hasRegistered(name) || name.contains(',') || name.trim().trim('"', '\'') != name) {
            return style(resolved.typeface, 400, false, resolved.variableWeightApplied)
        }
        return typeface(
            families = name,
            weight = 400L,
            italic = false,
            resolveRegistered = { _, _, _ -> null },
            resolveGeneric = resolveGeneric,
            buildSystem = buildSystem,
            style = style,
        )
    }
}

internal data class SystemFontFace(
    val path: String,
    val ttcIndex: Int,
    val weight: Int,
    val italic: Boolean,
    val variations: String = "",
    val wghtMin: Int = 0,
    val wghtMax: Int = 0,
) {
    val isVariableWeight: Boolean get() = wghtMin > 0 && wghtMax > wghtMin
}

private val fontExtensions = setOf("ttf", "otf", "ttc", "otc")

/** Lists regular font files under dirs in deterministic sorted order. */
internal fun listFontDirectoryFiles(dirs: List<File>): List<String> {
    val out = ArrayList<String>()
    val seen = HashSet<String>()
    for (dir in dirs) {
        val entries = try {
            dir.listFiles()
        } catch (_: Throwable) {
            null
        } ?: continue
        for (file in entries) {
            if (!file.isFile) continue
            val ext = file.extension.lowercase(Locale.ROOT)
            if (ext !in fontExtensions) continue
            val path = file.absolutePath
            if (seen.add(path)) out.add(path)
        }
    }
    out.sort()
    return out
}

/** Parses an OpenType font variation settings string (e.g. "'wght' 400, 'wdth' 75"). */
internal fun parseVariationSettings(settings: String): LinkedHashMap<String, Double> {
    val axes = LinkedHashMap<String, Double>()
    if (settings.isBlank()) return axes
    for (part in settings.split(',')) {
        val trimmed = part.trim()
        if (trimmed.isEmpty()) continue
        val tokens = trimmed.split(Regex("\\s+"))
        if (tokens.size != 2) continue
        val tag = tokens[0].trim('\'', '"')
        if (tag.length != 4) continue
        val value = tokens[1].toDoubleOrNull() ?: continue
        if (!value.isFinite()) continue
        axes[tag] = value
    }
    return axes
}

private fun formatAxisValue(v: Double): String {
    val r = round(v)
    if (abs(v - r) < 1e-4) return r.toLong().toString()
    return String.format(Locale.US, "%.3f", v).trimEnd('0').trimEnd('.')
}

/** Formats OpenType variation axes as Android's Typeface.Builder expects them. */
internal fun formatVariationSettings(axes: Map<String, Double>): String =
    axes.entries.joinToString(", ") { (tag, value) -> "'$tag' ${formatAxisValue(value)}" }

/**
 * Penalizes non-normal width presets (such as condensed wdth=75) so the main
 * family prefers normal width when both normal and condensed presets share a
 * family name.
 */
internal fun widthPenalty(variations: String): Int {
    val wdth = parseVariationSettings(variations)["wdth"] ?: return 0
    val diff = abs(wdth - 100.0)
    return if (diff < 0.5) 0 else 20_000 + (diff * 10).toInt()
}

/**
 * Picks the best face of a file-backed system family for the requested weight
 * and italic style: exact slant first, then normal width, then exact weight or
 * variable weight coverage, then nearest static weight.
 */
internal fun pickSystemFace(faces: List<SystemFontFace>, weight: Int, italic: Boolean): SystemFontFace =
    faces.minBy { f ->
        val italicPenalty = if (f.italic == italic) 0 else 1_000_000
        val wdthPenalty = widthPenalty(f.variations)
        val weightPenalty = if (f.isVariableWeight) {
            when {
                weight in f.wghtMin..f.wghtMax -> abs(f.weight - weight) / 100
                weight < f.wghtMin -> (f.wghtMin - weight) * 10
                else -> (weight - f.wghtMax) * 10
            }
        } else {
            abs(f.weight - weight) * 10
        }
        italicPenalty + wdthPenalty + weightPenalty
    }

/**
 * Computes the variation settings string and resulting weight for building a
 * Typeface from face at requestedWeight.
 */
internal fun variationSettingsFor(face: SystemFontFace, requestedWeight: Int): Pair<String, Int> {
    if (!face.isVariableWeight) {
        return face.variations to face.weight
    }
    val target = requestedWeight.coerceIn(face.wghtMin, face.wghtMax)
    val axes = parseVariationSettings(face.variations)
    axes["wght"] = target.toDouble()
    return formatVariationSettings(axes) to target
}

/**
 * Picks the first family in a comma-separated CSS-like list that resolve
 * recognizes, skipping empty entries and stripping surrounding quotes.
 */
internal fun <T> pickFamily(families: String, resolve: (String) -> T?): T? {
    for (raw in families.split(',')) {
        val f = raw.trim().trim('"', '\'')
        if (f.isEmpty()) continue
        resolve(f)?.let { return it }
    }
    return null
}
