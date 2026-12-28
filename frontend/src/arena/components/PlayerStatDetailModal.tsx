import { useState } from 'react';
import { Button, Field, Input, Modal, Tabs } from '../../components';
import type { ArenaPlayerStatDetail } from '../../types';

type Tab = 'possession' | 'shooting' | 'passing' | 'defending' | 'goalkeeping';

const TABS: { value: Tab; label: string }[] = [
  { value: 'possession', label: 'Possession' },
  { value: 'shooting', label: 'Shooting' },
  { value: 'passing', label: 'Passing' },
  { value: 'defending', label: 'Defending' },
  { value: 'goalkeeping', label: 'Goalkeeping' },
];

type CountKey =
  | 'shots'
  | 'passes'
  | 'dribbles'
  | 'tackles'
  | 'offsides'
  | 'fouls_committed'
  | 'possession_won'
  | 'possession_lost'
  | 'minutes_played'
  | 'gk_shots_against'
  | 'gk_shots_on_target'
  | 'gk_saves'
  | 'gk_goals_conceded'
  | 'gk_punch_saves'
  | 'gk_rush_saves'
  | 'gk_penalty_saves'
  | 'gk_penalty_goals_conceded'
  | 'gk_shootout_saves'
  | 'gk_shootout_goals_conceded'
  | 'gk_punch_clearance'
  | 'gk_cross_claims';

type PercentKey = 'shot_accuracy' | 'pass_accuracy' | 'dribble_success_rate' | 'tackle_success_rate' | 'gk_save_success_rate';
type DistanceKey = 'distance_covered_km' | 'distance_sprinted_km';
type ShotType = 'normal' | 'header' | 'volley' | 'finesse' | 'long_shot' | 'penalty';

const SHOT_TYPES: { key: ShotType; label: string }[] = [
  { key: 'normal', label: 'Normal' },
  { key: 'header', label: 'Header' },
  { key: 'volley', label: 'Volley' },
  { key: 'finesse', label: 'Finesse' },
  { key: 'long_shot', label: 'Long shot' },
  { key: 'penalty', label: 'Penalty' },
];

interface FormState {
  counts: Partial<Record<CountKey, string>>;
  percents: Partial<Record<PercentKey, string>>;
  distances: Partial<Record<DistanceKey, string>>;
  shotTypes: Partial<Record<ShotType, string>>;
}

const asString = (n: number | null | undefined): string => (n === null || n === undefined ? '' : String(n));

const toForm = (detail: ArenaPlayerStatDetail | null | undefined): FormState => ({
  counts: {
    shots: asString(detail?.shots),
    passes: asString(detail?.passes),
    dribbles: asString(detail?.dribbles),
    tackles: asString(detail?.tackles),
    offsides: asString(detail?.offsides),
    fouls_committed: asString(detail?.fouls_committed),
    possession_won: asString(detail?.possession_won),
    possession_lost: asString(detail?.possession_lost),
    minutes_played: asString(detail?.minutes_played),
    gk_shots_against: asString(detail?.gk_shots_against),
    gk_shots_on_target: asString(detail?.gk_shots_on_target),
    gk_saves: asString(detail?.gk_saves),
    gk_goals_conceded: asString(detail?.gk_goals_conceded),
    gk_punch_saves: asString(detail?.gk_punch_saves),
    gk_rush_saves: asString(detail?.gk_rush_saves),
    gk_penalty_saves: asString(detail?.gk_penalty_saves),
    gk_penalty_goals_conceded: asString(detail?.gk_penalty_goals_conceded),
    gk_shootout_saves: asString(detail?.gk_shootout_saves),
    gk_shootout_goals_conceded: asString(detail?.gk_shootout_goals_conceded),
    gk_punch_clearance: asString(detail?.gk_punch_clearance),
    gk_cross_claims: asString(detail?.gk_cross_claims),
  },
  percents: {
    shot_accuracy: asString(detail?.shot_accuracy),
    pass_accuracy: asString(detail?.pass_accuracy),
    dribble_success_rate: asString(detail?.dribble_success_rate),
    tackle_success_rate: asString(detail?.tackle_success_rate),
    gk_save_success_rate: asString(detail?.gk_save_success_rate),
  },
  distances: {
    distance_covered_km: asString(detail?.distance_covered_km),
    distance_sprinted_km: asString(detail?.distance_sprinted_km),
  },
  shotTypes: Object.fromEntries(SHOT_TYPES.map((t) => [t.key, asString(detail?.gk_shot_types_saved?.[t.key])])) as Partial<Record<ShotType, string>>,
});

/** A whole number from 0 up, or undefined for blank/invalid. */
const parseCount = (s: string | undefined): number | undefined => {
  if (!s || s.trim() === '') return undefined;
  const n = Number(s);
  return Number.isInteger(n) && n >= 0 ? n : undefined;
};
const countInvalid = (s: string | undefined) => !!s && s.trim() !== '' && parseCount(s) === undefined;

