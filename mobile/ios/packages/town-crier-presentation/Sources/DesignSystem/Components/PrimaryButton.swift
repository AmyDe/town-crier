import SwiftUI

/// Full-width `tcAmber` call-to-action button, 44pt high.
public struct PrimaryButton<Label: View>: View {
  private let action: () -> Void
  private let label: Label

  public init(action: @escaping () -> Void, @ViewBuilder label: () -> Label) {
    self.action = action
    self.label = label()
  }

  public var body: some View {
    Button(action: action) {
      label
        .font(TCTypography.bodyEmphasis)
        .frame(maxWidth: .infinity)
        .frame(height: 44)
    }
    .buttonStyle(.borderedProminent)
    .tint(Color.tcAmber)
    .foregroundStyle(Color.tcTextOnAccent)
    .clipShape(RoundedRectangle(cornerRadius: TCCornerRadius.medium))
  }
}

extension PrimaryButton where Label == Text {
  public init(_ title: String, action: @escaping () -> Void) {
    self.action = action
    self.label = Text(title)
  }
}
