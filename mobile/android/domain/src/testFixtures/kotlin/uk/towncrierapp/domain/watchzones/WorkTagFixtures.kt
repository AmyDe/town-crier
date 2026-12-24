package uk.towncrierapp.domain.watchzones

/** Two overlapping groups over four tags: `tag_b` is in both, `tag_d` is in none. */
public fun aWorkTagCatalog(
    version: Int = 1,
    tags: List<WorkTag> =
        listOf(
            WorkTag("tag_a", "Alpha works"),
            WorkTag("tag_b", "Bravo works"),
            WorkTag("tag_c", "Charlie works"),
            WorkTag("tag_d", "Delta works"),
        ),
    groups: List<WorkTagGroup> =
        listOf(
            WorkTagGroup("group_one", "Group One", listOf("tag_a", "tag_b")),
            WorkTagGroup("group_two", "Group Two", listOf("tag_b", "tag_c")),
        ),
): WorkTagCatalog = WorkTagCatalog(version, tags, groups)
