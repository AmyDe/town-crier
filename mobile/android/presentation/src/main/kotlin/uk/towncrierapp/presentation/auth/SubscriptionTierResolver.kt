package uk.towncrierapp.presentation.auth

import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache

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
    private val purchases: PurchaseSync,
) {
    internal suspend fun resolve(
        cachedTier: SubscriptionTier,
        refreshWhenFree: Boolean,
    ): TierResolution = TODO()
}
