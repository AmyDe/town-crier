package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.contentWidth

private class ScrollLock {
    var isHeld by mutableStateOf(false)
}

private val LocalScrollLock = staticCompositionLocalOf<ScrollLock?> { null }

/**
 * The layout of a form or a wizard step: everything scrolls, so large text, landscape and the keyboard never hide a
 * control. [actions] sit at the bottom when the screen has room. [isCentred] puts [content] in the middle of it.
 */
@Composable
internal fun FormColumn(
    modifier: Modifier = Modifier,
    contentPadding: PaddingValues = PaddingValues(TownCrierSpacing.lg),
    spacing: Dp = TownCrierSpacing.md,
    horizontalAlignment: Alignment.Horizontal = Alignment.Start,
    isCentred: Boolean = false,
    actions: (@Composable ColumnScope.() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val scrollLock = remember { ScrollLock() }
    BoxWithConstraints(modifier = modifier.imePadding()) {
        val viewportHeight = maxHeight
        CompositionLocalProvider(LocalScrollLock provides scrollLock) {
            Column(
                modifier =
                    Modifier.fillMaxWidth().verticalScroll(rememberScrollState(), enabled = !scrollLock.isHeld),
            ) {
                Column(
                    modifier = Modifier.contentWidth().heightIn(min = viewportHeight).padding(contentPadding),
                    verticalArrangement = Arrangement.SpaceBetween,
                ) {
                    if (isCentred) Spacer(modifier = Modifier.heightIn(min = 0.dp))
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(spacing),
                        horizontalAlignment = horizontalAlignment,
                        content = content,
                    )
                    Column(
                        modifier = Modifier.fillMaxWidth().padding(top = if (actions == null) 0.dp else spacing),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        actions?.invoke(this)
                    }
                }
            }
        }
    }
}

/** For a map inside a [FormColumn]: the form stands still while a finger is on it, so the map can pan and draw. */
@Composable
internal fun Modifier.holdsFormScroll(): Modifier {
    val lock = LocalScrollLock.current ?: return this
    return pointerInput(lock) {
        awaitEachGesture {
            awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
            lock.isHeld = true
            try {
                do {
                    val event = awaitPointerEvent(PointerEventPass.Initial)
                } while (event.changes.any { it.pressed })
            } finally {
                lock.isHeld = false
            }
        }
    }
}
