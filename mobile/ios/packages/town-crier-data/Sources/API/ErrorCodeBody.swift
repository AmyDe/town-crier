import Foundation

/// DTO for the `{error, message}` error envelope.
struct ErrorCodeBody: Decodable, Sendable {
  let error: String
  let message: String?
}
