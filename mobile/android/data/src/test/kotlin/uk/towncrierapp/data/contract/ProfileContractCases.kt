package uk.towncrierapp.data.contract

import uk.towncrierapp.data.profile.ApiUserProfileRepository
import uk.towncrierapp.data.profile.ServerProfileDto
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import kotlin.test.assertEquals

private const val ME_PATH = "/v1/me"
private const val USER_ID = "auth0|contract-user"
private const val ACCOUNT_TOKEN = "00000000-0000-4000-8000-0000000000b1"

private val unreadProfileKeys =
    setOf("subscriptionPeriodEnd")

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

internal val profileContractCases: Map<String, ContractCase> =
    mapOf(
        "me-get" to
            getCase(
                ServerProfile(
                    userId = USER_ID,
                    pushEnabled = true,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.WEDNESDAY,
                    emailDigestEnabled = false,
                    savedDecisionPush = false,
                    savedDecisionEmail = true,
                    subscriptionSource = SubscriptionSource.APPLE,
                    subscriptionAutoRenew = true,
                    appAccountToken = ACCOUNT_TOKEN,
                ),
            ),
        "me-get-free" to
            getCase(
                ServerProfile(
                    userId = USER_ID,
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
                ServerProfile(
                    userId = USER_ID,
                    pushEnabled = true,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.WEDNESDAY,
                    emailDigestEnabled = true,
                    savedDecisionPush = true,
                    savedDecisionEmail = true,
                    subscriptionSource = SubscriptionSource.APPLE,
                    subscriptionAutoRenew = true,
                    appAccountToken = ACCOUNT_TOKEN,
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
                ServerProfile(
                    userId = USER_ID,
                    pushEnabled = false,
                    tier = SubscriptionTier.PRO,
                    digestDay = DigestDay.FRIDAY,
                    emailDigestEnabled = false,
                    savedDecisionPush = false,
                    savedDecisionEmail = false,
                    subscriptionSource = SubscriptionSource.APPLE,
                    subscriptionAutoRenew = true,
                    appAccountToken = ACCOUNT_TOKEN,
                ),
            ),
    )
