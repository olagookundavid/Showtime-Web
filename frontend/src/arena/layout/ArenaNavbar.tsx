import { useMemo } from 'react';
import { Link, NavLink } from 'react-router-dom';
import { ArrowLeftIcon, ArrowRightEndOnRectangleIcon, Bars3Icon, Cog6ToothIcon, UserCircleIcon } from '@heroicons/react/24/outline';
import { ButtonLink, DashboardUserMenu, Select, buttonClass, navLinkClass, type DashboardUserMenuLink } from '../../components';
import { useAuth } from '../../contexts';
import { useArenaScope } from '../scope';

/** True when Arena is being served from inside the Showtime site, where "/" is the Showtime home page. */
const INSIDE_SHOWTIME = /(^|\.)showtimeflag\.football$|^showtime-web-omega\.vercel\.app$/.test(window.location.hostname);

const DivisionPicker = () => {
  const { divisions, divisionId, setDivisionId } = useArenaScope();
  if (divisions.length < 2) return null;
  return (
    <Select shape="square" tone="dark" aria-label="Division" value={divisionId} onChange={(e) => setDivisionId(e.target.value)} className="w-28 sm:w-44">
      {divisions.map((d) => (
        <option key={d.id} value={d.id}>
          {d.name}
        </option>
      ))}
    </Select>
  );
};

interface ArenaNavbarProps {
  primaryLinks: { to: string; label: string; end?: boolean }[];
  canSeeAdmin: boolean;
  onOpenMenu: () => void;
  onLogout: () => void;
}

/** The top bar every Arena page sits under: brand, primary links, division picker and account menu — Showtime's Navbar, tailored to Arena. */
export const ArenaNavbar = ({ primaryLinks, canSeeAdmin, onOpenMenu, onLogout }: ArenaNavbarProps) => {
  const { isAuthenticated } = useAuth();
  const accountMenuLinks = useMemo<DashboardUserMenuLink[]>(() => {
    const links: DashboardUserMenuLink[] = [{ to: '/me', label: 'My Arena', icon: UserCircleIcon }];
    if (canSeeAdmin) links.push({ to: '/admin', label: 'Admin', icon: Cog6ToothIcon });
    return links;
  }, [canSeeAdmin]);

  return (
    <header className="sticky top-0 z-50 border-b-4 border-sffl-red bg-sffl-navy shadow-lg">
      <div className="mx-auto flex h-16 max-w-shell items-center gap-3 px-4 sm:px-6 lg:px-8">
        <button type="button" onClick={onOpenMenu} aria-label="Open menu" className="inline-flex h-11 w-11 items-center justify-center text-white lg:hidden">
          <Bars3Icon className="h-6 w-6" aria-hidden="true" />
        </button>

        <Link to="/" className="flex shrink-0 items-center gap-2 transition-transform duration-300 hover:scale-105">
          <img src={`${import.meta.env.BASE_URL}logo.svg`} alt="" className="h-8 w-8" aria-hidden="true" />
          <span className="whitespace-nowrap text-lg font-black italic uppercase tracking-tighter text-white">
            E-SPORTS<span className="text-sffl-red">LEAGUE</span>
          </span>
        </Link>

        <nav aria-label="Arena" className="no-scrollbar hidden min-w-0 flex-1 flex-nowrap items-center justify-center gap-5 overflow-x-auto lg:flex">
          {primaryLinks.map((link) => (
            <NavLink key={link.to} to={link.to} end={link.end} className={({ isActive }) => `shrink-0 whitespace-nowrap ${navLinkClass(isActive, 'text-white/90')}`}>
              {link.label}
            </NavLink>
          ))}
        </nav>

        <div className="flex items-center gap-2 sm:gap-3">
          {INSIDE_SHOWTIME && (
            // A plain link: "/" must leave Arena for the Showtime site, not stay in Arena's router.
            <a href="/" className={`hidden sm:inline-flex ${buttonClass('ghost', 'sm', false, '', 'light', 'square')}`}>
              <ArrowLeftIcon className="h-4 w-4" aria-hidden="true" />
              <span>Showtime</span>
            </a>
          )}
          <DivisionPicker />
          {isAuthenticated ? (
            <DashboardUserMenu onLogout={onLogout} links={accountMenuLinks} compact />
          ) : (
            <ButtonLink shape="square" to="/login" size="sm" variant="navy" icon={ArrowRightEndOnRectangleIcon}>
              Log in
            </ButtonLink>
          )}
        </div>
      </div>
    </header>
  );
};
