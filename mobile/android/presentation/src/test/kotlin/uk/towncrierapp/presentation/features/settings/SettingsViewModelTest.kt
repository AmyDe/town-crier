package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.UserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.devicetoken.FakeDeviceTokenRepository
import uk.towncrierapp.domain.devicetoken.FakePushTokenSource
import uk.towncrierapp.domain.devicetoken.PushRegistration
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.domain.settings.FakeAppearanceStore
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionStore
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.subscriptions.PaymentNotice
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class SettingsViewModelTest {
    @Suppress("LongParameterList") // Test factory: every parameter defaults.
    private fun makeSut(
        authService: FakeAuthenticationService = FakeAuthenticationService(),
        userProfileRepository: FakeUserProfileRepository = FakeUserProfileRepository(),
        deviceTokenRepository: FakeDeviceTokenRepository? = FakeDeviceTokenRepository(),
        tier: SubscriptionTier = SubscriptionTier.FREE,
        onSignedOut: () -> Unit = {},
        sessionEvents: MutableList<String> = mutableListOf(),
        store: FakeSubscriptionStore = FakeSubscriptionStore(),
    ) = SettingsViewModel(
        authenticationService = authService,
        userProfileRepository = userProfileRepository,
        appearanceCoordinator = AppearanceCoordinator(FakeAppearanceStore()),
        plan = aPlanSource(MutableStateFlow(tier), store),
        appVersion = "1.2.3",
        signOutSupport =
            SettingsSignOutSupport(
                pushRegistration =
                    deviceTokenRepository?.let { repository ->
                        PushRegistration(FakePushTokenSource(), repository) { authService }
                    },
                onSigningOut = { sessionEvents += "signingOut" },
                onSignOutFailed = { sessionEvents += "signOutFailed" },
                onSignedOut = {
                    sessionEvents += "signedOut"
                    onSignedOut()
                },
            ),
    )

    // region Account

    @Test
    fun `load populates email name and authMethod from the current session`() {
        val authService =
            FakeAuthenticationService(
                currentSessionResult =
                    anAuthSession(
                        userProfile = UserProfile(userId = "auth0|1", email = "resident@example.test", name = "Res"),
                    ),
            )
        val viewModel = makeSut(authService = authService)

        viewModel.load()

        val state = viewModel.uiState.value
        assertEquals("resident@example.test", state.email)
        assertEquals("Res", state.name)
        assertEquals(AuthMethod.EMAIL_PASSWORD, state.authMethod)
        assertFalse(state.isLoading)
    }

    @Test
    fun `a blank SIWA email renders gracefully rather than as an error`() {
        val authService =
            FakeAuthenticationService(
                currentSessionResult =
                    anAuthSession(
                        userProfile = UserProfile(userId = "apple|1", email = "", name = null),
                    ),
            )
        val viewModel = makeSut(authService = authService)

        viewModel.load()

        assertEquals("", viewModel.uiState.value.email)
        assertEquals(AuthMethod.APPLE, viewModel.uiState.value.authMethod)
    }

    @Test
    fun `the constructor-supplied tier and app version are exposed immediately`() {
        val viewModel = makeSut(tier = SubscriptionTier.PRO)

        assertEquals(SubscriptionTier.PRO, viewModel.uiState.value.subscriptionTier)
        assertEquals("1.2.3", viewModel.uiState.value.appVersion)
    }

    // endregion

    // region Appearance

    @Test
    fun `setAppearance updates the uiState via the shared AppearanceCoordinator`() {
        val coordinator = AppearanceCoordinator(FakeAppearanceStore())
        val viewModel =
            SettingsViewModel(
                authenticationService = FakeAuthenticationService(),
                userProfileRepository = FakeUserProfileRepository(),
                appearanceCoordinator = coordinator,
                plan = aPlanSource(MutableStateFlow(SubscriptionTier.FREE)),
                appVersion = "1.0",
            )

        viewModel.setAppearance(Appearance.OledDark)

        assertEquals(Appearance.OledDark, viewModel.uiState.value.appearance)
        assertEquals(Appearance.OledDark, coordinator.appearance.value)
    }

    // endregion

    // region Account deletion (GDPR Art. 17 ordering)

    @Test
    fun `requestAccountDeletion shows the confirmation, cancelAccountDeletion dismisses it`() {
        val viewModel = makeSut()

        viewModel.requestAccountDeletion()
        assertTrue(viewModel.uiState.value.isShowingDeleteConfirmation)

        viewModel.cancelAccountDeletion()
        assertFalse(viewModel.uiState.value.isShowingDeleteConfirmation)
    }

    @Test
    fun `a server deletion failure keeps the user signed in with a retryable error`() {
        val authService = FakeAuthenticationService()
        val userProfileRepository =
            FakeUserProfileRepository(deleteAccountResult = Result.failure(DomainError.NetworkUnavailable))
        var signedOutCallCount = 0
        val viewModel =
            makeSut(authService = authService, userProfileRepository = userProfileRepository, onSignedOut = {
                signedOutCallCount++
            })

        viewModel.confirmDeleteAccount()

        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.deletionError)
        assertFalse(viewModel.uiState.value.isDeletingAccount)
        assertTrue(authService.deleteAccountCalls.isEmpty())
        assertEquals(0, signedOutCallCount)
    }

    @Test
    fun `a successful deletion attempts a best-effort device-token removal then wipes the local session`() {
        val authService = FakeAuthenticationService()
        val deviceTokenRepository = FakeDeviceTokenRepository()
        var signedOutCallCount = 0
        val viewModel =
            makeSut(authService = authService, deviceTokenRepository = deviceTokenRepository, onSignedOut = {
                signedOutCallCount++
            })

        viewModel.confirmDeleteAccount()

        assertEquals(1, deviceTokenRepository.removeCalls.size)
        assertEquals(1, authService.deleteAccountCalls.size)
        assertEquals(1, signedOutCallCount)
        assertNull(viewModel.uiState.value.deletionError)
    }

    @Test
    fun `deletion succeeds even when the device-token removal fails (best-effort)`() {
        val authService = FakeAuthenticationService()
        val deviceTokenRepository =
            FakeDeviceTokenRepository(removeResult = Result.failure(DomainError.NetworkUnavailable))
        var signedOutCallCount = 0
        val viewModel =
            makeSut(authService = authService, deviceTokenRepository = deviceTokenRepository, onSignedOut = {
                signedOutCallCount++
            })

        viewModel.confirmDeleteAccount()

        assertEquals(1, authService.deleteAccountCalls.size)
        assertEquals(1, signedOutCallCount)
    }

    @Test
    fun `deletion succeeds when there is no push registration`() {
        val authService = FakeAuthenticationService()
        var signedOutCallCount = 0
        val viewModel =
            makeSut(authService = authService, deviceTokenRepository = null, onSignedOut = { signedOutCallCount++ })

        viewModel.confirmDeleteAccount()

        assertEquals(1, authService.deleteAccountCalls.size)
        assertEquals(1, signedOutCallCount)
    }

    @Test
    fun `a failed deletion is retryable — calling confirmDeleteAccount again re-attempts the server DELETE`() {
        val userProfileRepository =
            FakeUserProfileRepository(deleteAccountResult = Result.failure(DomainError.NetworkUnavailable))
        val viewModel = makeSut(userProfileRepository = userProfileRepository)

        viewModel.confirmDeleteAccount()
        assertEquals(1, userProfileRepository.deleteAccountCalls.size)

        userProfileRepository.deleteAccountResult = Result.success(Unit)
        viewModel.confirmDeleteAccount()

        assertEquals(2, userProfileRepository.deleteAccountCalls.size)
        assertNull(viewModel.uiState.value.deletionError)
    }

    // endregion

    // region Sign out

    @Test
    fun `signOut attempts a best-effort device-token removal then wipes the local session`() {
        val authService = FakeAuthenticationService()
        val deviceTokenRepository = FakeDeviceTokenRepository()
        var signedOutCallCount = 0
        val viewModel =
            makeSut(authService = authService, deviceTokenRepository = deviceTokenRepository, onSignedOut = {
                signedOutCallCount++
            })

        viewModel.signOut()

        assertEquals(1, deviceTokenRepository.removeCalls.size)
        assertEquals(1, authService.logoutCalls.size)
        assertEquals(1, signedOutCallCount)
    }

    @Test
    fun `a sign-out that fails registers the device for push again`() {
        val authService =
            FakeAuthenticationService().apply {
                logoutResult =
                    Result.failure(DomainError.NetworkUnavailable)
            }
        val deviceTokenRepository = FakeDeviceTokenRepository()
        val viewModel = makeSut(authService = authService, deviceTokenRepository = deviceTokenRepository)

        viewModel.signOut()

        assertEquals(1, deviceTokenRepository.removeCalls.size)
        assertEquals(listOf("token-1"), deviceTokenRepository.registerCalls)
    }

    // endregion

    @Test
    fun `a failed browser sign-out after deletion still ends signed out, without an error`() {
        val authService =
            FakeAuthenticationService().apply {
                deleteAccountResult = Result.failure(DomainError.LogoutFailed("closed"))
            }
        val events = mutableListOf<String>()
        val viewModel = makeSut(authService = authService, sessionEvents = events)

        viewModel.confirmDeleteAccount()

        assertEquals(listOf("signingOut", "signedOut"), events)
        assertEquals(0, authService.logoutCalls.size)
        assertNull(viewModel.uiState.value.deletionError)
        assertFalse(viewModel.uiState.value.signOutFailed)
    }

    @Test
    fun `a failed sign-out keeps the session and says so`() {
        val authService =
            FakeAuthenticationService().apply { logoutResult = Result.failure(DomainError.LogoutFailed("closed")) }
        val events = mutableListOf<String>()
        val viewModel = makeSut(authService = authService, sessionEvents = events)

        viewModel.signOut()

        assertEquals(listOf("signingOut", "signOutFailed"), events)
        assertTrue(viewModel.uiState.value.signOutFailed)
    }

    @Test
    fun `signing out again after a failure clears the message and signs out`() {
        val authService =
            FakeAuthenticationService().apply { logoutResult = Result.failure(DomainError.LogoutFailed("closed")) }
        val events = mutableListOf<String>()
        val viewModel = makeSut(authService = authService, sessionEvents = events)
        viewModel.signOut()
        authService.logoutResult = Result.success(Unit)

        viewModel.signOut()

        assertFalse(viewModel.uiState.value.signOutFailed)
        assertEquals("signedOut", events.last())
    }

    @Test
    fun `an untyped sign-out failure still allows another attempt and restores expiry reports`() {
        val authService =
            FakeAuthenticationService().apply { logoutResult = Result.failure(IllegalStateException("sdk")) }
        val events = mutableListOf<String>()
        val viewModel = makeSut(authService = authService, sessionEvents = events)

        viewModel.signOut()
        authService.logoutResult = Result.success(Unit)
        viewModel.signOut()

        assertEquals(listOf("signingOut", "signOutFailed", "signingOut", "signedOut"), events)
    }

    @Test
    fun `a cancelled sign-out still allows another attempt and restores expiry reports`() {
        val authService =
            FakeAuthenticationService().apply { logoutResult = Result.failure(CancellationException("cancelled")) }
        val events = mutableListOf<String>()
        val viewModel = makeSut(authService = authService, sessionEvents = events)

        viewModel.signOut()
        authService.logoutResult = Result.success(Unit)
        viewModel.signOut()

        assertEquals(listOf("signingOut", "signOutFailed", "signingOut", "signedOut"), events)
    }

    @Test
    fun `the plan shown follows a tier that resolves later`() {
        val tier = MutableStateFlow(SubscriptionTier.FREE)
        val viewModel =
            SettingsViewModel(
                authenticationService = FakeAuthenticationService(),
                userProfileRepository = FakeUserProfileRepository(),
                appearanceCoordinator = AppearanceCoordinator(FakeAppearanceStore()),
                plan = aPlanSource(tier),
                appVersion = "1.0",
            )

        tier.value = SubscriptionTier.PRO

        assertEquals(SubscriptionTier.PRO, viewModel.uiState.value.subscriptionTier)
    }

    @Test
    fun `an account load that finds no network leaves the screen usable`() {
        val authService =
            FakeAuthenticationService().apply { currentSessionFailure = DomainError.NetworkUnavailable }
        val viewModel = makeSut(authService = authService)

        viewModel.load()

        assertFalse(viewModel.uiState.value.isLoading)
        assertNull(viewModel.uiState.value.email)
    }

    // region Plan

    private fun planState(
        source: SubscriptionSource?,
        tier: SubscriptionTier = SubscriptionTier.PRO,
        autoRenews: Boolean = true,
    ): SettingsUiState {
        val repository =
            FakeUserProfileRepository(
                fetchProfileResult =
                    Result.success(
                        aServerProfile(subscriptionSource = source, subscriptionAutoRenew = autoRenews),
                    ),
            )
        val viewModel = makeSut(userProfileRepository = repository, tier = tier)
        viewModel.load()
        return viewModel.uiState.value
    }

    @Test
    fun `someone who pays on the website is told so`() {
        assertEquals(PaymentNotice.WEBSITE, planState(SubscriptionSource.STRIPE).paymentNotice)
        assertEquals(PaymentNotice.WEBSITE, planState(SubscriptionSource.STRIPE_LIFETIME).paymentNotice)
    }

    @Test
    fun `someone who pays through Apple is told so`() {
        assertEquals(PaymentNotice.APP_STORE, planState(SubscriptionSource.APPLE).paymentNotice)
    }

    @Test
    fun `no payment notice for a free plan, a grant or a one-off Apple purchase`() {
        assertNull(planState(SubscriptionSource.STRIPE, tier = SubscriptionTier.FREE).paymentNotice)
        assertNull(planState(SubscriptionSource.APPLE_LIFETIME).paymentNotice)
        assertNull(planState(SubscriptionSource.OFFER_CODE).paymentNotice)
        assertNull(planState(SubscriptionSource.ADMIN).paymentNotice)
        assertNull(planState(null).paymentNotice)
    }

    @Test
    fun `a lifetime purchase shows the Lifetime badge`() {
        assertTrue(planState(SubscriptionSource.APPLE_LIFETIME).isLifetime)
        assertTrue(planState(SubscriptionSource.STRIPE_LIFETIME).isLifetime)
        assertFalse(planState(SubscriptionSource.APPLE).isLifetime)
    }

    @Test
    fun `a profile that cannot be read keeps the last known plan source`() {
        val repository =
            FakeUserProfileRepository(
                fetchProfileResult =
                    Result.success(aServerProfile(subscriptionSource = SubscriptionSource.STRIPE)),
            )
        val viewModel = makeSut(userProfileRepository = repository, tier = SubscriptionTier.PRO)
        viewModel.load()
        repository.fetchProfileResult = Result.failure(DomainError.NetworkUnavailable)

        viewModel.load()

        assertEquals(PaymentNotice.WEBSITE, viewModel.uiState.value.paymentNotice)
    }

    // endregion

    // region Delete account warning

    @Test
    fun `a website subscriber is warned that it ends without a refund, renewing or not`() {
        listOf(true, false).forEach { autoRenews ->
            assertEquals(
                DeletionWarning.WEBSITE_SUBSCRIPTION,
                planState(SubscriptionSource.STRIPE, autoRenews = autoRenews).deletionWarning,
            )
        }
    }

    @Test
    fun `a website lifetime owner is warned that Pro Lifetime is lost`() {
        assertEquals(
            DeletionWarning.LIFETIME,
            planState(SubscriptionSource.STRIPE_LIFETIME, autoRenews = false).deletionWarning,
        )
    }

    @Test
    fun `a renewing App Store subscriber is told to cancel with Apple`() {
        assertEquals(
            DeletionWarning.APP_STORE_SUBSCRIPTION,
            planState(SubscriptionSource.APPLE).deletionWarning,
        )
    }

    @Test
    fun `nothing extra for a free account, a cancelled store plan, a one-off purchase or a grant`() {
        assertNull(planState(SubscriptionSource.STRIPE, tier = SubscriptionTier.FREE).deletionWarning)
        assertNull(planState(SubscriptionSource.APPLE, autoRenews = false).deletionWarning)
        assertNull(planState(SubscriptionSource.APPLE_LIFETIME).deletionWarning)
        assertNull(planState(SubscriptionSource.OFFER_CODE).deletionWarning)
        assertNull(planState(SubscriptionSource.ADMIN).deletionWarning)
        assertNull(planState(null).deletionWarning)
    }

    @Test
    fun `nothing extra before the profile loads`() {
        val viewModel = makeSut(tier = SubscriptionTier.PRO)

        assertNull(viewModel.uiState.value.deletionWarning)
    }

    // endregion

    @Test
    fun `settings sections are in the iOS order`() {
        assertEquals(
            listOf(
                "ACCOUNT",
                "APPEARANCE",
                "NOTIFICATIONS",
                "WEBHOOKS",
                "SUBSCRIPTION",
                "ATTRIBUTION",
                "LEGAL",
                "SIGN_OUT",
                "ABOUT",
            ),
            SettingsSection.entries.map { it.name },
        )
    }
}
