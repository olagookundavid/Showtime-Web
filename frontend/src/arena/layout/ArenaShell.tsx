import { useMemo, useState } from 'react';
import { Outlet, useNavigate } from 'react-router-dom';
import { ArrowRightOnRectangleIcon } from '@heroicons/react/24/outline';
import { ConfirmDialog } from '../../components';
import { useAuth } from '../../contexts';
import { usePermissions } from '../../hooks';
import { useArenaMe } from '../hooks';
import { ArenaNavbar } from './ArenaNavbar';
import { ArenaFooter } from './ArenaFooter';
import { ArenaBottomNav } from './ArenaBottomNav';
import { ArenaMoreDrawer } from './ArenaMoreDrawer';
import { arenaFullNavFor, arenaPrimaryLinksFor } from './arenaNav';

const ARENA_FEATURES = ['arena_seasons', 'arena_clubs', 'arena_results', 'arena_transfers'] as const;

/** The frame every Arena page sits in: navbar, page content, footer, and (on phones) a bottom bar — Showtime's own chrome, not a dashboard's. */
export const ArenaShell = () => {
  const { user, logout } = useAuth();
  const { canView } = usePermissions();
  const me = useArenaMe();
  const navigate = useNavigate();
  const [isMenuOpen, setIsMenuOpen] = useState(false);
  const [confirmLogout, setConfirmLogout] = useState(false);

  const canSeeAdmin = ARENA_FEATURES.some(canView);
  const primaryLinks = useMemo(() => arenaPrimaryLinksFor(user, me.data), [user, me.data]);
  const fullNav = useMemo(() => arenaFullNavFor(user, me.data, canView), [user, me.data, canView]);

  const handleLogout = () => {
    setConfirmLogout(false);
    logout();
    navigate('/');
  };

  return (
    <div className="flex min-h-dvh w-full flex-col bg-slate-100 dark:bg-black">
      <ArenaNavbar primaryLinks={primaryLinks} canSeeAdmin={canSeeAdmin} onOpenMenu={() => setIsMenuOpen(true)} onLogout={() => setConfirmLogout(true)} />
      <main className="w-full grow">
        <Outlet />
      </main>
      <ArenaFooter />
      <ArenaBottomNav onMoreClick={() => setIsMenuOpen(true)} isMoreOpen={isMenuOpen} />
      <ArenaMoreDrawer open={isMenuOpen} onClose={() => setIsMenuOpen(false)} items={fullNav} />
      <ConfirmDialog
        open={confirmLogout}
        title="Log out?"
        description="You will need to log in again to manage your club or contracts."
        confirmLabel="Log out"
        tone="info"
        icon={ArrowRightOnRectangleIcon}
        dontAskAgainKey="arena-logout"
        onConfirm={handleLogout}
        onCancel={() => setConfirmLogout(false)}
      />
    </div>
  );
};
