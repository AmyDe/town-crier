package uk.towncrierapp.app

import uk.towncrierapp.data.versionconfig.ApiVersionConfigService
import uk.towncrierapp.domain.versionconfig.VersionConfigService

internal class ForceUpdateGraph(
    core: AppCore,
) {
    val versionConfigService: VersionConfigService = ApiVersionConfigService(core.anonymousApiClient)
}
