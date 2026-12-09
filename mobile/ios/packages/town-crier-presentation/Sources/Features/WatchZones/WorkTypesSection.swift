import SwiftUI
import TownCrierDomain

struct WorkTypesSection: View {
  @ObservedObject var viewModel: WatchZoneEditorViewModel

  var body: some View {
    Section {
      Button {
        Task { await viewModel.tapWorkTypesRow() }
      } label: {
        HStack(spacing: TCSpacing.small) {
          Text(WorkTagPickerCopy.title)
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
        viewModel.isWorkFilterLocked ? "Opens subscription plans" : WorkTagPickerCopy.openHint
      )
    } header: {
      Text(WorkTagPickerCopy.title)
    } footer: {
      if let footer = viewModel.workFilterFooter {
        Text(footer)
          .font(TCTypography.caption)
          .foregroundStyle(Color.tcTextSecondary)
      }
    }
  }
}

extension View {
  /// Pushes the work type picker. Attach it outside the `Form`, since
  /// `navigationDestination` is ignored inside lazy containers.
  func workTagPickerDestination(viewModel: WatchZoneEditorViewModel) -> some View {
    navigationDestination(
      isPresented: Binding(
        get: { viewModel.isWorkTagPickerPresented },
        set: { viewModel.isWorkTagPickerPresented = $0 }
      )
    ) {
      if let catalog = viewModel.catalog {
        WorkTagPickerView(
          viewModel: viewModel,
          catalog: catalog,
          initialMode: viewModel.workSelection.initialMode(in: catalog)
        )
      }
    }
  }
}
