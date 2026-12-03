import { Link, useLocation } from 'react-router-dom';
import { Bars3Icon } from '@heroicons/react/24/outline';
import { Bars3Icon as Bars3Solid } from '@heroicons/react/24/solid';
import { arenaBottomNav } from './arenaNav';

interface ArenaBottomNavProps {
  onMoreClick: () => void;
  isMoreOpen: boolean;
}

/** Phone-only bottom bar, modeled on the main site's BottomNav — Arena's own 4 shortcuts plus "More". */
export const ArenaBottomNav = ({ onMoreClick, isMoreOpen }: ArenaBottomNavProps) => {
  const location = useLocation();
  const isActive = (path: string, end?: boolean) => (end ? location.pathname === path : location.pathname.startsWith(path));

  return (
    <nav className="fixed inset-x-0 bottom-0 z-50 flex h-[calc(3.5rem+env(safe-area-inset-bottom,0px))] items-center justify-around border-t border-gray-800 bg-sffl-navy/95 px-1 pb-[env(safe-area-inset-bottom,0px)] shadow-[0_-4px_20px_rgba(0,0,0,0.25)] backdrop-blur-md lg:hidden">
      {arenaBottomNav.map((item) => {
        const active = isActive(item.path, item.end);
        const Icon = active ? item.solidIcon : item.icon;
        return (
          <Link
            key={item.name}
            to={item.path}
            className={`flex h-14 w-full flex-col items-center justify-center py-1 transition-colors ${active ? 'text-sffl-red' : 'text-gray-400'}`}
          >
            <Icon className="mb-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
            <span className="text-[10px] font-bold leading-none">{item.name}</span>
          </Link>
        );
      })}
      <button
        type="button"
        onClick={onMoreClick}
        className={`flex h-14 w-full flex-col items-center justify-center py-1 transition-colors ${isMoreOpen ? 'text-sffl-red' : 'text-gray-400'}`}
        aria-label="Open Arena menu"
        aria-expanded={isMoreOpen}
      >
        {isMoreOpen ? <Bars3Solid className="mb-0.5 h-5 w-5 shrink-0" aria-hidden="true" /> : <Bars3Icon className="mb-0.5 h-5 w-5 shrink-0" aria-hidden="true" />}
        <span className="text-[10px] font-bold leading-none">More</span>
      </button>
    </nav>
  );
};
