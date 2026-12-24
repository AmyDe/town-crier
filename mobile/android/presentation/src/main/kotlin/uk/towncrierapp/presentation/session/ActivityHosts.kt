package uk.towncrierapp.presentation.session

/**
 * The live Activities showing the session. [release] runs when the last of them finishes: up to Android 11 Back
 * finishes the root Activity, and its `onDestroy` can run after the relaunched one has already attached.
 */
public class ActivityHosts(
    private val release: () -> Unit,
) {
    private val attached = mutableSetOf<Any>()

    public fun attach(host: Any) {
        attached += host
    }

    public fun detach(
        host: Any,
        isFinishing: Boolean,
    ) {
        attached -= host
        if (isFinishing && attached.isEmpty()) release()
    }
}