/** A percentage from 0 to 100, or undefined for blank/invalid. */
const parsePercent = (s: string | undefined): number | undefined => {
  if (!s || s.trim() === '') return undefined;
  const n = Number(s);
  return Number.isFinite(n) && n >= 0 && n <= 100 ? n : undefined;
};
const percentInvalid = (s: string | undefined) => !!s && s.trim() !== '' && parsePercent(s) === undefined;

/** A non-negative distance in km, or undefined for blank/invalid. */
const parseDistance = (s: string | undefined): number | undefined => {
  if (!s || s.trim() === '') return undefined;
  const n = Number(s);
  return Number.isFinite(n) && n >= 0 ? n : undefined;
};
const distanceInvalid = (s: string | undefined) => !!s && s.trim() !== '' && parseDistance(s) === undefined;

const fromForm = (form: FormState): ArenaPlayerStatDetail | undefined => {
  const out: ArenaPlayerStatDetail = {};
  (Object.keys(form.counts) as CountKey[]).forEach((k) => {
    const v = parseCount(form.counts[k]);
    if (v !== undefined) out[k] = v;
  });
  (Object.keys(form.percents) as PercentKey[]).forEach((k) => {
    const v = parsePercent(form.percents[k]);
    if (v !== undefined) out[k] = v;
  });
  (Object.keys(form.distances) as DistanceKey[]).forEach((k) => {
    const v = parseDistance(form.distances[k]);
    if (v !== undefined) out[k] = v;
  });
  const shotTypes: Record<string, number> = {};
  SHOT_TYPES.forEach((t) => {
    const v = parseCount(form.shotTypes[t.key]);
    if (v !== undefined) shotTypes[t.key] = v;
  });
  if (Object.keys(shotTypes).length > 0) out.gk_shot_types_saved = shotTypes;
  return Object.keys(out).length > 0 ? out : undefined;
};

const hasInvalid = (form: FormState): boolean =>
  (Object.values(form.counts).some(countInvalid) as boolean) ||
  (Object.values(form.percents).some(percentInvalid) as boolean) ||
  (Object.values(form.distances).some(distanceInvalid) as boolean) ||
  (Object.values(form.shotTypes).some(countInvalid) as boolean);

const CountField = ({ label, value, onChange, hint }: { label: string; value: string | undefined; onChange: (v: string) => void; hint?: string }) => (
  <Field label={label} hint={hint}>
    <Input shape="square" type="number" inputMode="numeric" min={0} value={value ?? ''} invalid={countInvalid(value)} onChange={(e) => onChange(e.target.value)} placeholder="Optional" />
  </Field>
);

const PercentField = ({ label, value, onChange }: { label: string; value: string | undefined; onChange: (v: string) => void }) => (
  <Field label={`${label} (%)`}>
    <Input shape="square" type="number" inputMode="decimal" min={0} max={100} step={0.1} value={value ?? ''} invalid={percentInvalid(value)} onChange={(e) => onChange(e.target.value)} placeholder="Optional" />
  </Field>
);

interface PlayerStatDetailModalProps {
  open: boolean;
  onClose: () => void;
  gamertag: string;
  detail: ArenaPlayerStatDetail | null | undefined;
  onSave: (detail: ArenaPlayerStatDetail | undefined) => void;
}

/** The full EA FC-style stat breakdown for one player in one match: shots,
 * passes, dribbles, tackles, distance, and (for whoever played in goal)
 * saves and goals conceded. Everything is optional. */
