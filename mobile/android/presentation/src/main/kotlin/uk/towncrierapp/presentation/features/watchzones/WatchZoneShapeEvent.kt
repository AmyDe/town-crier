package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.watchzones.Coordinate

/**
 * Every shape-mode/polygon-drawing interaction the editor screen can raise,
 * routed through the single [WatchZoneEditorViewModel.onShapeEvent] entry
 * point.
 */
public sealed interface WatchZoneShapeEvent {
    /** The user switched between [WatchZoneShapeMode.CIRCLE] and [WatchZoneShapeMode.CUSTOM]. */
    public data class ModeSelected(
        public val mode: WatchZoneShapeMode,
    ) : WatchZoneShapeEvent

    /** A tap on the map away from a point, which adds the next point. */
    public data class VertexAdded(
        public val coordinate: Coordinate,
    ) : WatchZoneShapeEvent

    /** A drag on vertex [index] ended at [coordinate]. */
    public data class VertexMoved(
        public val index: Int,
        public val coordinate: Coordinate,
    ) : WatchZoneShapeEvent

    /** The user tapped the first point to finish the shape. */
    public data object FirstVertexTapped : WatchZoneShapeEvent

    /** Removes the last point. */
    public data object UndoRequested : WatchZoneShapeEvent
}
