package uk.towncrierapp.app

import androidx.annotation.StringRes
import androidx.compose.ui.graphics.vector.ImageVector

/** A bottom-navigation entry; [route] is the destination it opens. */
internal data class Tab(
    val route: Any,
    @StringRes val label: Int,
    val icon: ImageVector,
)
