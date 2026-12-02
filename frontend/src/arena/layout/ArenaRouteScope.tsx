import { useEffect } from 'react';
import { Outlet } from 'react-router-dom';
import { ArenaScopeProvider } from '../scope';
import '../index.css';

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
    return () => document.body.classList.remove('arena-theme');
  }, []);

  return (
    <ArenaScopeProvider>
      <Outlet />
    </ArenaScopeProvider>
  );
};
