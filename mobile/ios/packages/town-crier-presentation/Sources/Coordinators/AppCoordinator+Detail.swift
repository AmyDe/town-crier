import Foundation
import TownCrierDomain

/// Application-detail presentation, split out of `AppCoordinator` for the file-length limit.
extension AppCoordinator {
  /// Presents the detail sheet synchronously from a row payload, skipping the per-id fetch.
  /// The detail view model still runs `refresh()` to keep saved-row snapshots fresh on the server.
  func showApplicationDetail(_ application: PlanningApplication) {
    isDetailApplicationAnonymous = false
    detailApplication = application
  }

  /// Anonymous variant of ``showApplicationDetail(_:)-(PlanningApplication)``: no network call,
  /// and the detail view model hides Save, skips saved-state and refreshes via the by-slug read.
  public func showAnonymousApplicationDetail(_ application: PlanningApplication) {
    isDetailApplicationAnonymous = true
    detailApplication = application
  }

  func showApplicationDetail(_ id: PlanningApplicationId) {
    // Cancel any in-flight detail load so rapid taps collapse to a single
    // presentation instead of overlapping tasks each mutating `detailApplication`.
    pendingDetailLoad?.cancel()
    pendingDetailLoad = Task { [weak self] in
      guard let self else { return }
      do {
        let application = try await repository.fetchApplication(by: id)
        // Cancellation doesn't interrupt a non-cooperative `await`, so a
        // superseded fetch must not stomp the latest tap's mutation.
        guard !Task.isCancelled else { return }
        isDetailApplicationAnonymous = false
        detailApplication = application
      } catch let domainError as DomainError {
        guard !Task.isCancelled else { return }
        deepLinkError = domainError
      } catch {
        guard !Task.isCancelled else { return }
        deepLinkError = .unexpected(error.localizedDescription)
      }
    }
  }

  /// Resolves an inbound share Universal Link `/a/{authoritySlug}/{ref...}` into the detail screen.
  /// Signed-out users go through the anonymous by-slug repository, because the authed client throws
  /// `sessionExpired` with no session; signed-in users keep the authed path. `linkCode` goes only on
  /// the anonymous read so the code is never tied to an account in the logs.
  func showApplicationDetail(bySlug authoritySlug: String, ref: String, linkCode: String? = nil) {
    pendingDetailLoad?.cancel()
    pendingDetailLoad = Task { [weak self] in
      guard let self else { return }
      let isAnonymous = await authService.currentSession() == nil
      do {
        let application: PlanningApplication
        if isAnonymous, let anonymousApplicationDetailRepository {
          application = try await anonymousApplicationDetailRepository.fetchApplication(
            bySlug: authoritySlug, ref: ref, linkCode: linkCode)
        } else {
          application = try await repository.fetchApplication(bySlug: authoritySlug, ref: ref)
        }
        guard !Task.isCancelled else { return }
        isDetailApplicationAnonymous = isAnonymous && anonymousApplicationDetailRepository != nil
        detailApplication = application
      } catch let domainError as DomainError {
        guard !Task.isCancelled else { return }
        deepLinkError = domainError
      } catch {
        guard !Task.isCancelled else { return }
        deepLinkError = .unexpected(error.localizedDescription)
      }
    }
  }

  /// Test-only synchronisation: await the most recent
  /// `showApplicationDetail` fetch.
  public func waitForPendingDetailLoad() async {
    await pendingDetailLoad?.value
  }

  /// Builds the detail sheet's view model. When ``isDetailApplicationAnonymous`` is set it has no
  /// Save/saved-state and refreshes via the by-slug read; falls back to authed if no anonymous
  /// repository was injected.
  public func makeApplicationDetailViewModel(
    application: PlanningApplication
  ) -> ApplicationDetailViewModel {
    let viewModel: ApplicationDetailViewModel
    if isDetailApplicationAnonymous, let anonymousApplicationDetailRepository {
      viewModel = ApplicationDetailViewModel(
        application: application,
        anonymousApplicationDetailRepository: anonymousApplicationDetailRepository,
        shareEventReporter: shareEventReporter
      )
    } else {
      viewModel = ApplicationDetailViewModel(
        application: application,
        savedApplicationRepository: savedApplicationRepository,
        planningApplicationRepository: repository,
        shareEventReporter: shareEventReporter
      )
    }
    viewModel.onDismiss = { [weak self] in
      self?.detailApplication = nil
    }
    viewModel.onOpenPortal = { [weak self] _ in
      self?.reviewPromptTracker?.record(.tappedPortal)
    }
    viewModel.onSaved = { [weak self] in
      self?.reviewPromptTracker?.record(.savedApplication)
    }
    viewModel.onRequestAuthentication = { [weak self] screen in
      self?.onRequestAuthentication?(screen)
    }
    return viewModel
  }
}
