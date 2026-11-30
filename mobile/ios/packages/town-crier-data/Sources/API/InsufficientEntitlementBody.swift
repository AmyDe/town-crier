import Foundation

/// DTO for parsing 403 responses from the API when the user lacks an entitlement.
///
/// The API returns `{"error": "insufficient_entitlement", "required": "<entitlement>"}`.
struct InsufficientEntitlementBody: Decodable, Sendable {
  let error: String
  let required: String
}
