package uk.towncrierapp.data.contract

import uk.towncrierapp.data.profile.ApiUserProfileRepository
import uk.towncrierapp.data.profile.ServerProfileDto
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import kotlin.test.assertEquals

private const val ME_PATH = "/v1/me"

private val unreadProfileKeys =
    setOf("subscriptionSource", "subscriptionAutoRenew", "subscriptionPeriodEnd", "appAccountToken")

private fun getCase(expected: ServerProfile) =
    ContractCase(
        path = ME_PATH,
        responseDescriptor = ServerProfileDto.serializer().descriptor,
        ignoredKeys = unreadProfileKeys,
    ) { client ->
        assertEquals(expected, ApiUserProfileRepository(client).fetchProfile())
    }

private fun updateCase(
    preferences: UserPreferences,
    expected: ServerProfile,
) = ContractCase(
    path = ME_PATH,
    responseDescriptor = ServerProfileDto.serializer().descriptor,
    ignoredKeys = unreadProfileKeys,
) { client ->
    assertEquals(expected, ApiUserProfileRepository(client).updatePreferences(preferences))
}

private fun aContractProfile(
    pushEnabled: Boolean,
    tier: SubscriptionTier,
    digestDay: DigestDay,
    emailDigestEnabled: Boolean,
    savedDecisionPush: Boolean,
    savedDecisionEmail: Boolean,
) = ServerProfile(
    userId = "auth0|contract-user",
    pushEnabled = pushEnabled,
    tier = tier,
    digestDay = digestDay,
    emailDigestEnabled = emailDigestEnabled,
    savedDecisionPush = savedDecisionPush,
    savedDecisionEmail = savedDecisionEmail,
)

internal val profileContractCases: Map<String, ContractCase> =
    mapOf(
        "me-get" to
            getCase(
                aContractProfile(
                    pushEnabled = true,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.WEDNESDAY,
                    emailDigestEnabled = false,
                    savedDecisionPush = false,
                    savedDecisionEmail = true,
                ),
            ),
        "me-get-free" to
            getCase(
                aContractProfile(
                    pushEnabled = false,
                    tier = SubscriptionTier.FREE,
                    digestDay = DigestDay.FRIDAY,
                    emailDigestEnabled = true,
                    savedDecisionPush = true,
                    savedDecisionEmail = false,
                ),
            ),
        "me-update" to
            updateCase(
                UserPreferences(
                    pushEnabled = true,
                    digestDay = DigestDay.WEDNESDAY,
                    emailDigestEnabled = true,
                    savedDecisionPush = true,
                    savedDecisionEmail = true,
                ),
                aContractProfile(
                    pushEnabled = true,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.WEDNESDAY,
                    emailDigestEnabled = true,
                    savedDecisionPush = true,
                    savedDecisionEmail = true,
                ),
            ),
        "me-update-off" to
            updateCase(
                UserPreferences(
                    pushEnabled = false,
                    digestDay = DigestDay.FRIDAY,
                    emailDigestEnabled = false,
                    savedDecisionPush = false,
                    savedDecisionEmail = false,
                ),
                aContractProfile(
                    pushEnabled = false,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.FRIDAY,
                    emailDigestEnabled = false,
                    savedDecisionPush = false,
                    savedDecisionEmail = false,
                ),
            ),
    )
