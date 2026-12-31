package uk.towncrierapp.presentation.auth

import kotlinx.coroutines.CancellationException
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache
import uk.towncrierapp.domain.subscriptions.resolveTier

/** [claimedByAnother] means the user must be told a purchase belongs to a different account. */
internal data class TierResolution(
    val tier: SubscriptionTier,
    val claimedByAnother: Boolean,
)

/** Resolves one account's tier from its store purchases, the server, the token claim and the cache. */
public class SubscriptionTierResolver(
    private val authService: AuthenticationService,
    private val profiles: UserProfileRepository,
    internal val tierCache: SubscriptionTierCache,
    internal val purchases: PurchaseSync,
) {
    internal suspend fun resolve(
        cachedTier: SubscriptionTier,
        refreshWhenFree: Boolean,
    ): TierResolution {
        val jwtTier = tierOrNull { authService.currentSession() } ?: SubscriptionTier.FREE
        val accountToken = profileOrNull()?.appAccountToken
        // The store goes first: telling the server about a purchase changes what it answers next.
        val store = purchases.run(accountToken)

        var resolved = maxOf(resolveTier(serverTier(), cachedTier, jwtTier), store.tier)
        if (resolved == SubscriptionTier.FREE && refreshWhenFree) {
            // The token claim may be stale, for example just after an upgrade. Refresh once only.
            val refreshedTier = tierOrNull { authService.refreshSession() } ?: jwtTier
            resolved = maxOf(resolveTier(serverTier(), cachedTier, refreshedTier), store.tier)
        }
        return TierResolution(resolved, store.claimedByAnother)
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // The credentials SDK and transport can fail in ways that are not DomainError; none may crash the app.
    private suspend fun tierOrNull(session: suspend () -> AuthSession?): SubscriptionTier? =
        try {
            session()?.subscriptionTier
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            null
        }

    @Suppress("SwallowedException")
    // Without the profile only the account id is unknown, and the server still checks each purchase.
    private suspend fun profileOrNull(): ServerProfile? =
        try {
            profiles.fetchProfile()
        } catch (e: DomainError) {
            null
        }

    /** `null` on failure, which [resolveTier] reads as "unknown", not Free. */
    @Suppress("SwallowedException")
    private suspend fun serverTier(): SubscriptionTier? =
        try {
            profiles.ensureProfile().tier
        } catch (e: DomainError) {
            null
        }
}
