package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.GatedToggle
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.designsystem.components.UnlockLargerZonesChip

@Composable
internal fun NameSection(
    name: String,
    onNameChange: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        Text(text = stringResource(R.string.watch_zone_editor_name_label), style = MaterialTheme.typography.labelMedium)
        OutlinedTextField(
            value = name,
            onValueChange = onNameChange,
            placeholder = { Text(stringResource(R.string.watch_zone_editor_name_placeholder)) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Text(
            text = stringResource(R.string.watch_zone_editor_name_footer),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun PostcodeSection(
    postcode: String,
    isLoading: Boolean,
    onPostcodeChange: (String) -> Unit,
    onLookUpClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        Text(
            text = stringResource(R.string.watch_zone_editor_postcode_label),
            style = MaterialTheme.typography.labelMedium,
        )
        Row(
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            OutlinedTextField(
                value = postcode,
                onValueChange = onPostcodeChange,
                placeholder = { Text(stringResource(R.string.watch_zone_editor_postcode_placeholder)) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Characters),
                modifier = Modifier.weight(1f),
            )
            if (isLoading) {
                CircularProgressIndicator(modifier = Modifier.padding(TownCrierSpacing.sm))
            } else {
                TextButton(onClick = onLookUpClick, enabled = postcode.isNotBlank()) {
                    Text(stringResource(R.string.watch_zone_editor_lookup_button))
                }
            }
        }
        Text(
            text = stringResource(R.string.watch_zone_editor_postcode_footer),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun RadiusSection(
    state: WatchZoneEditorUiState,
    onRadiusChange: (Float) -> Unit,
    onViewPlans: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        SectionHeader(stringResource(R.string.watch_zone_editor_radius_label))
        Text(text = RadiusFormatter.format(state.radiusMetres.toDouble()), style = TownCrierTheme.bodyEmphasis)
        val radiusLabel = stringResource(R.string.radius_content_description)
        val spokenRadius = RadiusFormatter.spoken(state.radiusMetres.toDouble())
        Slider(
            value = state.radiusMetres,
            onValueChange = onRadiusChange,
            valueRange = state.minRadiusMetres..state.maxRadiusMetres,
            steps = radiusSliderSteps(state.minRadiusMetres, state.maxRadiusMetres),
            modifier =
                Modifier.semantics {
                    contentDescription = radiusLabel
                    stateDescription = spokenRadius
                },
        )
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(
                text = RadiusFormatter.format(state.minRadiusMetres.toDouble()),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = RadiusFormatter.format(state.maxRadiusMetres.toDouble()),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (state.canUnlockLargerRadius) {
            UnlockLargerZonesChip(onClick = onViewPlans)
        }
    }
}

/** 100 m steps between [min] and [max] (design-language radius slider spec). */
private fun radiusSliderSteps(
    min: Float,
    max: Float,
): Int = (((max - min) / RADIUS_STEP_METRES).toInt() - 1).coerceAtLeast(0)

private const val RADIUS_STEP_METRES = 100f

/**
 * Circle/Custom-shape segmented toggle. Only rendered by
 * `WatchZoneEditorScreen` when [WatchZoneEditorUiState.allowsCustomBoundary]
 * is true — a Free-tier user never sees this control, so there is no
 * hidden/disabled path to custom-shape mode for them (see
 * [CustomShapeUpsellSection] for what they see instead).
 */
@Composable
internal fun ShapeModeSection(
    shapeMode: WatchZoneShapeMode,
    onShapeModeChange: (WatchZoneShapeMode) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        SectionHeader(stringResource(R.string.watch_zone_editor_shape_label))
        Row(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            CapsuleChip(
                label = stringResource(R.string.watch_zone_shape_mode_circle),
                selected = shapeMode == WatchZoneShapeMode.CIRCLE,
                onClick = { onShapeModeChange(WatchZoneShapeMode.CIRCLE) },
            )
            CapsuleChip(
                label = stringResource(R.string.watch_zone_shape_mode_custom),
                selected = shapeMode == WatchZoneShapeMode.CUSTOM,
                onClick = { onShapeModeChange(WatchZoneShapeMode.CUSTOM) },
            )
        }
    }
}

/** Shown to a user without custom shapes, in place of the shape control. Tappable only when [onViewPlans] is set. */
@Composable
internal fun CustomShapeUpsellSection(
    onViewPlans: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val clickLabel = stringResource(R.string.trade_filters_plans_action)
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .then(
                    if (onViewPlans == null) {
                        Modifier.semantics(mergeDescendants = true) {}
                    } else {
                        Modifier.clickable(onClickLabel = clickLabel, role = Role.Button, onClick = onViewPlans)
                    },
                ),
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(imageVector = Icons.Filled.Lock, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
        Text(
            text = stringResource(R.string.watch_zone_editor_custom_shape_upsell),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
internal fun PreviewSection(
    centre: Coordinate,
    radiusMetres: Double,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        SectionHeader(stringResource(R.string.watch_zone_editor_preview_label))
        ZonePreview(
            centre = centre,
            radiusMetres = radiusMetres,
            boundary = null,
            modifier = Modifier.fillMaxWidth().height(EDITOR_PREVIEW_HEIGHT),
        )
    }
}

/** A stored custom shape that the user's tier can no longer change: a still picture, with no drawing controls. */
@Composable
internal fun LockedShapeSection(
    centre: Coordinate,
    radiusMetres: Double,
    boundary: WatchZoneBoundary,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        SectionHeader(stringResource(R.string.watch_zone_editor_custom_shape_header))
        ZonePreview(
            centre = centre,
            radiusMetres = radiusMetres,
            boundary = boundary,
            modifier = Modifier.fillMaxWidth().height(EDITOR_PREVIEW_HEIGHT),
        )
        Text(
            text = stringResource(R.string.watch_zone_editor_custom_shape_locked),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private val EDITOR_PREVIEW_HEIGHT = 220.dp

@Composable
internal fun NotificationsSection(
    state: WatchZoneEditorUiState,
    onPushEnabledChange: (Boolean) -> Unit,
    onEmailInstantEnabledChange: (Boolean) -> Unit,
    onUpgradeRequired: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val isUnlocked = state.featureGate.hasEntitlement(state.instantAlertEntitlement)
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        GatedToggle(
            label = stringResource(R.string.watch_zone_editor_push_label),
            spokenLabel = stringResource(R.string.new_applications_push_content_description),
            checked = state.pushEnabled,
            onCheckedChange = onPushEnabledChange,
            isEnabled = isUnlocked,
            onUpgradeRequired = onUpgradeRequired,
        )
        GatedToggle(
            label = stringResource(R.string.watch_zone_editor_email_label),
            spokenLabel = stringResource(R.string.new_applications_email_content_description),
            checked = state.emailInstantEnabled,
            onCheckedChange = onEmailInstantEnabledChange,
            isEnabled = isUnlocked,
            onUpgradeRequired = onUpgradeRequired,
        )
        Text(
            text =
                stringResource(
                    if (isUnlocked) {
                        R.string.watch_zone_editor_notifications_footer_unlocked
                    } else {
                        R.string.watch_zone_editor_notifications_footer_locked
                    },
                ),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** Stays above the form, so a failure shows at every scroll position. A screen reader announces it. */
@Composable
internal fun ErrorBanner(
    message: String,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.errorContainer,
        contentColor = MaterialTheme.colorScheme.onErrorContainer,
    ) {
        Row(
            modifier =
                Modifier
                    .padding(TownCrierSpacing.md)
                    .semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Assertive },
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            Icon(imageVector = Icons.Filled.Warning, contentDescription = null)
            Text(text = message, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
        }
    }
}
