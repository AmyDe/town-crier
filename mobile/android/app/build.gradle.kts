import com.android.build.api.artifact.SingleArtifact
import uk.towncrierapp.buildlogic.ReleaseSigning
import uk.towncrierapp.buildlogic.releaseProblems
import uk.towncrierapp.buildlogic.releaseSigning
import uk.towncrierapp.buildlogic.versionCodeFrom

plugins {
    id("towncrier.release-inputs")
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Without this file the app builds with no Firebase project, so it has no push.
if (file("google-services.json").exists()) {
    apply(
        plugin =
            libs.plugins.google.services
                .get()
                .pluginId,
    )
}

val signing =
    releaseSigning { name ->
        providers.gradleProperty(name).orElse(providers.environmentVariable(name)).orNull
    }
val mapsApiKey = providers.gradleProperty("MAPS_API_KEY").getOrElse("")

android {
    namespace = "uk.towncrierapp.mobile"
    compileSdk = 36

    defaultConfig {
        applicationId = "uk.towncrierapp.mobile"
        minSdk = 26
        targetSdk = 36
        versionCode = versionCodeFrom(providers.gradleProperty("versionCode").orNull)
        versionName = "1.0.0"

        manifestPlaceholders["auth0Domain"] = "towncrierapp.uk.auth0.com"

        // A debug build without a key still works; the map renders no tiles.
        manifestPlaceholders["mapsApiKey"] = mapsApiKey
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    // `local` requests a dev-audience token because the local API validates that audience.
    flavorDimensions += "environment"
    productFlavors {
        create("dev") {
            dimension = "environment"
            applicationIdSuffix = ".dev"
            buildConfigField("String", "API_BASE_URL", "\"https://api-dev.towncrierapp.uk\"")
            buildConfigField("String", "AUTH0_AUDIENCE", "\"https://api-dev.towncrierapp.uk\"")
        }
        create("prod") {
            dimension = "environment"
            buildConfigField("String", "API_BASE_URL", "\"https://api.towncrierapp.uk\"")
            buildConfigField("String", "AUTH0_AUDIENCE", "\"https://api.towncrierapp.uk\"")
        }
        // 10.0.2.2 is the emulator's alias for the host. The ".dev" suffix is reused because only
        // that applicationId has an Auth0 callback URL registered.
        create("local") {
            dimension = "environment"
            applicationIdSuffix = ".dev"
            buildConfigField("String", "API_BASE_URL", "\"http://10.0.2.2:8080\"")
            buildConfigField("String", "AUTH0_AUDIENCE", "\"https://api-dev.towncrierapp.uk\"")
        }
    }

    signingConfigs {
        if (signing is ReleaseSigning.Signed) {
            create("release") {
                storeFile = file(signing.storeFile)
                storePassword = signing.storePassword
                keyAlias = signing.keyAlias
                keyPassword = signing.keyPassword
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = signingConfigs.findByName("release")
        }
    }

    lint {
        // Without this, :app's lint task skips the library modules.
        checkDependencies = true
    }

    testOptions {
        unitTests.all { it.useJUnitPlatform() }
        unitTests.isIncludeAndroidResources = false
    }
}

androidComponents {
    onVariants { variant ->
        // The Auth0 callback scheme is the applicationId, which the code passes to the SDK too.
        variant.manifestPlaceholders.put("auth0Scheme", variant.applicationId)

        val mergedManifest = variant.artifacts.get(SingleArtifact.MERGED_MANIFEST)
        val unitTestTask = "test${variant.name.replaceFirstChar(Char::uppercase)}UnitTest"
        tasks.withType<Test>().matching { it.name == unitTestTask }.configureEach {
            inputs
                .file(mergedManifest)
                .withPropertyName("mergedManifest")
                .withPathSensitivity(PathSensitivity.NONE)
            jvmArgumentProviders.add(
                CommandLineArgumentProvider {
                    listOf("-Dmerged.manifest=${mergedManifest.get().asFile.absolutePath}")
                },
            )
        }
    }
}

val verifyReleaseInputs =
    tasks.register("verifyReleaseInputs") {
        val problems = releaseProblems(signing, mapsApiKey)
        doLast {
            if (problems.isNotEmpty()) throw GradleException(problems.joinToString("\n"))
        }
    }

// Only the packaging tasks: unit tests, lint and IDE sync configure and compile release variants too.
androidComponents.onVariants(androidComponents.selector().withBuildType("release")) { variant ->
    val name = variant.name.replaceFirstChar(Char::uppercase)
    tasks
        .matching { it.name == "package$name" || it.name == "package${name}Bundle" }
        .configureEach { dependsOn(verifyReleaseInputs) }
}

kotlin {
    jvmToolchain(
        libs.versions.javaToolchain
            .get()
            .toInt(),
    )
}

dependencies {
    implementation(project(":domain"))
    implementation(project(":data"))
    implementation(project(":presentation"))

    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.core.splashscreen)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.navigation.compose)

    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.ui.graphics)
    implementation(libs.compose.ui.tooling.preview)
    implementation(libs.compose.material3)
    implementation(libs.compose.material.icons.core)
    debugImplementation(libs.compose.ui.tooling)

    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)

    implementation(libs.auth0)
    implementation(libs.okhttp)
    implementation(libs.androidx.datastore.preferences)
    implementation(libs.play.review.ktx)
    implementation(libs.compose.material.icons.extended)
    implementation(libs.maps.compose)
    implementation(libs.play.services.maps)
    implementation(libs.androidx.startup.runtime)
    implementation(platform(libs.firebase.bom))
    implementation(libs.firebase.messaging)

    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testRuntimeOnly(libs.junit.platform.launcher)
    testImplementation(kotlin("test"))
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.turbine)
    testImplementation(testFixtures(project(":domain")))
}
