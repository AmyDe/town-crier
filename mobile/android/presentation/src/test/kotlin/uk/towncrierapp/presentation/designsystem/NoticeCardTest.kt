package uk.towncrierapp.presentation.designsystem

import androidx.compose.ui.graphics.Color
import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class NoticeCardTest {
    @Test
    fun `top rule is amber when the card is new`() {
        assertEquals(Color.Red, noticeCardTopRuleColor(isNew = true, onSurface = Color.Blue, amber = Color.Red))
    }

    @Test
    fun `top rule is onSurface when the card is not new`() {
        assertEquals(Color.Blue, noticeCardTopRuleColor(isNew = false, onSurface = Color.Blue, amber = Color.Red))
    }
}
