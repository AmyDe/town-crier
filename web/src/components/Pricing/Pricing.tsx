import type { CSSProperties } from 'react';
import { appStoreUrl } from '../../config/links';
import { FEATURES, TIERS } from './plans';
import styles from './Pricing.module.css';

const gridRows = {
  '--feature-rows': FEATURES.length,
  '--card-rows': FEATURES.length + 2,
} as CSSProperties;

export function Pricing() {
  return (
    <section id="pricing" className={styles.container}>
      <h2 className={styles.heading}>Pricing</h2>
      <div className={styles.grid} style={gridRows}>
        {TIERS.map((tier) => (
          <article
            key={tier.name}
            className={`${styles.card} ${tier.recommended ? styles.recommended : ''}`}
          >
            {tier.recommended && (
              <span className={styles.badge}>Recommended</span>
            )}
            <div className={styles.header}>
              <h3 className={styles.tierName}>{tier.name}</h3>
              <p className={styles.price}>
                <span className={styles.priceAmount}>{tier.price}</span>
                {tier.period && <span className={styles.pricePeriod}>{tier.period}</span>}
              </p>
              <p className={styles.tagline}>{tier.tagline}</p>
            </div>
            <ul className={styles.featureList}>
              {FEATURES.map((feature) => {
                const value =
                  tier.name === 'Free'
                    ? feature.free
                    : tier.name === 'Personal'
                      ? feature.personal
                      : feature.pro;
                return (
                  <li key={feature.label} className={styles.featureRow}>
                    <span className={styles.featureLabel}>{feature.label}</span>
                    <span className={styles.featureValue}>{value}</span>
                  </li>
                );
              })}
            </ul>
            <div className={styles.footer}>
              <a
                className={`${styles.cta} ${
                  tier.cta.variant === 'primary' ? styles.ctaPrimary : styles.ctaSecondary
                }`}
                href={appStoreUrl('web-pricing')}
                target="_blank"
                rel="noopener noreferrer"
              >
                {tier.cta.label}
              </a>
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}
