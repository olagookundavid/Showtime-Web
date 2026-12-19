import {
  ArrowsRightLeftIcon,
  CalendarDaysIcon,
  ChartBarIcon,
  ClipboardDocumentCheckIcon,
  ClipboardDocumentListIcon,
  Cog6ToothIcon,
  DocumentTextIcon,
  HomeIcon,
  ScaleIcon,
  ShieldCheckIcon,
  Squares2X2Icon,
  TableCellsIcon,
  TrophyIcon,
  UserCircleIcon,
  UserGroupIcon,
} from '@heroicons/react/24/outline';
import type { ComponentType } from 'react';
import type { FeatureKey } from '../../config/featureAccess';
import type { ArenaMe } from '../../types';
import type { DashboardBottomNavItem, DashboardNavSection } from '../../components/dashboard/dashboardNav';

export interface ArenaNavItem {
  to: string;
  /** Exact-match only (the root "/" and "/esports/manage" index links need this). */
  end?: boolean;
  /** The hero's eyebrow label while this page is active — also the "More" drawer's section heading. */
  eyebrow: string;
  title: string;
  subtitle?: string;
  icon?: ComponentType<{ className?: string }>;
  /** Detail-route patterns (e.g. "/esports/matches/:id") that should still count as this section being active. */
  matchPaths?: string[];
}

const COMPETITION_EYEBROW = 'E-Sports League';
const MY_ARENA_EYEBROW = 'My Arena';
const ORGANISER_EYEBROW = 'League Admin';

/** The competition: what any visitor sees, signed in or not. */
const ARENA_PUBLIC_NAV: ArenaNavItem[] = [
  { to: '/esports', end: true, eyebrow: COMPETITION_EYEBROW, title: 'Home', subtitle: 'The competitive EA FC Pro Clubs league.', icon: HomeIcon },
  { to: '/esports/overview', eyebrow: COMPETITION_EYEBROW, title: 'Overview', subtitle: 'The season at a glance.', icon: Squares2X2Icon },
  { to: '/esports/matches', eyebrow: COMPETITION_EYEBROW, title: 'Matches', subtitle: 'Every fixture and result.', icon: CalendarDaysIcon, matchPaths: ['/esports/matches/:id'] },
  { to: '/esports/standings', eyebrow: COMPETITION_EYEBROW, title: 'Standings', subtitle: 'The league table.', icon: TableCellsIcon },
  { to: '/esports/players', eyebrow: COMPETITION_EYEBROW, title: 'Player Stats', subtitle: 'Goals, assists and ratings.', icon: ChartBarIcon, matchPaths: ['/esports/players/:id'] },
  { to: '/esports/clubs', eyebrow: COMPETITION_EYEBROW, title: 'Clubs', subtitle: 'Every club and its squad.', icon: ShieldCheckIcon, matchPaths: ['/esports/clubs/:slug'] },
  { to: '/esports/tournament', eyebrow: COMPETITION_EYEBROW, title: 'Tournament', subtitle: 'Format, divisions and the playoffs.', icon: TrophyIcon },
  { to: '/esports/rules', eyebrow: COMPETITION_EYEBROW, title: 'Rules', subtitle: 'Eligibility, gameplay, restarts and disputes.', icon: ScaleIcon },
];

/**
 * The public tier's nav. Organisers reach the Esports Admin dashboard through
 * the navbar's account menu now, not a tab in this carousel.
 */
export const arenaPublicNavFor = (): ArenaNavItem[] => ARENA_PUBLIC_NAV;

/** A signed-in visitor's own profile, contracts and results reporting. */
export const arenaMeNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/esports/me', end: true, eyebrow: MY_ARENA_EYEBROW, title: 'My Profile', subtitle: 'Your player profile and followed club.', icon: UserCircleIcon },
  ];
  // Anyone who plays for or manages a club can report its results.
  if (me?.player?.club_id || me?.managed_club) {
    nav.push({ to: '/esports/me/results', eyebrow: MY_ARENA_EYEBROW, title: 'Report Results', subtitle: "Send in the score of your club's matches.", icon: ClipboardDocumentCheckIcon, matchPaths: ['/esports/me/results/:matchId'] });
  }
  nav.push({ to: '/esports/me/contracts', eyebrow: MY_ARENA_EYEBROW, title: 'My Contracts', subtitle: 'Offers from clubs, to sign or turn down.', icon: DocumentTextIcon });
  return nav;
};

