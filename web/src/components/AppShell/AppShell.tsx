import { Suspense, useState } from 'react';
import { Outlet } from 'react-router';
import { Sidebar } from '../Sidebar/Sidebar';
import { LoadingSkeleton } from '../LoadingSkeleton/LoadingSkeleton';
import { MenuIcon } from '../MenuIcon/MenuIcon';
import styles from './AppShell.module.css';

export function AppShell() {
  const [menuOpen, setMenuOpen] = useState(false);

  const handleMenuToggle = () => {
    setMenuOpen((prev) => !prev);
  };

  const handleOverlayClick = () => {
    setMenuOpen(false);
  };

  return (
    <div className={styles.shell}>
      <div
        className={`${styles.sidebarContainer} ${menuOpen ? styles.open : ''}`}
      >
        <Sidebar />
      </div>

      {menuOpen && (
        <div
          className={styles.overlay}
          data-testid="mobile-overlay"
          onClick={handleOverlayClick}
        />
      )}

      <div className={styles.main}>
        <header className={styles.mobileHeader}>
          <button
            className={styles.hamburger}
            onClick={handleMenuToggle}
            aria-label="Menu"
            aria-expanded={menuOpen ? 'true' : 'false'}
          >
            <MenuIcon open={menuOpen} />
          </button>
          <span className={styles.mobileTitle}>Town Crier</span>
        </header>

        <div className={styles.content}>
          <Suspense fallback={<LoadingSkeleton />}>
            <Outlet />
          </Suspense>
        </div>
      </div>
    </div>
  );
}
