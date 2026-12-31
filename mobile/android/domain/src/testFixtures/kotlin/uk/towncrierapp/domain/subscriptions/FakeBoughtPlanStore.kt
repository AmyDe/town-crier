package uk.towncrierapp.domain.subscriptions

class FakeBoughtPlanStore(
    var period: SubscriptionPeriod? = null,
) : BoughtPlanStore {
    override suspend fun read(): SubscriptionPeriod? = period

    override suspend fun write(period: SubscriptionPeriod) {
        this.period = period
    }

    override suspend fun clear() {
        period = null
    }
}
