# Compose UI (reference)

Read when writing any composable, screen, UiState, or ViewModel-to-UI wiring. Follow the official Compose API guidelines; the shapes below are how they land in this codebase. For every visual decision — colors, type, spacing, components — consult the `design-language` skill first; this file covers structure, not styling.

## The screen pattern: Route + Screen

Every destination splits into a thin stateful *Route* and a stateless, previewable *Screen*:

```kotlin
@Composable
public fun WatchZonesRoute(
    viewModel: WatchZoneListViewModel,
    onZoneSelected: (WatchZone) -> Unit,
    onAddZone: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    WatchZoneListScreen(
        state = state,
        onZoneSelected = onZoneSelected,
        onDeleteZone = viewModel::deleteZone,
        onAddZoneClick = onAddZone,
        modifier = modifier,
    )
}
```

(Trimmed to the shape; the real signature has more callbacks.)

- State flows down as immutable parameters; events flow up as lambdas. The Screen knows nothing about ViewModels, navigation or repositories, which is what makes it previewable.
- Navigation lambdas are supplied by the `*NavGraph.kt` files in `:app`. **ViewModels never navigate.**
- `collectAsStateWithLifecycle()`, not `collectAsState()`, so collection stops when the UI is backgrounded.

## Routes and screen arguments

Destinations are type-safe `@Serializable` objects and classes. No hand-rolled route strings.

**Routes carry ids only.** A screen may show a seed from an in-memory holder, and must load by id when it is absent. Never flatten an entity into route arguments: any field somebody forgets is written back as empty.

```kotlin
@Serializable
internal data class WatchZoneEditorDestination(
    val zoneId: String? = null,
)

internal fun NavGraphBuilder.watchZonesNavGraph(shell: Shell) {
    composable<WatchZoneEditorDestination> { entry -> WatchZoneEditorContent(entry, shell) }
}
```

`WatchZoneEditorContent` takes the seed from `shell.entities` and loads by id through `RouteEntityViewModel` when it is absent.

Use `rememberSaveable` or `SavedStateHandle` for user input that must survive process death (form text, drawn points, wizard step).

## UiState modelling

One immutable `UiState` type per screen, exposed as a single `StateFlow`:

- **Flat data class** when aspects overlap (content while loading, an error over content): `WatchZoneListUiState(zones, isLoading, error, ...)`.
- **Sealed interface** when states are mutually exclusive by design, rendered with an exhaustive `when`.
- Fields hold what the Screen renders. No `MutableState`, no lambdas, no ViewModel references.
- **User-facing text is a resource** in `presentation/src/main/res/values/strings_<feature>.xml`; `strings.xml` holds what two features share. UiState carries the `DomainError` (or a `@StringRes` id) and the presentation layer maps it with `userCopy()`. ViewModels and domain code never hold English copy.

## Loading, errors, empty

- **Reload on every appearance** (`LaunchedEffect` in the destination) with an in-flight guard in the ViewModel. Keep current content on screen while reloading. Do not add a load-once flag that skips the reload. `hasLoaded` in the list UiStates only keeps an empty result on screen while it is read again.
- **Render every error, with retry.** A Screen that receives `state.error` must show it. Check it before the empty state, so a failed load never reads as "nothing here". `DomainError.isRetryable` says whether to offer retry.
- A switch of zone or filter sets the loading state, so no false empty state flashes.
- **Use the shared states** in `designsystem/components`: `EmptyState`, `ErrorState`, `ListSkeleton`, `CardSkeleton`, `MapSkeleton`. A masthead or filter row goes in their `header` slot, so that it scrolls with them.
- **Account change:** ViewModels, coordinators and the back stack must not carry one account's state into the next.

## Forms, controls and accessibility

- A form or wizard step is a `FormColumn` (scrolls, clears the keyboard, 600dp wide at most). A map inside one takes `Modifier.holdsFormScroll()`. Other screens cap their width with `Modifier.contentWidth()`.
- Use `ToggleRow` or `GatedToggle` for a switch, `SectionHeader` for a group title and `CapsuleChip` for a choice. They carry the role and the spoken label.
- Touch targets are at least 48dp (`TownCrierSpacing.xxl`).

## Composable API rules (the ones that get violated)

- PascalCase noun names (`StatusBadge`, not `renderStatusBadge`); a composable either **emits UI or returns a value, never both**.
- `modifier: Modifier = Modifier` is the **first optional parameter** of every public composable that emits UI, and it is applied exactly once, to the root layout. Accepting no modifier makes a component un-composable into new layouts; applying it twice duplicates padding/click areas.
- Parameter order: required data first, then `modifier: Modifier = Modifier` leading the optionals, then the remaining optional params, then trailing content lambdas (slot APIs). Variable content is a `@Composable () -> Unit` slot, not a boolean-and-string parameter explosion.
- Hoist state: components take `value` + `onValueChange`, they don't own state internally. `remember` internal state only for genuinely internal, throwaway UI mechanics (e.g. ripple, scroll positions via `rememberLazyListState`).
- `remember(key)` and `LaunchedEffect(key)` keys must include everything the computation reads — a stale-key bug is a stale-UI bug. `rememberSaveable` for anything that must survive process death (text input drafts).
- Lazy lists always set stable `key = { it.id.value }` — without keys, deletion animations and scroll anchoring silently break.

## Theming

- Everything renders inside `TownCrierTheme(appearance = ...)`, which maps the Town Crier tokens onto a Material 3 `ColorScheme` and exposes extended tokens (status colours, `amberMuted`, `overlay`, `textTertiary`) via `TownCrierTheme.colors`. Spacing and radius come from `TownCrierSpacing` and `TownCrierRadius`. **Never a raw hex, never a hardcoded dp for a token that exists.** Token values are in the `design-language` skill.
- `colorScheme()` in `Theme.kt` sets every Material 3 colour role, and `ColorRoleTest` fails if a library upgrade adds one that is not set.
- Dynamic color is off by design; don't wire `dynamicColorScheme`.

## Previews

Every significant Screen and design-system component gets previews with realistic sample data, in at least light and dark. Preview data is `private` in the main source set (previews cannot see test or `testFixtures` source sets); keep samples small and accept the duplication:

```kotlin
@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun WatchZoneListScreenPreview() {
    TownCrierTheme {
        WatchZoneListScreen(state = WatchZoneListUiState(zones = listOf(previewHomeZone)), /* callbacks = {} */)
    }
}
```

Previews do not replace the live check. Navigation, permissions, deep links and layout at large font sizes are verified on the emulator via mobile-mcp.

## Performance notes (worry in this order)

1. Correct state reads: read state as late/deep as possible so recomposition scopes stay small.
2. Immutable parameters: data classes of `val`s and read-only collections. With the current Compose compiler (strong skipping, default since Kotlin 2.0.20) skippability comes from instance equality, so `List` fields are fine; don't chase `@Stable`/`@Immutable` annotations or `kotlinx-collections-immutable` until a measured problem exists.
3. `derivedStateOf` only when deriving cheaper-changing state from something that changes often (scroll position → "show scroll-to-top affordance" boolean class of problem).

Premature recomposition golf is a smell; broken-by-design state (mutable lists in state, missing keys) is the actual failure mode to prevent.
