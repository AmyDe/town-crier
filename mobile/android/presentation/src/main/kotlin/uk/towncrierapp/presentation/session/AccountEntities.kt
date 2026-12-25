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
    private val justRead = mutableSetOf<PlanningApplicationId>()

    /** [justRead] says that the server sent [application] for this very open; [takeJustRead] answers that once. */
    public fun remember(
        application: PlanningApplication,
        justRead: Boolean = false,
    ) {
        applications[application.id] = application
        if (justRead) this.justRead += application.id else this.justRead -= application.id
    }

    public fun takeJustRead(id: PlanningApplicationId): Boolean = justRead.remove(id)

    public fun remember(zone: WatchZone) {
        zones[zone.id] = zone
    }

    public fun application(id: PlanningApplicationId): PlanningApplication? = applications[id]

    public fun zone(id: WatchZoneId): WatchZone? = zones[id]

    override fun onCleared() {
        applications.clear()
        justRead.clear()
        zones.clear()
    }
}
