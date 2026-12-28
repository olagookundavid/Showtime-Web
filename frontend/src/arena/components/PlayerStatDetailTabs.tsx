import { useState } from 'react';
import { Tabs } from '../../components';
import type { ArenaPlayerStatDetail } from '../../types';

/** Whatever's being shown — a single match line or a season's worth of
 * totals for one player — this is all these stat tabs need from it. */
export interface StatRow {
  goals: number;
  assists: number;
  detail?: ArenaPlayerStatDetail | null;
}

type DetailTab = 'summary' | 'possession' | 'shooting' | 'passing' | 'defending' | 'goalkeeping';

const DETAIL_TABS: { value: DetailTab; label: string }[] = [
  { value: 'summary', label: 'Summary' },
  { value: 'possession', label: 'Possession' },
  { value: 'shooting', label: 'Shooting' },
  { value: 'passing', label: 'Passing' },
  { value: 'defending', label: 'Defending' },
  { value: 'goalkeeping', label: 'Goalkeeping' },
];

type Agg = 'sum' | 'avg';

interface StatDef {
  key: string;
  label: string;
  unit?: '%' | 'km';
  agg: Agg;
  value: (s: StatRow) => number | null | undefined;
}

const GOALS: StatDef = { key: 'goals', label: 'Goals', agg: 'sum', value: (s) => s.goals };
const ASSISTS: StatDef = { key: 'assists', label: 'Assists', agg: 'sum', value: (s) => s.assists };
const SHOTS: StatDef = { key: 'shots', label: 'Shots', agg: 'sum', value: (s) => s.detail?.shots };
const SHOT_ACCURACY: StatDef = { key: 'shot_accuracy', label: 'Shot accuracy', unit: '%', agg: 'avg', value: (s) => s.detail?.shot_accuracy };
const PASSES: StatDef = { key: 'passes', label: 'Passes', agg: 'sum', value: (s) => s.detail?.passes };
const PASS_ACCURACY: StatDef = { key: 'pass_accuracy', label: 'Pass accuracy', unit: '%', agg: 'avg', value: (s) => s.detail?.pass_accuracy };
const DRIBBLES: StatDef = { key: 'dribbles', label: 'Dribbles', agg: 'sum', value: (s) => s.detail?.dribbles };
const DRIBBLE_SUCCESS: StatDef = { key: 'dribble_success_rate', label: 'Dribble success rate', unit: '%', agg: 'avg', value: (s) => s.detail?.dribble_success_rate };
const TACKLES: StatDef = { key: 'tackles', label: 'Tackles', agg: 'sum', value: (s) => s.detail?.tackles };
const TACKLE_SUCCESS: StatDef = { key: 'tackle_success_rate', label: 'Tackle success rate', unit: '%', agg: 'avg', value: (s) => s.detail?.tackle_success_rate };
const OFFSIDES: StatDef = { key: 'offsides', label: 'Offsides', agg: 'sum', value: (s) => s.detail?.offsides };
const FOULS: StatDef = { key: 'fouls_committed', label: 'Fouls committed', agg: 'sum', value: (s) => s.detail?.fouls_committed };
const POSSESSION_WON: StatDef = { key: 'possession_won', label: 'Possession won', agg: 'sum', value: (s) => s.detail?.possession_won };
const POSSESSION_LOST: StatDef = { key: 'possession_lost', label: 'Possession lost', agg: 'sum', value: (s) => s.detail?.possession_lost };
const MINUTES_PLAYED: StatDef = { key: 'minutes_played', label: 'Minutes played (vs team average)', agg: 'avg', value: (s) => s.detail?.minutes_played };
const DISTANCE_COVERED: StatDef = { key: 'distance_covered_km', label: 'Distance covered (vs team average)', unit: 'km', agg: 'avg', value: (s) => s.detail?.distance_covered_km };
const DISTANCE_SPRINTED: StatDef = { key: 'distance_sprinted_km', label: 'Distance sprinted (vs team average)', unit: 'km', agg: 'avg', value: (s) => s.detail?.distance_sprinted_km };

