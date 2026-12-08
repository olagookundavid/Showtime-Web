// Fan predictions. Mirrors backend/internal/dto/prediction.go and
// backend/internal/domain/prediction.go — keep the two in step.

export type PredictionKind =
    | 'MATCH_RESULT'
    | 'TOTAL_OU'
    | 'MATCH_XP_OU'
    | 'TEAM_XP_OU'
    | 'FIRST_SCORE'
    | 'FIRST_TD'
    | 'CUSTOM';

export type PredictionRoundStatus = 'DRAFT' | 'OPEN' | 'CLOSED';

/** CLINCHED and BUSTED are provisional; WON, LOST and VOID are settled. */
export type PredictionPickState = 'PENDING' | 'CLINCHED' | 'BUSTED' | 'WON' | 'LOST' | 'VOID';

export type PredictionMarginBand = '1-6' | '7-12' | '13-18' | '19+';

/**
 * A fan's answer. Which fields apply depends on the market kind:
 * MATCH_RESULT side HOME|AWAY|DRAW (+ band for HOME/AWAY), TOTAL_OU / MATCH_XP_OU /
 * TEAM_XP_OU choice OVER|UNDER, FIRST_SCORE side HOME|AWAY|NONE,
 * FIRST_TD player_id (a featured player id, "OTHER" or "NONE"), CUSTOM option
 * (one of the market's options).
 */
export interface PredictionPick {
    side?: string;
    band?: string;
    choice?: string;
    player_id?: string;
    option?: string;
}

export interface PredictionTeam {
    id: string;
    name: string;
    short_name: string;
    logo: string;
}

export interface PredictionPlayerOption {
    id: string;
    name: string;
    jersey_number: number;
    position: string;
    image: string;
    /** HOME | AWAY | '' when not on either sheet. */
    team_side: string;
}

/** The scoring table. Commissioner-tunable. */
export interface PredictionPoints {
    winner: number;
    margin_band: number;
    total_ou: number;
    match_xp_ou: number;
    team_xp_ou: number;
    first_score: number;
    first_td: number;
    banker_multiplier: number;
}

export interface PredictionRoundSummary {
    id: string;
    name: string;
    status: PredictionRoundStatus;
    match_count: number;
    first_kickoff?: string;
    last_kickoff?: string;
    /** Distinct fans with at least one pick. */
    players: number;
    accepting_picks: boolean;
    /** When picks stop for the whole round: the admin's time, else the first kickoff. */
    closes_at?: string;
    /** true when an admin set it by hand rather than the first-kickoff default. */
    closes_at_custom: boolean;
}

export interface PredictionMatchFacts {
    /** SCHEDULED | LIVE | FINISHED | POSTPONED */
    status: string;
    home_score: number | null;
    away_score: number | null;
    has_play_log: boolean;
    home_xp: number;
    away_xp: number;
    /** HOME | AWAY, '' until a scoring play is logged. */
    first_score_side: string;
    /** Display name, '' until a touchdown is logged. */
    first_td_player: string;
    confirmed: boolean;
    voided: boolean;
    void_reason?: string;
    updated_at?: string;
}

export interface PredictionMyPick {
    pick: PredictionPick;
    banker: boolean;
    state: PredictionPickState;
    /** Provisional unless `settled`. */
    points: number;
    settled: boolean;
}

export interface PredictionMarketView {
    id: string;
    kind: PredictionKind;
    line?: number;
    team_side?: string;
    players?: PredictionPlayerOption[];
    /** CUSTOM scenarios: the admin's question and the answers to choose from. */
    question?: string;
    options?: string[];
    /** Bonus markets count against the fan's bonus allowance; MATCH_RESULT does not. */
    is_bonus: boolean;
    points: number;
    band_points?: number;
    /** Option id (HOME, OVER, a player id, ...) to number of fans. Only after kickoff. */
    crowd?: Record<string, number>;
    mine?: PredictionMyPick;
}

export interface PredictionMatchView {
    match_id: string;
    home: PredictionTeam;
    away: PredictionTeam;
    start_time: string;
    venue: string;
    locked: boolean;
    facts: PredictionMatchFacts;
    markets: PredictionMarketView[];
}

export interface PredictionMe {
    bonus_used: number;
    bonus_allowed: number;
    banker_used: number;
    banker_allowed: number;
    picks_made: number;
    settled_points: number;
    provisional_points: number;
    tiebreaker_total?: number | null;
}

