package uk.towncrierapp.app

import uk.towncrierapp.data.watchzones.ApiPostcodeGeocoder
import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import uk.towncrierapp.domain.watchzones.WatchZoneRepository

internal class WatchZonesGraph(
    core: AppCore,
) {
    val repository: WatchZoneRepository = ApiWatchZoneRepository(core.apiClient)

    val postcodeGeocoder: PostcodeGeocoder = ApiPostcodeGeocoder(core.apiClient)
}
