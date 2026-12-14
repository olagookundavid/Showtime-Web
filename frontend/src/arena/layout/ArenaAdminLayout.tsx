import { Outlet } from 'react-router-dom';
import { usePermissions } from '../../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaAdminNavFor } from './arenaNav';

/** Wraps the league organiser's pages (seasons, clubs, players, results, transfers) with the operator-style hero. */
export const ArenaAdminLayout = () => {
  const { canView } = usePermissions();
  return (
    <div className="space-y-4 md:space-y-8">
      <ArenaSectionHero navItems={arenaAdminNavFor(canView)} variant="operator" />
      <Outlet />
    </div>
  );
};
