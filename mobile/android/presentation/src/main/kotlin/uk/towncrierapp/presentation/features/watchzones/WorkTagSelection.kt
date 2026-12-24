package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WorkTagCatalog

/** Which list the trade filter picker shows. */
internal enum class WorkTagPickerMode { SIMPLE, ADVANCED }

/** A trade filter being edited: selected group keys and tag keys. */
public data class WorkTagSelection(
    val tags: Set<String> = emptySet(),
    val groups: Set<String> = emptySet(),
) {
    val isEmpty: Boolean
        get() = tags.isEmpty() && groups.isEmpty()

    internal fun toggleGroup(key: String): WorkTagSelection = copy(groups = groups.toggled(key))

    // A tag that a selected group covers is locked, so a tick the user made before stays stored.
    internal fun toggleTag(
        key: String,
        catalog: WorkTagCatalog?,
    ): WorkTagSelection = if (catalog != null && isLocked(key, catalog)) this else copy(tags = tags.toggled(key))

    internal fun isLocked(
        tag: String,
        catalog: WorkTagCatalog,
    ): Boolean = catalog.groupsCovering(tag, groups).isNotEmpty()

    internal fun lockingGroupLabels(
        tag: String,
        catalog: WorkTagCatalog,
    ): List<String> = catalog.groupsCovering(tag, groups).map { it.label }

    internal fun uncoveredTagCount(catalog: WorkTagCatalog): Int =
        catalog.knownTags(tags).count { !isLocked(it, catalog) }

    internal fun initialMode(catalog: WorkTagCatalog): WorkTagPickerMode =
        if (uncoveredTagCount(catalog) > 0) WorkTagPickerMode.ADVANCED else WorkTagPickerMode.SIMPLE

    private fun Set<String>.toggled(key: String): Set<String> = if (key in this) this - key else this + key

    internal companion object {
        fun of(zone: WatchZone?): WorkTagSelection =
            WorkTagSelection(zone?.workTags.orEmpty().toSet(), zone?.workTagGroups.orEmpty().toSet())
    }
}
