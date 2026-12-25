package uk.towncrierapp.app

import uk.towncrierapp.data.anonymous.ApiAnonymousApplicationsRepository
import uk.towncrierapp.data.anonymous.DataStoreAnonymousAreaRepository
import uk.towncrierapp.data.anonymous.PostcodesIoGeocoder
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.PublicApplicationRepository
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder

/** What the signed-out screens are built from. */
internal class AnonymousGraph(
    core: AppCore,
) {
    val areaRepository: AnonymousAreaRepository =
        core.storage.accountStore(::DataStoreAnonymousAreaRepository, keptAtSignIn = true) { clear() }

    val applicationRepository: PublicApplicationRepository =
        ApiAnonymousApplicationsRepository(core.anonymousApiClient)

    val geocoder: PostcodeGeocoder = PostcodesIoGeocoder(core.transport)
}
