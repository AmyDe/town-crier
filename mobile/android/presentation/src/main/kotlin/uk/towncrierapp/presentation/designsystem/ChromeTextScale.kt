package uk.towncrierapp.presentation.designsystem

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density

private const val CHROME_MAX_FONT_SCALE = 1.1f

internal fun Density.forChromeText(): Density =
    if (fontScale <= CHROME_MAX_FONT_SCALE) this else Density(density, CHROME_MAX_FONT_SCALE)

/**
 * For the text of navigation chrome, which has a fixed space: caps how far the system font size enlarges [content].
 */
@Composable
public fun ChromeTextScale(content: @Composable () -> Unit) {
    CompositionLocalProvider(LocalDensity provides LocalDensity.current.forChromeText(), content = content)
}
