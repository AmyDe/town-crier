package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModel
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId

/**
 * What one screen has handed the next, found again by the id in its route. Belongs in the account's ViewModel store,
 * or the signed-out one, so it ends with that; it is empty after process death.
 */
public class AccountEntities : ViewModel() {
    private val applications = mutableMapOf<PlanningApplicationId, PlanningApplication>()
    private val zones = mutableMapOf<WatchZoneId, WatchZone>()

    public fun remember(application: PlanningApplication) {
        applications[application.id] = application
    }

    public fun remember(zone: WatchZone) {
        zones[zone.id] = zone
    }

    public fun application(id: PlanningApplicationId): PlanningApplication? = applications[id]

    public fun zone(id: WatchZoneId): WatchZone? = zones[id]

    override fun onCleared() {
        applications.clear()
        zones.clear()
    }
}
