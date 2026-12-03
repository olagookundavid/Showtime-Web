import { Outlet } from 'react-router-dom';
import { useArenaMe } from '../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaManageNavFor } from './arenaNav';

/** Wraps a club manager's own pages (squad, team sheets, transfers) with the quieter operator-style hero. */
export const ArenaManageLayout = () => {
  const me = useArenaMe();
  return (
    <div>
      <ArenaSectionHero navItems={arenaManageNavFor(me.data)} variant="operator" />
      <div className="mx-auto max-w-shell px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
        <Outlet />
      </div>
    </div>
  );
};
