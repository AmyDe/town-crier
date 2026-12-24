package uk.towncrierapp.presentation.designsystem

import androidx.compose.foundation.shape.RoundedCornerShape
import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class ShapeTest {
    @Test
    fun `small surfaces and dialogs take their corners from the radius tokens`() {
        assertEquals(RoundedCornerShape(TownCrierRadius.sm), TownCrierShapes.small)
        assertEquals(RoundedCornerShape(TownCrierRadius.lg), TownCrierShapes.extraLarge)
    }
}
