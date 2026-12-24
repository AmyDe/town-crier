package uk.towncrierapp.presentation.errors

import uk.towncrierapp.presentation.R
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/** The module's real `strings.xml`, looked up by resource id. */
internal class StringResources {
    private val byName: Map<String, String> =
        DocumentBuilderFactory
            .newInstance()
            .newDocumentBuilder()
            .parse(File("src/main/res/values/strings.xml"))
            .getElementsByTagName("string")
            .let { nodes ->
                (0 until nodes.length).associate { index ->
                    val node = nodes.item(index)
                    node.attributes.getNamedItem("name").nodeValue to
                        node.textContent.replace("\\'", "'").replace("\\\"", "\"")
                }
            }

    private val names: Map<Int, String> = R.string::class.java.fields.associate { it.getInt(null) to it.name }

    fun text(id: Int): String = byName.getValue(names.getValue(id))
}
