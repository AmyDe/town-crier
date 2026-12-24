package uk.towncrierapp.data.contract

import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.data.watchzones.ApiZonePreferencesRepository
import uk.towncrierapp.data.watchzones.ListWatchZonesResponseDto
import uk.towncrierapp.data.watchzones.ZonePreferencesDto
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.ZoneNotificationPreferences
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.test.assertEquals
import kotlin.test.assertIs

private const val ZONES_PATH = "/v1/me/watch-zones"
private const val ZONE_ID = "00000000-0000-4000-8000-0000000000a1"
private const val ZONE_PATH = "$ZONES_PATH/$ZONE_ID"
private const val PREFERENCES_PATH = "$ZONE_PATH/preferences"

private val fieldBoundary: WatchZoneBoundary =
    assertIs<WatchZoneBoundaryResult.Valid>(
        WatchZoneBoundary.of(
            listOf(
                Coordinate(52.204, 0.118),
                Coordinate(52.204, 0.126),
                Coordinate(52.209, 0.126),
                Coordinate(52.209, 0.118),
            ),
        ),
    ).boundary

// authorityId is set so that sending it would show up as an extra request key.
private fun aSquareZone(alertsOn: Boolean) =
    aWatchZone(
        id = WatchZoneId(ZONE_ID),
        name = "Example Square",
        centre = Coordinate(52.2053, 0.1218),
        radiusMetres = 1500.0,
        authorityId = 9001,
        pushEnabled = alertsOn,
        emailInstantEnabled = alertsOn,
    )

private val aFieldZone =
    aWatchZone(
        id = WatchZoneId(ZONE_ID),
        name = "Example Field",
        centre = Coordinate(52.2065, 0.122),
        radiusMetres = 400.0,
        authorityId = 9001,
        boundary = fieldBoundary,
    )

private val listedZones =
    listOf(
        WatchZone(
            id = WatchZoneId(ZONE_ID),
            name = "Example Square",
            centre = Coordinate(52.2053, 0.1218),
            radiusMetres = 1500.0,
            pushEnabled = true,
            emailInstantEnabled = false,
        ),
        WatchZone(
            id = WatchZoneId("00000000-0000-4000-8000-0000000000a2"),
            name = "Example Field",
            centre = Coordinate(52.206499999926585, 0.12199999999985288),
            radiusMetres = 389.3261433173386,
            pushEnabled = false,
            emailInstantEnabled = true,
            boundary = fieldBoundary,
        ),
    )

private val createResponseKeys =
    setOf("latitude", "longitude", "radiusMetres", "boundary", "workTags", "workTagGroups", "nearbyApplications")

private val preferencesResponseKeys =
    setOf("zoneId", "newApplicationPush", "newApplicationEmail", "decisionPush", "decisionEmail")

private fun createCase(
    zone: WatchZone,
    ignoredKeys: Set<String> = emptySet(),
) = ContractCase(path = ZONES_PATH, ignoredKeys = ignoredKeys) { client ->
    ApiWatchZoneRepository(client).create(zone)
}

private fun updateCase(zone: WatchZone) =
    ContractCase(path = ZONE_PATH, ignoredKeys = setOf("zone")) { client ->
        ApiWatchZoneRepository(client).update(zone)
    }

private fun savePreferencesCase(preferences: ZoneNotificationPreferences) =
    ContractCase(path = PREFERENCES_PATH, ignoredKeys = preferencesResponseKeys) { client ->
        ApiZonePreferencesRepository(client).updatePreferences(preferences)
    }

internal val watchZoneContractCases: Map<String, ContractCase> =
    mapOf(
        "zone-list" to
            ContractCase(
                path = ZONES_PATH,
                responseDescriptor = ListWatchZonesResponseDto.serializer().descriptor,
                ignoredKeys = setOf("zones[].paused", "zones[].workTags", "zones[].workTagGroups"),
            ) { client ->
                assertEquals(listedZones, ApiWatchZoneRepository(client).zones())
            },
        "zone-create" to createCase(aSquareZone(alertsOn = true), createResponseKeys),
        "zone-create-shape" to createCase(aFieldZone, createResponseKeys),
        "zone-create-alerts-off" to createCase(aSquareZone(alertsOn = false)),
        "zone-update" to updateCase(aSquareZone(alertsOn = true)),
        "zone-update-shape" to updateCase(aFieldZone),
        "zone-update-alerts-off" to updateCase(aSquareZone(alertsOn = false)),
        "zone-preferences-get" to
            ContractCase(
                path = PREFERENCES_PATH,
                responseDescriptor = ZonePreferencesDto.serializer().descriptor,
            ) { client ->
                assertEquals(
                    ZoneNotificationPreferences(
                        zoneId = WatchZoneId(ZONE_ID),
                        newApplicationPush = false,
                        newApplicationEmail = true,
                        decisionPush = true,
                        decisionEmail = false,
                    ),
                    ApiZonePreferencesRepository(client).fetchPreferences(WatchZoneId(ZONE_ID)),
                )
            },
        "zone-preferences-save" to
            savePreferencesCase(
                ZoneNotificationPreferences(
                    zoneId = WatchZoneId(ZONE_ID),
                    newApplicationPush = true,
                    newApplicationEmail = true,
                    decisionPush = true,
                    decisionEmail = true,
                ),
            ),
        "zone-preferences-save-mixed" to
            savePreferencesCase(
                ZoneNotificationPreferences(
                    zoneId = WatchZoneId(ZONE_ID),
                    newApplicationPush = true,
                    newApplicationEmail = false,
                    decisionPush = false,
                    decisionEmail = true,
                ),
            ),
    )
