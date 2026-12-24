package uk.towncrierapp.presentation.features

/**
 * Lets the screen on show ask the user before navigation that Back does not cover, such as a bottom-bar tap,
 * removes it. Call from the main thread.
 */
public class LeaveGuard {
    private var ask: (() -> Unit)? = null

    /** Claims the guard until the returned function is called. A later claim replaces an earlier one. */
    public fun hold(ask: () -> Unit): () -> Unit {
        this.ask = ask
        return { if (this.ask === ask) this.ask = null }
    }

    /** True when a screen holds the guard: it is now asking, so the caller must not remove it. */
    public fun intercept(): Boolean {
        val held = ask ?: return false
        held()
        return true
    }
}
