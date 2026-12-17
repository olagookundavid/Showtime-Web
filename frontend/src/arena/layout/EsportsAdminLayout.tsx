import { ArrowsRightLeftIcon, ArrowUturnLeftIcon } from '@heroicons/react/24/outline';
import { DashboardShell } from '../../components';
import { usePermissions } from '../../hooks';
import { esportsAdminBottomNavFor, esportsAdminSectionsFor } from './esportsNav';

/** The league organiser's dashboard (seasons, clubs, players, results, transfers), on the same shell the Showtime admin panel uses. */
export const EsportsAdminLayout = () => {
  const { canView, isStaff } = usePermissions();

  return (
    <DashboardShell
      sections={esportsAdminSectionsFor(canView)}
      homePath="/esports/admin"
      brandLabel="Esports Admin Panel"
      navLabel="Esports Admin"
      drawerLabel="Esports Admin menu"
      bottomNavLabel="Esports Admin shortcuts"
      moreLabel="More esports admin pages"
      collapsedStorageKey="sffl_esports_admin_sidebar_collapsed"
      bottomNavItems={esportsAdminBottomNavFor(canView)}
      logoutDescription="You will need to sign in again to use the esports admin panel."
      brand={{
        logoSrc: '/images/branding/showtime-logo.webp',
        name: (
          <>
            ESPORTS <span className="text-sffl-red">LEAGUE</span>
          </>
        ),
      }}
      userMenuLinks={[
        { to: '/esports', label: 'Back to site', icon: ArrowUturnLeftIcon },
        ...(isStaff ? [{ to: '/admin', label: 'Switch to Showtime Admin', icon: ArrowsRightLeftIcon }] : []),
      ]}
    />
  );
};
