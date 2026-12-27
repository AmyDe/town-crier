import { useEffect, type ReactNode } from 'react';
import { Link } from 'react-router';
import styles from './AccountDeletionPage.module.css';

export const ACCOUNT_DELETION_TITLE = 'Delete your account | Town Crier';

const PRIVACY_EMAIL = 'privacy@towncrierapp.uk';
const SUPPORT_EMAIL = 'support@towncrierapp.uk';

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className={styles.section}>
      <h2 className={styles.sectionHeading}>{title}</h2>
      {children}
    </section>
  );
}

export function AccountDeletionPage() {
  useEffect(() => {
    const previousTitle = document.title;
    document.title = ACCOUNT_DELETION_TITLE;
    return () => {
      document.title = previousTitle;
    };
  }, []);

  return (
    <main className={styles.container}>
      <Link to="/" className={styles.home}>Town Crier</Link>
      <h1 className={styles.title}>Delete your Town Crier account</h1>
      <p className={styles.intro}>
        Town Crier is run by Ivo and the Bea Ltd, a UK-registered company. You can delete your
        account yourself, in the app or on this website. You can&apos;t undo it.
      </p>

      <Section title="If you have a subscription">
        <p>
          Deleting your account doesn&apos;t cancel an App Store subscription. It carries on
          renewing until you cancel it with Apple, so do that first.{' '}
          <a href="https://apps.apple.com/account/subscriptions">
            Manage your App Store subscriptions
          </a>
          .
        </p>
        <p>
          If you pay on this website, deleting your account ends your subscription straight away,
          without a refund. The <Link to="/legal/terms">Terms</Link> say when you&apos;re due one. If
          you are, email <a href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a> before you delete.
        </p>
        <p>If you bought Pro Lifetime on this website, you lose it and we don&apos;t refund it.</p>
      </Section>

      <Section title="In the app">
        <p>Sign in, open Settings, tap Delete Account, then tap Delete.</p>
      </Section>

      <Section title="On the web">
        <p>
          Sign in, open Settings, choose Delete Account, then Delete. If you had to sign in first,
          open Settings once you&apos;re in.
        </p>
        <p>
          <Link to="/settings" className={styles.action}>Go to Settings</Link>
        </p>
      </Section>

      <Section title="If you can't get in">
        <p>
          Email <a href={`mailto:${PRIVACY_EMAIL}`}>{PRIVACY_EMAIL}</a> and ask us to delete your
          account. Tell us how you signed in, and the email address if you used one.
        </p>
      </Section>

      <Section title="What we delete">
        <ul>
          <li>Your profile, preferences and subscription status.</li>
          <li>Your watch zones and saved applications.</li>
          <li>Your notifications and the devices registered for them.</li>
          <li>Your webhook, if you set one up.</li>
          <li>Your sign-in record.</li>
        </ul>
      </Section>

      <Section title="What we keep, and for how long">
        <ul>
          <li>Server logs and telemetry, which can include your account ID, are deleted after 30 days.</li>
          <li>
            Email delivery logs, which record the address each email went to, are deleted after 30
            days.
          </li>
          <li>Backups are kept for up to 35 days, then deleted automatically.</li>
          <li>
            If you paid on this website, Stripe keeps the records of your payments. We need those for
            tax for 6 years.
          </li>
          <li>
            If you redeemed an offer code, we keep a record that the code was used, with nothing
            that links it to you.
          </li>
        </ul>
        <p>
          The <Link to="/legal/privacy">Privacy Policy</Link> has the full detail.
        </p>
      </Section>
    </main>
  );
}
