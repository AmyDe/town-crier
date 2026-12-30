package uk.towncrierapp.presentation.features.settings

import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.subscriptions.PaymentNotice
import uk.towncrierapp.presentation.subscriptions.paymentNotice

/** State for [SettingsScreen]/[SettingsViewModel]. */
public data class SettingsUiState(
    val isLoading: Boolean = true,
    val email: String? = null,
    val name: String? = null,
    val authMethod: AuthMethod? = null,
    val subscriptionTier: SubscriptionTier = SubscriptionTier.FREE,
    val appearance: Appearance = Appearance.System,
    val isShowingDeleteConfirmation: Boolean = false,
    val isDeletingAccount: Boolean = false,
    val deletionError: DomainError? = null,
    val signOutFailed: Boolean = false,
    val appVersion: String = "",
    val subscriptionSource: SubscriptionSource? = null,
    val subscriptionAutoRenew: Boolean = false,
    val isInTrial: Boolean = false,
    /** The product of the subscription Google Play holds on this device. */
    val playSubscriptionProductId: String? = null,
    val holdsPlayLifetime: Boolean = false,
) {
    private val paidSource: SubscriptionSource?
        get() = subscriptionSource.takeIf { subscriptionTier != SubscriptionTier.FREE }

    public val isLifetime: Boolean
        get() = subscriptionTier != SubscriptionTier.FREE && (holdsPlayLifetime || paidSource?.isLifetime == true)

    public val paymentNotice: PaymentNotice? get() =
        paymentNotice(
            paidSource,
            playHoldsSubscription =
                playSubscriptionProductId != null,
        )

    public val showsTrialBadge: Boolean get() = isInTrial && subscriptionTier != SubscriptionTier.FREE

    public val canViewPlans: Boolean get() = !isLifetime

    /** A Google plan on another Google account has no product here, so only the general list opens. */
    public val canManageSubscription: Boolean
        get() = playSubscriptionProductId != null || paidSource == SubscriptionSource.GOOGLE

    /** What deleting the account does to the plan the user pays for, or `null` for nothing to warn about. */
    public val deletionWarning: DeletionWarning?
        get() =
            when (paidSource) {
                SubscriptionSource.STRIPE -> {
                    DeletionWarning.WEBSITE_SUBSCRIPTION
                }

                SubscriptionSource.STRIPE_LIFETIME -> {
                    DeletionWarning.LIFETIME
                }

                SubscriptionSource.APPLE -> {
                    DeletionWarning.APP_STORE_SUBSCRIPTION.takeIf { subscriptionAutoRenew }
                }

                SubscriptionSource.GOOGLE -> {
                    DeletionWarning.GOOGLE_PLAY_SUBSCRIPTION.takeIf { subscriptionAutoRenew }
                }

                SubscriptionSource.GOOGLE_LIFETIME -> {
                    DeletionWarning.LIFETIME
                }

                SubscriptionSource.APPLE_LIFETIME,
                SubscriptionSource.ELSEWHERE,
                SubscriptionSource.OFFER_CODE,
                SubscriptionSource.ADMIN,
                null,
                -> {
                    null
                }
            }
}

/** An extra paragraph for the delete-account confirmation. */
public enum class DeletionWarning {
    WEBSITE_SUBSCRIPTION,
    LIFETIME,
    APP_STORE_SUBSCRIPTION,
    GOOGLE_PLAY_SUBSCRIPTION,
}
