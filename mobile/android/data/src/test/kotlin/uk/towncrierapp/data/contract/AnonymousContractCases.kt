package uk.towncrierapp.data.contract

import kotlinx.serialization.builtins.ListSerializer
import uk.towncrierapp.data.anonymous.ApiAnonymousApplicationsRepository
import uk.towncrierapp.data.applications.ApplicationDetailDto
import uk.towncrierapp.data.applications.MapClusterDto
import uk.towncrierapp.domain.anonymous.PublicCluster
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.StatusEvent
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate
import java.time.LocalDate
import kotlin.test.assertEquals

private val centre = Coordinate(52.2053, 0.1218)

private val croydon = LocalAuthority(code = "301", name = "Croydon", slug = "croydon")

private val loftConversion =
    PlanningApplication(
        id = PlanningApplicationId("301", "24/00123/FUL"),
        reference = "24/00123/FUL",
        authority = croydon,
        status = ApplicationStatus.Permitted,
        receivedDate = LocalDate.parse("2026-01-15"),
        description = "Loft conversion with rear dormer and solar panels",
        address = "1 Example Street, Exampleton",
        location = Coordinate(52.206, 0.122),
        portalUrl = "https://planning.example.org/24-00123-FUL",
        statusHistory =
            listOf(
                StatusEvent(ApplicationStatus.Undecided, LocalDate.parse("2026-01-15")),
                StatusEvent(ApplicationStatus.Permitted, LocalDate.parse("2026-03-12")),
            ),
    )

private val replacementWindows =
    PlanningApplication(
        id = PlanningApplicationId("9001", "24/00456/LBC"),
        reference = "24/00456/LBC",
        authority = LocalAuthority(code = "9001", name = "Exampleton", slug = "exampleton"),
        status = ApplicationStatus.Unknown(""),
        receivedDate = LocalDate.parse("2026-02-01"),
        description = "Replacement windows",
        address = "2 Example Street, Exampleton",
    )

private val publicClusters =
    run {
        val pin = PlanningApplicationId("301", "24/00123/FUL")
        val neighbour = PlanningApplicationId("301", "24/00789/HSE")
        val elsewhere = PlanningApplicationId("9001", "24/00456/LBC")
        listOf(
            PublicCluster(
                MapCluster(Coordinate(52.206, 0.122), 1, mapOf(ApplicationStatus.Permitted to 1), member = pin),
                mapOf(pin to "croydon"),
            ),
            PublicCluster(
                MapCluster(
                    Coordinate(52.207, 0.124),
                    5,
                    mapOf(ApplicationStatus.Undecided to 3, ApplicationStatus.Rejected to 2),
                    member = null,
                ),
                emptyMap(),
            ),
            PublicCluster(
                MapCluster(
                    Coordinate(52.208, 0.125),
                    2,
                    mapOf(ApplicationStatus.Undecided to 2),
                    member = null,
                    members = listOf(neighbour, pin),
                ),
                mapOf(neighbour to "croydon", pin to "croydon"),
            ),
            PublicCluster(
                MapCluster(Coordinate(52.204, 0.119), 1, mapOf(ApplicationStatus.Conditions to 1), member = elsewhere),
                emptyMap(),
            ),
        )
    }

internal val anonymousContractCases: Map<String, ContractCase> =
    mapOf(
        "public-near-point" to
            anonymousContractCase(
                path = "/v1/applications/near-point",
                responseDescriptor = ListSerializer(ApplicationDetailDto.serializer()).descriptor,
                ignoredKeys = setOf("[].consultedDate"),
            ) { client ->
                assertEquals(
                    listOf(loftConversion, replacementWindows),
                    ApiAnonymousApplicationsRepository(client).nearby(centre, 1500.0),
                )
            },
        "public-clusters" to
            anonymousContractCase(
                path = "/v1/applications/clusters",
                responseDescriptor = ListSerializer(MapClusterDto.serializer()).descriptor,
            ) { client ->
                assertEquals(
                    publicClusters,
                    ApiAnonymousApplicationsRepository(client)
                        .clusters(centre, 1500.0, MapViewport(0.1, 52.19, 0.14, 52.22), 14),
                )
            },
        "public-application-by-slug" to
            anonymousContractCase(
                path = "/v1/applications/by-slug/croydon/24/00123/FUL",
                responseDescriptor = ApplicationDetailDto.serializer().descriptor,
                ignoredKeys = setOf("consultedDate"),
            ) { client ->
                assertEquals(
                    loftConversion,
                    ApiAnonymousApplicationsRepository(client).bySlug("croydon", "24/00123/FUL"),
                )
            },
    )
