package uk.towncrierapp.presentation.features.watchzones

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.watchzones.WorkTag
import uk.towncrierapp.domain.watchzones.WorkTagCatalog
import uk.towncrierapp.domain.watchzones.WorkTagGroup
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.ChromeTextScale
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.contentWidth

// The server's catch-all group and tag, whose names say nothing about what they hold.
private const val OTHER_KEY = "other"

/** Edits the editor's selection only; the editor's Save persists it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WorkTagPickerScreen(
    catalog: WorkTagCatalog,
    selection: WorkTagSelection,
    onEvent: (WorkFilterEvent) -> Unit,
    modifier: Modifier = Modifier,
) {
    var mode by rememberSaveable { mutableStateOf(selection.initialMode(catalog)) }
    Scaffold(
        modifier = modifier,
        topBar = { PickerTopBar(canClear = !selection.isEmpty, onEvent = onEvent) },
    ) { contentPadding ->
        Box(modifier = Modifier.padding(contentPadding).fillMaxSize(), contentAlignment = Alignment.TopCenter) {
            LazyColumn(
                modifier = Modifier.contentWidth().fillMaxHeight(),
                contentPadding = PaddingValues(TownCrierSpacing.md),
                verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            ) {
                item { PickerIntro(mode = mode, onModeChange = { mode = it }) }
                when (mode) {
                    WorkTagPickerMode.SIMPLE -> {
                        items(catalog.groups, key = { it.key }) { group ->
                            GroupRow(group, catalog, selection, onEvent)
                        }
                        val extra = selection.uncoveredTagCount(catalog)
                        if (extra > 0) {
                            item { Footnote(stringResource(R.string.trade_filters_extra_picks, extra)) }
                        }
                    }

                    WorkTagPickerMode.ADVANCED -> {
                        items(catalog.tags, key = { it.key }) { tag -> TagRow(tag, catalog, selection, onEvent) }
                    }
                }
                item { Footnote(stringResource(R.string.trade_filters_picker_footer)) }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun PickerTopBar(
    canClear: Boolean,
    onEvent: (WorkFilterEvent) -> Unit,
) {
    // The title shares one line with two buttons.
    ChromeTextScale {
        TopAppBar(
            title = {
                Text(stringResource(R.string.trade_filters_title), maxLines = 1, overflow = TextOverflow.Ellipsis)
            },
            navigationIcon = {
                IconButton(onClick = { onEvent(WorkFilterEvent.PickerClosed) }) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                        contentDescription = stringResource(R.string.back_content_description),
                    )
                }
            },
            actions = {
                TextButton(onClick = { onEvent(WorkFilterEvent.Cleared) }, enabled = canClear) {
                    Text(stringResource(R.string.trade_filters_clear_all))
                }
            },
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PickerIntro(
    mode: WorkTagPickerMode,
    onModeChange: (WorkTagPickerMode) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        Text(
            text = stringResource(R.string.trade_filters_intro),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        FlowRow(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            CapsuleChip(
                label = stringResource(R.string.trade_filters_mode_simple),
                selected = mode == WorkTagPickerMode.SIMPLE,
                onClick = { onModeChange(WorkTagPickerMode.SIMPLE) },
            )
            CapsuleChip(
                label = stringResource(R.string.trade_filters_mode_advanced),
                selected = mode == WorkTagPickerMode.ADVANCED,
                onClick = { onModeChange(WorkTagPickerMode.ADVANCED) },
            )
        }
        Footnote(stringResource(R.string.trade_filters_mode_caption))
    }
}

@Composable
private fun GroupRow(
    group: WorkTagGroup,
    catalog: WorkTagCatalog,
    selection: WorkTagSelection,
    onEvent: (WorkFilterEvent) -> Unit,
) {
    val detail =
        if (group.key == OTHER_KEY) {
            stringResource(R.string.trade_filters_other_detail)
        } else {
            val labels = catalog.tags.associate { it.key to it.label }
            group.tags.mapNotNull(labels::get).joinToString(", ")
        }
    PickerRow(
        title = group.label,
        detail = detail,
        detailMaxLines = if (group.key == OTHER_KEY) Int.MAX_VALUE else 1,
        isSelected = group.key in selection.groups,
        isLocked = false,
        onToggle = { onEvent(WorkFilterEvent.GroupToggled(group.key)) },
    )
}

@Composable
private fun TagRow(
    tag: WorkTag,
    catalog: WorkTagCatalog,
    selection: WorkTagSelection,
    onEvent: (WorkFilterEvent) -> Unit,
) {
    val isLocked = selection.isLocked(tag.key, catalog)
    val detail =
        when {
            isLocked -> {
                stringResource(
                    R.string.trade_filters_from_groups,
                    selection.lockingGroupLabels(tag.key, catalog).joinToString(", "),
                )
            }

            tag.key == OTHER_KEY -> {
                stringResource(R.string.trade_filters_other_detail)
            }

            else -> {
                null
            }
        }
    PickerRow(
        title = tag.label,
        detail = detail,
        isSelected = isLocked || tag.key in selection.tags,
        isLocked = isLocked,
        onToggle = { onEvent(WorkFilterEvent.TagToggled(tag.key)) },
    )
}

@Composable
private fun PickerRow(
    title: String,
    detail: String?,
    isSelected: Boolean,
    isLocked: Boolean,
    onToggle: () -> Unit,
    detailMaxLines: Int = Int.MAX_VALUE,
) {
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .toggleable(value = isSelected, enabled = !isLocked, role = Role.Checkbox) { onToggle() }
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        Checkbox(checked = isSelected, onCheckedChange = null, enabled = !isLocked)
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurface,
            )
            if (detail != null) {
                Text(
                    text = detail,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = detailMaxLines,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun Footnote(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f)
@Composable
private fun WorkTagPickerScreenPreview() {
    TownCrierTheme {
        WorkTagPickerScreen(
            catalog =
                WorkTagCatalog(
                    version = 1,
                    tags = listOf(WorkTag("loft", "Loft and dormer"), WorkTag(OTHER_KEY, "Other work")),
                    groups = listOf(WorkTagGroup("builders", "Builders", listOf("loft"))),
                ),
            selection = WorkTagSelection(groups = setOf("builders")),
            onEvent = {},
        )
    }
}
