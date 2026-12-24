package uk.towncrierapp.data.contract

import kotlinx.serialization.builtins.ListSerializer
import uk.towncrierapp.data.applications.ApiPlanningApplicationRepository
import uk.towncrierapp.data.applications.ApiSavedApplicationRepository
import uk.towncrierapp.data.applications.PlanningApplicationRowDto
import uk.towncrierapp.data.applications.SavedApplicationDto
import uk.towncrierapp.domain.applications.ApplicationPage
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LatestUnreadEvent
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.SavedApplication
import uk.towncrierapp.domain.applications.StatusEvent
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneId
import java.time.LocalDate
import java.time.OffsetDateTime
import kotlin.test.assertEquals

private const val ZONE_ID = "00000000-0000-4000-8000-0000000000a1"
private const val SAVED_PATH = "/v1/me/saved-applications"

private val exampleton = LocalAuthority(code = "9001", name = "Exampleton")

private val permittedApplication =
    PlanningApplication(
        id = PlanningApplicationId("9001", "24/00123/FUL"),
        reference = "24/00123/FUL",
        authority = exampleton,
        status = ApplicationStatus.Permitted,
        receivedDate = LocalDate.parse("2026-01-15"),
        description = "Loft conversion with rear dormer and solar panels",
        address = "1 Example Street, Exampleton",
        location = Coordinate(52.206, 0.122),
        portalUrl = "https://planit.example.org/planapplic/24-00123-FUL",
        statusHistory =
            listOf(
                StatusEvent(ApplicationStatus.Undecided, LocalDate.parse("2026-01-15")),
                StatusEvent(ApplicationStatus.Permitted, LocalDate.parse("2026-03-12")),
            ),
    )

private val sparseApplication =
    PlanningApplication(
        id = PlanningApplicationId("9001", "24/00456/LBC"),
        reference = "24/00456/LBC",
        authority = exampleton,
        status = ApplicationStatus.Unknown(""),
        receivedDate = LocalDate.parse("2026-02-01"),
        description = "Replacement windows",
        address = "2 Example Street, Exampleton",
    )

private val savedAt = OffsetDateTime.parse("2026-04-01T10:15:30Z")

internal val applicationContractCases: Map<String, ContractCase> =
    mapOf(
        "zone-application-list" to
            ContractCase(
                path = "/v1/me/watch-zones/$ZONE_ID/applications",
                responseDescriptor = ListSerializer(PlanningApplicationRowDto.serializer()).descriptor,
                ignoredKeys = setOf("[].consultedDate"),
            ) { client ->
                val unread =
                    LatestUnreadEvent(
                        type = "DecisionUpdate",
                        decision = "Permitted",
                        createdAt = OffsetDateTime.parse("2026-03-13T09:30:00Z"),
                    )
                assertEquals(
                    ApplicationPage(
                        listOf(permittedApplication.copy(latestUnreadEvent = unread), sparseApplication),
                    ),
                    ApiPlanningApplicationRepository(client)
                        .applications(WatchZoneId(ZONE_ID), ApplicationSortOrder.entries.first()),
                )
            },
        "saved-application-list" to
            ContractCase(
                path = SAVED_PATH,
                responseDescriptor = ListSerializer(SavedApplicationDto.serializer()).descriptor,
                ignoredKeys = setOf("[].application.consultedDate"),
            ) { client ->
                assertEquals(
                    listOf(
                        SavedApplication(permittedApplication.id, savedAt, permittedApplication),
                        SavedApplication(sparseApplication.id, savedAt, sparseApplication),
                    ),
                    ApiSavedApplicationRepository(client).savedApplications(),
                )
            },
        "saved-application-save" to
            ContractCase(path = "$SAVED_PATH/9001%2F24%2F00123%2FFUL") { client ->
                ApiSavedApplicationRepository(client).save(permittedApplication.id)
            },
    )
