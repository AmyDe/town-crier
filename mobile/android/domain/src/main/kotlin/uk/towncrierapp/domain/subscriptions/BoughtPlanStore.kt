package uk.towncrierapp.domain.subscriptions

/** The Pro period this account bought on this device, which Play does not report back. */
public interface BoughtPlanStore {
    public suspend fun read(): SubscriptionPeriod?

    public suspend fun write(period: SubscriptionPeriod)

    public suspend fun clear()
}
