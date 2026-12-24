package uk.towncrierapp.presentation.features

import androidx.activity.compose.LocalActivity
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewmodel.compose.viewModel

/** Whether a destination is on screen, remembered across the Activity being recreated. */
internal class ScreenAppearance : ViewModel() {
    private var isVisible = false

    /** Returns whether this is a new appearance. */
    fun appear(): Boolean {
        val isNew = !isVisible
        isVisible = true
        return isNew
    }

    fun disappear(isChangingConfigurations: Boolean) {
        if (!isChangingConfigurations) isVisible = false
    }
}

/**
 * Calls [onAppear] each time the destination comes back on screen (first show, tab return, back navigation), but not
 * when a rotation or theme change rebuilds it.
 */
@Composable
public fun OnScreenAppear(onAppear: () -> Unit) {
    val appearance = viewModel { ScreenAppearance() }
    val activity = LocalActivity.current
    val latestOnAppear by rememberUpdatedState(onAppear)
    DisposableEffect(appearance) {
        if (appearance.appear()) latestOnAppear()
        onDispose { appearance.disappear(activity?.isChangingConfigurations == true) }
    }
}
