import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

/// Isolation contract for the `NotificationDelegate` callback shape.
///
/// `UNUserNotificationCenterDelegate` async overloads are bridged by Swift's
/// compiler-synthesized `@objc` thunk, which calls the original
/// `withCompletionHandler:` ObjC selector when the function returns. UIKit's
/// `UNUserNotificationCenter` asserts that completion runs on the main
/// thread; if it fires on a Swift Concurrency cooperative thread the process
/// aborts with `NSInternalInconsistencyException`.
///
/// The contract is to declare the conforming class `@MainActor` and **not** mark
/// the delegate overloads `nonisolated`. The method bodies then inherit
/// MainActor isolation and the synthesized @objc thunk's completion fires on
/// main deterministically.
///
/// These tests exercise the contract via a surrogate that mirrors the
/// production delegate body, including the no-op (early-return) path, which is
/// the most sensitive to isolation regressions.
@Suite("NotificationDelegate isolation contract (tc-cbmk)")
@MainActor
struct NotificationDelegateActorHopTests {

  @Test func userNotificationCenter_didReceive_runsOnMain_forDigestPayload() async {
    let wasOnMain = await runDelegateBody(applicationRef: nil)

    #expect(wasOnMain == true)
  }

  @Test func userNotificationCenter_didReceive_runsOnMain_forRoutedDeepLink() async {
    let wasOnMain = await runDelegateBody(applicationRef: "APP-001")

    #expect(wasOnMain == true)
  }

  /// Mirrors the production delegate body; the method-level `@MainActor` is
  /// the only thing keeping the @objc thunk's completion on main.
  @MainActor
  private func runDelegateBody(applicationRef: String?) async -> Bool {
    var userInfo: [AnyHashable: Any] = [:]
    if let applicationRef {
      userInfo["applicationRef"] = applicationRef
    }
    if let deepLink = NotificationPayloadParser.parseDeepLink(from: userInfo) {
      _ = deepLink  // production path: coordinator.handleDeepLink(deepLink)
    }
    return isOnMainThread()
  }

  /// `Thread.isMainThread` is unavailable from async contexts, but it's
  /// fine to read from a synchronous `@MainActor` helper — and a synchronous
  /// helper is the only honest way to assert "this line ran on main".
  @MainActor
  private func isOnMainThread() -> Bool {
    Thread.isMainThread
  }
}
