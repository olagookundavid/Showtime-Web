import {
  ArrowsRightLeftIcon,
  CalendarDaysIcon,
  ChartBarIcon,
  ClipboardDocumentCheckIcon,
  ClipboardDocumentListIcon,
  Cog6ToothIcon,
  DocumentTextIcon,
  HomeIcon,
  ShieldCheckIcon,
  Squares2X2Icon,
  TableCellsIcon,
  TrophyIcon,
  UserCircleIcon,
  UserGroupIcon,
} from '@heroicons/react/24/outline';
import {
  CalendarDaysIcon as CalendarDaysSolid,
  HomeIcon as HomeSolid,
  ShieldCheckIcon as ShieldCheckSolid,
  TableCellsIcon as TableCellsSolid,
} from '@heroicons/react/24/solid';
import type { ComponentType } from 'react';
import type { DashboardBottomNavItem } from '../../components';
import type { User } from '../../contexts';
import type { FeatureKey } from '../../config/featureAccess';
import type { ArenaMe } from '../../types';

export interface ArenaNavItem {
  to: string;
  /** Exact-match only (the root "/" and "/manage" index links need this). */
  end?: boolean;
  /** The hero's eyebrow label while this page is active — also the "More" drawer's section heading. */
  eyebrow: string;
  title: string;
  subtitle?: string;
  icon?: ComponentType<{ className?: string }>;
  /** Detail-route patterns (e.g. "/matches/:id") that should still count as this section being active. */
  matchPaths?: string[];
}

const COMPETITION_EYEBROW = 'E-Sports League';
const MY_ARENA_EYEBROW = 'My Arena';
const ORGANISER_EYEBROW = 'League Admin';

/** The competition: what any visitor sees, signed in or not. */
export const ARENA_PUBLIC_NAV: ArenaNavItem[] = [
  { to: '/', end: true, eyebrow: COMPETITION_EYEBROW, title: 'Overview', subtitle: 'The season at a glance.', icon: HomeIcon },
  { to: '/matches', eyebrow: COMPETITION_EYEBROW, title: 'Matches', subtitle: 'Every fixture and result.', icon: CalendarDaysIcon, matchPaths: ['/matches/:id'] },
  { to: '/standings', eyebrow: COMPETITION_EYEBROW, title: 'Standings', subtitle: 'The league table.', icon: TableCellsIcon },
  { to: '/players', eyebrow: COMPETITION_EYEBROW, title: 'Player Stats', subtitle: 'Goals, assists and ratings.', icon: ChartBarIcon, matchPaths: ['/players/:id'] },
  { to: '/clubs', eyebrow: COMPETITION_EYEBROW, title: 'Clubs', subtitle: 'Every club and its squad.', icon: ShieldCheckIcon, matchPaths: ['/clubs/:slug'] },
  { to: '/tournament', eyebrow: COMPETITION_EYEBROW, title: 'Tournament', subtitle: 'Format, divisions and the playoffs.', icon: TrophyIcon },
];

/** A signed-in visitor's own profile, contracts and results reporting. */
export const arenaMeNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/me', end: true, eyebrow: MY_ARENA_EYEBROW, title: 'My Profile', subtitle: 'Your player profile and followed club.', icon: UserCircleIcon },
  ];
  // Anyone who plays for or manages a club can report its results.
  if (me?.player?.club_id || me?.managed_club) {
    nav.push({ to: '/me/results', eyebrow: MY_ARENA_EYEBROW, title: 'Report Results', subtitle: "Send in the score of your club's matches.", icon: ClipboardDocumentCheckIcon, matchPaths: ['/me/results/:matchId'] });
  }
  nav.push({ to: '/me/contracts', eyebrow: MY_ARENA_EYEBROW, title: 'My Contracts', subtitle: 'Offers from clubs, to sign or turn down.', icon: DocumentTextIcon });
  return nav;
};

