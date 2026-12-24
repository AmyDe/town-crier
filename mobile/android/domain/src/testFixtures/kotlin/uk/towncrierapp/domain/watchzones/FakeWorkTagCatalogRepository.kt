package uk.towncrierapp.domain.watchzones

import uk.towncrierapp.domain.auth.DomainError

/** Hand-written fake for [WorkTagCatalogRepository]. */
public class FakeWorkTagCatalogRepository(
    public var stored: WorkTagCatalog = aWorkTagCatalog(),
) : WorkTagCatalogRepository {
    public var failWith: DomainError? = null
    public var beforeCatalog: suspend () -> Unit = {}

    /** The `bypassCache` argument of each call. */
    public val catalogCalls: MutableList<Boolean> = mutableListOf()

    override suspend fun catalog(bypassCache: Boolean): WorkTagCatalog {
        catalogCalls += bypassCache
        beforeCatalog()
        failWith?.let { throw it }
        return stored
    }
}
