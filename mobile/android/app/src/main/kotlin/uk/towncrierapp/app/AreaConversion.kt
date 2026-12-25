package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import uk.towncrierapp.presentation.features.conversion.AreaConversionViewModel
import uk.towncrierapp.presentation.session.AccountScope

// Held by the account, so that the Zones row and the sheet share one model.
@Composable
internal fun areaConversionViewModel(
    appGraph: AppGraph,
    account: AccountScope,
): AreaConversionViewModel =
    viewModel(
        viewModelStoreOwner = account,
        factory =
            viewModelFactory {
                initializer {
                    AreaConversionViewModel(appGraph.anonymous.areaRepository, appGraph.watchZones.repository)
                }
            },
    )
