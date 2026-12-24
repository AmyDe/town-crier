package uk.towncrierapp.domain.watchzones

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class WorkTagCatalogTest {
    private val catalog = aWorkTagCatalog()

    @Test
    fun `unknown keys are dropped and the given order is kept`() {
        assertEquals(listOf("tag_c", "tag_a"), catalog.knownTags(listOf("tag_c", "gone", "tag_a")))
        assertEquals(listOf("group_two"), catalog.knownGroups(listOf("gone", "group_two")))
    }

    @Test
    fun `the groups covering a tag are in display order`() {
        val covering = catalog.groupsCovering("tag_b", listOf("group_two", "group_one"))

        assertEquals(listOf("group_one", "group_two"), covering.map { it.key })
    }

    @Test
    fun `a summary names selected groups then the tags they do not cover`() {
        assertEquals(
            listOf("Group One", "Delta works"),
            catalog.summaryLabels(listOf("tag_d", "tag_a"), listOf("group_one")),
        )
    }

    @Test
    fun `a summary ignores keys the catalog does not have`() {
        assertEquals(emptyList(), catalog.summaryLabels(listOf("gone"), listOf("also_gone")))
    }
}
