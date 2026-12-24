package uk.towncrierapp.app

import uk.towncrierapp.data.applications.ApiNotificationStateRepository
import uk.towncrierapp.data.applications.ApiPlanningApplicationRepository
import uk.towncrierapp.data.applications.DataStoreApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.NotificationStateRepository
import uk.towncrierapp.domain.applications.PlanningApplicationRepository

internal class ApplicationsGraph(
    core: AppCore,
) {
    val repository: PlanningApplicationRepository = ApiPlanningApplicationRepository(core.apiClient)

    val notificationStateRepository: NotificationStateRepository = ApiNotificationStateRepository(core.apiClient)

    val listPreferencesStore: ApplicationListPreferencesStore =
        core.storage.accountStore(::DataStoreApplicationListPreferencesStore) { clearLastSelectedZoneId() }
}
