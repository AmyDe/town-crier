package uk.towncrierapp.presentation.features.watchzones

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.watchzones.aWorkTagCatalog
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class WorkTagSelectionTest {
    private val catalog = aWorkTagCatalog()

    @Test
    fun `toggling a group selects then deselects it`() {
        val selected = WorkTagSelection().toggleGroup("group_one")

        assertEquals(setOf("group_one"), selected.groups)
        assertEquals(emptySet(), selected.toggleGroup("group_one").groups)
    }

    @Test
    fun `a selected group locks its tags and toggling one does nothing`() {
        val selection = WorkTagSelection(groups = setOf("group_one"))

        assertTrue(selection.isLocked("tag_a", catalog))
        assertFalse(selection.isLocked("tag_c", catalog))
        assertEquals(selection, selection.toggleTag("tag_a", catalog))
        assertEquals(setOf("tag_c"), selection.toggleTag("tag_c", catalog).tags)
    }

    @Test
    fun `a ticked tag survives its group being ticked and unticked`() {
        val selection = WorkTagSelection().toggleTag("tag_a", catalog).toggleGroup("group_one").toggleGroup("group_one")

        assertEquals(setOf("tag_a"), selection.tags)
    }

    @Test
    fun `locking group labels are in display order`() {
        val selection = WorkTagSelection(groups = setOf("group_two", "group_one"))

        assertEquals(listOf("Group One", "Group Two"), selection.lockingGroupLabels("tag_b", catalog))
    }

    @Test
    fun `the picker opens on Advanced only for a known tag no selected group covers`() {
        assertEquals(WorkTagPickerMode.SIMPLE, WorkTagSelection(groups = setOf("group_one")).initialMode(catalog))
        assertEquals(
            WorkTagPickerMode.SIMPLE,
            WorkTagSelection(tags = setOf("tag_a", "gone"), groups = setOf("group_one")).initialMode(catalog),
        )
        val loose = WorkTagSelection(tags = setOf("tag_a", "tag_c", "tag_d"), groups = setOf("group_one"))
        assertEquals(WorkTagPickerMode.ADVANCED, loose.initialMode(catalog))
        assertEquals(2, loose.uncoveredTagCount(catalog))
    }
}
