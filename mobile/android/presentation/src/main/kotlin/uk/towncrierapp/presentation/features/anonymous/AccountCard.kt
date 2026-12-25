package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.features.login.LoginUiState

// The most of a screen the banner may take below the content, so that large text never hides what is above it.
private const val BANNER_MAX_HEIGHT_FRACTION = 0.5f

// Below this height a banner under the content leaves too little of it, and at this width there is room for both.
private const val COMPACT_HEIGHT_DP = 480f
private const val SIDE_BY_SIDE_MIN_WIDTH_DP = 560f
private val SIDE_BANNER_WIDTH = 300.dp

internal enum class BannerPlacement {
    BELOW,
    BESIDE,
}

internal fun bannerPlacement(
    widthDp: Float,
    heightDp: Float,
): BannerPlacement {
    val isShortAndWide = widthDp > heightDp && heightDp < COMPACT_HEIGHT_DP && widthDp >= SIDE_BY_SIDE_MIN_WIDTH_DP
    return if (isShortAndWide) BannerPlacement.BESIDE else BannerPlacement.BELOW
}

/** The offer of a free account, on the banner and under an application. */
@Composable
internal fun AccountCard(
    login: LoginUiState,
    onCreateAccountClick: () -> Unit,
    onSignInClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
    ) {
        Column(
            modifier = Modifier.padding(TownCrierSpacing.md),
            verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            Text(
                text = stringResource(R.string.anonymous_banner_headline),
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                text = stringResource(R.string.anonymous_banner_subline),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            SignInControls(
                login = login,
                primaryText = stringResource(R.string.anonymous_create_account_button),
                onPrimaryClick = onCreateAccountClick,
                secondaryText = stringResource(R.string.anonymous_sign_in_button),
                onSecondaryClick = onSignInClick,
            )
        }
    }
}

/** [content] with the account banner under it, or beside it on a short wide screen, never over it. */
@Composable
internal fun WithAccountBanner(
    login: LoginUiState,
    onCreateAccountClick: () -> Unit,
    onSignInClick: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable (BannerPlacement) -> Unit,
) {
    BoxWithConstraints(modifier = modifier.fillMaxSize()) {
        val placement = bannerPlacement(maxWidth.value, maxHeight.value)
        // One layout for both placements, so that turning the device keeps what the content saved.
        Layout(
            content = {
                Box { content(placement) }
                Box(
                    modifier =
                        Modifier
                            .then(
                                if (placement == BannerPlacement.BESIDE) Modifier.statusBarsPadding() else Modifier,
                            ).contentWidth()
                            .verticalScroll(rememberScrollState())
                            .padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                ) {
                    AccountCard(login, onCreateAccountClick, onSignInClick)
                }
            },
        ) { (body, banner), constraints ->
            val width = constraints.maxWidth
            val height = constraints.maxHeight
            if (placement == BannerPlacement.BESIDE) {
                val bannerWidth = SIDE_BANNER_WIDTH.roundToPx()
                val bannerPlaceable =
                    banner.measure(Constraints(minWidth = bannerWidth, maxWidth = bannerWidth, maxHeight = height))
                val bodyPlaceable = body.measure(Constraints.fixed(width - bannerWidth, height))
                layout(width, height) {
                    bodyPlaceable.placeRelative(0, 0)
                    bannerPlaceable.placeRelative(width - bannerWidth, 0)
                }
            } else {
                val bannerMaxHeight = (height * BANNER_MAX_HEIGHT_FRACTION).toInt()
                val bannerPlaceable =
                    banner.measure(Constraints(minWidth = width, maxWidth = width, maxHeight = bannerMaxHeight))
                val bodyPlaceable = body.measure(Constraints.fixed(width, height - bannerPlaceable.height))
                layout(width, height) {
                    bodyPlaceable.placeRelative(0, 0)
                    bannerPlaceable.placeRelative(0, bodyPlaceable.height)
                }
            }
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360)
@Composable
private fun AccountCardPreview() {
    TownCrierTheme {
        AccountCard(login = LoginUiState(), onCreateAccountClick = {}, onSignInClick = {})
    }
}
