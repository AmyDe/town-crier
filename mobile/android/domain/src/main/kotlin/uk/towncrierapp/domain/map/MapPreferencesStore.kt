package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.WatchZoneId

/** The Map tab's last selected zone: a cold-start restore value, read once rather than observed. */
public interface MapPreferencesStore {
    public suspend fun readLastSelectedZoneId(): WatchZoneId?

    public suspend fun writeLastSelectedZoneId(zoneId: WatchZoneId)

    public suspend fun clearLastSelectedZoneId()
}
