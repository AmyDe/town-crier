package uk.towncrierapp.data.api

/** Told when the device's default network moves. */
public interface DefaultNetworkListener {
    /** A network became the default one. */
    public fun onDefaultNetworkChanged()

    /** The device has no default network. */
    public fun onDefaultNetworkLost()
}
