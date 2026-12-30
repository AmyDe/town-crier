package uk.towncrierapp.presentation.subscriptions

import androidx.annotation.StringRes
import uk.towncrierapp.presentation.R

internal val PaymentNotice.textRes: Int
    @StringRes
    get() =
        when (this) {
            PaymentNotice.WEBSITE -> R.string.settings_payment_notice_website
            PaymentNotice.APP_STORE -> R.string.settings_payment_notice_app_store
            PaymentNotice.ELSEWHERE -> R.string.payment_notice_elsewhere
        }
