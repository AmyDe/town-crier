package uk.towncrierapp.presentation.auth

import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionServer
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionStore
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache

internal fun aResolver(
    authService: AuthenticationService,
    profiles: UserProfileRepository,
    tierCache: SubscriptionTierCache,
    purchases: PurchaseSync = PurchaseSync(FakeSubscriptionStore(), FakeSubscriptionServer()),
) = SubscriptionTierResolver(authService, profiles, tierCache, purchases)
