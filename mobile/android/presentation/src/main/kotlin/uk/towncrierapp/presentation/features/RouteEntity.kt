package uk.towncrierapp.presentation.features

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.CardSkeleton
import uk.towncrierapp.presentation.designsystem.components.ErrorState

/** Shows [content] once the destination's entity is to hand, with loading and retry in the meantime. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
public fun <T : Any> RouteEntity(
    viewModel: RouteEntityViewModel<T>,
    onBack: () -> Unit,
    content: @Composable (T) -> Unit,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val entity = state.entity
    if (entity != null) {
        content(entity)
        return
    }
    Scaffold(
        topBar = {
            TopAppBar(
                title = {},
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.back_content_description),
                        )
                    }
                },
            )
        },
    ) { contentPadding ->
        Box(modifier = Modifier.padding(contentPadding).fillMaxSize(), contentAlignment = Alignment.Center) {
            val error = state.error
            if (error == null) {
                CardSkeleton(modifier = Modifier.align(Alignment.TopCenter).padding(TownCrierSpacing.md))
            } else {
                ErrorState(error = error, onRetry = viewModel::load, modifier = Modifier.fillMaxSize())
            }
        }
    }
}
