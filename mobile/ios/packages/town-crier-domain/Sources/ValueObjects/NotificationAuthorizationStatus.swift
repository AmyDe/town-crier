/// Domain-level authorization status for system notification permission.
/// `authorized` also covers `provisional` and `ephemeral`, since notifications
/// can be delivered in both.
public enum NotificationAuthorizationStatus: Sendable, Equatable {
  case notDetermined
  case denied
  case authorized
}
