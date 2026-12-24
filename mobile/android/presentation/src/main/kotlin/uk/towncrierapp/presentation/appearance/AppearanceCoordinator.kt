package uk.towncrierapp.presentation.appearance

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import uk.towncrierapp.domain.settings.AppearancePreference
import uk.towncrierapp.domain.settings.AppearanceStore
import uk.towncrierapp.presentation.designsystem.Appearance
import java.io.IOException

/** Owns the app-wide appearance preference. A change shows at once through [appearance], then is stored. */
public class AppearanceCoordinator(
    private val store: AppearanceStore,
) {
    private val _appearance = MutableStateFlow(Appearance.System)
    public val appearance: StateFlow<Appearance> = _appearance.asStateFlow()

    private val _isLoaded = MutableStateFlow(false)

    /** True once [load] has finished, whether or not the stored preference could be read. */
    public val isLoaded: StateFlow<Boolean> = _isLoaded.asStateFlow()

    /** Reads the stored preference, falling back to [Appearance.System] when there is none or it cannot be read. */
    @Suppress("SwallowedException") // An unreadable preference is the same as none.
    public suspend fun load() {
        try {
            _appearance.value = store.read()?.toAppearance() ?: Appearance.System
        } catch (e: IOException) {
            _appearance.value = Appearance.System
        } finally {
            _isLoaded.value = true
        }
    }

    public suspend fun setAppearance(value: Appearance) {
        _appearance.value = value
        store.write(value.toPreference())
    }
}

internal fun Appearance.toPreference(): AppearancePreference =
    when (this) {
        Appearance.System -> AppearancePreference.SYSTEM
        Appearance.Light -> AppearancePreference.LIGHT
        Appearance.Dark -> AppearancePreference.DARK
        Appearance.OledDark -> AppearancePreference.OLED_DARK
    }

internal fun AppearancePreference.toAppearance(): Appearance =
    when (this) {
        AppearancePreference.SYSTEM -> Appearance.System
        AppearancePreference.LIGHT -> Appearance.Light
        AppearancePreference.DARK -> Appearance.Dark
        AppearancePreference.OLED_DARK -> Appearance.OledDark
    }
