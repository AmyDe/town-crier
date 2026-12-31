package uk.towncrierapp.presentation.features.paywall

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.noticeCard
import java.math.BigDecimal
import java.text.NumberFormat
import java.util.Currency
import java.util.Locale

private const val MICROS_PER_UNIT_DIGITS = 6
private const val MONTHS_PER_YEAR = 12

private val PERSONAL_FEATURES =
    listOf(
        R.string.paywall_feature_zones_personal,
        R.string.paywall_feature_radius_personal,
        R.string.paywall_feature_alerts,
    )

private val PRO_FEATURES =
    listOf(
        R.string.paywall_feature_zones_pro,
        R.string.paywall_feature_radius_pro,
        R.string.paywall_feature_alerts,
        R.string.paywall_feature_trade_filters,
        R.string.paywall_feature_webhooks,
    )

@Composable
internal fun PersonalPlanCard(
    card: PlanCard,
    isBusy: Boolean,
    onBuy: (SubscriptionProduct) -> Unit,
    modifier: Modifier = Modifier,
) {
    PlanSurface(R.string.paywall_plan_personal, modifier) {
        PlanPrice(card.product)
        PlanDetails(card, PERSONAL_FEATURES, isBusy, onBuy)
    }
}

@Composable
internal fun ProPlanCard(
    state: PaywallUiState,
    card: PlanCard,
    actions: PaywallActions,
    modifier: Modifier = Modifier,
) {
    PlanSurface(R.string.paywall_plan_pro, modifier) {
        if (state.proOptions.size > 1) {
            PeriodPicker(state.proOptions.map { it.product.period }, card.product.period, actions.onSelectPeriod)
        }
        PlanPrice(card.product)
        if (card.product.period == SubscriptionPeriod.ANNUAL) AnnualSaving(card.product, state.savingPercent)
        PlanDetails(card, PRO_FEATURES, state.isBusy, actions.onBuy)
    }
}

@Composable
private fun PlanSurface(
    @StringRes title: Int,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    Column(
        modifier = modifier.fillMaxWidth().noticeCard().padding(TownCrierSpacing.md),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Text(
            text = stringResource(title),
            style = MaterialTheme.typography.titleLarge,
            modifier = Modifier.semantics { heading() },
        )
        content()
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PeriodPicker(
    periods: List<SubscriptionPeriod>,
    selected: SubscriptionPeriod,
    onSelect: (SubscriptionPeriod) -> Unit,
) {
    val label = stringResource(R.string.paywall_period_picker)
    // Chips wrap at large text sizes, where a segmented row would cut its labels off.
    FlowRow(
        modifier = Modifier.selectableGroup().semantics { contentDescription = label },
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        periods.forEach { period ->
            FilterChip(
                selected = period == selected,
                onClick = { onSelect(period) },
                label = { Text(stringResource(period.labelRes)) },
            )
        }
    }
}

@Composable
private fun PlanPrice(product: SubscriptionProduct) {
    val format =
        when (product.period) {
            SubscriptionPeriod.MONTHLY -> R.string.paywall_price_monthly
            SubscriptionPeriod.ANNUAL -> R.string.paywall_price_annual
            SubscriptionPeriod.LIFETIME -> R.string.paywall_price_lifetime
        }
    Text(text = stringResource(format, product.displayPrice), style = MaterialTheme.typography.headlineSmall)
}

@Composable
private fun AnnualSaving(
    product: SubscriptionProduct,
    savingPercent: Int?,
) {
    Text(
        text =
            stringResource(
                R.string.paywall_annual_equivalent,
                monthlyEquivalent(product, LocalConfiguration.current.locales[0]),
            ),
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    if (savingPercent != null) Badge(stringResource(R.string.paywall_annual_saving, savingPercent))
}

@Composable
private fun PlanDetails(
    card: PlanCard,
    features: List<Int>,
    isBusy: Boolean,
    onBuy: (SubscriptionProduct) -> Unit,
) {
    val product = card.product
    product.trialDays?.let { Badge(stringResource(R.string.paywall_trial_badge, it)) }
    features.forEach { feature ->
        Row(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            Icon(Icons.Filled.Check, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
            Text(text = stringResource(feature), style = MaterialTheme.typography.bodyLarge)
        }
    }
    if (card.isCurrent) {
        Text(text = stringResource(R.string.paywall_current_plan), style = MaterialTheme.typography.titleMedium)
    } else if (card.canBuy) {
        PrimaryButton(
            text = stringResource(product.buttonRes),
            onClick = { onBuy(product) },
            enabled = !isBusy,
            modifier = Modifier.fillMaxWidth(),
        )
        Text(
            text = disclosure(product),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun Badge(text: String) {
    Text(text = text, style = MaterialTheme.typography.labelLarge, color = TownCrierTheme.colors.statusPending)
}

@Composable
private fun disclosure(product: SubscriptionProduct): String {
    val price = product.displayPrice
    val trial = product.trialDays
    return when (product.period) {
        SubscriptionPeriod.MONTHLY -> {
            if (trial == null) {
                stringResource(R.string.paywall_disclosure_monthly, price)
            } else {
                stringResource(R.string.paywall_disclosure_monthly_trial, trial, price)
            }
        }

        SubscriptionPeriod.ANNUAL -> {
            if (trial == null) {
                stringResource(R.string.paywall_disclosure_annual, price)
            } else {
                stringResource(R.string.paywall_disclosure_annual_trial, trial, price)
            }
        }

        SubscriptionPeriod.LIFETIME -> {
            stringResource(R.string.paywall_disclosure_lifetime, price)
        }
    }
}

private val SubscriptionPeriod.labelRes: Int
    @StringRes
    get() =
        when (this) {
            SubscriptionPeriod.MONTHLY -> R.string.paywall_period_monthly
            SubscriptionPeriod.ANNUAL -> R.string.paywall_period_annual
            SubscriptionPeriod.LIFETIME -> R.string.paywall_period_lifetime
        }

private val SubscriptionProduct.buttonRes: Int
    @StringRes
    get() =
        when {
            period == SubscriptionPeriod.LIFETIME -> R.string.paywall_button_lifetime
            trialDays != null -> R.string.paywall_button_trial
            period == SubscriptionPeriod.ANNUAL -> R.string.paywall_button_annual
            else -> R.string.paywall_button_monthly
        }

/** A twelfth of an annual price, written as [locale] writes the product's currency. */
internal fun monthlyEquivalent(
    product: SubscriptionProduct,
    locale: Locale,
): String {
    val format = NumberFormat.getCurrencyInstance(locale)
    format.currency = Currency.getInstance(product.currencyCode)
    val yearly = BigDecimal.valueOf(product.priceMicros, MICROS_PER_UNIT_DIGITS)
    return format.format(yearly.divide(BigDecimal(MONTHS_PER_YEAR), format.roundingMode))
}
