import Testing

@testable import TownCrierPresentation

@MainActor
@Suite("UnlockLargerZonesChip")
struct UnlockLargerZonesChipTests {

  // MARK: - Title

  @Test func title_invitesAnUpgrade() {
    #expect(UnlockLargerZonesChip.Copy.title == "Do more with a plan")
  }

  // MARK: - Benefits line

  @Test func benefits_coverBiggerZones() {
    #expect(UnlockLargerZonesChip.Copy.benefits.contains("Bigger watch zones up to 10 km"))
  }

  @Test func benefits_coverMoreThanOneZone() {
    #expect(UnlockLargerZonesChip.Copy.benefits.contains("more than one watch zone"))
  }

  @Test func benefits_coverCustomShapes() {
    #expect(UnlockLargerZonesChip.Copy.benefits.contains("custom shapes instead of a circle"))
  }

  @Test func benefits_phrasePushAndEmailAsOneAlert() {
    // Push + email are two channels for the SAME alert, never two features.
    #expect(UnlockLargerZonesChip.Copy.benefits.contains("instant alerts by push and email"))
  }

  @Test func benefits_clarifyTheFreeTier() {
    #expect(UnlockLargerZonesChip.Copy.benefits.contains("Free gives you a weekly digest."))
  }

  @Test func benefits_exactWording() {
    #expect(
      UnlockLargerZonesChip.Copy.benefits
        == "Bigger watch zones up to 10 km, custom shapes instead of a circle, more than "
        + "one watch zone, and instant alerts by push and email. Free gives you a weekly digest."
    )
  }

  // MARK: - Accessibility

  @Test func accessibilityLabel_describesTheWholeUpgrade() {
    #expect(
      UnlockLargerZonesChip.Copy.accessibilityLabel
        == "Do more with a plan. Bigger watch zones up to 10 kilometres, custom shapes "
        + "instead of a circle, more than one watch zone, and instant alerts by push and "
        + "email. Free gives you a weekly digest."
    )
  }

  @Test func accessibilityLabel_describesCustomShapes() {
    #expect(
      UnlockLargerZonesChip.Copy.accessibilityLabel.contains("custom shapes instead of a circle")
    )
  }

  @Test func accessibilityLabel_spellsOutKilometres() {
    #expect(UnlockLargerZonesChip.Copy.accessibilityLabel.contains("10 kilometres"))
  }

  @Test func accessibilityHint_opensPlans() {
    #expect(UnlockLargerZonesChip.Copy.accessibilityHint == "Opens subscription plans")
  }

  // MARK: - View

  @Test func body_renders() {
    let sut = UnlockLargerZonesChip {}
    _ = sut.body
  }
}
