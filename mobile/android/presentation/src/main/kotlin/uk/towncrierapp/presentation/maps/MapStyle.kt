package uk.towncrierapp.presentation.maps

import androidx.annotation.RawRes
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import com.google.maps.android.compose.ComposeMapColorScheme
import uk.towncrierapp.presentation.R

internal data class MapStyle(
    @param:RawRes val styleRes: Int,
    val colorScheme: ComposeMapColorScheme,
)

private const val DARK_LUMINANCE = 0.5f

// Read from the theme's background, so that the map follows the in-app appearance and not the system's.
internal fun mapStyleFor(background: Color): MapStyle =
    if (background.luminance() < DARK_LUMINANCE) {
        MapStyle(R.raw.map_style_dark, ComposeMapColorScheme.DARK)
    } else {
        MapStyle(R.raw.map_style_light, ComposeMapColorScheme.LIGHT)
    }
