package uk.towncrierapp.presentation.features.anonymous

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class BannerPlacementTest {
    @Test
    fun `a phone in landscape shows the banner beside the content`() {
        // 800 x 360 and 914 x 411 dp phones, less the status and bottom bars.
        assertEquals(BannerPlacement.BESIDE, bannerPlacement(widthDp = 800f, heightDp = 232f))
        assertEquals(BannerPlacement.BESIDE, bannerPlacement(widthDp = 914f, heightDp = 276f))
    }

    @Test
    fun `a phone in portrait keeps the banner below`() {
        assertEquals(BannerPlacement.BELOW, bannerPlacement(widthDp = 360f, heightDp = 670f))
    }

    @Test
    fun `a tablet in landscape has the height to keep the banner below`() {
        assertEquals(BannerPlacement.BELOW, bannerPlacement(widthDp = 1280f, heightDp = 690f))
        assertEquals(BannerPlacement.BELOW, bannerPlacement(widthDp = 1000f, heightDp = 480f))
    }

    @Test
    fun `a short window too narrow for two columns keeps the banner below`() {
        assertEquals(BannerPlacement.BELOW, bannerPlacement(widthDp = 480f, heightDp = 360f))
    }
}
