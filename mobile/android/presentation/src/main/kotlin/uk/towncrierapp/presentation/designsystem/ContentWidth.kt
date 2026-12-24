package uk.towncrierapp.presentation.designsystem

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentWidth
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

private val MAX_CONTENT_WIDTH = 600.dp

/** Fills the width up to 600dp and centres what is left over on wide screens. */
public fun Modifier.contentWidth(): Modifier =
    fillMaxWidth().wrapContentWidth().widthIn(max = MAX_CONTENT_WIDTH).fillMaxWidth()
