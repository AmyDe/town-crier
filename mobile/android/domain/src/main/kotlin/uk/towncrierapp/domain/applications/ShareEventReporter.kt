package uk.towncrierapp.domain.applications

/** Where a user sent a shared link. [wireValue] is what `POST /v1/share-events` accepts. */
public enum class ShareDestination(
    public val wireValue: String,
) {
    MESSAGES("messages"),
    MAIL("mail"),
    WHATSAPP("whatsapp"),
    FACEBOOK("facebook"),
    COPY("copy"),
    OTHER("other"),
}

/** Adds one share to the daily total for a destination. It carries nothing else and never fails the caller. */
public fun interface ShareEventReporter {
    public suspend fun report(destination: ShareDestination)
}
