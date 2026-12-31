#if os(iOS)
  import SwiftUI
  import UIKit

  /// SwiftUI wrapper around `UIActivityViewController`. `onCompleted` fires only
  /// when the user finishes a share, with the raw activity type.
  public struct ShareSheet: UIViewControllerRepresentable {
    private let activityItems: [Any]
    private let onCompleted: ((String?) -> Void)?

    public init(activityItems: [Any], onCompleted: ((String?) -> Void)? = nil) {
      self.activityItems = activityItems
      self.onCompleted = onCompleted
    }

    public func makeUIViewController(context: Context) -> UIActivityViewController {
      let controller = UIActivityViewController(
        activityItems: activityItems, applicationActivities: nil)
      if let onCompleted {
        controller.completionWithItemsHandler = { activityType, completed, _, _ in
          if completed { onCompleted(activityType?.rawValue) }
        }
      }
      return controller
    }

    public func updateUIViewController(
      _ uiViewController: UIActivityViewController,
      context: Context
    ) {}
  }
#endif
