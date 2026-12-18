import { Outlet } from 'react-router-dom';
import { useArenaMe } from '../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaManageNavFor } from './esportsNav';

/** Wraps a club manager's own pages (squad, team sheets, transfers) with the quieter operator-style hero. */
export const ArenaManageLayout = () => {
  const me = useArenaMe();
  return (
    <div className="space-y-4 md:space-y-8">
      <ArenaSectionHero navItems={arenaManageNavFor(me.data)} variant="operator" />
      <Outlet />
    </div>
  );
};
