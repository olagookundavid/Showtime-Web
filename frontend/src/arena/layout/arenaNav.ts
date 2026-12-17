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
import type { ComponentType } from 'react';
import { ARENA_FEATURES, type FeatureKey } from '../../config/featureAccess';
import type { ArenaMe } from '../../types';

export interface ArenaNavItem {
  to: string;
  /** Exact-match only (the root "/" and "/e-sports/manage" index links need this). */
  end?: boolean;
  /** The hero's eyebrow label while this page is active — also the "More" drawer's section heading. */
  eyebrow: string;
  title: string;
  subtitle?: string;
  icon?: ComponentType<{ className?: string }>;
  /** Detail-route patterns (e.g. "/e-sports/matches/:id") that should still count as this section being active. */
  matchPaths?: string[];
}

const COMPETITION_EYEBROW = 'E-Sports League';
const MY_ARENA_EYEBROW = 'My Arena';
const ORGANISER_EYEBROW = 'League Admin';

/** The competition: what any visitor sees, signed in or not. */
const ARENA_PUBLIC_NAV: ArenaNavItem[] = [
  { to: '/e-sports', end: true, eyebrow: COMPETITION_EYEBROW, title: 'Home', subtitle: 'The competitive EA FC Pro Clubs league.', icon: HomeIcon },
  { to: '/e-sports/overview', eyebrow: COMPETITION_EYEBROW, title: 'Overview', subtitle: 'The season at a glance.', icon: Squares2X2Icon },
  { to: '/e-sports/matches', eyebrow: COMPETITION_EYEBROW, title: 'Matches', subtitle: 'Every fixture and result.', icon: CalendarDaysIcon, matchPaths: ['/e-sports/matches/:id'] },
  { to: '/e-sports/standings', eyebrow: COMPETITION_EYEBROW, title: 'Standings', subtitle: 'The league table.', icon: TableCellsIcon },
  { to: '/e-sports/players', eyebrow: COMPETITION_EYEBROW, title: 'Player Stats', subtitle: 'Goals, assists and ratings.', icon: ChartBarIcon, matchPaths: ['/e-sports/players/:id'] },
  { to: '/e-sports/clubs', eyebrow: COMPETITION_EYEBROW, title: 'Clubs', subtitle: 'Every club and its squad.', icon: ShieldCheckIcon, matchPaths: ['/e-sports/clubs/:slug'] },
  { to: '/e-sports/tournament', eyebrow: COMPETITION_EYEBROW, title: 'Tournament', subtitle: 'Format, divisions and the playoffs.', icon: TrophyIcon },
  { to: '/e-sports/me', eyebrow: MY_ARENA_EYEBROW, title: 'My Arena', subtitle: 'Your profile, contracts and results.', icon: UserCircleIcon },
];

/**
 * The public tier's nav, plus a League Admin tab for whoever holds an Arena
 * organiser feature — the same audience the old ArenaNavbar showed an
 * "Admin" account-menu entry to, just surfaced in the hero's nav carousel
 * instead now that there's no separate Arena navbar/account menu.
 */
export const arenaPublicNavFor = (canView: (feature: FeatureKey) => boolean): ArenaNavItem[] => {
  if (!ARENA_FEATURES.some(canView)) return ARENA_PUBLIC_NAV;
  return [
    ...ARENA_PUBLIC_NAV,
    { to: '/e-sports/admin', eyebrow: ORGANISER_EYEBROW, title: 'League Admin', subtitle: 'Seasons, clubs, results and transfers.', icon: Cog6ToothIcon },
  ];
};

/** A signed-in visitor's own profile, contracts and results reporting. */
export const arenaMeNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/e-sports/me', end: true, eyebrow: MY_ARENA_EYEBROW, title: 'My Profile', subtitle: 'Your player profile and followed club.', icon: UserCircleIcon },
  ];
  // Anyone who plays for or manages a club can report its results.
  if (me?.player?.club_id || me?.managed_club) {
    nav.push({ to: '/e-sports/me/results', eyebrow: MY_ARENA_EYEBROW, title: 'Report Results', subtitle: "Send in the score of your club's matches.", icon: ClipboardDocumentCheckIcon, matchPaths: ['/e-sports/me/results/:matchId'] });
  }
  nav.push({ to: '/e-sports/me/contracts', eyebrow: MY_ARENA_EYEBROW, title: 'My Contracts', subtitle: 'Offers from clubs, to sign or turn down.', icon: DocumentTextIcon });
  return nav;
};

/** A club manager's own squad, team sheets and transfers. */
export const arenaManageNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const eyebrow = me?.managed_club?.name ?? 'Club Management';
  const nav: ArenaNavItem[] = [
    { to: '/e-sports/manage', end: true, eyebrow, title: 'My Club', subtitle: 'Your squad and what needs doing.', icon: Squares2X2Icon },
    { to: '/e-sports/manage/teamsheets', eyebrow, title: 'Team Sheets', subtitle: 'Pick your XI for each match.', icon: ClipboardDocumentListIcon },
  ];
  if (me?.managed_club) {
    nav.push({ to: '/e-sports/manage/transfers', eyebrow, title: 'Transfers', subtitle: 'Offer contracts and answer release requests.', icon: ArrowsRightLeftIcon });
  }
  return nav;
};

/** An organiser's tools, narrowed to whichever Arena features they hold. */
export const arenaAdminNavFor = (canView: (feature: FeatureKey) => boolean): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/e-sports/admin', end: true, eyebrow: ORGANISER_EYEBROW, title: 'Dashboard', subtitle: 'What needs doing this season.', icon: Cog6ToothIcon },
  ];
  if (canView('arena_seasons')) {
    nav.push({ to: '/e-sports/admin/seasons', eyebrow: ORGANISER_EYEBROW, title: 'Seasons', subtitle: 'Seasons, divisions, fixtures and playoffs.', icon: TrophyIcon, matchPaths: ['/e-sports/admin/seasons/:id'] });
  }
  if (canView('arena_clubs')) {
    nav.push({ to: '/e-sports/admin/clubs', eyebrow: ORGANISER_EYEBROW, title: 'Clubs', subtitle: 'Register clubs and assign managers.', icon: ShieldCheckIcon, matchPaths: ['/e-sports/admin/clubs/:id'] });
    nav.push({ to: '/e-sports/admin/players', eyebrow: ORGANISER_EYEBROW, title: 'Players', subtitle: 'Players and their registrations.', icon: UserGroupIcon });
  }
  if (canView('arena_results')) {
    nav.push({ to: '/e-sports/admin/results', eyebrow: ORGANISER_EYEBROW, title: 'Results', subtitle: 'Enter scores, and confirm the ones clubs report.', icon: ClipboardDocumentListIcon, matchPaths: ['/e-sports/admin/results/:matchId'] });
  }
  if (canView('arena_transfers')) {
    nav.push({ to: '/e-sports/admin/transfers', eyebrow: ORGANISER_EYEBROW, title: 'Transfers', subtitle: 'Every contract and the transfer window.', icon: ArrowsRightLeftIcon });
  }
  return nav;
};
