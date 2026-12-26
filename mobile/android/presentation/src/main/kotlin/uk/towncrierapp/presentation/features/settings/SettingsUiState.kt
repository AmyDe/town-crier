package uk.towncrierapp.presentation.features.settings

import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.SubscriptionSource
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.designsystem.Appearance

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
) {
    private val paidSource: SubscriptionSource?
        get() = subscriptionSource.takeIf { subscriptionTier != SubscriptionTier.FREE }

    public val isLifetime: Boolean get() = paidSource?.isLifetime == true

    public val paymentNotice: PaymentNotice?
        get() =
            when (paidSource) {
                SubscriptionSource.STRIPE, SubscriptionSource.STRIPE_LIFETIME -> PaymentNotice.WEBSITE

                // A one-off Apple purchase has nothing to change or cancel.
                SubscriptionSource.APPLE -> PaymentNotice.APP_STORE

                SubscriptionSource.APPLE_LIFETIME,
                SubscriptionSource.OFFER_CODE,
                SubscriptionSource.ADMIN,
                null,
                -> null
            }

    /** What deleting the account does to the plan the user pays for, or `null` for nothing to warn about. */
    public val deletionWarning: DeletionWarning?
        get() =
            when (paidSource) {
                SubscriptionSource.STRIPE -> {
                    DeletionWarning.WEBSITE_SUBSCRIPTION
                }

                SubscriptionSource.STRIPE_LIFETIME -> {
                    DeletionWarning.WEBSITE_LIFETIME
                }

                SubscriptionSource.APPLE -> {
                    DeletionWarning.APP_STORE_SUBSCRIPTION.takeIf { subscriptionAutoRenew }
                }

                SubscriptionSource.APPLE_LIFETIME,
                SubscriptionSource.OFFER_CODE,
                SubscriptionSource.ADMIN,
                null,
                -> {
                    null
                }
            }
}

/** Says where a plan bought elsewhere is paid for. It never links anywhere. */
public enum class PaymentNotice {
    WEBSITE,
    APP_STORE,
}

/** An extra paragraph for the delete-account confirmation. */
public enum class DeletionWarning {
    WEBSITE_SUBSCRIPTION,
    WEBSITE_LIFETIME,
    APP_STORE_SUBSCRIPTION,
}
