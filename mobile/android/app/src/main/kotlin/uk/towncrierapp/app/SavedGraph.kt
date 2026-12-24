package uk.towncrierapp.app

import uk.towncrierapp.data.applications.ApiSavedApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository

internal class SavedGraph(
    core: AppCore,
) {
    val repository: SavedApplicationRepository = ApiSavedApplicationRepository(core.apiClient)
}
