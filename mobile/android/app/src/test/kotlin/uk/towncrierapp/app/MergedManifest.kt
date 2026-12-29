package uk.towncrierapp.app

import org.w3c.dom.Element
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/** Every [tag] element of this variant's merged manifest. */
internal fun mergedManifestElements(tag: String): List<Element> {
    val path = checkNotNull(System.getProperty("merged.manifest")) { "the build must pass merged.manifest" }
    val nodes =
        DocumentBuilderFactory
            .newInstance()
            .newDocumentBuilder()
            .parse(File(path))
            .getElementsByTagName(tag)
    return (0 until nodes.length).map { nodes.item(it) as Element }
}
