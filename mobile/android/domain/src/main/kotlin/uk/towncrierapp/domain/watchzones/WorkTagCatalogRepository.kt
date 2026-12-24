package uk.towncrierapp.domain.watchzones

/** Supplies the server's work tag vocabulary. */
public interface WorkTagCatalogRepository {
    /** Returns the catalog, from memory when already loaded unless [bypassCache]. A failure is not remembered. */
    public suspend fun catalog(bypassCache: Boolean = false): WorkTagCatalog
}
