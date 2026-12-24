package uk.towncrierapp.app

import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import androidx.navigation.NavHostController
import uk.towncrierapp.presentation.features.LeaveGuard

@Composable
internal fun BottomBar(
    tabs: List<Tab>,
    currentRoute: String?,
    navController: NavHostController,
    leaveGuard: LeaveGuard,
) {
    // A `data object` route's destination is named by its qualified class name.
    val tabRoutes = tabs.map { it.route::class.qualifiedName.orEmpty() }
    val selected = currentTab(tabRoutes) { route -> navController.isOnBackStack(tabs[tabRoutes.indexOf(route)].route) }

    NavigationBar {
        tabs.forEachIndexed { index, tab ->
            NavigationBarItem(
                selected = selected == tabRoutes[index],
                onClick = {
                    val tap = tabTap(tabRoutes[index], selected, currentRoute, leaveGuard)
                    val returned =
                        tap == TabTap.RETURN_TO_ROOT && navController.popBackStack(tab.route, inclusive = false)
                    if (tap != TabTap.ASKING && !returned) navController.navigateToTab(tab.route)
                },
                icon = { Icon(imageVector = tab.icon, contentDescription = null) },
                label = { Text(stringResource(tab.label)) },
            )
        }
    }
}

/**
 * The tab that the screen on show belongs to. Switching tabs keeps at most one tab root above the first tab, which is
 * the start destination and so is always underneath.
 */
internal fun currentTab(
    tabs: List<String>,
    isOnBackStack: (String) -> Boolean,
): String = tabs.drop(1).lastOrNull(isOnBackStack) ?: tabs.first()

internal enum class TabTap {
    /** A screen holds the leave guard and is now asking, so nothing moves. */
    ASKING,
    RETURN_TO_ROOT,
    SWITCH,
}

/**
 * A tap on the current tab from a screen above its root returns to the root, which discards that screen, so [guard] is
 * asked first. Anything else switches tabs, which keeps the screen.
 */
internal fun tabTap(
    tapped: String,
    currentTab: String,
    currentRoute: String?,
    guard: LeaveGuard,
): TabTap =
    when {
        tapped != currentTab || currentRoute == tapped -> TabTap.SWITCH
        guard.intercept() -> TabTap.ASKING
        else -> TabTap.RETURN_TO_ROOT
    }

// getBackStackEntry throws for a route that is not there, and no public call asks without throwing.
@Suppress("SwallowedException")
private fun NavHostController.isOnBackStack(route: Any): Boolean =
    try {
        getBackStackEntry(route)
        true
    } catch (e: IllegalArgumentException) {
        false
    }

/** Switches tab, keeping one instance of each and restoring its saved state. */
internal fun NavHostController.navigateToTab(route: Any) {
    navigate(route) {
        popUpTo(graph.startDestinationId) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}
