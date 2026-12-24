package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.navigation.compose.NavHost

/** A new feature adds its nav graph here; its destinations stay in its own file. */
@Composable
internal fun ShellNavHost(
    shell: Shell,
    modifier: Modifier = Modifier,
) {
    NavHost(navController = shell.navController, startDestination = Applications, modifier = modifier) {
        applicationsNavGraph(shell)
        watchZonesNavGraph(shell)
        savedNavGraph(shell)
        mapNavGraph(shell)
        settingsNavGraph(shell)
        notificationPreferencesNavGraph(shell)
        legalNavGraph(shell)
        webhooksNavGraph(shell)
    }
}
