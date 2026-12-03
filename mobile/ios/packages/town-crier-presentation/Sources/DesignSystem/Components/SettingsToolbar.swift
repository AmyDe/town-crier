import SwiftUI

extension View {
  /// Adds a Settings gear icon to the trailing edge of the navigation bar;
  /// call once on every tab. Tapping the icon invokes `action`.
  public func settingsToolbar(action: @escaping () -> Void) -> some View {
    toolbar {
      ToolbarItem(placement: settingsToolbarPlacement) {
        Button(action: action) {
          Image(systemName: "gearshape")
            .foregroundStyle(Color.tcTextPrimary)
        }
        .accessibilityLabel("Settings")
      }
    }
  }

  private var settingsToolbarPlacement: ToolbarItemPlacement {
    #if os(iOS)
      return .topBarTrailing
    #else
      return .automatic
    #endif
  }
}