/** A club manager's own squad, team sheets and transfers. */
export const arenaManageNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const eyebrow = me?.managed_club?.name ?? 'Club Management';
  const nav: ArenaNavItem[] = [
    { to: '/manage', end: true, eyebrow, title: 'My Club', subtitle: 'Your squad and what needs doing.', icon: Squares2X2Icon },
    { to: '/manage/teamsheets', eyebrow, title: 'Team Sheets', subtitle: 'Pick your XI for each match.', icon: ClipboardDocumentListIcon },
  ];
  if (me?.managed_club) {
    nav.push({ to: '/manage/transfers', eyebrow, title: 'Transfers', subtitle: 'Offer contracts and answer release requests.', icon: ArrowsRightLeftIcon });
  }
  return nav;
};

/** An organiser's tools, narrowed to whichever Arena features they hold. */
export const arenaAdminNavFor = (canView: (feature: FeatureKey) => boolean): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/admin', end: true, eyebrow: ORGANISER_EYEBROW, title: 'Dashboard', subtitle: 'What needs doing this season.', icon: Cog6ToothIcon },
  ];
  if (canView('arena_seasons')) {
    nav.push({ to: '/admin/seasons', eyebrow: ORGANISER_EYEBROW, title: 'Seasons', subtitle: 'Seasons, divisions, fixtures and playoffs.', icon: TrophyIcon, matchPaths: ['/admin/seasons/:id'] });
  }
  if (canView('arena_clubs')) {
    nav.push({ to: '/admin/clubs', eyebrow: ORGANISER_EYEBROW, title: 'Clubs', subtitle: 'Register clubs and assign managers.', icon: ShieldCheckIcon, matchPaths: ['/admin/clubs/:id'] });
    nav.push({ to: '/admin/players', eyebrow: ORGANISER_EYEBROW, title: 'Players', subtitle: 'Players and their registrations.', icon: UserGroupIcon });
  }
  if (canView('arena_results')) {
    nav.push({ to: '/admin/results', eyebrow: ORGANISER_EYEBROW, title: 'Results', subtitle: 'Enter scores, and confirm the ones clubs report.', icon: ClipboardDocumentListIcon, matchPaths: ['/admin/results/:matchId'] });
  }
  if (canView('arena_transfers')) {
    nav.push({ to: '/admin/transfers', eyebrow: ORGANISER_EYEBROW, title: 'Transfers', subtitle: 'Every contract offered, signed or closed.', icon: ArrowsRightLeftIcon });
  }
  return nav;
};

/** The navbar's always-visible links, plus the manager entry point into Manage. Overview is left out (the logo already links there), and so are My Arena and Admin (they're in the account dropdown). */
export const arenaPrimaryLinksFor = (user: User | null, me: ArenaMe | undefined) => {
  const links: { to: string; label: string; end?: boolean }[] = ARENA_PUBLIC_NAV.filter((n) => n.to !== '/').map((n) => ({ to: n.to, label: n.title, end: n.end }));
  if (user && me?.managed_club) links.push({ to: '/manage', label: 'Manage' });
  return links;
};

/**
 * Every link the signed-in user can reach, grouped by `eyebrow` — the "More"
 * drawer's full menu (phones and the navbar's collapsed state alike).
 */
export const arenaFullNavFor = (user: User | null, me: ArenaMe | undefined, canView: (feature: FeatureKey) => boolean): ArenaNavItem[] => {
  if (!user) return ARENA_PUBLIC_NAV;
  const nav = [...ARENA_PUBLIC_NAV, ...arenaMeNavFor(me)];
  if (me?.managed_club) nav.push(...arenaManageNavFor(me));
  const canOrganise = (['arena_seasons', 'arena_clubs', 'arena_results', 'arena_transfers'] as const).some(canView);
  if (canOrganise) nav.push(...arenaAdminNavFor(canView));
  return nav;
};

export const arenaBottomNav: DashboardBottomNavItem[] = [
  { name: 'Overview', path: '/', end: true, icon: HomeIcon, solidIcon: HomeSolid },
  { name: 'Matches', path: '/matches', icon: CalendarDaysIcon, solidIcon: CalendarDaysSolid },
  { name: 'Table', path: '/standings', icon: TableCellsIcon, solidIcon: TableCellsSolid },
  { name: 'Clubs', path: '/clubs', icon: ShieldCheckIcon, solidIcon: ShieldCheckSolid },
];
