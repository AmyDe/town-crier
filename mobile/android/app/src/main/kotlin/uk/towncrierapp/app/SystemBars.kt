package uk.towncrierapp.app

import android.graphics.Color
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.resolveIsDark

// The library's own navigation bar scrims, for three-button navigation.
private val LIGHT_NAVIGATION_SCRIM = Color.argb(0xe6, 0xff, 0xff, 0xff)
private val DARK_NAVIGATION_SCRIM = Color.argb(0x80, 0x1b, 0x1b, 0x1b)

/** Status and navigation bar icons that contrast with what the app shows, not with the system's night mode. */
@Composable
internal fun SystemBars(
    activity: ComponentActivity,
    appearance: Appearance,
) {
    val isDark = resolveIsDark(appearance, isSystemInDarkTheme())
    DisposableEffect(activity, isDark) {
        activity.enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT) { isDark },
            navigationBarStyle = SystemBarStyle.auto(LIGHT_NAVIGATION_SCRIM, DARK_NAVIGATION_SCRIM) { isDark },
        )
        onDispose {}
    }
}
