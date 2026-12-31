import SwiftUI

extension Binding where Value: Sendable {
  /// Returns a binding whose setter runs on the main thread, for frameworks
  /// (e.g. StoreKit's `manageSubscriptionsSheet`) that call it from a background
  /// thread. Uses GCD because `Task { @MainActor in }` leaves a race window.
  public func dispatchingSetOnMain() -> Binding<Value> {
    Binding<Value>(
      get: { self.wrappedValue },
      set: { newValue in
        if Thread.isMainThread {
          self.wrappedValue = newValue
        } else {
          DispatchQueue.main.async {
            self.wrappedValue = newValue
          }
        }
      }
    )
  }
}
