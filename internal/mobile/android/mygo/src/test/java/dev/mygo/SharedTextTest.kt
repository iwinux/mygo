package dev.mygo

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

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

    @Test fun subjectAloneWithoutTextLinkOrFilesProducesNothing() {
        val share = SharedText("   ", "content://provider/doc.pdf")
        assertEquals(emptyList<SharePayload>(), deliveredPayloads(share, subject = "Report.pdf"))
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

    @Test fun copySharedFilesReportsFailuresWithoutStopping() {
        val result = copySharedFiles(
            items = listOf("a.jpg", "bad.jpg", "b.png"),
            nameOf = { it },
            copy = { item, name ->
                if (item == "bad.jpg") throw IOException("permission denied")
                "/cache/shared/1/$name"
            },
        )
        assertEquals(listOf("/cache/shared/1/a.jpg", "/cache/shared/1/b.png"), result.files)
        assertEquals(listOf(ShareFileError("bad.jpg", "permission denied")), result.errors)
    }

    @Test fun copySharedFilesHandlesBlankExceptionMessageAndFailingNameLookup() {
        val result = copySharedFiles(
            items = listOf("broken"),
            nameOf = { throw SecurityException("no query") },
            copy = { _, _ -> throw SecurityException("") },
        )
        assertEquals(emptyList<String>(), result.files)
        assertEquals(1, result.errors.size)
        assertEquals("file", result.errors[0].name)
        assertTrue(result.errors[0].error.contains("SecurityException"))
    }

    private fun delivered(share: SharedText) = buildList {
        share.send { text, link -> add(text to link) }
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
