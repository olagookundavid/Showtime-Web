// E-Sports League (EA FC Pro Clubs tournament). These mirror the JSON the
// /api/v1/arena endpoints return; keep them in step with backend/internal/arena.

export type ArenaSeasonStatus = "setup" | "active" | "playoffs" | "completed";
export type ArenaMatchStage = "league" | "quarter" | "semi" | "final";
export type ArenaMatchStatus = "scheduled" | "completed" | "forfeit" | "postponed";
export type ArenaContractStatus =
  | "awaiting_release"
  | "awaiting_player"
  | "signed"
  | "rejected"
  | "release_declined"
  | "withdrawn";
export type ArenaSquadRole = "first_team" | "rotation" | "reserve";
export type ArenaPlatform = "PS" | "XBOX" | "PC";
export type ArenaSheetStatus = "draft" | "submitted";

/** One place in the weekly calendar a match can be played. */
export interface ArenaMatchSlot {
  /** 0 = Sunday ... 6 = Saturday, in Lagos time. */
  day: number;
  /** Kick-off time, HH:MM in WAT. */
  time: string;
}

/** When matches are played. A season sets it once and its divisions use it. Each match gets its own slot, in order, week after week. */
export interface ArenaSchedule {
  /** Any number of slots; the same day and time may be listed twice to play two matches at once. */
  match_slots: ArenaMatchSlot[];
}

/** One prize the organiser has set for a season. */
export interface ArenaPrize {
  id: string;
  label: string;
  /** Whole amount, in the season's prize currency. */
  amount: number;
  sort_order: number;
}

export interface ArenaSeason extends ArenaSchedule {
  id: string;
  number: number;
  name: string;
  starts_on: string | null;
  ends_on: string | null;
  status: ArenaSeasonStatus;
  /** Currency symbol shown before each prize amount. */
  prize_currency: string;
  /** How many managers each club may have while this is the current season (1 to 10). */
  max_managers: number;
  /** Always present on a single season and on the public scope; may be missing on the seasons list. */
  prizes?: ArenaPrize[];
  created_at: string;
  updated_at: string;
  divisions?: ArenaDivision[];
}

export interface ArenaDivision extends ArenaSchedule {
  id: string;
  season_id: string;
  name: string;
  description: string;
  sort_order: number;
  playoff_spots: 0 | 2 | 4 | 7;
  club_ids: string[];
  club_count: number;
  /** True once a result is in: clubs can't be moved and fixtures can't be deleted. */
  locked: boolean;
}

/** One rule (e.g. "1.1") under a rule section. An inactive rule is a draft: hidden from the public rulebook. */
export interface ArenaRuleItem {
  id: string;
  section_id: string;
  number: string;
  body: string;
  sort_order: number;
  active: boolean;
  created_at: string;
  updated_at: string;
}

/** One numbered heading in the league rulebook (e.g. "1.0 Administration and eligibility"). */
export interface ArenaRuleSection {
  id: string;
  number: string;
  title: string;
  sort_order: number;
  items: ArenaRuleItem[];
  created_at: string;
  updated_at: string;
}

export interface ArenaRuleSectionInput {
  number: string;
  title: string;
  sort_order: number;
}

export interface ArenaRuleItemInput {
  number: string;
  body: string;
  sort_order: number;
  active: boolean;
}

export interface ArenaClubRef {
  id: string;
  slug: string;
  name: string;
  short: string;
  color: string;
  crest_url: string;
}

export interface ArenaClub {
  id: string;
  slug: string;
  name: string;
  short: string;
  color: string;
  crest_url: string;
  founded_year: number | null;
  /** The club's managers, oldest first. All have the same powers. Missing on the public pages. */
  managers?: ArenaClubManager[];
  /** Staff only: people emailed a sign-up link to manage the club. Each holds a manager seat. */
  pending_invites?: ArenaInvite[];
  /** Staff only: how many managers the current season allows each club. */
  manager_limit?: number;
  status: "active" | "archived";
  division_id?: string | null;
  division_name?: string;
  squad_size: number;
  has_played: boolean;
  created_at: string;
}

/** One person who manages a club. */
export interface ArenaClubManager {
  user_id: string;
  name: string;
  email: string;
  added_at: string;
}

/** Someone staff chose who has no Showtime account yet, so was emailed a sign-up link. */
export interface ArenaInvite {
  email: string;
  created_at: string;
}

/** A Showtime account, as shown when staff choose a manager or a player's account. */
export interface ArenaAccount {
  id: string;
  name: string;
  email: string;
  /** The club this account already manages, or "". */
  manages_club: string;
  /** The gamertag of the player already linked to this account, or "". */
  player: string;
}

/** Who staff chose: an account found by search, or just an email (invited if it has no account). Neither means nobody. */
export interface ArenaInvitee {
  user_id?: string;
  email?: string;
}

/** The choice made in the account picker: a found account, or an email to invite. */
export type ArenaAccountChoice = { account: ArenaAccount } | { email: string };

export interface ArenaPlayer {
  id: string;
  user_id: string | null;
  /** Staff only: the person was emailed a sign-up link and is not linked yet. */
  pending_invite?: ArenaInvite | null;
  gamertag: string;
  ea_id: string;
  platform: ArenaPlatform;
  primary_position: string;
  avatar_url: string;
  club_id: string | null;
  club_slug?: string;
  club_name?: string;
  club_short?: string;
  club_color?: string;
  shirt_number: number | null;
  squad_role?: ArenaSquadRole | "";
  created_at: string;
}

export interface ArenaMatch {
  id: string;
  season_id: string;
  division_id: string;
  division_name?: string;
  stage: ArenaMatchStage;
  matchweek: number;
  home_club_id: string | null;
  away_club_id: string | null;
  home: ArenaClubRef | null;
  away: ArenaClubRef | null;
  kickoff_at: string | null;
  status: ArenaMatchStatus;
  home_score: number | null;
  away_score: number | null;
  penalty_winner: "home" | "away" | null;
  feeds_match_id: string | null;
  feeds_slot: "home" | "away" | null;
}

export interface ArenaStandingRow {
  rank: number;
  club: ArenaClubRef;
  played: number;
  won: number;
  drawn: number;
  lost: number;
  gf: number;
  ga: number;
  gd: number;
  points: number;
  /** Last five results, oldest first, e.g. "WWDLW". */
  form: string;
}

export interface ArenaPlayerSeasonStats {
  player_id: string;
  gamertag: string;
  position: string;
  club_id: string;
  club_name: string;
  club_short: string;
  club_color: string;
  shirt_number: number | null;
  avatar_url: string;
  apps: number;
  goals: number;
  assists: number;
  avg_rating: number | null;
  motms: number;
  /** Season totals/averages across every match counted above, in the same
   * shape as a single match's detail. */
  detail?: ArenaPlayerStatDetail | null;
}

export interface ArenaPlayerStat {
  match_id: string;
  player_id: string;
  club_id: string;
  gamertag?: string;
  /** The player's main position, not the slot they filled that match. */
  position?: string;
  started: boolean;
  goals: number;
  assists: number;
  rating: number | null;
  motm: boolean;
  detail?: ArenaPlayerStatDetail | null;
}

/** The full EA FC-style breakdown for one player in one match, beyond goals,
 * assists and rating. Every field is optional: an admin fills in only what
 * they have. The goalkeeping fields only mean something for whoever played
 * in goal that match. */
export interface ArenaPlayerStatDetail {
  shots?: number | null;
  shot_accuracy?: number | null;
  passes?: number | null;
  pass_accuracy?: number | null;
  dribbles?: number | null;
  dribble_success_rate?: number | null;
  tackles?: number | null;
  tackle_success_rate?: number | null;
  offsides?: number | null;
  fouls_committed?: number | null;
  possession_won?: number | null;
  possession_lost?: number | null;
  minutes_played?: number | null;
  distance_covered_km?: number | null;
  distance_sprinted_km?: number | null;

  gk_shots_against?: number | null;
  gk_shots_on_target?: number | null;
  gk_saves?: number | null;
  gk_goals_conceded?: number | null;
  gk_save_success_rate?: number | null;
  gk_punch_saves?: number | null;
  gk_rush_saves?: number | null;
  gk_penalty_saves?: number | null;
  gk_penalty_goals_conceded?: number | null;
  gk_shootout_saves?: number | null;
  gk_shootout_goals_conceded?: number | null;
  gk_punch_clearance?: number | null;
  gk_cross_claims?: number | null;
  gk_shot_types_saved?: Record<string, number> | null;
}

export interface ArenaContractEvent {
  label: string;
  at: string;
}

export interface ArenaContract {
  id: string;
  season_id: string;
  player_id: string;
  player_name: string;
  club_id: string;
  club_name: string;
  club_short: string;
  club_color: string;
  from_club_id: string | null;
  from_club_name?: string;
  squad_role: ArenaSquadRole;
  end_date: string;
  fee_ngn: number;
  terms: string;
  status: ArenaContractStatus;
  signature: string;
  signed_at: string | null;
  reason: string;
  created_at: string;
  updated_at: string;
  events?: ArenaContractEvent[];
}

export interface ArenaFormation {
  name: string;
  slots: string[];
  /** [x, y] as a percentage of the pitch board. */
  coords: [number, number][];
}

export interface ArenaSheetSlot {
  index: number;
  position: string;
  player_id: string;
}

export interface ArenaTeamSheet {
  id: string;
  match_id: string;
  club_id: string;
  formation: string;
  captain_player_id: string | null;
  status: ArenaSheetStatus;
  revision: number;
  submitted_at: string | null;
  review_reason: string;
  starters: ArenaSheetSlot[];
  bench: string[];
  errors?: string[];
}

export interface ArenaSheetEditor {
  match: ArenaMatch;
  sheet: ArenaTeamSheet;
  roster: ArenaPlayer[];
  formations: ArenaFormation[];
  locked: boolean;
  lock_reason: string;
  errors: string[];
}

export interface ArenaSheetPlayer {
  index: number;
  position: string;
  player_id: string;
  gamertag: string;
  shirt_number: number | null;
}

/** A submitted team sheet with names, as shown on a match page. */
export interface ArenaSheetView {
  club_id: string;
  formation: string;
  captain_player_id: string;
  starters: ArenaSheetPlayer[];
  bench: ArenaSheetPlayer[];
}

export interface ArenaScope {
  season: ArenaSeason;
  division: ArenaDivision | null;
  divisions: ArenaDivision[];
}

export interface ArenaMetrics {
  clubs: number;
  players: number;
  matches_played: number;
  goals: number;
  goals_per_match: number;
  last_matchweek: number;
  total_matchweeks: number;
  next_matchweek: number;
}

export interface ArenaOverview {
  scope: ArenaScope;
  metrics: ArenaMetrics;
  latest: ArenaMatch[];
  upcoming: ArenaMatch[];
  standings: ArenaStandingRow[];
  top_scorers: ArenaPlayerSeasonStats[];
  champion: ArenaClubRef | null;
}

export interface ArenaStandingsView {
  scope: ArenaScope;
  rows: ArenaStandingRow[];
  playoff_spots: number;
  metrics: ArenaMetrics;
}

export interface ArenaMatchesView {
  scope: ArenaScope;
  matches: ArenaMatch[];
}

export interface ArenaMatchDetail {
  match: ArenaMatch;
  stats: ArenaPlayerStat[];
  sheets: ArenaSheetView[];
}

export interface ArenaClubProfile {
  club: ArenaClub;
  scope: ArenaScope | null;
  standing: ArenaStandingRow | null;
  recent: ArenaMatch[];
  upcoming: ArenaMatch[];
  squad: ArenaPlayerSeasonStats[];
  starting_xi: ArenaSheetView | null;
}

export interface ArenaPlayerStatsView {
  scope: ArenaScope;
  players: ArenaPlayerSeasonStats[];
}

export interface ArenaPlayerMatchLine {
  match_id: string;
  kickoff_at: string | null;
  club_id: string;
  opponent: string;
  home_away: "home" | "away";
  goals_for: number;
  goals_against: number;
  goals: number;
  assists: number;
  rating: number | null;
  motm: boolean;
}

export interface ArenaPlayerProfile {
  player: ArenaPlayer;
  season: ArenaPlayerSeasonStats | null;
  recent: ArenaPlayerMatchLine[];
}

export interface ArenaBracketView {
  scope: ArenaScope;
  quarters: ArenaMatch[];
  semis: ArenaMatch[];
  final: ArenaMatch | null;
  champion: ArenaClubRef | null;
}

export interface ArenaMe {
  player: ArenaPlayer | null;
  managed_club: ArenaClub | null;
  followed_club_id: string;
  open_offers: number;
  pending_releases: number;
}

// ---- admin ---------------------------------------------------------------

export interface ArenaPlannedFixture {
  matchweek: number;
  home: ArenaClubRef;
  away: ArenaClubRef;
  kickoff_at: string;
}

export interface ArenaFixturePlan {
  division: ArenaDivision;
  matchweeks: number;
  fixtures: ArenaPlannedFixture[];
}

export interface ArenaResultFormRow {
  player_id: string;
  gamertag: string;
  position: string;
  shirt_number: number | null;
  included: boolean;
  started: boolean;
  goals: number;
  assists: number;
  rating: number | null;
  motm: boolean;
  detail?: ArenaPlayerStatDetail | null;
}

export interface ArenaResultFormSide {
  club: ArenaClubRef;
  players: ArenaResultFormRow[];
}

export interface ArenaResultForm {
  match: ArenaMatch;
  home: ArenaResultFormSide;
  away: ArenaResultFormSide;
  /** Scores the clubs sent in that still wait for an organiser. Only the organiser's form carries them. */
  reports: ArenaResultReport[];
}

// ---- result reports: scores sent in by players and managers ----------------------

export type ArenaReportStatus = 'pending' | 'accepted' | 'rejected' | 'superseded' | 'withdrawn';

export interface ArenaResultReport {
  id: string;
  match_id: string;
  club_id: string;
  club: ArenaClubRef;
  /** The name on the reporter's account. */
  reported_by: string;
  home_score: number;
  away_score: number;
  penalty_winner: 'home' | 'away' | null;
  /** Optional player lines; the score is what matters. */
  stats: ArenaPlayerStat[];
  note: string;
  status: ArenaReportStatus;
  review_note: string;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
}

/** The report screen: the entry grid, plus the user's club's pending report. */
export interface ArenaReportForm extends ArenaResultForm {
  /** The user's own side of the match. */
  club_id: string;
  report: ArenaResultReport | null;
  locked: boolean;
  lock_reason: string;
}

/** A match the user's club has no result for yet. */
export interface ArenaReportableMatch extends ArenaMatch {
  can_report: boolean;
  lock_reason: string;
  /** The club's latest report on this match, while it is pending or after it was turned down. */
  report: ArenaResultReport | null;
}

export interface ArenaReportOverview {
  /** Null when the user neither plays for nor manages a club. */
  club: ArenaClubRef | null;
  matches: ArenaReportableMatch[];
}

/** One match with the reports its clubs sent in. */
export interface ArenaReportGroup {
  match: ArenaMatch;
  reports: ArenaResultReport[];
  /** True when both clubs reported and gave the same score. */
  agree: boolean;
}

export interface ArenaReportQueue {
  pending: number;
  groups: ArenaReportGroup[];
}

// ---- request bodies ----------------------------------------------------------

export interface ArenaSeasonInput extends ArenaSchedule {
  number: number;
  name: string;
  starts_on: string;
  ends_on: string;
  /** Managers per club, 1 to 10. */
  max_managers: number;
}

export interface ArenaPrizesInput {
  currency: string;
  prizes: { label: string; amount: number }[];
}

export interface ArenaDivisionInput {
  name: string;
  description: string;
  playoff_spots: number;
}

export interface ArenaFixtureRequest {
  first_date?: string;
  legs?: 1 | 2;
}

export interface ArenaClubInput {
  name: string;
  short: string;
  color: string;
  crest_url: string;
  founded_year: number | null;
  division_id?: string;
  /** Create only: the club's first manager, as a found account or an email to invite. */
  manager_user_id?: string;
  manager_email?: string;
}

export interface ArenaPlayerInput {
  gamertag: string;
  ea_id: string;
  platform: ArenaPlatform;
  primary_position: string;
  avatar_url?: string;
  user_id?: string;
  user_email?: string;
  club_id?: string;
  shirt_number?: number;
  squad_role?: ArenaSquadRole;
}

export interface ArenaMyPlayerInput {
  gamertag: string;
  ea_id: string;
  platform: ArenaPlatform;
  primary_position: string;
}

export interface ArenaStatLine {
  player_id: string;
  club_id: string;
  started: boolean;
  goals: number;
  assists: number;
  rating: number | null;
  motm: boolean;
  detail?: ArenaPlayerStatDetail | null;
}

export interface ArenaResultInput {
  home_score: number;
  away_score: number;
  penalty_winner?: "home" | "away" | "";
  forfeit_winner?: "home" | "away" | "";
  stats: ArenaStatLine[];
}

export interface ArenaReportInput {
  home_score: number;
  away_score: number;
  penalty_winner?: 'home' | 'away' | '';
  stats: ArenaStatLine[];
  note: string;
}

export interface ArenaOfferInput {
  player_id: string;
  squad_role: ArenaSquadRole;
  end_date: string;
  fee_ngn: number;
  terms: string;
}

export interface ArenaSheetSave {
  formation: string;
  starters: Record<string, string>;
  bench: string[];
  captain: string;
  submit: boolean;
}

export interface ArenaRescheduleInput {
  kickoff_at: string | null;
  postponed: boolean;
}
