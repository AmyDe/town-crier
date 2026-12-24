package uk.towncrierapp.presentation.maps

import com.google.android.gms.maps.model.LatLng
import com.google.android.gms.maps.model.LatLngBounds
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate

internal fun Coordinate.toLatLng(): LatLng = LatLng(latitude, longitude)

internal fun LatLng.toCoordinate(): Coordinate = Coordinate(latitude, longitude)

internal fun LatLngBounds.toMapViewport(): MapViewport =
    MapViewport(
        west = southwest.longitude,
        south = southwest.latitude,
        east = northeast.longitude,
        north = northeast.latitude,
    )
