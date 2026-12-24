package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.PreviewLightDark
import androidx.compose.ui.unit.dp
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.StatusEvent
import uk.towncrierapp.presentation.designsystem.DateDisplayFormatter
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import java.time.LocalDate

private val MARKER_SIZE = 32.dp

private const val MARKER_TINT_ALPHA = 0.15f

/** A vertical timeline of absolute dates, its entries joined by a line. */
@Composable
public fun StatusTimeline(
    items: List<TimelineItem>,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier) {
        items.forEachIndexed { index, item ->
            TimelineRow(item, isLast = index == items.lastIndex)
        }
    }
}

@Composable
private fun TimelineRow(
    item: TimelineItem,
    isLast: Boolean,
) {
    val display = statusDisplay(item.event.status)
    Row(
        modifier = Modifier.height(IntrinsicSize.Min).semantics(mergeDescendants = true) {},
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(
                modifier =
                    Modifier
                        .size(MARKER_SIZE)
                        .background(display.color.copy(alpha = MARKER_TINT_ALPHA), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = display.icon,
                    contentDescription = null,
                    tint = display.color,
                    modifier = Modifier.size(20.dp),
                )
            }
            if (!isLast) {
                Box(Modifier.width(2.dp).fillMaxHeight().background(MaterialTheme.colorScheme.outlineVariant))
            }
        }
        Column(modifier = Modifier.weight(1f).padding(bottom = if (isLast) 0.dp else TownCrierSpacing.md)) {
            Text(
                text = display.label,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = if (item.isCurrent) FontWeight.SemiBold else FontWeight.Normal,
            )
            Text(
                text = DateDisplayFormatter.format(item.event.date),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@PreviewLightDark
@Composable
private fun StatusTimelinePreview() {
    TownCrierTheme {
        StatusTimeline(
            items =
                listOf(
                    TimelineItem(StatusEvent(ApplicationStatus.Undecided, LocalDate.of(2026, 1, 15)), false),
                    TimelineItem(StatusEvent(ApplicationStatus.Permitted, LocalDate.of(2026, 3, 2)), true),
                ),
        )
    }
}
