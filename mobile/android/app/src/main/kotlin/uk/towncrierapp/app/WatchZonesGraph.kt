package uk.towncrierapp.app

import uk.towncrierapp.data.watchzones.ApiPostcodeGeocoder
import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.data.watchzones.ApiWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.domain.watchzones.WorkTagCatalogRepository

internal class WatchZonesGraph(
    core: AppCore,
) {
    val repository: WatchZoneRepository = ApiWatchZoneRepository(core.apiClient)

    val workTagCatalog: WorkTagCatalogRepository = ApiWorkTagCatalogRepository(core.apiClient)

    val postcodeGeocoder: PostcodeGeocoder = ApiPostcodeGeocoder(core.apiClient)
}
