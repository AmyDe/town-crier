package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.domain.settings.FakeAppearanceStore
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionServer
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionStore
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.PurchaseVerdict
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.aPurchase
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

internal fun aPlanSource(
    tier: MutableStateFlow<SubscriptionTier>,
    store: FakeSubscriptionStore = FakeSubscriptionStore(),
    sync: PurchaseSync = PurchaseSync(store, FakeSubscriptionServer()),
) = SettingsPlanSource(tier, sync)

@ExtendWith(MainDispatcherExtension::class)
class SettingsPlanTest {
    private val store = FakeSubscriptionStore()
    private val server = FakeSubscriptionServer()
    private val sync = PurchaseSync(store, server)

    private fun loaded(
        source: SubscriptionSource? = null,
        tier: SubscriptionTier = SubscriptionTier.PRO,
        inTrial: Boolean = false,
        autoRenews: Boolean = true,
    ): SettingsUiState {
        val profile =
            aServerProfile(
                tier = tier,
                subscriptionSource = source,
                subscriptionAutoRenew = autoRenews,
                subscriptionInTrial = inTrial,
            )
        val viewModel =
            SettingsViewModel(
                FakeAuthenticationService(),
                FakeUserProfileRepository(fetchProfileResult = Result.success(profile)),
                AppearanceCoordinator(FakeAppearanceStore()),
                aPlanSource(MutableStateFlow(tier), store, sync),
                "1.0",
            )
        // As at sign-in, which always runs before Settings can open.
        runTest {
            sync.run(accountToken = "account-token")
            viewModel.load()
        }
        return viewModel.uiState.value
    }

    @Test
    fun `another account's Play purchase is not counted`() {
        store.purchases = listOf(aPurchase(PlayProductIds.LIFETIME))
        server.verdicts["play-token"] = PurchaseVerdict.CLAIMED

        val state = loaded(SubscriptionSource.APPLE)

        assertFalse(state.holdsPlayLifetime)
        assertTrue(state.canViewPlans)
    }

    @Test
    fun `an unanswered purchase of another account is not counted`() {
        store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL, accountId = "other"))
        server.verifyFailure = DomainError.NetworkUnavailable

        val state = loaded(SubscriptionSource.APPLE)

        assertNull(state.playSubscriptionProductId)
        assertFalse(state.canManageSubscription)
    }

    @Test
    fun `a free account can view plans and has nothing to manage`() {
        val state = loaded(tier = SubscriptionTier.FREE)

        assertTrue(state.canViewPlans)
        assertFalse(state.canManageSubscription)
    }

    @Test
    fun `a Play subscription can be managed by its product`() {
        store.purchases = listOf(aPurchase(PlayProductIds.PERSONAL))

        val state = loaded(SubscriptionSource.GOOGLE, SubscriptionTier.PERSONAL)

        assertTrue(state.canManageSubscription)
        assertEquals(PlayProductIds.PERSONAL, state.playSubscriptionProductId)
        assertNull(state.paymentNotice)
    }

    @Test
    fun `a Google plan held on another account can still open the general list`() {
        val state = loaded(SubscriptionSource.GOOGLE)

        assertTrue(state.canManageSubscription)
        assertNull(state.playSubscriptionProductId)
    }

    @Test
    fun `website and App Store subscribers have nothing to manage here`() {
        assertFalse(loaded(SubscriptionSource.STRIPE).canManageSubscription)
        assertFalse(loaded(SubscriptionSource.APPLE).canManageSubscription)
    }

    @Test
    fun `an unreadable store hides only the manage row`() {
        store.purchasesFailure = DomainError.PurchaseFailed

        val state = loaded()

        assertFalse(state.canManageSubscription)
        assertTrue(state.canViewPlans)
    }

    @Test
    fun `a lifetime owner gets the badge and no plans to view`() {
        for (source in listOf(SubscriptionSource.GOOGLE_LIFETIME, SubscriptionSource.APPLE_LIFETIME)) {
            val state = loaded(source)

            assertTrue(state.isLifetime, source.name)
            assertFalse(state.canViewPlans, source.name)
        }
        store.purchases = listOf(aPurchase(PlayProductIds.LIFETIME))

        assertTrue(loaded().isLifetime)
    }

    @Test
    fun `a trial shows its badge only on a paid tier`() {
        assertTrue(loaded(inTrial = true).showsTrialBadge)
        assertFalse(loaded(tier = SubscriptionTier.FREE, inTrial = true).showsTrialBadge)
        assertFalse(loaded().showsTrialBadge)
    }

    @Test
    fun `deleting a renewing Google Play plan says it is cancelled`() {
        assertEquals(
            DeletionWarning.GOOGLE_PLAY_SUBSCRIPTION,
            loaded(SubscriptionSource.GOOGLE).deletionWarning,
        )
        assertNull(loaded(SubscriptionSource.GOOGLE, autoRenews = false).deletionWarning)
        assertEquals(DeletionWarning.LIFETIME, loaded(SubscriptionSource.GOOGLE_LIFETIME).deletionWarning)
    }
}
