import SwiftUI

/// The anonymous (pre-signup) tab shell, parallel to the
/// authenticated `MainTabView` (`town-crier-app/Sources/MainTabView.swift`):
/// four tabs — Applications, Map, Zones, Settings.
/// No Saved tab: saving is account-bound.
///
/// The persistent ``AccountCTABanner`` appears over Applications and Map via
/// `View.accountCTABanner(onCreateAccount:onSignIn:)`, applied inside each
/// tab's own content, never on this `TabView` (see `accountCTABanner`).
/// It is omitted on Settings and Zones, which already carry their own
/// sign-up CTAs.
public struct AnonymousMainTabView: View {
  @ObservedObject var coordinator: AnonymousBrowseCoordinator

  public init(coordinator: AnonymousBrowseCoordinator) {
    self.coordinator = coordinator
  }

  public var body: some View {
    TabView(selection: $coordinator.selectedTab) {
      applicationsTab
      mapTab
      zonesTab
      settingsTab
    }
    .tint(Color.tcAmber)
  }

  // MARK: - Tabs

  @ViewBuilder
  private var applicationsTab: some View {
    NavigationStack {
      if let listViewModel = coordinator.makeApplicationListViewModel() {
        AnonymousApplicationListView(viewModel: listViewModel)
          .accountCTABanner(
            onCreateAccount: { coordinator.requestAuthentication(startingAt: .signUp) },
            onSignIn: { coordinator.requestAuthentication(startingAt: .logIn) }
          )
      }
    }
    .tabItem {
      Label("Applications", systemImage: "doc.text.magnifyingglass")
    }
    .tag(AnonymousBrowseCoordinator.Tab.applications)
  }

  @ViewBuilder
  private var mapTab: some View {
    // Full-bleed: no nav title, no nav bar — the tab bar already
    // says "Map". Nothing else is nav-bar-anchored on this screen; the CTA
    // banner is a bottom `safeAreaInset` applied inside `AnonymousMapView`'s
    // own content, unaffected by hiding the bar above it.
    NavigationStack {
      if let mapViewModel = coordinator.mapViewModel {
        AnonymousMapView(viewModel: mapViewModel)
          #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
          #endif
          .accountCTABanner(
            onCreateAccount: { coordinator.requestAuthentication(startingAt: .signUp) },
            onSignIn: { coordinator.requestAuthentication(startingAt: .logIn) }
          )
      }
    }
    .tabItem {
      Label("Map", systemImage: "map")
    }
    .tag(AnonymousBrowseCoordinator.Tab.map)
  }

  @ViewBuilder
  private var zonesTab: some View {
    NavigationStack {
      DeviceLocalZoneListView(viewModel: coordinator.makeDeviceLocalZoneListViewModel())
    }
    .tabItem {
      Label("Zones", systemImage: "mappin.and.ellipse")
    }
    .tag(AnonymousBrowseCoordinator.Tab.zones)
  }

  private var settingsTab: some View {
    NavigationStack {
      AnonymousSettingsView(
        viewModel: coordinator.makeSettingsViewModel(),
        onCreateAccount: { coordinator.requestAuthentication(startingAt: .signUp) },
        onSignIn: { coordinator.requestAuthentication(startingAt: .logIn) },
        onPrivacyPolicy: { coordinator.showPrivacyPolicy() },
        onTermsOfService: { coordinator.showTermsOfService() },
        onRateApp: { coordinator.requestRateApp() }
      )
    }
    .tabItem {
      Label("Settings", systemImage: "gearshape")
    }
    .tag(AnonymousBrowseCoordinator.Tab.settings)
  }
}
