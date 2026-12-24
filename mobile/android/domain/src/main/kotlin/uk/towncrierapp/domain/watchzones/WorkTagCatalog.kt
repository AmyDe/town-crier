package uk.towncrierapp.domain.watchzones

/** A type of work an application can be tagged with, as published by the server. */
public data class WorkTag(
    public val key: String,
    public val label: String,
)

/** A named set of work tags, as published by the server. */
public data class WorkTagGroup(
    public val key: String,
    public val label: String,
    public val tags: List<String>,
)

/** The server's vocabulary of work tags and groups. [tags] are in vocabulary order and [groups] in display order. */
public data class WorkTagCatalog(
    public val version: Int,
    public val tags: List<WorkTag>,
    public val groups: List<WorkTagGroup>,
) {
    /** The keys that exist in the catalog, in the order given. */
    public fun knownTags(keys: Collection<String>): List<String> {
        val known = tags.mapTo(mutableSetOf()) { it.key }
        return keys.filter { it in known }
    }

    /** The keys that exist in the catalog, in the order given. */
    public fun knownGroups(keys: Collection<String>): List<String> {
        val known = groups.mapTo(mutableSetOf()) { it.key }
        return keys.filter { it in known }
    }

    /** The [selectedGroups] that contain [tag], in display order. */
    public fun groupsCovering(
        tag: String,
        selectedGroups: Collection<String>,
    ): List<WorkTagGroup> = groups.filter { it.key in selectedGroups && tag in it.tags }

    /**
     * What a filter is called: the labels of the selected groups (display order), then the selected tags no
     * selected group covers (catalog order). Keys the catalog does not have are ignored.
     */
    public fun summaryLabels(
        selectedTags: Collection<String>,
        selectedGroups: Collection<String>,
    ): List<String> {
        val activeGroups = groups.filter { it.key in selectedGroups }
        val covered = activeGroups.flatMapTo(mutableSetOf()) { it.tags }
        val looseTags = tags.filter { it.key in selectedTags && it.key !in covered }
        return activeGroups.map { it.label } + looseTags.map { it.label }
    }
}