const SUMMARY_FIELDS: StatDef[] = [
  GOALS, ASSISTS, SHOTS, SHOT_ACCURACY, PASSES, PASS_ACCURACY, DRIBBLES, DRIBBLE_SUCCESS,
  TACKLES, TACKLE_SUCCESS, OFFSIDES, FOULS, POSSESSION_WON, POSSESSION_LOST,
  MINUTES_PLAYED, DISTANCE_COVERED, DISTANCE_SPRINTED,
];
const POSSESSION_FIELDS: StatDef[] = [POSSESSION_WON, POSSESSION_LOST, DRIBBLES, DRIBBLE_SUCCESS];
const SHOOTING_FIELDS: StatDef[] = [GOALS, SHOTS, SHOT_ACCURACY];
const PASSING_FIELDS: StatDef[] = [PASSES, PASS_ACCURACY, ASSISTS];
const DEFENDING_FIELDS: StatDef[] = [TACKLES, TACKLE_SUCCESS, FOULS, OFFSIDES];

interface GKDef {
  key: string;
  label: string;
  unit?: '%';
  agg: Agg;
  value: (s: StatRow) => number | null | undefined;
}

const GK_FIELDS: GKDef[] = [
  { key: 'gk_shots_against', label: 'Shots against', agg: 'sum', value: (s) => s.detail?.gk_shots_against },
  { key: 'gk_shots_on_target', label: 'Shots on target', agg: 'sum', value: (s) => s.detail?.gk_shots_on_target },
  { key: 'gk_saves', label: 'Saves', agg: 'sum', value: (s) => s.detail?.gk_saves },
  { key: 'gk_goals_conceded', label: 'Goals conceded', agg: 'sum', value: (s) => s.detail?.gk_goals_conceded },
  { key: 'gk_save_success_rate', label: 'Save success rate', unit: '%', agg: 'avg', value: (s) => s.detail?.gk_save_success_rate },
  { key: 'gk_punch_saves', label: 'Punch saves', agg: 'sum', value: (s) => s.detail?.gk_punch_saves },
  { key: 'gk_rush_saves', label: 'Rush saves', agg: 'sum', value: (s) => s.detail?.gk_rush_saves },
  { key: 'gk_penalty_saves', label: 'Penalty saves', agg: 'sum', value: (s) => s.detail?.gk_penalty_saves },
  { key: 'gk_penalty_goals_conceded', label: 'Penalty goals conceded', agg: 'sum', value: (s) => s.detail?.gk_penalty_goals_conceded },
  { key: 'gk_shootout_saves', label: 'Shootout saves', agg: 'sum', value: (s) => s.detail?.gk_shootout_saves },
  { key: 'gk_shootout_goals_conceded', label: 'Shootout goals conceded', agg: 'sum', value: (s) => s.detail?.gk_shootout_goals_conceded },
  { key: 'gk_punch_clearance', label: 'Punch clearance', agg: 'sum', value: (s) => s.detail?.gk_punch_clearance },
  { key: 'gk_cross_claims', label: 'Cross claim', agg: 'sum', value: (s) => s.detail?.gk_cross_claims },
];

const SHOT_TYPE_LABELS: Record<string, string> = {
  normal: 'Normal',
  header: 'Header',
  volley: 'Volley',
  finesse: 'Finesse',
  long_shot: 'Long shot',
  penalty: 'Penalty',
};

const hasValue = (v: number | null | undefined): v is number => v !== null && v !== undefined;

/** Sums or averages a stat across a list of rows (a single match's team, a
 * whole season's worth of a club's rows, or just one row — aggregating one
 * row returns that row's own value). */
const aggregate = (rows: StatRow[], def: StatDef): number | null => {
  const values = rows.map(def.value).filter(hasValue);
  if (values.length === 0) return null;
  const total = values.reduce((a, b) => a + b, 0);
  if (def.agg === 'sum') return total;
  return Math.round((total / values.length) * 10) / 10;
};

const formatValue = (v: number | null | undefined, unit?: '%' | 'km'): string => {
  if (!hasValue(v)) return '—';
  if (unit === '%') return `${Math.round(v)}%`;
  if (unit === 'km') return `${v.toFixed(1)} km`;
  return String(Math.round(v));
};

/** Two columns of label/value rows: the player's own number (aggregated
 * across `playerRows`), and the same aggregate over `teamRows`. */
