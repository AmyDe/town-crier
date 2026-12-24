package uk.towncrierapp.app

import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.res.stringResource
import androidx.navigation.NavHostController

@Composable
internal fun BottomBar(
    tabs: List<Tab>,
    currentRoute: String?,
    navController: NavHostController,
) {
    // The tab that screens above it, such as Settings, were opened from.
    var openedTab by rememberSaveable { mutableStateOf<String?>(null) }
    // A `data object` route's destination is named by its qualified class name.
    val currentTab = currentRoute?.takeIf { route -> tabs.any { it.route::class.qualifiedName == route } } ?: openedTab
    SideEffect { openedTab = currentTab }

    NavigationBar {
        tabs.forEach { tab ->
            val tabRoute = tab.route::class.qualifiedName
            NavigationBarItem(
                selected = currentTab == tabRoute,
                onClick = {
                    val returned =
                        returnsToTabRoot(tabRoute, currentTab, currentRoute) &&
                            navController.popBackStack(tab.route, inclusive = false)
                    if (!returned) navController.navigateToTab(tab.route)
                },
                icon = { Icon(imageVector = tab.icon, contentDescription = null) },
                label = { Text(stringResource(tab.label)) },
            )
        }
    }
}

/** True when the tapped tab is the one that the screen on show was opened from. */
internal fun returnsToTabRoot(
    tapped: String?,
    currentTab: String?,
    currentRoute: String?,
): Boolean = tapped == currentTab && currentRoute != tapped

/** Switches tab, keeping one instance of each and restoring its saved state. */
internal fun NavHostController.navigateToTab(route: Any) {
    navigate(route) {
        popUpTo(graph.startDestinationId) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}