export interface PredictionTiebreaker {
    match_id: string;
    home: PredictionTeam;
    away: PredictionTeam;
    locked: boolean;
    actual_total?: number | null;
}

export interface PredictionCard {
    round: PredictionRoundSummary;
    bonus_picks: number;
    bankers: number;
    tiebreaker?: PredictionTiebreaker;
    matches: PredictionMatchView[];
    /** Absent when signed out. */
    me?: PredictionMe;
    points: PredictionPoints;
    generated_at: string;
}

export interface SavePickRequest {
    market_id: string;
    pick: PredictionPick;
    banker: boolean;
}

/** Replaces the fan's picks on every unlocked market. Send the whole card every time. */
export interface SaveCardRequest {
    picks: SavePickRequest[];
    tiebreaker_total: number | null;
}

export interface PredictionUpdatedEvent {
    round_id: string;
    match_id: string;
    updated_at: string;
}

export interface PredictionLeaderboardRow {
    rank: number;
    user_id: string;
    name: string;
    settled_points: number;
    correct_picks: number;
    settled_picks: number;
    tiebreaker_diff?: number | null;
    prize_eligible: boolean;
    is_me: boolean;
}

export interface PredictionLeaderboard {
    /** 'round' | 'season' */
    scope: string;
    round_id?: string;
    rows: PredictionLeaderboardRow[];
    me?: PredictionLeaderboardRow | null;
    total: number;
}

export interface PredictionPointsInfo {
    points: PredictionPoints;
    bonus_picks: number;
    bankers: number;
}

// ── Admin ────────────────────────────────────────────────────────────────────

export interface CreatePredictionRoundRequest {
    name: string;
    event_day_id?: string | null;
    bonus_picks?: number | null;
    bankers?: number | null;
    tiebreaker_match_id?: string | null;
    /** ISO time picks close. Leave out for the default, the first kickoff. */
    closes_at?: string | null;
}

export interface UpdatePredictionRoundRequest {
    name?: string;
    event_day_id?: string | null;
    bonus_picks?: number | null;
    bankers?: number | null;
    tiebreaker_match_id?: string | null;
    /** true clears the tie-breaker match / event day. */
    clear_tiebreaker?: boolean;
    clear_event_day?: boolean;
    closes_at?: string | null;
    /** true returns to the default (first kickoff). */
    clear_closes_at?: boolean;
}

export interface GenerateMarketsRequest {
    match_ids: string[];
}

/** Creates or edits one market. match_id, kind and team_side apply on create only. */
export interface PredictionMarketRequest {
    match_id?: string;
    kind?: PredictionKind;
    line?: number | null;
    team_side?: string;
    featured_player_ids?: string[];
    /** CUSTOM scenarios: question, 2 to 6 options, points for a right answer. */
    question?: string;
    options?: string[];
    points?: number;
}

export interface PredictionAdminMarket {
    id: string;
    match_id: string;
    kind: PredictionKind;
    line?: number;
    team_side?: string;
    featured_player_ids?: string[];
    players?: PredictionPlayerOption[];
    /** CUSTOM scenarios. `answer` is the option that came true, absent until the admin records it. */
    question?: string;
    options?: string[];
    answer?: string;
    points?: number;
    /** Fans who have picked. Editing and deleting are blocked once above 0. */
    picks: number;
    label: string;
}

export interface PredictionMatchAdmin {
    match_id: string;
    home: PredictionTeam;
    away: PredictionTeam;
    start_time: string;
    facts: PredictionMatchFacts;
    round_id?: string;
    round_name?: string;
    picks: number;
    waiting_days: number;
    confirmed_at?: string;
    warnings?: string[];
    markets?: PredictionAdminMarket[];
}

export interface PredictionAdminRound {
    round: PredictionRoundSummary;
    event_day_id?: string | null;
    bonus_picks: number;
    bankers: number;
    tiebreaker_match_id?: string | null;
    matches: PredictionMatchAdmin[];
}

export interface PredictionMatchOption {
    match_id: string;
    home: PredictionTeam;
    away: PredictionTeam;
    start_time: string;
    status: string;
    in_another_round: boolean;
}

export interface ConfirmResultsRequest {
    /** false un-confirms, re-opening the picks as provisional. */
    confirmed: boolean;
}

export interface VoidMatchRequest {
    voided: boolean;
    reason: string;
}

export interface PredictionSettings {
    points: PredictionPoints;
}
