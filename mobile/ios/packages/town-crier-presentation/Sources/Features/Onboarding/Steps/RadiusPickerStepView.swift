import SwiftUI

/// Radius selection step — user picks how far around their postcode to monitor.
///
/// Uses the same `Slider` paradigm as `WatchZoneEditorView`, bounded at the
/// tier's maximum radius so a free user cannot exceed their 2 km cap by
/// construction.
///
/// Wrapped in a `ScrollView` because the step can stack the radius control,
/// upsell chip, custom-shape card and large-radius warning; `OnboardingView`
/// gives it the full remaining height so overflow scrolls rather than clips.
struct RadiusPickerStepView: View {
  @ObservedObject var viewModel: OnboardingViewModel

  var body: some View {
    ScrollView {
      VStack(spacing: TCSpacing.large) {
        Text("How far?")
          .font(TCTypography.displaySmall)
          .foregroundStyle(Color.tcTextPrimary)

        Text("Choose a radius around your postcode to monitor for planning applications.")
          .font(TCTypography.body)
          .foregroundStyle(Color.tcTextSecondary)
          .multilineTextAlignment(.center)

        radiusControl

        if !viewModel.canDrawCustomShape {
          CustomShapeUpsellCard {
            viewModel.requestCustomShapeUpgrade()
          }
        } else {
          // Re-entry for an already-entitled user who backed out of the drawing
          // step; the upsell card above only shows pre-purchase.
          CustomShapeAvailableCard {
            viewModel.selectCustomShape()
          }
        }

        if viewModel.canUnlockLargerRadius {
          UnlockLargerZonesChip {
            viewModel.requestLargerRadiusUpgrade()
          }
        }

        if viewModel.showsLargeZoneWarning {
          LargeZoneWarningView()
        }

        PrimaryButton("Continue") {
          viewModel.confirmRadius()
        }

        Button("Back") {
          viewModel.goBack()
        }
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextSecondary)
      }
      .padding(TCSpacing.extraLarge)
      .frame(maxWidth: .infinity)
    }
  }

  private var radiusControl: some View {
    VStack(alignment: .leading, spacing: TCSpacing.small) {
      Text(formatRadius(viewModel.selectedRadiusMetres))
        .font(TCTypography.bodyEmphasis)
        .foregroundStyle(Color.tcTextPrimary)
        .frame(maxWidth: .infinity, alignment: .center)

      Slider(
        value: $viewModel.selectedRadiusMetres,
        in: 100...viewModel.maxRadiusMetres,
        step: 100
      )
      .tint(Color.tcAmber)
      .accessibilityLabel("Radius")
      .accessibilityValue(formatRadius(viewModel.selectedRadiusMetres))

      HStack {
        Text(formatRadius(100))
        Spacer()
        Text(formatRadius(viewModel.maxRadiusMetres))
      }
      .font(TCTypography.caption)
      .foregroundStyle(Color.tcTextSecondary)
    }
  }

}
