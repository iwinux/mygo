package dev.mygo

import java.io.File
import java.net.URI
import java.net.URISyntaxException
import java.util.Locale
import java.util.UUID
import java.util.concurrent.Executor
import java.util.concurrent.Executors

internal const val SHARED_CACHE_DIR = "shared"
private const val STALE_SHARED_PREFIX = "shared-stale-"

internal data class ShareFileError(val name: String, val error: String)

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

internal fun unsupportedMimeReason(mime: String?): String {
    val label = normalizeMime(mime)?.let { "${it.first}/${it.second}" }
        ?: mime?.trim()?.takeIf { it.isNotEmpty() }
    return if (label != null) "unsupported file type: $label" else "unsupported file type: unknown"
}

/**
 * Stages any stale share cache directory left by earlier processes under a
 * unique name synchronously so copies created in this process are never
 * deleted, then deletes the staged directories via [runAsync].
 */
internal fun cleanStaleSharedCache(
    cacheDir: File,
    logWarning: (String) -> Unit = { android.util.Log.w("mygo", it) },
    runAsync: (() -> Unit) -> Unit,
) {
    val stale = ArrayList<File>()
    cacheDir.listFiles()?.forEach { f ->
        if (f.name.startsWith(STALE_SHARED_PREFIX)) stale.add(f)
    }
    val shared = File(cacheDir, SHARED_CACHE_DIR)
    if (shared.exists()) {
        val staged = File(cacheDir, "$STALE_SHARED_PREFIX${UUID.randomUUID()}")
        if (shared.renameTo(staged)) {
            stale.add(staged)
        } else {
            logWarning("failed to stage stale share cache ${shared.path}")
            if (!shared.deleteRecursively()) {
                logWarning("failed to delete stale share cache ${shared.path}")
            }
        }
    }
    if (stale.isNotEmpty()) {
        runAsync {
            for (dir in stale) {
                if (!dir.deleteRecursively()) {
                    logWarning("failed to delete stale share cache ${dir.path}")
                }
            }
        }
    }
}

/** Serializes share copying and event emission in intent order. */
internal class ShareQueue(
    private val executor: Executor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "mygo-share").apply { isDaemon = true }
    },
) {
    fun enqueue(task: () -> Unit) {
        executor.execute(task)
    }

    fun <T> enqueueShare(
        share: SharedText,
        subject: String,
        items: List<T>,
        receivePatterns: List<String>,
        fileAssociationPatterns: List<String>,
        mimeOf: (T) -> String?,
        nameOf: (T) -> String,
        copy: (T, String) -> String,
        emitShare: (SharePayload) -> Unit,
        openFiles: (List<T>) -> Unit,
    ) {
        enqueue {
            deliverShare(
                share = share,
                subject = subject,
                items = items,
                receivePatterns = receivePatterns,
                fileAssociationPatterns = fileAssociationPatterns,
                mimeOf = mimeOf,
                nameOf = nameOf,
                copy = copy,
                emitShare = emitShare,
                openFiles = openFiles,
            )
        }
    }
}

internal fun <T> deliverShare(
    share: SharedText,
    subject: String,
    items: List<T>,
    receivePatterns: List<String>,
    fileAssociationPatterns: List<String>,
    mimeOf: (T) -> String?,
    nameOf: (T) -> String,
    copy: (T, String) -> String,
    emitShare: (SharePayload) -> Unit,
    openFiles: (List<T>) -> Unit,
) {
    if (receivePatterns.isEmpty() || items.isEmpty()) {
        share.send(subject, emit = emitShare)
        if (items.isNotEmpty()) openFiles(items)
        return
    }
    val files = ArrayList<String>()
    val errors = ArrayList<ShareFileError>()
    val associated = ArrayList<T>()
    for (item in items) {
        val mime = try {
            mimeOf(item)
        } catch (_: Exception) {
            null
        }
        when {
            matchesAnyMime(receivePatterns, mime) -> {
                val name = safeItemName(item, nameOf)
                try {
                    files.add(copy(item, name))
                } catch (e: Exception) {
                    val reason = e.message?.takeIf { it.isNotBlank() } ?: e.toString()
                    errors.add(ShareFileError(name, reason))
                }
            }
            matchesAnyMime(fileAssociationPatterns, mime) -> {
                associated.add(item)
            }
            else -> {
                val name = safeItemName(item, nameOf)
                errors.add(ShareFileError(name, unsupportedMimeReason(mime)))
            }
        }
    }
    share.send(subject, files, errors, emitShare)
    if (associated.isNotEmpty()) openFiles(associated)
}

private fun <T> safeItemName(item: T, nameOf: (T) -> String): String =
    try {
        nameOf(item).ifBlank { "file" }
    } catch (_: Exception) {
        "file"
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

    fun send(
        subject: String = "",
        files: List<String> = emptyList(),
        fileErrors: List<ShareFileError> = emptyList(),
        emit: (SharePayload) -> Unit,
    ) {
        val trimmedSubject = subject.trim()
        var sent = false
        fun emitItem(text: String, link: String) {
            if (!sent) {
                sent = true
                emit(SharePayload(trimmedSubject, text, link, files, fileErrors))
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
        if (!sent && (trimmedSubject.isNotEmpty() || files.isNotEmpty() || fileErrors.isNotEmpty())) {
            emit(SharePayload(trimmedSubject, "", "", files, fileErrors))
        }
    }
}
