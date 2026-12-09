import Foundation
import TownCrierDomain

/// Extracts deep-link destinations and renders user-facing copy from push
/// notification payloads delivered by APNs. ``DecisionVocabulary`` owns the
/// raw PlanIt `app_state` to UK term mapping.
public enum NotificationPayloadParser {
  public static func parseDeepLink(from userInfo: [AnyHashable: Any]) -> DeepLink? {
    // Both fields are required to identify the application on the server; a
    // payload missing either (including every digest push) yields nil.
    guard let applicationRef = userInfo["applicationRef"] as? String,
      let authorityId = userInfo["authorityId"] as? Int
    else {
      return nil
    }
    return .applicationDetail(
      PlanningApplicationId(authority: String(authorityId), name: applicationRef)
    )
  }

  /// Renders the body for a decision-update push payload, e.g.
  /// `"Application 12345 was Approved with conditions"`. Returns `nil` for any
  /// payload that is not a recognised `DecisionUpdate` with a known decision
  /// state, so callers keep the `aps.alert.body` APNs delivered.
  public static func renderBody(from userInfo: [AnyHashable: Any]) -> String? {
    guard let eventType = userInfo["eventType"] as? String,
      eventType == "DecisionUpdate"
    else {
      return nil
    }
    guard let applicationName = userInfo["applicationName"] as? String,
      !applicationName.isEmpty
    else {
      return nil
    }
    let rawDecision = userInfo["decision"] as? String
    guard let label = DecisionVocabulary.displayLabel(forPlanItAppState: rawDecision) else {
      return nil
    }
    return "Application \(applicationName) was \(label)"
  }
}
