import Foundation

/// 403 body: `{"error": "insufficient_entitlement", "required": "<entitlement>"}`.
struct InsufficientEntitlementBody: Decodable, Sendable {
  let error: String
  let required: String
}
