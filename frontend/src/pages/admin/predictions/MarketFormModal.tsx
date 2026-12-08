import { useState } from 'react';
import { Button, Field, Input, Modal, Select } from '../../../components';
import { adminPredictionsApi } from '../../../services';
import { KIND_LABELS, KIND_ORDER, needsLine, parseLine } from '../../../utils';
import type { PredictionAdminMarket, PredictionKind, PredictionMarketRequest, PredictionMatchAdmin } from '../../../types';
import { FeaturedPlayersEditor } from './FeaturedPlayersEditor';
import { useAdminPredictionWrite } from './useAdminPredictionWrite';

interface Props {
    roundId: string;
    match: PredictionMatchAdmin;
    /** Present to edit that market; leave out to add a new one. */
    market?: PredictionAdminMarket;
    onClose: () => void;
}

/** Adds a market by hand, or edits a line or the featured players on one. Mount it only while open. */
export const MarketFormModal = ({ roundId, match, market, onClose }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const editing = !!market;
    const [kind, setKind] = useState<PredictionKind>(market?.kind ?? 'TOTAL_OU');
    const [lineText, setLineText] = useState(market?.line !== undefined ? String(market.line) : '');
    const [teamSide, setTeamSide] = useState(market?.team_side ?? 'HOME');
    const [players, setPlayers] = useState<string[]>(market?.featured_player_ids ?? []);

    const home = match.home.short_name || match.home.name;
    const away = match.away.short_name || match.away.name;
    const line = needsLine(kind) ? parseLine(lineText) : null;
    const lineError = line && !line.ok && lineText !== '' ? line.message : undefined;
    const valid = (!line || line.ok) && (kind !== 'FIRST_TD' || players.length > 0);

    const save = async () => {
        if (!valid) return;
        const body: PredictionMarketRequest = {
            match_id: match.match_id,
            kind,
            line: line && line.ok ? line.value : undefined,
            team_side: kind === 'TEAM_XP_OU' ? teamSide : undefined,
            featured_player_ids: kind === 'FIRST_TD' ? players : undefined,
        };
        const result = await run(
            () => (market ? adminPredictionsApi.updateMarket(market.id, body) : adminPredictionsApi.createMarket(roundId, body)),
            editing ? 'Market updated' : 'Market added',
            editing ? 'Could not update the market' : 'Could not add the market',
        );
        if (result) onClose();
    };

    return (
        <Modal
            open
            onClose={busy ? undefined : onClose}
            maxWidth="lg"
            title={editing ? 'Edit market' : 'Add a market'}
            subtitle={`${home} v ${away}`}
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={!valid} onClick={save}>
                        {editing ? 'Save changes' : 'Add market'}
                    </Button>
                </>
            }
        >
            <div className="space-y-4">
                <Field label="Question" htmlFor="market-kind">
                    <Select id="market-kind" value={kind} disabled={editing} onChange={(e) => setKind(e.target.value as PredictionKind)}>
                        {KIND_ORDER.map((k) => (
                            <option key={k} value={k}>
                                {KIND_LABELS[k]}
                            </option>
                        ))}
                    </Select>
                </Field>

                {kind === 'TEAM_XP_OU' && (
                    <Field label="Team" htmlFor="market-team">
                        <Select id="market-team" value={teamSide} disabled={editing} onChange={(e) => setTeamSide(e.target.value)}>
                            <option value="HOME">{home} (home)</option>
                            <option value="AWAY">{away} (away)</option>
                        </Select>
                    </Field>
                )}

                {needsLine(kind) && (
                    <Field
                        label="Line"
                        htmlFor="market-line"
                        hint="Use a half point like 38.5, so a result can never land exactly on the line."
                        error={lineError}
                    >
                        <Input
                            id="market-line"
                            inputMode="decimal"
                            value={lineText}
                            invalid={!!lineError}
                            placeholder="e.g. 38.5"
                            onChange={(e) => setLineText(e.target.value)}
                        />
                    </Field>
                )}

                {kind === 'FIRST_TD' && (
                    <FeaturedPlayersEditor
                        matchId={match.match_id}
                        homeName={home}
                        awayName={away}
                        selectedIds={players}
                        knownPlayers={market?.players}
                        onChange={setPlayers}
                    />
                )}

                {kind === 'MATCH_RESULT' && (
                    <p className="text-sm text-gray-600 dark:text-gray-300">
                        Home, draw or away, with an optional margin band. Nothing else to set.
                    </p>
                )}
            </div>
        </Modal>
    );
};
