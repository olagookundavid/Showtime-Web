import { Outlet } from 'react-router-dom';
import { usePermissions } from '../../hooks';
import { ArenaSectionHero } from './ArenaSectionHero';
import { arenaPublicNavFor } from './arenaNav';

/** Wraps every public Arena page with the marketing-style hero + competition nav. */
export const ArenaPublicLayout = () => {
  const { canView } = usePermissions();
  return (
    <div className="space-y-4 md:space-y-8">
      <ArenaSectionHero navItems={arenaPublicNavFor(canView)} variant="marketing" showDivisionPicker />
      <Outlet />
    </div>
  );
};
