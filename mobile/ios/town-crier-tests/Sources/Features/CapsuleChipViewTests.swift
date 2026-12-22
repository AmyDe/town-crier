import SwiftUI
import Testing

@testable import TownCrierPresentation

@Suite("CapsuleChipView")
@MainActor
struct CapsuleChipViewTests {

  @Test(arguments: ["All", "Mill Road"])
  func init_selected_rendersWithoutCrashing(label: String) {
    let sut = CapsuleChipView(label: label, isSelected: true) {}
    _ = sut.body
  }

  @Test(arguments: ["Pending", "City Centre"])
  func init_unselected_rendersWithoutCrashing(label: String) {
    let sut = CapsuleChipView(label: label, isSelected: false) {}
    _ = sut.body
  }

  @Test(arguments: ["Refused", "Trumpington"])
  func onTap_invokesClosure(label: String) {
    var tapped = false
    let sut = CapsuleChipView(label: label, isSelected: false) { tapped = true }
    sut.onTap()
    #expect(tapped)
  }
}
