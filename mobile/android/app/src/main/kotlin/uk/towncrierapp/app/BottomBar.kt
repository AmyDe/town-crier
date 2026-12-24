package uk.towncrierapp.app

import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import androidx.navigation.NavHostController

@Composable
internal fun BottomBar(
    tabs: List<Tab>,
    currentRoute: String?,
    navController: NavHostController,
) {
    NavigationBar {
        tabs.forEach { tab ->
            NavigationBarItem(
                // A `data object` route's destination is named by its qualified class name.
                selected = currentRoute == tab.route::class.qualifiedName,
                onClick = { navController.navigateToTab(tab.route) },
                icon = { Icon(imageVector = tab.icon, contentDescription = null) },
                label = { Text(stringResource(tab.label)) },
            )
        }
    }
}

/** Switches tab, keeping one instance of each and restoring its saved state. */
internal fun NavHostController.navigateToTab(route: Any) {
    navigate(route) {
        popUpTo(graph.startDestinationId) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}
