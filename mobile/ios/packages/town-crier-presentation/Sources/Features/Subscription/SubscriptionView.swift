import SwiftUI
import TownCrierDomain

#if os(iOS)
  import StoreKit
#endif

/// Subscription paywall displaying products, purchase buttons, and App Store disclosures.
public struct SubscriptionView: View {
  @StateObject private var viewModel: SubscriptionViewModel

  public init(viewModel: SubscriptionViewModel) {
    _viewModel = StateObject(wrappedValue: viewModel)
  }

  public var body: some View {
    ScrollView {
      VStack(spacing: TCSpacing.large) {
        headerSection

        if viewModel.isLoading {
          ProgressView()
            .padding(.top, TCSpacing.extraLarge)
        } else if let error = viewModel.error {
          errorSection(error)
        } else {
          if let notice = viewModel.paymentNotice {
            PaymentNotice(text: notice)
          }
          if let message = viewModel.purchasePendingMessage {
            pendingPurchaseBanner(message)
          }
          productsSection
          restoreSection
        }

        // Always visible — App Store Guideline 3.1.2(c) requires functional
        // Privacy Policy and Terms of Use links on the paywall itself, even
        // when products fail to load.
        legalLinksFooter
      }
      .padding(.horizontal, TCSpacing.medium)
      .padding(.top, TCSpacing.extraLarge)
      .padding(.bottom, TCSpacing.large)
    }
    .background(Color.tcBackground)
    .task { await viewModel.loadProducts() }
    .sheet(item: $viewModel.presentedLegalDocument) { documentType in
      NavigationStack {
        LegalDocumentView(viewModel: LegalDocumentViewModel(documentType: documentType))
      }
    }
    .alert(
      SubscriptionViewModel.cancelPromptTitle,
      isPresented: $viewModel.isCancelSubscriptionPromptPresented
    ) {
      Button(SubscriptionViewModel.cancelPromptManageButtonTitle) {
        viewModel.showManageSubscriptions()
      }
      Button(SubscriptionViewModel.cancelPromptDismissButtonTitle, role: .cancel) {}
    } message: {
      Text(SubscriptionViewModel.cancelPromptMessage)
    }
    .alert(
      SubscriptionViewModel.transactionClaimedAlertTitle,
      isPresented: $viewModel.isTransactionClaimedAlertPresented
    ) {
      Button(SubscriptionViewModel.transactionClaimedAlertButtonTitle) {}
    } message: {
      Text(SubscriptionViewModel.transactionClaimedAlertMessage)
    }
    #if os(iOS)
      .manageSubscriptionsSheet(
        isPresented: $viewModel.isManageSubscriptionsPresented.dispatchingSetOnMain()
      )
    #endif
  }

  // MARK: - Header

