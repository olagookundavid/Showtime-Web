import { Outlet } from 'react-router-dom';
import { ArenaSectionHero } from './ArenaSectionHero';
import { ARENA_PUBLIC_NAV } from './arenaNav';

/** Wraps every public Arena page with the marketing-style hero + competition nav. */
export const ArenaPublicLayout = () => (
  <div>
    <ArenaSectionHero navItems={ARENA_PUBLIC_NAV} variant="marketing" showDivisionPicker />
    <div className="mx-auto max-w-shell px-4 py-6 sm:px-6 sm:py-8 lg:px-8">
      <Outlet />
    </div>
  </div>
);
