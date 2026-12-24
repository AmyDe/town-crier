package uk.towncrierapp.domain.watchzones

/** How a zone update treats the stored work filter. */
public sealed interface WorkFilterUpdate {
    /** Leave the stored filter as it is, including keys this app does not know. */
    public data object Unchanged : WorkFilterUpdate

    /** Replace the stored filter. Empty lists clear it. */
    public data class Set(
        public val tags: List<String>,
        public val groups: List<String>,
    ) : WorkFilterUpdate
}
