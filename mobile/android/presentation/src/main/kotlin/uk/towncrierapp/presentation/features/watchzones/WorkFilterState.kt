package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.watchzones.WorkTagCatalog

/** What a trade filter is called. */
public sealed interface WorkFilterSummary {
    public data object AllApplications : WorkFilterSummary

    /** The catalog is not loaded, so only the number of picks is known. */
    public data class Picked(
        val count: Int,
    ) : WorkFilterSummary

    public data class Labels(
        val shown: List<String>,
        val more: Int,
    ) : WorkFilterSummary
}

private const val MAX_SUMMARY_LABELS = 2

internal fun workFilterSummary(
    catalog: WorkTagCatalog?,
    tags: Collection<String>,
    groups: Collection<String>,
): WorkFilterSummary {
    if (catalog == null) {
        val count = tags.size + groups.size
        return if (count == 0) WorkFilterSummary.AllApplications else WorkFilterSummary.Picked(count)
    }
    val labels = catalog.summaryLabels(tags, groups)
    if (labels.isEmpty()) return WorkFilterSummary.AllApplications
    val shown = labels.take(MAX_SUMMARY_LABELS)
    return WorkFilterSummary.Labels(shown, more = labels.size - shown.size)
}

public sealed interface WorkTagCatalogState {
    public data object Loading : WorkTagCatalogState

    public data class Loaded(
        val catalog: WorkTagCatalog,
    ) : WorkTagCatalogState

    public data object Failed : WorkTagCatalogState
}

public sealed interface WorkFilterRowValue {
    public data object Pro : WorkFilterRowValue

    public data object Loading : WorkFilterRowValue

    public data object Unavailable : WorkFilterRowValue

    public data class Summary(
        val summary: WorkFilterSummary,
    ) : WorkFilterRowValue
}

/** The trade filter part of the zone editor. [stored] is what the zone had when the editor opened. */
public data class WorkFilterState(
    val selection: WorkTagSelection = WorkTagSelection(),
    val stored: WorkTagSelection = WorkTagSelection(),
    val catalogState: WorkTagCatalogState = WorkTagCatalogState.Loading,
    val isPro: Boolean = false,
    val isPickerShown: Boolean = false,
) {
    val isLocked: Boolean
        get() = !isPro

    val hasStoredFilter: Boolean
        get() = !stored.isEmpty

    val catalog: WorkTagCatalog?
        get() = (catalogState as? WorkTagCatalogState.Loaded)?.catalog

    /** The stored filter while locked, otherwise the one being edited. */
    val summary: WorkFilterSummary
        get() {
            val shown = if (isLocked) stored else selection
            return workFilterSummary(catalog, shown.tags, shown.groups)
        }

    val rowValue: WorkFilterRowValue
        get() =
            when {
                isLocked && !hasStoredFilter -> WorkFilterRowValue.Pro
                isLocked -> WorkFilterRowValue.Summary(summary)
                catalogState is WorkTagCatalogState.Loading -> WorkFilterRowValue.Loading
                catalogState is WorkTagCatalogState.Failed -> WorkFilterRowValue.Unavailable
                else -> WorkFilterRowValue.Summary(summary)
            }

    // Without a catalog the keys go as they are, and the server rejects a stale one.
    internal fun tagsToSend(): List<String> =
        selection.tags.sorted().let { keys -> catalog?.knownTags(keys) ?: keys }

    internal fun groupsToSend(): List<String> =
        selection.groups.sorted().let { keys -> catalog?.knownGroups(keys) ?: keys }
}

/** What the user can do with the trade filter. */
public sealed interface WorkFilterEvent {
    public data object RowClicked : WorkFilterEvent

    public data object PickerClosed : WorkFilterEvent

    public data class GroupToggled(
        val key: String,
    ) : WorkFilterEvent

    public data class TagToggled(
        val key: String,
    ) : WorkFilterEvent

    public data object Cleared : WorkFilterEvent
}