/** A club manager's own squad, team sheets and transfers. */
export const arenaManageNavFor = (me: ArenaMe | undefined): ArenaNavItem[] => {
  const eyebrow = me?.managed_club?.name ?? 'Club Management';
  const nav: ArenaNavItem[] = [
    { to: '/esports/manage', end: true, eyebrow, title: 'My Club', subtitle: 'Your squad and what needs doing.', icon: Squares2X2Icon },
    { to: '/esports/manage/teamsheets', eyebrow, title: 'Team Sheets', subtitle: 'Pick your XI for each match.', icon: ClipboardDocumentListIcon },
  ];
  if (me?.managed_club) {
    nav.push({ to: '/esports/manage/transfers', eyebrow, title: 'Transfers', subtitle: 'Offer contracts and answer release requests.', icon: ArrowsRightLeftIcon });
  }
  return nav;
};

/** An organiser's tools, narrowed to whichever Arena features they hold. */
export const arenaAdminNavFor = (canView: (feature: FeatureKey) => boolean): ArenaNavItem[] => {
  const nav: ArenaNavItem[] = [
    { to: '/esports/admin', end: true, eyebrow: ORGANISER_EYEBROW, title: 'Dashboard', subtitle: 'What needs doing this season.', icon: Cog6ToothIcon },
  ];
  if (canView('arena_seasons')) {
    nav.push({ to: '/esports/admin/seasons', eyebrow: ORGANISER_EYEBROW, title: 'Seasons', subtitle: 'Seasons, divisions, fixtures and playoffs.', icon: TrophyIcon, matchPaths: ['/esports/admin/seasons/:id'] });
  }
  if (canView('arena_clubs')) {
    nav.push({ to: '/esports/admin/clubs', eyebrow: ORGANISER_EYEBROW, title: 'Clubs', subtitle: 'Register clubs and assign managers.', icon: ShieldCheckIcon, matchPaths: ['/esports/admin/clubs/:id'] });
    nav.push({ to: '/esports/admin/players', eyebrow: ORGANISER_EYEBROW, title: 'Players', subtitle: 'Players and their registrations.', icon: UserGroupIcon });
  }
  if (canView('arena_results')) {
    nav.push({ to: '/esports/admin/results', eyebrow: ORGANISER_EYEBROW, title: 'Results', subtitle: 'Enter scores, and confirm the ones clubs report.', icon: ClipboardDocumentListIcon, matchPaths: ['/esports/admin/results/:matchId'] });
  }
  if (canView('arena_transfers')) {
    nav.push({ to: '/esports/admin/transfers', eyebrow: ORGANISER_EYEBROW, title: 'Transfers', subtitle: 'Every contract offered, signed or closed.', icon: ArrowsRightLeftIcon });
  }
  if (canView('arena_rules')) {
    nav.push({ to: '/esports/admin/rules', eyebrow: ORGANISER_EYEBROW, title: 'Rules', subtitle: 'Edit the rules everyone sees.', icon: ScaleIcon });
  }
  return nav;
};

/** The Esports Admin dashboard's sidebar, in the same shape the Showtime admin panel's sidebar uses. */
export const esportsAdminSectionsFor = (canView: (feature: FeatureKey) => boolean): DashboardNavSection[] => [
  {
    title: ORGANISER_EYEBROW,
    links: arenaAdminNavFor(canView).map((item) => ({
      name: item.title,
      path: item.to,
      icon: item.icon ?? Cog6ToothIcon,
      end: item.end,
    })),
  },
];

/** Up to four of the organiser's pages, for the phone bottom nav. */
export const esportsAdminBottomNavFor = (canView: (feature: FeatureKey) => boolean): DashboardBottomNavItem[] =>
  arenaAdminNavFor(canView)
    .slice(0, 4)
    .map((item) => ({
      name: item.title,
      path: item.to,
      end: item.end,
      icon: item.icon ?? Cog6ToothIcon,
      solidIcon: item.icon ?? Cog6ToothIcon,
    }));
