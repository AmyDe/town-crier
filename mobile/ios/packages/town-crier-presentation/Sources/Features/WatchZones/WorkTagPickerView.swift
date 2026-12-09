import SwiftUI
import TownCrierDomain

/// Picks the types of work a watch zone alerts about. Edits the editor's
/// in-memory selection only; the editor's Save persists it.
struct WorkTagPickerView: View {
  @ObservedObject var viewModel: WatchZoneEditorViewModel
  let catalog: WorkTagCatalog
  @State private var mode: WorkTagPickerMode

  init(
    viewModel: WatchZoneEditorViewModel,
    catalog: WorkTagCatalog,
    initialMode: WorkTagPickerMode
  ) {
    self.viewModel = viewModel
    self.catalog = catalog
    _mode = State(initialValue: initialMode)
  }

  var body: some View {
    List {
      Section {
        Text(
          "Use Town Crier to find leads. Pick the types of work you take on, "
            + "and we alert you only about matching planning applications. "
            + "Nothing picked means every application in this zone."
        )
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextSecondary)
        Picker("Mode", selection: $mode) {
          Text("Simple").tag(WorkTagPickerMode.simple)
          Text("Advanced").tag(WorkTagPickerMode.advanced)
        }
        .pickerStyle(.segmented)
        .accessibilityIdentifier("workTagPicker.modePicker")
      }

      switch mode {
      case .simple:
        simpleSection
      case .advanced:
        advancedSection
      }

      Section {
      } footer: {
        Text(
          "This applies to push alerts, emails and webhooks. "
            + "Work types are added automatically, "
            + "so some applications can be missed or wrongly sorted."
        )
        .font(TCTypography.caption)
        .foregroundStyle(Color.tcTextSecondary)
      }
    }
    .navigationTitle("Application filters")
    #if os(iOS)
      .navigationBarTitleDisplayMode(.inline)
    #endif
    .toolbar {
      ToolbarItem(placement: .primaryAction) {
        Button("Clear all") { viewModel.workSelection.clear() }
          .disabled(viewModel.workSelection.isEmpty)
          .accessibilityIdentifier("workTagPicker.clearAll")
      }
    }
  }

  private var simpleSection: some View {
    Section {
      ForEach(catalog.groups, id: \.key) { group in
        let isSelected = viewModel.workSelection.groups.contains(group.key)
        pickerRow(
          title: group.label,
          detail: WorkTagPickerCopy.groupDetail(for: group, tags: catalog.tags),
          isSelected: isSelected,
          isLocked: false
        ) {
          viewModel.workSelection.toggleGroup(group.key)
        }
        .accessibilityIdentifier("workTagPicker.group.\(group.key)")
      }
    } footer: {
      let extra = viewModel.workSelection.uncoveredTagCount(in: catalog)
      if extra > 0 {
        Text(
          "Plus \(extra) specific \(extra == 1 ? "type" : "types") of work. "
            + "Switch to Advanced to change \(extra == 1 ? "it" : "them")."
        )
        .font(TCTypography.caption)
        .foregroundStyle(Color.tcTextSecondary)
      }
    }
  }

  private var advancedSection: some View {
    Section {
      ForEach(catalog.tags, id: \.key) { tag in
        let selection = viewModel.workSelection
        let locked = selection.isLocked(tag: tag.key, in: catalog)
        let fromLabels = selection.lockingGroupLabels(tag: tag.key, in: catalog)
        pickerRow(
          title: tag.label,
          detail: WorkTagPickerCopy.tagDetail(key: tag.key, lockedBy: locked ? fromLabels : nil),
          isSelected: locked || selection.tags.contains(tag.key),
          isLocked: locked
        ) {
          viewModel.workSelection.toggleTag(tag.key, in: catalog)
        }
        .accessibilityIdentifier("workTagPicker.tag.\(tag.key)")
      }
    }
  }

  private func pickerRow(
    title: String,
    detail: String?,
    isSelected: Bool,
    isLocked: Bool,
    action: @escaping () -> Void
  ) -> some View {
    Button(action: action) {
      HStack(spacing: TCSpacing.medium) {
        Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
          .font(TCTypography.body)
          .imageScale(.large)
          .foregroundStyle(isSelected && !isLocked ? Color.tcAmber : Color.tcTextTertiary)
          .accessibilityHidden(true)
        VStack(alignment: .leading, spacing: TCSpacing.extraSmall) {
          Text(title)
            .font(TCTypography.body)
            .foregroundStyle(Color.tcTextPrimary)
          if let detail {
            Text(detail)
              .font(TCTypography.caption)
              .foregroundStyle(Color.tcTextSecondary)
              .lineLimit(1)
              .truncationMode(.tail)
          }
        }
        Spacer(minLength: 0)
      }
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .disabled(isLocked)
    .accessibilityAddTraits(isSelected ? .isSelected : [])
  }
}

/// Detail lines for picker rows.
enum WorkTagPickerCopy {
  static let otherKey = "other"
  static let otherDetail = "Anything that does not fit our other types."

  static func groupDetail(for group: WorkTagGroup, tags: [WorkTag]) -> String {
    if group.key == otherKey { return otherDetail }
    let labels = Dictionary(uniqueKeysWithValues: tags.map { ($0.key, $0.label) })
    return group.tags.compactMap { labels[$0] }.joined(separator: ", ")
  }

  static func tagDetail(key: String, lockedBy groupLabels: [String]?) -> String? {
    if let groupLabels { return "From \(groupLabels.joined(separator: ", "))" }
    return key == otherKey ? otherDetail : nil
  }
}
