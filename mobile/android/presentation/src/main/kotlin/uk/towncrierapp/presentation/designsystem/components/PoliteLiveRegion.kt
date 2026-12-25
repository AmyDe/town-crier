package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics

/** Makes a screen reader announce this content when it appears or changes, after what it is already saying. */
internal fun Modifier.politeLiveRegion(): Modifier =
    semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }
