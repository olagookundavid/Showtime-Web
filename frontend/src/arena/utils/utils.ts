import type { ArenaAccountChoice, ArenaContractStatus, ArenaInvitee, ArenaMatch, ArenaSchedule, ArenaSquadRole } from '../../types';

/** Every time in Arena is shown in West Africa Time, wherever the visitor is. */
const TZ = 'Africa/Lagos';

export const formatKickoffTime = (iso: string | null): string =>
  iso
    ? new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: TZ }).format(new Date(iso))
    : 'TBC';

export const formatMatchDate = (iso: string | null): string =>
  iso
    ? new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', timeZone: TZ }).format(new Date(iso))
    : 'Date TBC';

export const formatLongDate = (iso: string | null): string =>
  iso
    ? new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: TZ }).format(new Date(iso))
    : 'Date to be confirmed';

/** A plain yyyy-mm-dd date (no time) as "12 Oct 2026". */
export const formatDateOnly = (date: string | null | undefined): string => {
  if (!date) return '';
  const [y, m, d] = date.split('-').map(Number);
  return new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }).format(new Date(Date.UTC(y, m - 1, d)));
};

export const formatDateTime = (iso: string | null): string =>
  iso
    ? new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: TZ }).format(new Date(iso))
    : '';

/** An ISO instant as the value of a datetime-local input, in Lagos time. */
export const toLagosInput = (iso: string | null): string => {
  if (!iso) return '';
  const parts = new Intl.DateTimeFormat('sv-SE', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(iso));
  return parts.replace(' ', 'T');
};

/** A datetime-local value, read as Lagos time, as an ISO instant. */
export const fromLagosInput = (value: string): string => new Date(`${value}:00+01:00`).toISOString();

export const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'] as const;

/** "a", "a and b", "a, b and c". */
export const joinWords = (items: string[]): string =>
  items.length <= 1 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;

/**
 * "5 matches a week: Mondays at 23:00 (2 matches); Tuesdays at 23:00 and 23:30; Wednesdays at 23:00 WAT".
 * The same day and time listed twice reads as "(2 matches)".
 */
export const describeSchedule = (s: Pick<ArenaSchedule, 'match_slots'>): string => {
  const slots = s.match_slots ?? [];
  if (slots.length === 0) return 'No kick-off slots set';
  const byDay = new Map<number, Map<string, number>>();
  for (const { day, time } of [...slots].sort((a, b) => a.day - b.day || a.time.localeCompare(b.time))) {
    const times = byDay.get(day) ?? new Map<string, number>();
    times.set(time, (times.get(time) ?? 0) + 1);
    byDay.set(day, times);
  }
  const parts = [...byDay.entries()].map(([day, times]) => {
    const list = [...times.entries()].map(([time, n]) => (n > 1 ? `${time} (${n} matches)` : time));
    return `${WEEKDAYS[day] ?? 'Sunday'}s at ${joinWords(list)}`;
  });
  const count = `${slots.length} ${slots.length === 1 ? 'match' : 'matches'} a week`;
  return `${count}: ${parts.join('; ')} WAT`;
};

/** A prize amount with its currency in front: "$1,200". */
export const formatPrize = (amount: number, currency: string): string => `${currency}${amount.toLocaleString('en-US')}`;

export const POSITIONS = ['GK', 'CB', 'LB', 'RB', 'LWB', 'RWB', 'CDM', 'CM', 'CAM', 'LM', 'RM', 'LW', 'RW', 'ST'] as const;

/** Positions back to front, left to right, as a squad list reads (the owner's order;
 * each wing-back follows its full-back, and CAM, LM and RM sit between CM and the wingers). */
const POSITION_ORDER: readonly string[] = ['GK', 'LB', 'LWB', 'CB', 'RB', 'RWB', 'CDM', 'CM', 'CAM', 'LM', 'RM', 'LW', 'RW', 'ST'];

/** Sort key for a position: GK lowest, ST highest, anything unknown last. */
export const positionRank = (position: string): number => {
  const i = POSITION_ORDER.indexOf(position);
  return i === -1 ? POSITION_ORDER.length : i;
};

export const PLATFORMS = [
  { value: 'PS', label: 'PlayStation' },
  { value: 'XBOX', label: 'Xbox' },
  { value: 'PC', label: 'PC' },
] as const;

export const SQUAD_ROLES: { value: ArenaSquadRole; label: string }[] = [
  { value: 'first_team', label: 'First team' },
  { value: 'rotation', label: 'Rotation' },
  { value: 'reserve', label: 'Reserve' },
];

export const squadRoleLabel = (role: string | undefined): string => SQUAD_ROLES.find((r) => r.value === role)?.label ?? '';

export const CONTRACT_STATUS_LABEL: Record<ArenaContractStatus, string> = {
  awaiting_release: 'Awaiting release',
  awaiting_player: 'Awaiting player',
  signed: 'Signed',
  rejected: 'Rejected',
  release_declined: 'Release declined',
  withdrawn: 'Withdrawn',
};

export const STAGE_LABEL: Record<string, string> = { league: 'League', quarter: 'Quarter-final', semi: 'Semi-final', final: 'Final' };

/** "Gameweek 12", "Semi-final" or "Final". */
export const matchRound = (m: Pick<ArenaMatch, 'stage' | 'matchweek'>): string =>
  m.stage === 'league' ? `Gameweek ${m.matchweek}` : STAGE_LABEL[m.stage];

export const formatNaira = (n: number): string => `₦${n.toLocaleString('en-NG')}`;

export const initialsOf = (name: string): string =>
  name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase() ?? '')
    .join('');

/** The message to show for a failed request: the server's own words when it sent some. */
export const errorMessage = (err: unknown, fallback = 'Something went wrong. Please try again.'): string => {
  const data = (err as { response?: { data?: { error?: string; message?: string } } })?.response?.data;
  return data?.error || data?.message || fallback;
};

export const ordinal = (n: number): string => {
  const s = ['th', 'st', 'nd', 'rd'];
  const v = n % 100;
  return n + (s[(v - 20) % 10] || s[v] || s[0]);
};

/** A report's score as "2 - 1", home first. */
export const reportScore = (r: { home_score: number; away_score: number }): string => `${r.home_score} - ${r.away_score}`;

/** What an invited person becomes, in the words of the invite messages. */
export const INVITE_ROLE = { manager: 'the manager', player: 'the player' } as const;

/** What staff are told right after an invite email goes out. */
export const inviteSentMessage = (email: string, kind: keyof typeof INVITE_ROLE): string =>
  `No Showtime account uses ${email}, so we emailed them a link to sign up. They become ${INVITE_ROLE[kind]} once they sign up with that email and verify it.`;

/** What to send to the server for a choice in the account picker. */
export const inviteeOf = (choice: ArenaAccountChoice | null): ArenaInvitee =>
  !choice ? {} : 'account' in choice ? { user_id: choice.account.id } : { email: choice.email };
