import Foundation

/// Parses timestamp strings emitted by the Go backend's `platform.DotNetTime`
/// format (`2006-01-02T15:04:05.9999999-07:00`).
///
/// Fractional seconds appear only when non-zero, and a single
/// `ISO8601DateFormatter` cannot cover both forms, so fractional is tried
/// first, then plain.
///
/// `nonisolated(unsafe)`: the formatters are never mutated after init, and
/// `ISO8601DateFormatter` parsing is safe for concurrent use once configured.
enum DotNetTimeParser {
  private nonisolated(unsafe) static let fractional: ISO8601DateFormatter = {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    return formatter
  }()

  private nonisolated(unsafe) static let plain: ISO8601DateFormatter = {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime]
    return formatter
  }()

  static func date(from string: String) -> Date? {
    fractional.date(from: string) ?? plain.date(from: string)
  }
}
