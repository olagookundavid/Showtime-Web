import { useEffect } from 'react';
import { Outlet } from 'react-router-dom';
import { MotionConfig } from 'motion/react';
import { ArenaScopeProvider } from '../scope';
import '../index.css';

const FONTS_LINK_ID = 'arena-fonts';
const FONTS_URL = 'https://fonts.googleapis.com/css2?family=Barlow+Condensed:wght@500;600;700;800&family=DM+Sans:wght@400;500;600;700&display=swap';

/**
 * Arena lives inside the main app's single bundle now, so its font/colour
 * overrides (arena/index.css) are scoped to this class instead of :root —
 * otherwise they'd apply to every other page too. Toggled on body (not a
 * wrapping element) because Modal/ConfirmDialog render via a portal to
 * document.body, outside this route's own DOM subtree.
 */
export const ArenaRouteScope = () => {
  useEffect(() => {
    document.body.classList.add('arena-theme');

    // Barlow Condensed / DM Sans, fetched only once an Arena route is
    // actually opened — the same on-demand pattern FontContext's
    // loadWebFont uses for the site's optional fonts.
    if (!document.getElementById(FONTS_LINK_ID)) {
      const link = document.createElement('link');
      link.id = FONTS_LINK_ID;
      link.rel = 'stylesheet';
      link.href = FONTS_URL;
      document.head.appendChild(link);
    }

    return () => document.body.classList.remove('arena-theme');
  }, []);

  return (
    <MotionConfig reducedMotion="user">
      <ArenaScopeProvider>
        <Outlet />
      </ArenaScopeProvider>
    </MotionConfig>
  );
};
