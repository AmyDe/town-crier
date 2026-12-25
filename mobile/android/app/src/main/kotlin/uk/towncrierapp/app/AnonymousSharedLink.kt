package uk.towncrierapp.app

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavHostController
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.presentation.features.RouteEntityViewModel
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailRoute
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailViewModel
import uk.towncrierapp.presentation.sharing.LinkErrorDialog

@Serializable
internal data object SignedOutScreens

/** The page of a share link, shown to a signed-out user over whatever screen they were on. */
@Serializable
internal data class SharedApplication(
    val authoritySlug: String,
    val ref: String,
    val linkCode: String? = null,
)

/** Opens a share link as it arrives. It needs no account and no stored area. */
@Composable
internal fun SharedLinkDispatcher(
    appGraph: AppGraph,
    navController: NavHostController,
) {
    val link by appGraph.pendingLinkHolder.signedOutLink.collectAsStateWithLifecycle()
    LaunchedEffect(link) {
        link?.let {
            navController.navigate(SharedApplication(it.authoritySlug, it.ref, it.linkCode)) {
                popUpTo<SignedOutScreens>()
            }
            appGraph.pendingLinkHolder.consumeSignedOut()
        }
    }
}

@Composable
internal fun SharedApplicationScreen(
    route: SharedApplication,
    appGraph: AppGraph,
    onClose: () -> Unit,
    footer: @Composable () -> Unit,
) {
    val repository = appGraph.anonymous.applicationRepository
    val linkViewModel =
        viewModel {
            RouteEntityViewModel<PlanningApplication>(held = null) {
                repository.bySlug(route.authoritySlug, route.ref, route.linkCode)
            }
        }
    val state by linkViewModel.uiState.collectAsStateWithLifecycle()
    val application = state.entity
    if (application == null) {
        val error = state.error
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            if (error == null) LoadingScreen() else LinkErrorDialog(error = error, onDismiss = onClose)
        }
        return
    }
    val detailViewModel: ApplicationDetailViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer { ApplicationDetailViewModel.anonymous(repository, application, isCurrent = true) }
                },
        )
    val context = LocalContext.current
    ApplicationDetailRoute(
        viewModel = detailViewModel,
        onBack = onClose,
        onShare = { url -> openShareSheet(context, url) },
        footer = footer,
    )
}
