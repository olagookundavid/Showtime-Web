import { Outlet } from 'react-router-dom';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaPublicNavFor } from './esportsNav';

/** Wraps every public Arena page with the marketing-style hero + competition nav. */
export const ArenaPublicLayout = () => {
  return (
    <div className="space-y-4 md:space-y-8">
      <ArenaSectionHero navItems={arenaPublicNavFor()} variant="marketing" showDivisionPicker />
      <Outlet />
    </div>
  );
};
