package uk.towncrierapp.presentation.designsystem.components

import android.provider.Settings
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.tooling.preview.PreviewLightDark
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.designsystem.noticeCard

private const val SKELETON_CARD_COUNT = 5
private const val SHIMMER_MILLIS = 1_500
private const val SHIMMER_ALPHA = 0.3f

/** The system animator scale is zero when the user has removed animations. */
internal fun showsShimmer(animatorDurationScale: Float): Boolean = animatorDurationScale > 0f

/** Placeholder cards for a list that is loading, under an optional [header] that scrolls with them. */
@Composable
internal fun ListSkeleton(
    modifier: Modifier = Modifier,
    header: (@Composable () -> Unit)? = null,
) {
    Column(
        modifier = modifier.verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        header?.invoke()
        val loading = stringResource(R.string.loading_content_description)
        Column(
            modifier = Modifier.clearAndSetSemantics { contentDescription = loading },
            verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            repeat(SKELETON_CARD_COUNT) {
                CardSkeleton(modifier = Modifier.padding(horizontal = TownCrierSpacing.md))
            }
        }
    }
}

@Composable
internal fun CardSkeleton(modifier: Modifier = Modifier) {
    Column(
        modifier = modifier.contentWidth().noticeCard().padding(TownCrierSpacing.md),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        SkeletonBar(height = 12.dp, modifier = Modifier.width(100.dp))
        SkeletonBar(height = 16.dp, modifier = Modifier.fillMaxWidth())
        SkeletonBar(height = 12.dp, modifier = Modifier.width(200.dp))
    }
}

/** A blank map with three chip placeholders under it. */
@Composable
internal fun MapSkeleton(modifier: Modifier = Modifier) {
    val loading = stringResource(R.string.loading_content_description)
    Column(
        modifier = modifier.clearAndSetSemantics { contentDescription = loading },
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        Shimmering(modifier = Modifier.fillMaxWidth().weight(1f))
        Row(
            modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            repeat(3) { SkeletonBar(height = 28.dp, modifier = Modifier.weight(1f)) }
        }
    }
}

@Composable
private fun SkeletonBar(
    height: Dp,
    modifier: Modifier = Modifier,
) {
    Shimmering(modifier = modifier.height(height))
}

@Composable
private fun Shimmering(modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val shimmers =
        remember(context) {
            showsShimmer(
                Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f),
            )
        }
    val block =
        modifier
            .clip(MaterialTheme.shapes.small)
            .background(MaterialTheme.colorScheme.outlineVariant)
    Box(modifier = if (shimmers) block.shimmer(TownCrierTheme.colors.textTertiary) else block)
}

@Composable
private fun Modifier.shimmer(highlight: Color): Modifier {
    val progress by
        rememberInfiniteTransition(label = "shimmer").animateFloat(
            initialValue = -1f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(tween(SHIMMER_MILLIS, easing = LinearEasing)),
            label = "shimmer",
        )
    return drawWithContent {
        drawContent()
        val start = progress * size.width
        drawRect(
            Brush.horizontalGradient(
                listOf(Color.Transparent, highlight.copy(alpha = SHIMMER_ALPHA), Color.Transparent),
                startX = start,
                endX = start + size.width,
            ),
            topLeft = Offset.Zero,
        )
    }
}

@PreviewLightDark
@Composable
private fun ListSkeletonPreview() {
    TownCrierTheme { ListSkeleton() }
}