  private var headerSection: some View {
    VStack(spacing: TCSpacing.small) {
      Image(systemName: "bell.badge.fill")
        .font(TCTypography.displayLarge)
        .foregroundStyle(Color.tcAmber)

      Text("Upgrade Town Crier")
        .font(TCTypography.displayLarge)
        .foregroundStyle(Color.tcTextPrimary)

      Text("Get more from your planning alerts")
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextSecondary)
    }
    .multilineTextAlignment(.center)
  }

  // MARK: - Products

  private var productsSection: some View {
    VStack(spacing: TCSpacing.medium) {
      ForEach(viewModel.personalProducts, id: \.id) { product in
        personalCard(product)
      }

      if let selected = viewModel.selectedProProduct {
        proCard(selected)
      }
    }
  }

  private func personalCard(_ product: SubscriptionProduct) -> some View {
    VStack(alignment: .leading, spacing: TCSpacing.small) {
      HStack {
        VStack(alignment: .leading, spacing: TCSpacing.extraSmall) {
          Text(product.displayName)
            .font(TCTypography.headline)
            .foregroundStyle(Color.tcTextPrimary)

          Text(viewModel.priceLine(for: product))
            .font(TCTypography.body)
            .foregroundStyle(Color.tcTextSecondary)
        }

        Spacer()

        if product.hasFreeTrial {
          trialBadge(days: product.trialDays)
        }
      }

      featureList(for: product)
        .padding(.top, TCSpacing.extraSmall)
        .padding(.bottom, TCSpacing.small)

      if viewModel.showsPurchaseButtons {
        if viewModel.isCurrentProduct(product) {
          currentPlanLabel
        } else {
          purchaseButton(for: product)
        }
      }

      disclosure(for: product)
    }
    .padding(TCSpacing.medium)
    .background(Color.tcSurface)
    .clipShape(RoundedRectangle(cornerRadius: TCCornerRadius.medium))
  }

  private func proCard(_ selected: SubscriptionProduct) -> some View {
    VStack(alignment: .leading, spacing: TCSpacing.small) {
      Text(selected.tier.rawValue.capitalized)
        .font(TCTypography.headline)
        .foregroundStyle(Color.tcTextPrimary)

      if viewModel.proOptions.count > 1 {
        periodPicker
      }

      HStack(alignment: .top) {
        VStack(alignment: .leading, spacing: TCSpacing.extraSmall) {
          Text(viewModel.priceLine(for: selected))
            .font(TCTypography.body)
            .foregroundStyle(Color.tcTextSecondary)

          if selected.period == .annual, let subLine = viewModel.annualSubLine {
            Text(subLine)
              .font(TCTypography.caption)
              .foregroundStyle(Color.tcTextSecondary)
          }
        }

        Spacer()

        if selected.hasFreeTrial {
          trialBadge(days: selected.trialDays)
        }

        if selected.period == .annual, let savings = viewModel.annualSavingsBadge {
          badge(savings)
        }
      }

      featureList(for: selected)
        .padding(.top, TCSpacing.extraSmall)
        .padding(.bottom, TCSpacing.small)

      if viewModel.showsPurchaseButtons, !viewModel.isCurrentProduct(selected) {
        purchaseButton(for: selected)
      } else {
        currentPlanLabel
      }

      disclosure(for: selected)
    }
    .padding(TCSpacing.medium)
    .background(Color.tcSurface)
    .clipShape(RoundedRectangle(cornerRadius: TCCornerRadius.medium))
  }

  private var periodPicker: some View {
    Picker("Pro plan", selection: $viewModel.selectedProPeriod) {
      ForEach(viewModel.proOptions, id: \.id) { option in
        Text(option.period.pickerTitle).tag(option.period)
      }
    }
    .pickerStyle(.segmented)
  }

  private func disclosure(for product: SubscriptionProduct) -> some View {
    Text(viewModel.subscriptionDisclosure(for: product))
      .font(TCTypography.caption)
      .foregroundStyle(Color.tcTextTertiary)
  }

  private func featureList(for product: SubscriptionProduct) -> some View {
    VStack(alignment: .leading, spacing: TCSpacing.small) {
      ForEach(product.tier.featureHighlights, id: \.self) { feature in
        Label {
          Text(feature)
            .font(TCTypography.body)
            .foregroundStyle(Color.tcTextPrimary)
            .fixedSize(horizontal: false, vertical: true)
        } icon: {
          Image(systemName: "checkmark.circle.fill")
            .font(TCTypography.body)
            .foregroundStyle(Color.tcAmber)
        }
      }
    }
    .frame(maxWidth: .infinity, alignment: .leading)
  }

  private func trialBadge(days: Int) -> some View {
    badge("\(days)-day free trial")
  }

  private func badge(_ text: String) -> some View {
    Text(text)
      .font(TCTypography.captionEmphasis)
      .foregroundStyle(Color.tcStatusPermitted)
      .padding(.horizontal, TCSpacing.small)
      .padding(.vertical, TCSpacing.extraSmall)
      .background(Color.tcStatusPermitted.opacity(0.15))
      .clipShape(Capsule())
  }

  private func purchaseButton(for product: SubscriptionProduct) -> some View {
    PrimaryButton {
      Task { await viewModel.purchase(productId: product.id) }
    } label: {
      if viewModel.isPurchasing {
        ProgressView()
          .tint(Color.tcTextOnAccent)
      } else {
        Text(viewModel.purchaseButtonTitle(for: product))
      }
    }
    .disabled(viewModel.isPurchasing)
  }

  private var currentPlanLabel: some View {
    HStack {
      Image(systemName: "checkmark.circle.fill")
        .foregroundStyle(Color.tcStatusPermitted)
      Text("Current plan")
        .font(TCTypography.bodyEmphasis)
        .foregroundStyle(Color.tcStatusPermitted)
    }
    .frame(maxWidth: .infinity)
    .frame(minHeight: 44)
  }

  // MARK: - Restore

  private var restoreSection: some View {
    Button {
      Task { await viewModel.restorePurchases() }
    } label: {
      if viewModel.isRestoring {
        ProgressView()
      } else {
        Text("Restore Purchases")
          .font(TCTypography.body)
          .foregroundStyle(Color.tcAmber)
      }
    }
    .disabled(viewModel.isRestoring)
    .padding(.top, TCSpacing.small)
  }

  // MARK: - Legal

  private var legalLinksFooter: some View {
    HStack(spacing: TCSpacing.extraSmall) {
      legalLink("Privacy Policy") { viewModel.showLegalDocument(.privacyPolicy) }

      Text("·")
        .font(TCTypography.caption)
        .foregroundStyle(Color.tcTextTertiary)

      legalLink("Terms of Use") { viewModel.showLegalDocument(.termsOfService) }
    }
    .frame(minHeight: 44)
  }

  private func legalLink(_ title: String, action: @escaping () -> Void) -> some View {
    Button(action: action) {
      Text(title)
        .font(TCTypography.caption)
        .foregroundStyle(Color.tcAmber)
    }
  }

  // MARK: - Pending purchase

  private func pendingPurchaseBanner(_ message: String) -> some View {
    HStack(alignment: .top, spacing: TCSpacing.small) {
      Image(systemName: "clock.fill")
        .foregroundStyle(Color.tcStatusPending)
        .accessibilityHidden(true)

      Text(message)
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextPrimary)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
    .padding(TCSpacing.medium)
    .background(Color.tcStatusPending.opacity(0.15))
    .clipShape(RoundedRectangle(cornerRadius: TCCornerRadius.medium))
    .accessibilityElement(children: .combine)
  }

  // MARK: - Error

  private func errorSection(_ error: DomainError) -> some View {
    VStack(spacing: TCSpacing.medium) {
      Image(systemName: "exclamationmark.triangle")
        .font(TCTypography.displayLarge)
        .foregroundStyle(Color.tcTextTertiary)

      Text("Something went wrong")
        .font(TCTypography.headline)
        .foregroundStyle(Color.tcTextPrimary)

      Text("Unable to load subscription options. Please try again.")
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextSecondary)
        .multilineTextAlignment(.center)

      PrimaryButton("Try Again") {
        Task { await viewModel.loadProducts() }
      }
    }
    .padding(.top, TCSpacing.large)
  }
}
