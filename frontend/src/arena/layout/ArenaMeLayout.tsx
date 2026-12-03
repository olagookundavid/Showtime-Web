import { Outlet } from 'react-router-dom';
import { useArenaMe } from '../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaMeNavFor } from './arenaNav';

/** Wraps a signed-in visitor's own pages (profile, contracts, results) with the marketing-style hero. */
export const ArenaMeLayout = () => {
  const me = useArenaMe();
  return (
    <div>
      <ArenaSectionHero navItems={arenaMeNavFor(me.data)} variant="marketing" />
      <div className="mx-auto max-w-shell px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
        <Outlet />
      </div>
    </div>
  );
};
