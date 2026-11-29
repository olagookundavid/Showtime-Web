export type FantasyNavItem = {
  to: string;
  /** Nav pill label. */
  label: string;
  eyebrow: string;
  title: string;
  subtitle?: string;
  /** Extra route patterns (matched via react-router-dom's matchPath) that
   * should resolve to this entry's banner/active-pill even though the
   * current pathname isn't an exact match on `to` — e.g. a step nested
   * inside this page's own flow. */
  matchPaths?: string[];
  /** false = exists for title/subtitle resolution only, never rendered as
   * a pill in the nav strip. Default true. */
  pill?: boolean;
};

const EYEBROW = "Fantasy Football";

export const FANTASY_NAV: FantasyNavItem[] = [
  {
    to: "/fantasy/dashboard",
    label: "Dashboard",
    eyebrow: EYEBROW,
    title: "DASHBOARD",
    subtitle: "Your weekly home for progress, deadlines and league standings.",
  },
  {
    to: "/fantasy/build",
    label: "Pick Team",
    eyebrow: EYEBROW,
    title: "PICK YOUR TEAM",
    subtitle: "Arrange your starting 14 and bench before the deadline.",
  },
  {
    to: "/fantasy/transfers",
    label: "Transfers",
    eyebrow: EYEBROW,
    title: "TRANSFERS",
    subtitle: "Buy and sell players to build your squad.",
  },
  {
    to: "/fantasy/points",
    label: "Points",
    eyebrow: EYEBROW,
    title: "POINTS",
    subtitle:
      "Your score every gameweek, against the average and where you ranked — including the pitch for any past gameweek.",
  },
  {
    to: "/fantasy/leagues",
    label: "Leagues",
    eyebrow: EYEBROW,
    title: "LEAGUES & PRIZE POOLS",
    subtitle: "Join private leagues with friends or official cash-prize competitions.",
    matchPaths: ["/fantasy/leagues/confirm"],
  },
  {
    to: "/fantasy/leaderboard",
    label: "Standings",
    eyebrow: EYEBROW,
    title: "STANDINGS",
    subtitle: "See how every manager and league ranks this season.",
    // Also matches every deep link into a specific league's table (from a
    // league card, the dashboard, pick-team/points sidebars, weekly report),
    // so this pill lights up there too.
    matchPaths: ["/fantasy/leaderboard/:id"],
  },
  {
    to: "/fantasy/wallet",
    label: "Prize Wallet",
    eyebrow: EYEBROW,
    title: "PRIZE WALLET",
    subtitle: "See what you've won and request a payout to your bank account.",
  },
  {
    to: "/fantasy/analytics",
    label: "Weekly Report",
    eyebrow: EYEBROW,
    title: "WEEKLY REPORT",
    subtitle: "Who's in form, who everyone's picking and this gameweek's dream team.",
  },
  {
    to: "/fantasy/players",
    label: "Player Leaderboard",
    eyebrow: EYEBROW,
    title: "PLAYER LEADERBOARD",
    subtitle: "Every player ranked by fantasy points, price and ownership.",
  },
];