export const PlayerStatDetailModal = ({ open, onClose, gamertag, detail, onSave }: PlayerStatDetailModalProps) => {
  const [tab, setTab] = useState<Tab>('shooting');
  const [form, setForm] = useState<FormState>(() => toForm(detail));

  const setCount = (k: CountKey, v: string) => setForm((f) => ({ ...f, counts: { ...f.counts, [k]: v } }));
  const setPercent = (k: PercentKey, v: string) => setForm((f) => ({ ...f, percents: { ...f.percents, [k]: v } }));
  const setDistance = (k: DistanceKey, v: string) => setForm((f) => ({ ...f, distances: { ...f.distances, [k]: v } }));
  const setShotType = (k: ShotType, v: string) => setForm((f) => ({ ...f, shotTypes: { ...f.shotTypes, [k]: v } }));

  const invalid = hasInvalid(form);

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Full match stats"
      subtitle={gamertag}
      maxWidth="2xl"
      shape="square"
      footer={
        <>
          <Button shape="square" variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button
            shape="square"
            disabled={invalid}
            onClick={() => {
              onSave(fromForm(form));
              onClose();
            }}
          >
            Save stats
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Tabs aria-label="Stat category" items={TABS} value={tab} onChange={setTab} />

        {tab === 'shooting' && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <CountField label="Shots" value={form.counts.shots} onChange={(v) => setCount('shots', v)} />
            <PercentField label="Shot accuracy" value={form.percents.shot_accuracy} onChange={(v) => setPercent('shot_accuracy', v)} />
          </div>
        )}

        {tab === 'passing' && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <CountField label="Passes" value={form.counts.passes} onChange={(v) => setCount('passes', v)} />
            <PercentField label="Pass accuracy" value={form.percents.pass_accuracy} onChange={(v) => setPercent('pass_accuracy', v)} />
          </div>
        )}

        {tab === 'possession' && (
          <div className="space-y-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <CountField label="Possession won" value={form.counts.possession_won} onChange={(v) => setCount('possession_won', v)} />
              <CountField label="Possession lost" value={form.counts.possession_lost} onChange={(v) => setCount('possession_lost', v)} />
              <CountField label="Dribbles" value={form.counts.dribbles} onChange={(v) => setCount('dribbles', v)} />
              <PercentField label="Dribble success rate" value={form.percents.dribble_success_rate} onChange={(v) => setPercent('dribble_success_rate', v)} />
            </div>
            <div>
              <p className="mb-2 text-xs font-bold uppercase tracking-wider text-gray-500">Physical</p>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                <CountField label="Minutes played" value={form.counts.minutes_played} onChange={(v) => setCount('minutes_played', v)} />
                <Field label="Distance covered (km)">
                  <Input
                    shape="square"
                    type="number"
                    inputMode="decimal"
                    min={0}
                    step={0.1}
                    value={form.distances.distance_covered_km ?? ''}
                    invalid={distanceInvalid(form.distances.distance_covered_km)}
                    onChange={(e) => setDistance('distance_covered_km', e.target.value)}
                    placeholder="Optional"
                  />
                </Field>
                <Field label="Distance sprinted (km)">
                  <Input
                    shape="square"
                    type="number"
                    inputMode="decimal"
                    min={0}
                    step={0.1}
                    value={form.distances.distance_sprinted_km ?? ''}
                    invalid={distanceInvalid(form.distances.distance_sprinted_km)}
                    onChange={(e) => setDistance('distance_sprinted_km', e.target.value)}
                    placeholder="Optional"
                  />
                </Field>
              </div>
            </div>
          </div>
        )}

        {tab === 'defending' && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <CountField label="Tackles" value={form.counts.tackles} onChange={(v) => setCount('tackles', v)} />
            <PercentField label="Tackle success rate" value={form.percents.tackle_success_rate} onChange={(v) => setPercent('tackle_success_rate', v)} />
            <CountField label="Fouls committed" value={form.counts.fouls_committed} onChange={(v) => setCount('fouls_committed', v)} />
            <CountField label="Offsides" value={form.counts.offsides} onChange={(v) => setCount('offsides', v)} />
          </div>
        )}

        {tab === 'goalkeeping' && (
          <div className="space-y-5">
            <p className="text-sm text-gray-600 dark:text-gray-400">Only fill these in for whoever played in goal this match.</p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <CountField label="Shots against" value={form.counts.gk_shots_against} onChange={(v) => setCount('gk_shots_against', v)} />
              <CountField label="Shots on target" value={form.counts.gk_shots_on_target} onChange={(v) => setCount('gk_shots_on_target', v)} />
              <CountField label="Saves" value={form.counts.gk_saves} onChange={(v) => setCount('gk_saves', v)} />
              <CountField label="Goals conceded" value={form.counts.gk_goals_conceded} onChange={(v) => setCount('gk_goals_conceded', v)} />
              <PercentField label="Save success rate" value={form.percents.gk_save_success_rate} onChange={(v) => setPercent('gk_save_success_rate', v)} />
              <CountField label="Punch saves" value={form.counts.gk_punch_saves} onChange={(v) => setCount('gk_punch_saves', v)} />
              <CountField label="Rush saves" value={form.counts.gk_rush_saves} onChange={(v) => setCount('gk_rush_saves', v)} />
              <CountField label="Penalty saves" value={form.counts.gk_penalty_saves} onChange={(v) => setCount('gk_penalty_saves', v)} />
              <CountField label="Penalty goals conceded" value={form.counts.gk_penalty_goals_conceded} onChange={(v) => setCount('gk_penalty_goals_conceded', v)} />
              <CountField label="Shootout saves" value={form.counts.gk_shootout_saves} onChange={(v) => setCount('gk_shootout_saves', v)} />
              <CountField label="Shootout goals conceded" value={form.counts.gk_shootout_goals_conceded} onChange={(v) => setCount('gk_shootout_goals_conceded', v)} />
              <CountField label="Punch clearance" value={form.counts.gk_punch_clearance} onChange={(v) => setCount('gk_punch_clearance', v)} />
              <CountField label="Cross claims" value={form.counts.gk_cross_claims} onChange={(v) => setCount('gk_cross_claims', v)} />
            </div>
            <div>
              <p className="mb-2 text-xs font-bold uppercase tracking-wider text-gray-500">Shot type saved</p>
              <div className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                {SHOT_TYPES.map((t) => (
                  <CountField key={t.key} label={t.label} value={form.shotTypes[t.key]} onChange={(v) => setShotType(t.key, v)} />
                ))}
              </div>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
};