const CompareRows = ({ defs, playerRows, teamRows }: { defs: StatDef[]; playerRows: StatRow[]; teamRows: StatRow[] }) => {
  const any = defs.some((d) => hasValue(aggregate(playerRows, d)));
  if (!any) {
    return <p className="py-6 text-sm text-gray-500 dark:text-gray-400">No stats recorded here for this player.</p>;
  }
  return (
    <div>
      <div className="grid grid-cols-[1fr_4rem_4rem] gap-3 pb-1 text-[11px] font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400">
        <span />
        <span className="text-right">Player</span>
        <span className="text-right">Team</span>
      </div>
      <dl className="divide-y divide-gray-100 dark:divide-white/10">
        {defs.map((d) => (
          <div key={d.key} className="grid grid-cols-[1fr_4rem_4rem] items-center gap-3 py-2.5 text-sm">
            <dt className="min-w-0 text-gray-600 dark:text-gray-400">{d.label}</dt>
            <dd className="tabular text-right font-bold text-sffl-navy dark:text-white">{formatValue(aggregate(playerRows, d), d.unit)}</dd>
            <dd className="tabular text-right text-gray-500 dark:text-gray-400">{formatValue(aggregate(teamRows, d), d.unit)}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
};

/** The goalkeeper's own numbers only, aggregated across `playerRows`: there's
 * one keeper on the pitch at a time, so a team comparison wouldn't mean much. */
const GoalkeepingRows = ({ playerRows }: { playerRows: StatRow[] }) => {
  const shotTypes = new Map<string, number>();
  for (const row of playerRows) {
    for (const [type, n] of Object.entries(row.detail?.gk_shot_types_saved ?? {})) {
      if (hasValue(n)) shotTypes.set(type, (shotTypes.get(type) ?? 0) + n);
    }
  }
  const any = GK_FIELDS.some((d) => hasValue(aggregate(playerRows, d))) || shotTypes.size > 0;
  if (!any) {
    return <p className="py-6 text-sm text-gray-500 dark:text-gray-400">No goalkeeping stats recorded.</p>;
  }
  return (
    <div className="space-y-5">
      <dl className="divide-y divide-gray-100 dark:divide-white/10">
        {GK_FIELDS.map((d) => (
          <div key={d.key} className="flex items-center justify-between gap-3 py-2.5 text-sm">
            <dt className="text-gray-600 dark:text-gray-400">{d.label}</dt>
            <dd className="tabular font-bold text-sffl-navy dark:text-white">{formatValue(aggregate(playerRows, d), d.unit)}</dd>
          </div>
        ))}
      </dl>
      {shotTypes.size > 0 && (
        <div>
          <p className="mb-2 text-xs font-bold uppercase tracking-wider text-gray-500 dark:text-gray-400">Shot type saved</p>
          <dl className="divide-y divide-gray-100 dark:divide-white/10">
            {[...shotTypes.entries()].map(([type, n]) => (
              <div key={type} className="flex items-center justify-between gap-3 py-2 text-sm">
                <dt className="text-gray-600 dark:text-gray-400">{SHOT_TYPE_LABELS[type] ?? type}</dt>
                <dd className="tabular font-bold text-sffl-navy dark:text-white">{n}</dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </div>
  );
};

interface PlayerStatDetailTabsProps {
  /** The rows that make up the selected player's own numbers: one match
   * line for a single match, or every match they played for a season. */
  playerRows: StatRow[];
  /** Every row the "Team" column is aggregated over (the whole side or squad). */
  teamRows: StatRow[];
  /** Whether to offer the Goalkeeping tab at all: only keepers have those
   * stats, so pages that know the player's position can hide it otherwise. */
  showGoalkeeping?: boolean;
}

/** The Summary/Possession/Shooting/Passing/Defending/Goalkeeping tab bar and
 * its content, shared by the per-match and per-season stat views. */
export const PlayerStatDetailTabs = ({ playerRows, teamRows, showGoalkeeping = true }: PlayerStatDetailTabsProps) => {
  const [tab, setTab] = useState<DetailTab>('summary');
  const tabs = showGoalkeeping ? DETAIL_TABS : DETAIL_TABS.filter((t) => t.value !== 'goalkeeping');
  return (
    <div className="space-y-4">
      <Tabs aria-label="Stat category" items={tabs} value={tab} onChange={setTab} className="overflow-x-auto" />
      {tab === 'summary' && <CompareRows defs={SUMMARY_FIELDS} playerRows={playerRows} teamRows={teamRows} />}
      {tab === 'possession' && <CompareRows defs={POSSESSION_FIELDS} playerRows={playerRows} teamRows={teamRows} />}
      {tab === 'shooting' && <CompareRows defs={SHOOTING_FIELDS} playerRows={playerRows} teamRows={teamRows} />}
      {tab === 'passing' && <CompareRows defs={PASSING_FIELDS} playerRows={playerRows} teamRows={teamRows} />}
      {tab === 'defending' && <CompareRows defs={DEFENDING_FIELDS} playerRows={playerRows} teamRows={teamRows} />}
      {tab === 'goalkeeping' && showGoalkeeping && <GoalkeepingRows playerRows={playerRows} />}
    </div>
  );
};
