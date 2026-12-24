package uk.towncrierapp.data.contract

import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.data.watchzones.ListWatchZonesResponseDto
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WorkFilterUpdate
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.test.assertEquals
import kotlin.test.assertIs

private const val ZONES_PATH = "/v1/me/watch-zones"
private const val ZONE_ID = "00000000-0000-4000-8000-0000000000a1"
private const val ZONE_PATH = "$ZONES_PATH/$ZONE_ID"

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

private val tags = listOf("loft_dormer", "solar_pv")
private val groups = listOf("renewables")

private val listedZones =
    listOf(
        WatchZone(
            id = WatchZoneId(ZONE_ID),
            name = "Example Square",
            centre = Coordinate(52.2053, 0.1218),
            radiusMetres = 1500.0,
            pushEnabled = true,
            emailInstantEnabled = false,
            workTags = listOf("loft_dormer"),
            workTagGroups = listOf("renewables"),
        ),
        WatchZone(
            id = WatchZoneId("00000000-0000-4000-8000-0000000000a2"),
            name = "Example Field",
            centre = Coordinate(52.206499999926585, 0.12199999999985288),
            radiusMetres = 389.3261433173386,
            pushEnabled = false,
            emailInstantEnabled = true,
            boundary = fieldBoundary,
            workTags = listOf("solar_pv"),
            workTagGroups = listOf("builders"),
        ),
    )

private val createResponseKeys =
    setOf("latitude", "longitude", "radiusMetres", "boundary", "workTags", "workTagGroups", "nearbyApplications")

private fun createCase(
    zone: WatchZone,
    ignoredKeys: Set<String> = emptySet(),
) = ContractCase(path = ZONES_PATH, ignoredKeys = ignoredKeys) { client ->
    ApiWatchZoneRepository(client).create(zone)
}

private fun updateCase(
    zone: WatchZone,
    workFilter: WorkFilterUpdate = WorkFilterUpdate.Unchanged,
) = ContractCase(path = ZONE_PATH, ignoredKeys = setOf("zone")) { client ->
    ApiWatchZoneRepository(client).update(zone, workFilter)
}

internal val watchZoneContractCases: Map<String, ContractCase> =
    mapOf(
        "zone-list" to
            ContractCase(
                path = ZONES_PATH,
                responseDescriptor = ListWatchZonesResponseDto.serializer().descriptor,
                ignoredKeys = setOf("zones[].paused"),
            ) { client ->
                assertEquals(listedZones, ApiWatchZoneRepository(client).zones())
            },
        "zone-create" to createCase(aSquareZone(alertsOn = true), createResponseKeys),
        "zone-create-shape" to createCase(aFieldZone, createResponseKeys),
        "zone-create-alerts-off" to createCase(aSquareZone(alertsOn = false)),
        "zone-create-work-tags" to
            createCase(aFieldZone.copy(workTags = tags, workTagGroups = groups), createResponseKeys),
        "zone-update" to updateCase(aSquareZone(alertsOn = true)),
        "zone-update-shape" to updateCase(aFieldZone),
        "zone-update-alerts-off" to updateCase(aSquareZone(alertsOn = false)),
        "zone-update-work-tags" to updateCase(aFieldZone, WorkFilterUpdate.Set(tags, groups)),
    )
