package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.io.IOException
import java.nio.file.Files
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class SharedTextTest {
    private val link = "https://example.org/post"
    private val other = "https://example.org/other"

    @Test fun fileBeforeTextAndLink() {
        val share = SharedText("  ", "content://provider/file")
        share.add(null, "file:///tmp/file")
        share.add(" caption ", "https://")
        share.add(null, link)
        assertEquals(listOf(" caption " to link), delivered(share))
    }

    @Test fun listAndClipRepresentTheSameShare() {
        val share = SharedText(arrayListOf("one", null, " ", StringBuilder("two")), null)
        share.add("one", "content://provider/file")
        share.add("three", null)
        assertEquals(listOf("one" to "", "two" to "", "three" to ""), delivered(share))
    }

    @Test fun linkStaysWithItsClipItem() {
        val share = SharedText(listOf("one", "two"), null)
        share.add("one", "content://provider/file")
        share.add("two", link)
        assertEquals(listOf("one" to "", "two" to link), delivered(share))
    }

    @Test fun linksAndCaption() {
        val share = SharedText("title", link)
        share.add("title", link)
        share.add(null, "HTTP://example.org/other")
        assertEquals(listOf("title" to link, "" to "HTTP://example.org/other"), delivered(share))
    }

    @Test fun linkRepeatedAsText() {
        val share = SharedText(link, link)
        share.add(link, link)
        assertEquals(listOf(link to link), delivered(share))
    }

    @Test fun matchingDataLinkComesBeforeClipLinks() {
        val share = SharedText(link, link)
        share.add(null, other)
        assertEquals(listOf(link to link, "" to other), delivered(share))
    }

    @Test fun matchingFirstClipLinkComesBeforeLaterLinks() {
        val share = SharedText(link, null)
        share.add(null, link)
        share.add(null, other)
        assertEquals(listOf(link to link, "" to other), delivered(share))
    }

    @Test fun laterLinkAlreadyInTextIsNotSentSeparately() {
        val text = " $link "
        val first = "https://example.org/one"
        val second = "https://example.org/two"
        val share = SharedText(text, other)
        share.add(null, first)
        share.add(text, link)
        share.add(null, other)
        share.add(null, second)
        assertEquals(listOf(text to other, "" to first, "" to second), delivered(share))
    }

    @Test fun linkInAnotherTextStaysWithItsClipItem() {
        val share = SharedText(listOf(link, "caption"), null)
        share.add("caption", link)
        share.add(link, other)
        assertEquals(listOf(link to other, "caption" to link), delivered(share))
    }

    @Test fun fileBeforeLinksWithoutText() {
        val share = SharedText(null, "content://provider/file")
        share.add(null, "file:///tmp/file")
        share.add(null, link)
        share.add(null, link)
        assertEquals(listOf("" to link), delivered(share))
    }

    @Test fun filesAlone() {
        val share = SharedText(null, "content://provider/file")
        share.add(null, "file:///tmp/file")
        assertEquals(emptyList<Pair<String, String>>(), delivered(share))
    }

    @Test fun subjectPrefersExtraSubjectOverTitleAndTrims() {
        assertEquals("Page", shareSubject("  Page  ", "Fallback"))
        assertEquals("Fallback", shareSubject("   ", "  Fallback  "))
        assertEquals("Fallback", shareSubject(null, "Fallback"))
        assertEquals("", shareSubject(null, "   "))
        assertEquals("", shareSubject(null, null))
    }

    @Test fun textAndFilesArriveInOneEvent() {
        val share = SharedText("caption", null)
        val got = deliveredPayloads(
            share,
            subject = "Trip",
            files = listOf("/cache/shared/1/a.jpg", "/cache/shared/1/b.jpg"),
        )
        assertEquals(
            listOf(
                SharePayload(
                    subject = "Trip",
                    text = "caption",
                    url = "",
                    files = listOf("/cache/shared/1/a.jpg", "/cache/shared/1/b.jpg"),
                ),
            ),
            got,
        )
    }

    @Test fun filesWithoutTextStillProduceOneEvent() {
        val share = SharedText(null, null)
        val got = deliveredPayloads(
            share,
            subject = "Photos",
            files = listOf("/cache/shared/1/a.jpg"),
        )
        assertEquals(
            listOf(SharePayload(subject = "Photos", text = "", url = "", files = listOf("/cache/shared/1/a.jpg"))),
            got,
        )
    }

    @Test fun fileErrorsAloneStillProduceOneEvent() {
        val share = SharedText(null, null)
        val errs = listOf(ShareFileError("broken.jpg", "permission denied"))
        val got = deliveredPayloads(share, subject = "", fileErrors = errs)
        assertEquals(listOf(SharePayload(subject = "", text = "", url = "", fileErrors = errs)), got)
    }

    @Test fun subjectAloneDeliversWithEmptyRest() {
        val share = SharedText("   ", "content://provider/doc.pdf")
        assertEquals(
            listOf(SharePayload(subject = "Report.pdf", text = "", url = "")),
            deliveredPayloads(share, subject = "  Report.pdf  "),
        )
    }

    @Test fun blankSubjectAloneProducesNothing() {
        val share = SharedText("   ", "content://provider/doc.pdf")
        assertEquals(emptyList<SharePayload>(), deliveredPayloads(share, subject = "   "))
    }

    @Test fun multipleTextsAttachSubjectAndFilesOnlyOnce() {
        val share = SharedText(listOf("one", "two"), null)
        val got = deliveredPayloads(
            share,
            subject = "Album",
            files = listOf("/cache/shared/1/a.jpg"),
            fileErrors = listOf(ShareFileError("b.jpg", "io error")),
        )
        assertEquals(
            listOf(
                SharePayload(
                    subject = "Album",
                    text = "one",
                    url = "",
                    files = listOf("/cache/shared/1/a.jpg"),
                    fileErrors = listOf(ShareFileError("b.jpg", "io error")),
                ),
                SharePayload(subject = "", text = "two", url = ""),
            ),
            got,
        )
    }

    @Test fun mimePatternParsingAndMatching() {
        assertEquals(listOf("image/*", "application/pdf"), parseMimePatterns("IMAGE/*, image/*, application/pdf, bad"))
        assertEquals(emptyList<String>(), parseMimePatterns(null))
        assertTrue(mimeMatches("image/*", "image/jpeg"))
        assertTrue(mimeMatches("image/*", "IMAGE/PNG; charset=utf-8"))
        assertTrue(mimeMatches("image/*", "image/*"))
        assertFalse(mimeMatches("image/*", "application/pdf"))
        assertFalse(mimeMatches("image/*", "*/*"))
        assertTrue(mimeMatches("*/*", "application/pdf"))
        assertTrue(mimeMatches("image/png", "image/png"))
        assertFalse(mimeMatches("image/png", "image/jpeg"))
        assertFalse(mimeMatches("image/png", "image/*"))
        assertTrue(matchesAnyMime(listOf("image/*", "video/*"), "video/mp4"))
        assertFalse(matchesAnyMime(listOf("image/*", "video/*"), "application/pdf"))
    }

    @Test fun chooseShareMimeResolution() {
        assertEquals("image/jpeg", chooseShareMime("image/jpeg", "application/pdf", "*/*"))
        assertEquals("application/pdf", chooseShareMime("application/pdf", "image/jpeg", "image/*"))
        assertEquals("image/jpeg", chooseShareMime("application/octet-stream", "image/jpeg", "*/*"))
        assertEquals("image/jpeg", chooseShareMime("application/octet-stream", null, "image/jpeg"))
        assertEquals("application/octet-stream", chooseShareMime("application/octet-stream", null, "*/*"))
        assertEquals("image/*", chooseShareMime("*/*", null, "image/*"))
        assertEquals("image/*", chooseShareMime(null, null, "image/*"))
    }

    @Test fun deliverShareReportsCopyFailuresWithoutStopping() {
        data class Item(val name: String, val mime: String)
        val emitted = ArrayList<SharePayload>()
        val opened = ArrayList<List<Item>>()
        deliverShare(
            share = SharedText("caption", null),
            subject = "Photos",
            items = listOf(Item("a.jpg", "image/jpeg"), Item("bad.jpg", "image/jpeg"), Item("b.png", "image/png")),
            receivePatterns = listOf("image/*"),
            fileAssociationPatterns = emptyList(),
            mimeOf = { it.mime },
            nameOf = { it.name },
            copy = { item, name ->
                if (item.name == "bad.jpg") throw IOException("permission denied")
                "/cache/shared/1/$name"
            },
            emitShare = { emitted.add(it) },
            openFiles = { opened.add(it) },
        )
        assertEquals(
            listOf(
                SharePayload(
                    subject = "Photos",
                    text = "caption",
                    url = "",
                    files = listOf("/cache/shared/1/a.jpg", "/cache/shared/1/b.png"),
                    fileErrors = listOf(ShareFileError("bad.jpg", "permission denied")),
                ),
            ),
            emitted,
        )
        assertEquals(emptyList<List<Item>>(), opened)
    }

    @Test fun deliverShareHandlesBlankExceptionMessageAndFailingNameLookup() {
        val emitted = ArrayList<SharePayload>()
        deliverShare(
            share = SharedText(null, null),
            subject = "",
            items = listOf("broken"),
            receivePatterns = listOf("image/*"),
            fileAssociationPatterns = emptyList(),
            mimeOf = { "image/png" },
            nameOf = { throw SecurityException("no query") },
            copy = { _, _ -> throw SecurityException("") },
            emitShare = { emitted.add(it) },
            openFiles = {},
        )
        assertEquals(1, emitted.size)
        assertEquals(emptyList<String>(), emitted[0].files)
        assertEquals(1, emitted[0].fileErrors.size)
        assertEquals("file", emitted[0].fileErrors[0].name)
        assertTrue(emitted[0].fileErrors[0].error.contains("SecurityException"))
    }

    @Test fun deliverShareReportsUnsupportedTypesInFileErrorsInsteadOfOpenFile() {
        data class Item(val name: String, val mime: String?)
        val emitted = ArrayList<SharePayload>()
        val opened = ArrayList<List<Item>>()
        deliverShare(
            share = SharedText("mixed", null),
            subject = "Bundle",
            items = listOf(
                Item("photo.jpg", "image/jpeg"),
                Item("report.pdf", "application/pdf"),
                Item("mystery", null),
            ),
            receivePatterns = listOf("image/*"),
            fileAssociationPatterns = emptyList(),
            mimeOf = { it.mime },
            nameOf = { it.name },
            copy = { _, name -> "/cache/shared/1/$name" },
            emitShare = { emitted.add(it) },
            openFiles = { opened.add(it) },
        )
        assertEquals(
            listOf(
                SharePayload(
                    subject = "Bundle",
                    text = "mixed",
                    url = "",
                    files = listOf("/cache/shared/1/photo.jpg"),
                    fileErrors = listOf(
                        ShareFileError("report.pdf", "unsupported file type: application/pdf"),
                        ShareFileError("mystery", "unsupported file type: unknown"),
                    ),
                ),
            ),
            emitted,
        )
        assertEquals(emptyList<List<Item>>(), opened)
    }

    @Test fun deliverShareRoutesFileAssociationsToOpenFileAndUnsupportedToFileErrors() {
        data class Item(val name: String, val mime: String)
        val emitted = ArrayList<SharePayload>()
        val opened = ArrayList<List<Item>>()
        val pdf = Item("doc.pdf", "application/pdf")
        deliverShare(
            share = SharedText(null, null),
            subject = "",
            items = listOf(
                Item("photo.png", "image/png"),
                pdf,
                Item("clip.mp4", "video/mp4"),
            ),
            receivePatterns = listOf("image/*"),
            fileAssociationPatterns = listOf("application/pdf"),
            mimeOf = { it.mime },
            nameOf = { it.name },
            copy = { _, name -> "/cache/shared/1/$name" },
            emitShare = { emitted.add(it) },
            openFiles = { opened.add(it) },
        )
        assertEquals(
            listOf(
                SharePayload(
                    subject = "",
                    text = "",
                    url = "",
                    files = listOf("/cache/shared/1/photo.png"),
                    fileErrors = listOf(ShareFileError("clip.mp4", "unsupported file type: video/mp4")),
                ),
            ),
            emitted,
        )
        assertEquals(listOf(listOf(pdf)), opened)
    }

    @Test fun deliverShareWithoutReceiveSharedFilesKeepsSendingFilesToOpenFile() {
        val emitted = ArrayList<SharePayload>()
        val opened = ArrayList<List<String>>()
        deliverShare(
            share = SharedText("caption", null),
            subject = "Doc",
            items = listOf("doc.pdf"),
            receivePatterns = emptyList(),
            fileAssociationPatterns = listOf("application/pdf"),
            mimeOf = { "application/pdf" },
            nameOf = { it },
            copy = { _, _ -> throw AssertionError("must not copy via receiveSharedFiles") },
            emitShare = { emitted.add(it) },
            openFiles = { opened.add(it) },
        )
        assertEquals(listOf(SharePayload(subject = "Doc", text = "caption", url = "")), emitted)
        assertEquals(listOf(listOf("doc.pdf")), opened)
    }

    @Test fun shareQueuePreservesIntentOrderWhenFirstCopyIsSlower() {
        val executor = Executors.newSingleThreadExecutor()
        try {
            val queue = ShareQueue(executor)
            val firstCopyStarted = CountDownLatch(1)
            val allowFirstCopyToFinish = CountDownLatch(1)
            val allDelivered = CountDownLatch(3)
            val emitted = CopyOnWriteArrayList<SharePayload>()

            // 1. Slow share with a file copy.
            queue.enqueueShare(
                share = SharedText("first", null),
                subject = "One",
                items = listOf("slow.jpg"),
                receivePatterns = listOf("image/*"),
                fileAssociationPatterns = emptyList(),
                mimeOf = { "image/jpeg" },
                nameOf = { it },
                copy = { _, name ->
                    firstCopyStarted.countDown()
                    assertTrue(allowFirstCopyToFinish.await(5, TimeUnit.SECONDS))
                    "/cache/shared/1/$name"
                },
                emitShare = {
                    emitted.add(it)
                    allDelivered.countDown()
                },
                openFiles = {},
            )

            assertTrue(firstCopyStarted.await(5, TimeUnit.SECONDS))

            // 2. Text-only share with no files must not overtake share 1.
            queue.enqueueShare(
                share = SharedText("second", null),
                subject = "Two",
                items = emptyList<String>(),
                receivePatterns = listOf("image/*"),
                fileAssociationPatterns = emptyList(),
                mimeOf = { null },
                nameOf = { it },
                copy = { _, _ -> throw AssertionError("no files to copy") },
                emitShare = {
                    emitted.add(it)
                    allDelivered.countDown()
                },
                openFiles = {},
            )

            // 3. Fast share with a file copy must also wait for shares 1 and 2.
            queue.enqueueShare(
                share = SharedText("third", null),
                subject = "Three",
                items = listOf("fast.jpg"),
                receivePatterns = listOf("image/*"),
                fileAssociationPatterns = emptyList(),
                mimeOf = { "image/jpeg" },
                nameOf = { it },
                copy = { _, name -> "/cache/shared/3/$name" },
                emitShare = {
                    emitted.add(it)
                    allDelivered.countDown()
                },
                openFiles = {},
            )

            assertEquals(emptyList<SharePayload>(), emitted)
            allowFirstCopyToFinish.countDown()
            assertTrue(allDelivered.await(5, TimeUnit.SECONDS))

            assertEquals(
                listOf(
                    SharePayload(subject = "One", text = "first", url = "", files = listOf("/cache/shared/1/slow.jpg")),
                    SharePayload(subject = "Two", text = "second", url = ""),
                    SharePayload(subject = "Three", text = "third", url = "", files = listOf("/cache/shared/3/fast.jpg")),
                ),
                emitted,
            )
        } finally {
            executor.shutdownNow()
        }
    }

    @Test fun cleanStaleSharedCacheDeletesOldCopiesWithoutTouchingThisProcessCopies() {
        val cacheDir = Files.createTempDirectory("mygo-share-cache").toFile()
        try {
            val oldShare = File(cacheDir, "$SHARED_CACHE_DIR/100/old.jpg").apply {
                parentFile!!.mkdirs()
                writeText("old")
            }
            val leftoverStale = File(cacheDir, "shared-stale-prev/99/stray.jpg").apply {
                parentFile!!.mkdirs()
                writeText("stray")
            }
            val pickedFile = File(cacheDir, "picked/50/keep.txt").apply {
                parentFile!!.mkdirs()
                writeText("keep")
            }

            val pendingDeletes = ArrayList<() -> Unit>()
            cleanStaleSharedCache(cacheDir) { pendingDeletes.add(it) }

            // Immediately after staging (before background delete runs), old
            // copies are already out of cache/shared and a new OnOpenFile copy
            // created in this process lands in a fresh cache/shared directory.
            assertFalse(oldShare.exists())
            val newOpenFile = File(cacheDir, "$SHARED_CACHE_DIR/200/opened.pdf").apply {
                parentFile!!.mkdirs()
                writeText("current")
            }

            assertEquals(1, pendingDeletes.size)
            pendingDeletes[0]()

            assertTrue(newOpenFile.exists())
            assertEquals("current", newOpenFile.readText())
            assertTrue(pickedFile.exists())
            assertFalse(leftoverStale.exists())
            assertTrue(cacheDir.listFiles().orEmpty().none { it.name.startsWith("shared-stale-") })
        } finally {
            cacheDir.deleteRecursively()
        }
    }

    @Test fun cleanStaleSharedCacheLogsWarningsOnRenameAndDeleteFailures() {
        val cacheDir = Files.createTempDirectory("mygo-share-cache-ro").toFile()
        val shared = File(cacheDir, SHARED_CACHE_DIR)
        val oldFile = File(shared, "100/old.jpg").apply {
            parentFile!!.mkdirs()
            writeText("old")
        }
        val leftoverStale = File(cacheDir, "shared-stale-prev")
        File(leftoverStale, "99/stray.jpg").apply {
            parentFile!!.mkdirs()
            writeText("stray")
        }
        try {
            if (!cacheDir.setWritable(false)) return
            val probe = File(cacheDir, "probe")
            val writable = try {
                probe.createNewFile().also { if (it) probe.delete() }
            } catch (_: IOException) {
                false
            }
            if (writable) return

            val warnings = ArrayList<String>()
            val pendingDeletes = ArrayList<() -> Unit>()
            cleanStaleSharedCache(cacheDir, logWarning = { warnings.add(it) }) {
                pendingDeletes.add(it)
            }

            assertTrue(
                "expected stage warning for ${shared.path}, got $warnings",
                warnings.any { it.contains("stage") && it.contains(shared.path) },
            )
            assertTrue(
                "expected sync delete warning for ${shared.path}, got $warnings",
                warnings.any { it.contains("delete") && it.contains(shared.path) },
            )
            assertFalse(oldFile.exists())

            assertEquals(1, pendingDeletes.size)
            warnings.clear()
            pendingDeletes[0]()
            assertTrue(
                "expected queued delete warning for ${leftoverStale.path}, got $warnings",
                warnings.any { it.contains("delete") && it.contains(leftoverStale.path) },
            )
        } finally {
            cacheDir.setWritable(true)
            cacheDir.deleteRecursively()
        }
    }

    private fun delivered(share: SharedText) = buildList {
        share.send { p -> add(p.text to p.url) }
    }

    private fun deliveredPayloads(
        share: SharedText,
        subject: String = "",
        files: List<String> = emptyList(),
        fileErrors: List<ShareFileError> = emptyList(),
    ) = buildList {
        share.send(subject, files, fileErrors) { add(it) }
    }
}
