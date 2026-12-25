import Combine
import Foundation
import TownCrierDomain

/// ViewModel managing subscription product display, purchasing, and restoration.
///
/// After a successful purchase or restore, refreshes the Auth0 token (best-effort)
/// so the `subscription_tier` JWT claim reflects the new tier.
@MainActor
public final class SubscriptionViewModel: ObservableObject, ErrorHandlingViewModel {
  @Published public private(set) var products: [SubscriptionProduct] = []
  @Published public private(set) var isLoading = false
  @Published public private(set) var isPurchasing = false
  @Published public private(set) var isRestoring = false
  @Published public internal(set) var error: DomainError?
  @Published public private(set) var currentEntitlement: SubscriptionEntitlement?
  @Published public var selectedProPeriod: SubscriptionPeriod = .annual
  @Published public var isCancelSubscriptionPromptPresented = false
  @Published public var isManageSubscriptionsPresented = false
  @Published public var isTransactionClaimedAlertPresented = false

  /// Informational (non-error) message shown while an Ask to Buy purchase awaits approval.
  @Published public private(set) var purchasePendingMessage: String?

  /// The legal document currently presented over the paywall, if any. A sheet local
  /// to `SubscriptionView`, because the root coordinator already owns the paywall sheet.
  @Published public var presentedLegalDocument: LegalDocumentType?

  /// Fired when a purchase fails (not when cancelled or successful). A failed
  /// purchase is a friction moment that suppresses the review prompt.
  public var onPurchaseFailed: (() -> Void)?

  private let subscriptionService: SubscriptionService
  private let authenticationService: AuthenticationService
  private let userProfileRepository: UserProfileRepository
  private let profileTimeout: Duration
  private let locale: Locale
  private var profile: ServerProfile?

  public var isSubscribed: Bool {
    currentEntitlement != nil
  }

  public var personalProducts: [SubscriptionProduct] {
    offeredProducts.filter { $0.tier == .personal }
  }

  /// Pro products ordered monthly, annual, lifetime.
  public var proOptions: [SubscriptionProduct] {
    offeredProducts.filter { $0.tier == .pro }.sorted { $0.period < $1.period }
  }

  public var selectedProProduct: SubscriptionProduct? {
    proOptions.first { $0.period == selectedProPeriod } ?? proOptions.first
  }

  /// False once the user holds a lifetime entitlement: there is nothing left to buy.
  public var showsPurchaseButtons: Bool {
    currentEntitlement?.isLifetime != true && !hasExternalLifetime
  }

  public var paymentNotice: String? {
    PaymentNoticeCopy.text(for: profile?.subscriptionSource)
  }

  private var hasExternalLifetime: Bool {
    profile?.subscriptionSource?.billing == .lifetimeElsewhere
  }

  // Someone who already pays elsewhere must not be sold a second renewing plan. A web
  // subscriber can still move up a tier.
  private var offeredProducts: [SubscriptionProduct] {
    guard let profile, case .renewingElsewhere(let seller) = profile.subscriptionSource?.billing
    else { return products }
    switch seller {
    case .website:
      switch profile.tier {
      case .free: return products
      case .personal: return products.filter { $0.tier == .pro }
      case .pro: return products.filter { $0.period == .lifetime }
      }
    case .other:
      return products.filter { $0.period == .lifetime }
    }
  }

  /// Whole-number percentage the annual plan saves against twelve monthly payments.
  /// Nil when either plan is unavailable or the saving rounds to less than 1%.
  public var annualSavingsPercent: Int? {
    guard let monthly = proProduct(for: .monthly), let annual = proProduct(for: .annual),
      monthly.price > 0
    else { return nil }
    let yearOfMonthly = monthly.price * 12
    let fraction = (yearOfMonthly - annual.price) / yearOfMonthly * 100
    let percent = Int((Double(fraction.description) ?? 0).rounded())
    return percent >= 1 ? percent : nil
  }

  public var annualMonthlyEquivalent: String? {
    guard let annual = proProduct(for: .annual) else { return nil }
    return (annual.price / 12).formatted(
      .currency(code: annual.currencyCode).locale(locale)
    )
  }

  public var annualSubLine: String? {
    annualMonthlyEquivalent.map { "Works out at \($0) a month" }
  }

  public var annualSavingsBadge: String? {
    annualSavingsPercent.map { "Save \($0)%" }
  }

  public static let cancelPromptTitle = "Cancel your old subscription"
  public static let cancelPromptMessage =
    "You now have lifetime Pro, but your subscription will still renew. "
    + "Apple doesn't cancel it for you, so cancel it now or you'll pay twice."
  public static let cancelPromptManageButtonTitle = "Manage subscription"
  public static let cancelPromptDismissButtonTitle = "Not now"

  /// Shown when a purchase or restore's Apple ID transaction is already
  /// linked to a different Town Crier account. Never names or hints at the
  /// other account.
  public static let transactionClaimedAlertTitle = "This subscription is on another account"
  public static let transactionClaimedAlertMessage =
    "The subscription on this Apple ID is already linked to a different Town Crier "
    + "account. Sign in with that account to use it, or get in touch and we'll sort it out."
  public static let transactionClaimedAlertButtonTitle = "OK"

  public init(
    subscriptionService: SubscriptionService,
    authenticationService: AuthenticationService,
    userProfileRepository: UserProfileRepository,
    profileTimeout: Duration = .seconds(3),
    locale: Locale = .current
  ) {
    self.subscriptionService = subscriptionService
    self.authenticationService = authenticationService
    self.userProfileRepository = userProfileRepository
    self.profileTimeout = profileTimeout
    self.locale = locale
  }

