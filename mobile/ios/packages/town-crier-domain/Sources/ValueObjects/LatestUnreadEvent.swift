import Foundation

/// A row's unread notification; `nil` when the application has none for the user (ADR 0035).
///
/// `type` mirrors the API's `NotificationEventType`, kept as a string so
/// unrecognised future values do not fail decoding. `decision` is the raw PlanIt
/// `app_state` for `DecisionUpdate` events, `nil` otherwise. `createdAt` is when
/// the notification was raised.
public struct LatestUnreadEvent: Equatable, Sendable {
  public let type: String
  public let decision: String?
  public let createdAt: Date

  public init(type: String, decision: String?, createdAt: Date) {
    self.type = type
    self.decision = decision
    self.createdAt = createdAt
  }
}
