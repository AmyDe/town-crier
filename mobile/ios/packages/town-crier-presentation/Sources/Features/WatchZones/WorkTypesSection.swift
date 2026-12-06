import SwiftUI
import TownCrierDomain

/// The "Types of work" row of the watch zone editor. Pro opens the picker.
/// Other tiers open the subscription plans.
struct WorkTypesSection: View {
  @ObservedObject var viewModel: WatchZoneEditorViewModel
  @State private var isPickerPresented = false

  var body: some View {
    Section {
      Button(action: tapRow) {
        HStack(spacing: TCSpacing.small) {
          Text("Types of work")
            .foregroundStyle(Color.tcTextPrimary)
          Spacer(minLength: 0)
          Text(viewModel.workFilterRowValue)
            .foregroundStyle(Color.tcTextSecondary)
          Image(systemName: viewModel.isWorkFilterLocked ? "lock.fill" : "chevron.right")
            .font(TCTypography.caption)
            .foregroundStyle(viewModel.isWorkFilterLocked ? Color.tcAmber : Color.tcTextTertiary)
            .accessibilityHidden(true)
        }
        .contentShape(Rectangle())
      }
      .buttonStyle(.plain)
      .accessibilityIdentifier("watchZoneEditor.workTypesRow")
      .accessibilityHint(
        viewModel.isWorkFilterLocked ? "Opens subscription plans" : "Opens the types of work picker"
      )
      .navigationDestination(isPresented: $isPickerPresented) {
        if let catalog = viewModel.catalog {
          WorkTagPickerView(
            viewModel: viewModel,
            catalog: catalog,
            initialMode: viewModel.workSelection.initialMode(in: catalog)
          )
        }
      }
    } header: {
      Text("Types of work")
    } footer: {
      if let footer = viewModel.workFilterFooter {
        Text(footer)
          .font(TCTypography.caption)
          .foregroundStyle(Color.tcTextSecondary)
      }
    }
  }

  private func tapRow() {
    if viewModel.isWorkFilterLocked {
      viewModel.viewPlans()
    } else if viewModel.catalog != nil {
      isPickerPresented = true
    } else if viewModel.catalogState == .failed {
      Task { isPickerPresented = await viewModel.retryCatalog() }
    }
  }
}
