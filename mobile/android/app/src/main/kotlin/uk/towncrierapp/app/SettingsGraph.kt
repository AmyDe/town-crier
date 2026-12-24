package uk.towncrierapp.app

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import uk.towncrierapp.data.settings.DataStoreAppearanceStore
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.features.settings.exportDirectory

internal class SettingsGraph(
    core: AppCore,
) {
    val appearanceCoordinator = AppearanceCoordinator(core.storage.deviceStore(::DataStoreAppearanceStore))

    init {
        core.storage.accountData.register {
            withContext(Dispatchers.IO) {
                check(exportDirectory(core.platform.cacheDir).deleteRecursively()) { "Export not deleted" }
            }
        }
    }
}
