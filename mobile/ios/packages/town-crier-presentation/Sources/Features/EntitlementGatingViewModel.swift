import TownCrierDomain

@MainActor
protocol EntitlementGatingViewModel: ErrorHandlingViewModel {
  var entitlementGate: Entitlement? { get set }
}

extension EntitlementGatingViewModel {
  func handleError(
    _ error: Error,
    fallback: (String) -> DomainError = { .unexpected($0) }
  ) {
    if error.isCancellation { return }
    let domainError = error as? DomainError
    if let domainError, case .insufficientEntitlement(let required) = domainError {
      if let entitlement = Entitlement(rawValue: required) {
        self.entitlementGate = entitlement
        self.error = nil
      } else {
        self.entitlementGate = nil
        self.error = domainError
      }
    } else {
      self.entitlementGate = nil
      if let domainError = error as? DomainError {
        self.error = domainError
      } else {
        self.error = fallback(error.localizedDescription)
      }
    }
  }
}
