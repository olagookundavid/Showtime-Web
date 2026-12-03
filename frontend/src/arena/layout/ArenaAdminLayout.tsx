import { Outlet } from 'react-router-dom';
import { usePermissions } from '../../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaAdminNavFor } from './arenaNav';

/** Wraps the league organiser's pages (seasons, clubs, players, results, transfers) with the operator-style hero. */
export const ArenaAdminLayout = () => {
  const { canView } = usePermissions();
  return (
    <div>
      <ArenaSectionHero navItems={arenaAdminNavFor(canView)} variant="operator" />
      <div className="mx-auto max-w-shell px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
        <Outlet />
      </div>
    </div>
  );
};