  public func loadProducts() async {
    isLoading = true
    error = nil
    async let fetchedProfile = fetchProfile()
    do {
      products = try await subscriptionService.availableProducts()
      profile = await fetchedProfile
      currentEntitlement = await subscriptionService.currentEntitlement()
      selectedProPeriod = initialProPeriod()
    } catch {
      handleError(error)
    }
    isLoading = false
  }

  public func purchase(productId: String) async {
    isPurchasing = true
    error = nil
    purchasePendingMessage = nil
    do {
      let entitlement = try await subscriptionService.purchase(
        productId, appAccountToken: profile?.appAccountToken)
      currentEntitlement = entitlement
      await refreshAuthSession()
      if entitlement.isLifetime, await subscriptionService.hasActiveAutoRenewingSubscription() {
        isCancelSubscriptionPromptPresented = true
      }
    } catch DomainError.purchaseCancelled {
      // User cancelled — not an error
    } catch DomainError.purchasePending {
      purchasePendingMessage = DomainError.purchasePending.userMessage
    } catch DomainError.transactionAlreadyClaimed {
      isTransactionClaimedAlertPresented = true
      onPurchaseFailed?()
    } catch {
      handleError(error) { .purchaseFailed($0) }
      onPurchaseFailed?()
    }
    isPurchasing = false
  }

  /// Restores previously purchased subscriptions (App Store requirement); on an
  /// active entitlement, refreshes the auth token.
  public func restorePurchases() async {
    isRestoring = true
    error = nil
    do {
      let entitlement = try await subscriptionService.restorePurchases()
      currentEntitlement = entitlement
      if entitlement != nil {
        await refreshAuthSession()
      }
    } catch DomainError.transactionAlreadyClaimed {
      isTransactionClaimedAlertPresented = true
    } catch {
      handleError(error) { .restoreFailed($0) }
    }
    isRestoring = false
  }

  public func showManageSubscriptions() {
    isManageSubscriptionsPresented = true
  }

  /// Presents the given legal document (Privacy Policy or Terms of Use) over the paywall.
  public func showLegalDocument(_ documentType: LegalDocumentType) {
    presentedLegalDocument = documentType
  }

  // MARK: - Server profile

  // Bounded: a slow or failed profile read must never hold back the paywall or a sale.
  private func fetchProfile() async -> ServerProfile? {
    let repository = userProfileRepository
    let timeout = profileTimeout
    return await withTaskGroup(of: ServerProfile?.self) { group in
      group.addTask { try? await repository.fetch() }
      group.addTask {
        try? await Task.sleep(for: timeout)
        return nil
      }
      let first = await group.next().flatMap(\.self)
      group.cancelAll()
      return first
    }
  }

  // MARK: - Token refresh

  /// Best-effort: failure is silently absorbed so the purchase/restore is not affected.
  private func refreshAuthSession() async {
    _ = try? await authenticationService.refreshSession()
  }

  public func isCurrentProduct(_ product: SubscriptionProduct) -> Bool {
    currentEntitlement?.productId == product.id
  }

  public func priceLine(for product: SubscriptionProduct) -> String {
    switch product.period {
    case .monthly: "\(product.displayPrice)/month"
    case .annual: "\(product.displayPrice)/year"
    case .lifetime: "\(product.displayPrice) once"
    }
  }

  public func purchaseButtonTitle(for product: SubscriptionProduct) -> String {
    switch product.period {
    case .monthly: product.hasFreeTrial ? "Start Free Trial" : "Subscribe"
    case .annual: "Subscribe yearly"
    case .lifetime: "Buy lifetime"
    }
  }

  /// Returns subscription disclosure text for App Store compliance.
  public func subscriptionDisclosure(for product: SubscriptionProduct) -> String {
    switch product.period {
    case .monthly:
      monthlyDisclosure(for: product)
    case .annual:
      """
      Your subscription renews automatically at \(product.displayPrice)/year unless you \
      cancel at least 24 hours before the end of the current period. You can manage or \
      cancel it in your App Store settings.
      """
    case .lifetime:
      """
      One payment of \(product.displayPrice). This is not a subscription and nothing \
      renews. Pro stays on your account for as long as Town Crier runs.
      """
    }
  }

  private func monthlyDisclosure(for product: SubscriptionProduct) -> String {
    var disclosure = """
      Your subscription will automatically renew at \
      \(product.displayPrice)/month unless cancelled at least \
      24 hours before the end of the current period. You can \
      manage or cancel your subscription in your App Store settings.
      """

    if product.hasFreeTrial {
      disclosure = """
        Start with a \(product.trialDays)-day free trial. \
        After the trial, your subscription will automatically \
        renew at \(product.displayPrice)/month unless cancelled \
        at least 24 hours before the end of the current period. \
        You can manage or cancel your subscription in your \
        App Store settings.
        """
    }

    return disclosure
  }

  private func proProduct(for period: SubscriptionPeriod) -> SubscriptionProduct? {
    proOptions.first { $0.period == period }
  }

  private func initialProPeriod() -> SubscriptionPeriod {
    let preferred: SubscriptionPeriod
    if hasExternalLifetime {
      preferred = .lifetime
    } else if let entitlement = currentEntitlement, entitlement.tier == .pro {
      if entitlement.isLifetime {
        preferred = .lifetime
      } else {
        preferred = proOptions.first { $0.id == entitlement.productId }?.period ?? .annual
      }
    } else {
      preferred = .annual
    }
    guard let first = proOptions.first, !proOptions.contains(where: { $0.period == preferred })
    else { return preferred }
    return first.period
  }
}
