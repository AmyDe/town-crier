package uk.towncrierapp.buildlogic

import org.gradle.api.Plugin
import org.gradle.api.Project

/** Puts the release input rules on a build script's classpath. It configures nothing. */
class ReleaseInputsPlugin : Plugin<Project> {
    override fun apply(target: Project) = Unit
}
