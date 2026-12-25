# Town Crier — Android

Native Android client (Kotlin + Jetpack Compose). The plan for parity with iOS and the
Play launch is [GH#1584](https://github.com/AmyDe/town-crier/issues/1584). iOS at HEAD
is the source of truth for behaviour; the Go API code and the iOS repositories are the
wire contract.

The module split mirrors the iOS packages (`:domain` / `:data` / `:presentation` /
`:app`): `:domain` has zero Android dependencies, `:data` and `:presentation` both
depend on `:domain` only (`:presentation` may **never** depend on `:data`), and `:app`
is the sole composition root that sees everything. See the `android-coding-standards`
Claude skill (`.claude/skills/android-coding-standards/`) for the architecture, testing
and style rules.

## Toolchain setup (one-time, per Mac)

```bash
brew install --cask temurin@21 android-commandlinetools
yes | sdkmanager --licenses
sdkmanager --install "platform-tools" "platforms;android-36" "build-tools;35.0.0" \
  "emulator" "system-images;android-36;google_apis;arm64-v8a"
avdmanager create avd -n towncrier -k "system-images;android-36;google_apis;arm64-v8a" -d pixel_7
```

Environment (add to `~/.zshrc` or equivalent):

```bash
export ANDROID_HOME="$HOME/Library/Android/sdk"   # or the brew cask location, e.g.
                                                    # /opt/homebrew/share/android-commandlinetools
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
```

Use `google_apis` system images, **not** `google_apis_playstore` — Play images block
`adb root` and are only needed for on-device Play Billing, which license testers on
real devices already cover.

The build itself needs **Java 21** on `JAVA_HOME` when invoking Gradle — this project
pins Kotlin's `jvmToolchain` to 21, and (see "Toolchain pins" below) the Gradle/AGP
combination in use here is incompatible with newer JDKs as the Gradle daemon's own
launcher JVM:

```bash
export JAVA_HOME=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home
```

## Build & test

Run from `mobile/android/`:

```bash
./gradlew test                       # All JVM unit tests, every module
./gradlew ktlintFormat                # Auto-format (run before committing)
./gradlew ktlintCheck detekt          # Lint + static analysis — CI-blocking
./gradlew :app:assembleDevDebug       # Debug build, dev flavor (emulator work)
./gradlew :app:bundleProdRelease      # Release bundle, prod flavor (needs MAPS_API_KEY)
```

The pre-flight gate for any change here: `ktlintFormat`, then
`test ktlintCheck detekt :app:assembleDevDebug` all green, with `JAVA_HOME` set to
Temurin 21 and a UTF-8 `LANG`. PR Gate runs the same Gradle tasks apart from
`ktlintFormat`.

### Non-interactive/CI-like sessions: set LANG before invoking Gradle

If `./gradlew test` (or `compileDebugUnitTestKotlin`) fails with
`java.nio.file.InvalidPathException: Malformed input or input contains unmappable
characters`, the shell's locale is the cause, not the test itself. A bare/unset
`LANG`/`LC_ALL` (common in non-interactive or cloud containers — `locale -a` only
lists `C`/`C.utf8`/`POSIX`) makes the JVM's `sun.jnu.encoding` fall back to ASCII
even when `file.encoding` is UTF-8, and Kotlin's incremental-compilation
output-path writer chokes on the non-ASCII class-file name derived from any test
name containing unicode characters (e.g. an em-dash). A normal interactive Mac
shell already has a UTF-8 locale and won't hit this. Before running Gradle in a
non-interactive or CI-like session, set a UTF-8 locale that exists on the machine:

```bash
export LANG=en_GB.UTF-8   # macOS
export LANG=C.utf8        # Linux containers
```

### Toolchain pins (read before bumping any version)

`gradle/libs.versions.toml` pins Gradle **9.5.1** and AGP **8.13.2** together:

- **AGP 9.x removes the separate `org.jetbrains.kotlin.android` plugin** in favour of
  built-in Kotlin, with a different DSL. AGP 8.13.x stays on the classic plugin model
  and supports `compileSdk` 36.
- **AGP 8.x cannot run on Gradle 9.6+**, which removed an internal API
  (`InternalProblems`) that AGP 8 uses.
- **`compileSdk`/`targetSdk` are 36.** Several libraries now require `compileSdk` 37
  and AGP 9.1+ in their newest releases, so `libs.versions.toml` holds them at the
  newest release that accepts 36.
- **Build tools stay at 35.0.0**, AGP 8.13.2's default, although `compileSdk` is 36.

Bumping `compileSdk` means installing the matching SDK platform first
(`sdkmanager --install "platforms;android-<n>"`).

## Emulator verification loop (agent-driven, no human in the loop)

Per this repo's UI verification policy (`CLAUDE.md`), Android UI changes are
verified live on the emulator by the agent itself — never by asking a human to
click through the app.

```bash
# 1. Boot the emulator (background; first boot takes ~20-60s, subsequent boots ~15-20s)
emulator -avd towncrier -no-snapshot -no-audio -no-boot-anim &
adb wait-for-device

# 2. Wait for the boot to actually finish (wait-for-device only means the ADB
#    transport is up, not that the system UI is ready)
until [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = "1" ]; do
  sleep 2
done

# 3. Install and launch the dev debug build
./gradlew :app:installDevDebug
adb shell monkey -p uk.towncrierapp.mobile.dev -c android.intent.category.LAUNCHER 1

# 4. Screenshot — use an ABSOLUTE path
adb exec-out screencap -p > /absolute/path/to/screenshot.png
```

With **mobile-mcp** (the MCP server that drives both the iOS simulator and this
Android emulator in the dev environment), the equivalent loop is: list devices →
launch `uk.towncrierapp.mobile.dev` → screenshot. mobile-mcp screenshot paths must
be absolute, same as the raw `adb exec-out` form above.

A passing launch shows the sign-in screen (or the Applications tab if a session is
stored), themed for the current appearance, with no crash and no blank screen.

## Module map

| Module | Kind | Depends on | Contains |
|---|---|---|---|
| `:domain` | `kotlin("jvm")` | stdlib, `kotlinx-coroutines-core`, `java.time` only | Entities, value classes, repository ports, `DomainError`; shared fakes and fixtures in `testFixtures` |
| `:data` | android-library | `:domain` | `ApiClient`, DTOs, `Api*` repositories, DataStore stores, Auth0 sign-in, bundled legal documents |
| `:presentation` | android-library, Compose | `:domain` only, never `:data` | Design system (`designsystem/`), ViewModels, screens (`features/`), `AuthCoordinator`, link handling (`sharing/`) |
| `:app` | android-application, Compose | everything | `MainActivity`, `AppGraph` composition root, `*NavGraph.kt` navigation, manifest, flavors |

`:presentation` → `:data` is blocked both structurally (the dependency is simply
never declared) and by a Gradle-level guard: `./gradlew verifyModuleGraph` (wired
into the plain `test` task name, so `./gradlew test` runs it too) walks
`:presentation`'s declared project dependencies and fails the build if `:data` is
reachable, directly or transitively.

### Flavors

`:app` has three product flavors on the `environment` dimension, the *only*
environment mechanism (no `.env` files, no per-flavor secrets):

| Flavor | applicationId | `API_BASE_URL` |
|---|---|---|
| `dev` | `uk.towncrierapp.mobile.dev` | `https://api-dev.towncrierapp.uk` |
| `prod` | `uk.towncrierapp.mobile` | `https://api.towncrierapp.uk` |
| `local` | `uk.towncrierapp.mobile.dev` | `http://10.0.2.2:8080` (a Go API on the host machine) |

`local` requests a dev-audience token and shares `dev`'s applicationId, so installing
one replaces the other. It is the only flavor allowed cleartext HTTP
(`app/src/local/res/xml/network_security_config.xml`).

## Google Maps API key

The Map tab uses `maps-compose`. The key is injected as
`manifestPlaceholders["mapsApiKey"]` in `app/build.gradle.kts` from the `MAPS_API_KEY`
Gradle property. Without it a debug build succeeds and the map shows no tiles. A release
build fails (see "Release build").

Maps SDK for Android map loads are
[free and unlimited](https://developers.google.com/maps/billing-and-pricing/pricing),
but the Google Cloud project needs
[billing enabled](https://developers.google.com/maps/documentation/android-sdk/usage-and-billing).
Style the map with bundled JSON. Do not use a cloud Map ID.

Creating the key is an owner step (GH#1584, O3); agents must not do it. Create it at
<https://console.cloud.google.com/google/maps-apis/credentials?project=town-crier-e4359>:

1. **API restriction:** Maps SDK for Android only.
2. **Application restriction:** Android apps, one `(package name, SHA-1)` entry each for:
   - `uk.towncrierapp.mobile.dev` with the debug keystore SHA-1:
     `keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android -keypass android`
   - `uk.towncrierapp.mobile` with the **Play App Signing** SHA-1 from Play Console,
     once the first bundle is uploaded (R3). Not the upload key's.
3. Pass it with `-PMAPS_API_KEY=...` or set it in `~/.gradle/gradle.properties`. Never
   commit it.

## Release build

| Input | Gradle property or environment variable | If it is absent |
|---|---|---|
| Maps key | `MAPS_API_KEY` (Gradle property) | the release build fails |
| Version code | `versionCode` (Gradle property, positive integer) | 1 |
| Upload keystore file | `ANDROID_UPLOAD_KEYSTORE_PATH` (absolute path) | see below |
| Keystore password | `ANDROID_KEYSTORE_PASSWORD` | see below |
| Key alias | `ANDROID_KEY_ALIAS` | see below |
| Key password | `ANDROID_KEY_PASSWORD` | see below |

With none of the four signing inputs the release is unsigned. With some of them it fails
and names the missing ones. Never commit a keystore.

`versionName` is set in `app/build.gradle.kts` and bumped by hand. Never take it from a
git tag. A build that only has to compile the release can pass
`MAPS_API_KEY=PLACEHOLDER_MAPS_API_KEY_NOT_FOR_PLAY`, which a signed build rejects.

## Play release

[CD Android Play](https://github.com/AmyDe/town-crier/actions/workflows/cd-android-play.yml)
runs on `v*` tags that change `mobile/android/`, and uploads to the **internal** track
only. It takes the highest version code on Play plus one. With no secret set, a tag run
passes and says so. With only some set, it fails and names the missing ones, so add them
together.

Release notes come from `scripts/android-release-notes.sh`, at most 500 characters:
`Release-Note:` trailers, then `feat`/`fix` subjects, of commits that touch
`mobile/android/`. Do not add a trailer to an Android commit yet, because the iOS notes
read trailers from every commit.

Repository secrets (<https://github.com/AmyDe/town-crier/settings/secrets/actions>):

| Secret | Value | Needed for |
|---|---|---|
| `ANDROID_UPLOAD_KEYSTORE` | the keystore file, base64 | every build |
| `ANDROID_KEYSTORE_PASSWORD` | keystore password | every build |
| `ANDROID_KEY_ALIAS` | `upload` | every build |
| `ANDROID_KEY_PASSWORD` | key password | every build |
| `MAPS_API_KEY` | see "Google Maps API key" | every build |
| `PLAY_SERVICE_ACCOUNT_JSON` | the service account key file, as it is | tag runs and uploads |

### Upload keystore (owner only, agents never run this)

```bash
keytool -genkeypair -v -keystore upload.jks -alias upload -keyalg RSA -keysize 4096 -validity 10000
base64 -i upload.jks | gh secret set ANDROID_UPLOAD_KEYSTORE -R AmyDe/town-crier
```

`keytool` asks for the password. Use it for both password secrets. Keep `upload.jks` and
the password in a safe place outside the repository.

### First upload

The Play API cannot create the first release, so the owner does it by hand:

1. Set the five build secrets.
2. [Run the workflow](https://github.com/AmyDe/town-crier/actions/workflows/cd-android-play.yml)
   from `main` with mode `build-only` and version code `1`.
3. Download the `android-release-bundle` artifact (kept for 3 days).
4. Upload the `.aab` to the internal testing track in
   [Play Console](https://play.google.com/console/developers).
5. In Play Console under Users and permissions, invite the service account with permission
   to release to testing tracks. Enable the
   [Android Publisher API](https://console.cloud.google.com/apis/library/androidpublisher.googleapis.com)
   in its project.
6. Set `PLAY_SERVICE_ACCOUNT_JSON`. Later releases upload on their own.

Between steps 1 and 6, a tag run that changes the Android app fails and names
`PLAY_SERVICE_ACCOUNT_JSON`. A manual run works from `main` or a `v*` tag only, because
the `production` environment allows no other ref.

While the app is a draft in Play Console, the workflow creates a draft release that you
roll out by hand.

## Design system

`:presentation`'s `designsystem/` package implements the Town Crier design language
(`.claude/skills/design-language/`) for Compose:

- `Color.kt` — raw token values per theme (`TcPalette` + `LightPalette`/
  `DarkPalette`/`OledPalette`).
- `Theme.kt` — `Appearance` (System/Light/Dark/OledDark), the pure resolution
  functions (`resolveIsDark`, `resolveIsOled`, `resolvePalette`), the Material 3
  role mapping (`colorScheme`), and the `TownCrierTheme` composable + companion
  object (`TownCrierTheme.colors`, `TownCrierTheme.bodyEmphasis`) for tokens with no
  Material 3 slot.
- `Type.kt` — Inter (the same upstream release `web/public/fonts/inter-latin*.woff2`
  self-hosts, v4.001) bundled as four static-weight TTFs, mapped onto the Material 3
  type scale.
- `Spacing.kt` — the 4dp-base spacing scale, corner radius scale, and the M3
  `Shapes` override.
- `components/` — shared composables such as `PrimaryButton`, `StatusBadge`,
  `CapsuleChip`, `ApplicationRow` and `Masthead`.

Dynamic color is off by design — brand colors are pinned tokens, never derived from
device wallpaper. `Color.kt` is generated from `design/tokens.json`; do not edit it by
hand. `ThemeMappingTest` asserts the light/dark/OLED hex values against the resolved
`ColorScheme` and `TownCrierColors`.
