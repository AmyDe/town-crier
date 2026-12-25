package uk.towncrierapp.presentation.features.watchzones

import java.util.Locale

/**
 * Formats a watch-zone radius in metric units: whole metres under 1 km, otherwise kilometres with one decimal place
 * only when there is a fraction. [Locale.UK] is pinned so that the decimal separator never varies.
 */
public object RadiusFormatter {
    public fun format(metres: Double): String {
        if (metres >= 1_000.0) {
            val km = metres / 1_000.0
            return if (km % 1.0 == 0.0) {
                "${km.toInt()}km"
            } else {
                String.format(Locale.UK, "%.1fkm", km)
            }
        }
        return "${metres.toInt()}m"
    }

    /** The same distance with the unit written out, for a screen reader. */
    public fun spoken(metres: Double): String {
        val shown = format(metres)
        val number = shown.removeSuffix("km").removeSuffix("m")
        val unit = if (shown.endsWith("km")) "kilometre" else "metre"
        return if (number == "1") "$number $unit" else "$number ${unit}s"
    }
}
