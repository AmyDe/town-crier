package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.NotificationsOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.designsystem.noticeCard
import uk.towncrierapp.presentation.features.login.LoginUiState
import uk.towncrierapp.presentation.features.watchzones.RadiusFormatter
import uk.towncrierapp.presentation.features.watchzones.ZonePreview

/** The signed-out Zones tab: the one stored area and what an account adds to it. */
@Composable
public fun AnonymousZonesRoute(
    area: AnonymousArea?,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    onEditArea: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var isSignUpSheetShown by rememberSaveable { mutableStateOf(false) }
    AnonymousZonesScreen(
        area = area,
        login = login,
        onSignInRequested = onSignInRequested,
        onEditArea = onEditArea,
        onAlertsClick = { isSignUpSheetShown = true },
        modifier = modifier,
    )
    if (isSignUpSheetShown) {
        SignUpSheet(login, onSignInRequested, onDismiss = { isSignUpSheetShown = false })
    }
}

@Composable
internal fun AnonymousZonesScreen(
    area: AnonymousArea?,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    onEditArea: () -> Unit,
    onAlertsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(modifier = Modifier.statusBarsPadding().contentWidth().verticalScroll(rememberScrollState())) {
            Masthead(title = stringResource(R.string.bottom_nav_zones))
            Column(
                modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.lg),
            ) {
                if (area != null) AreaCard(area, onEditArea, onAlertsClick)
                PitchCard(login, onSignInRequested)
            }
        }
    }
}

@Composable
private fun AreaCard(
    area: AnonymousArea,
    onClick: () -> Unit,
    onAlertsClick: () -> Unit,
) {
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .noticeCard()
                .clickable(onClick = onClick)
                .padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        ZonePreview(area.centre, area.radiusMetres, boundary = null, modifier = Modifier.size(56.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = RadiusFormatter.format(area.radiusMetres),
                style = TownCrierTheme.mono,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(text = area.name, style = MaterialTheme.typography.titleMedium)
        }
        IconButton(onClick = onAlertsClick) {
            Icon(
                imageVector = Icons.Filled.NotificationsOff,
                contentDescription = stringResource(R.string.anonymous_alerts_locked_description),
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Icon(
            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun PitchCard(
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.background,
        border = BorderStroke(1.5.dp, MaterialTheme.colorScheme.primary),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(TownCrierSpacing.md),
            verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            Text(
                text = stringResource(R.string.anonymous_free_account_eyebrow).uppercase(),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary,
            )
            Text(
                text = stringResource(R.string.anonymous_pitch_title),
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.semantics { heading() },
            )
            Text(
                text = stringResource(R.string.anonymous_pitch_message),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            SignInControls(
                login = login,
                primaryText = stringResource(R.string.anonymous_create_account_button),
                onPrimaryClick = { onSignInRequested(AuthScreen.SignUp) },
                secondaryText = stringResource(R.string.anonymous_sign_in_button),
                onSecondaryClick = { onSignInRequested(AuthScreen.LogIn) },
            )
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360, heightDp = 640)
@Composable
private fun AnonymousZonesScreenPreview() {
    TownCrierTheme {
        AnonymousZonesScreen(
            area = AnonymousArea("1", "Home", Postcode.parse("CB1 2AD")!!, Coordinate(52.2, 0.12), 1_500.0),
            login = LoginUiState(),
            onSignInRequested = {},
            onEditArea = {},
            onAlertsClick = {},
        )
    }
}
