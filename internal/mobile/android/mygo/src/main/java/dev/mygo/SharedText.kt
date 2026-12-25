package dev.mygo

import java.net.URI
import java.net.URISyntaxException
import java.util.Locale

internal data class ShareFileError(val name: String, val error: String)

internal data class CopiedShareFiles(
    val files: List<String>,
    val errors: List<ShareFileError>,
)

internal data class SharePayload(
    val subject: String,
    val text: String,
    val url: String,
    val files: List<String> = emptyList(),
    val fileErrors: List<ShareFileError> = emptyList(),
)

internal fun shareSubject(subject: CharSequence?, title: CharSequence?): String {
    val primary = subject?.toString()?.trim().orEmpty()
    if (primary.isNotEmpty()) return primary
    return title?.toString()?.trim().orEmpty()
}

internal fun parseMimePatterns(raw: String?): List<String> {
    if (raw.isNullOrBlank()) return emptyList()
    val out = ArrayList<String>()
    val seen = HashSet<String>()
    for (part in raw.split(',')) {
        val norm = normalizeMime(part) ?: continue
        val pattern = "${norm.first}/${norm.second}"
        if (seen.add(pattern)) out.add(pattern)
    }
    return out
}

internal fun mimeMatches(pattern: String, mime: String?): Boolean {
    val p = normalizeMime(pattern) ?: return false
    val m = normalizeMime(mime) ?: return false
    if (p.first == "*" && p.second == "*") return true
    if (p.first != m.first) return false
    return p.second == "*" || p.second == m.second
}

internal fun matchesAnyMime(patterns: List<String>, mime: String?): Boolean =
    patterns.any { mimeMatches(it, mime) }

internal fun chooseShareMime(fromProvider: String?, fromExt: String?, intentType: String?): String? {
    val providerNorm = normalizeMime(fromProvider)
    if (providerNorm != null && providerNorm != ("*" to "*") && providerNorm != ("application" to "octet-stream")) {
        return fromProvider
    }
    if (normalizeMime(fromExt) != null) return fromExt
    if (providerNorm == ("*" to "*")) return intentType
    val intentNorm = normalizeMime(intentType)
    if (providerNorm == ("application" to "octet-stream") && intentNorm != null && intentNorm != ("*" to "*")) {
        return intentType
    }
    return fromProvider ?: intentType
}

internal fun normalizeMime(raw: String?): Pair<String, String>? {
    if (raw == null) return null
    val base = raw.substringBefore(';').trim().lowercase(Locale.ROOT)
    val slash = base.indexOf('/')
    if (slash <= 0 || slash == base.lastIndex || base.indexOf('/', slash + 1) >= 0) return null
    val type = base.substring(0, slash).trim()
    val sub = base.substring(slash + 1).trim()
    if (type.isEmpty() || sub.isEmpty()) return null
    return type to sub
}

internal fun <T> copySharedFiles(
    items: List<T>,
    nameOf: (T) -> String,
    copy: (T, String) -> String,
): CopiedShareFiles {
    val files = ArrayList<String>(items.size)
    val errors = ArrayList<ShareFileError>()
    for (item in items) {
        val name = try {
            nameOf(item).ifBlank { "file" }
        } catch (_: Exception) {
            "file"
        }
        try {
            files.add(copy(item, name))
        } catch (e: Exception) {
            val reason = e.message?.takeIf { it.isNotBlank() } ?: e.toString()
            errors.add(ShareFileError(name, reason))
        }
    }
    return CopiedShareFiles(files, errors)
}

// Android can repeat EXTRA_TEXT and data in ClipData. Keep the order in
// which each distinct value first appeared in this intent.
internal class SharedText(extra: Any?, data: String?) {
    private val texts = linkedMapOf<String, String?>()
    private val links = linkedSetOf<String>()

    init {
        if (extra is List<*>) {
            for (item in extra) add(item as? CharSequence, null)
        }
        add(extra as? CharSequence, data)
    }

    fun add(text: CharSequence?, uri: String?) {
        val link = webLink(uri)
        if (link != null) links.add(link)
        val value = text?.toString() ?: return
        if (value.isNotBlank() && texts[value] == null) texts[value] = link
    }

    private fun webLink(raw: String?): String? {
        if (raw == null) return null
        val uri = try {
            URI(raw)
        } catch (_: URISyntaxException) {
            return null
        }
        if (!uri.scheme.equals("https", true) && !uri.scheme.equals("http", true)) return null
        return raw.takeUnless { uri.host.isNullOrEmpty() }
    }

    fun send(emit: (String, String) -> Unit) {
        send(subject = "", files = emptyList(), fileErrors = emptyList()) { p ->
            emit(p.text, p.url)
        }
    }

    fun send(
        subject: String,
        files: List<String> = emptyList(),
        fileErrors: List<ShareFileError> = emptyList(),
        emit: (SharePayload) -> Unit,
    ) {
        var sent = false
        fun emitItem(text: String, link: String) {
            if (!sent) {
                sent = true
                emit(SharePayload(subject, text, link, files, fileErrors))
            } else {
                emit(SharePayload("", text, link))
            }
        }
        for ((text, paired) in texts) {
            val link = if (texts.size == 1) links.firstOrNull() else paired
            emitItem(text, link.orEmpty())
            if (link != null) links.remove(link)
            links.remove(text.trim())
        }
        for (link in links) emitItem("", link)
        if (!sent && (files.isNotEmpty() || fileErrors.isNotEmpty())) {
            emit(SharePayload(subject, "", "", files, fileErrors))
        }
    }
}
