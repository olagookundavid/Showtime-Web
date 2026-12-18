import { Outlet } from 'react-router-dom';
import { useArenaMe } from '../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaMeNavFor } from './esportsNav';

/** Wraps a signed-in visitor's own pages (profile, contracts, results) with the marketing-style hero. */
export const ArenaMeLayout = () => {
  const me = useArenaMe();
  return (
    <div className="space-y-4 md:space-y-8">
      <ArenaSectionHero navItems={arenaMeNavFor(me.data)} variant="marketing" />
      <Outlet />
    </div>
  );
};
