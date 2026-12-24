package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.ViewModelStoreOwner

/**
 * One signed-in stretch of one account. It owns every per-account ViewModel, so a new sign-in starts empty.
 * [key] is unique to the stretch, for keying saved UI state.
 */
public class AccountScope(
    public val accountId: String,
    public val key: String,
) : ViewModelStoreOwner {
    override val viewModelStore: ViewModelStore = ViewModelStore()
}
