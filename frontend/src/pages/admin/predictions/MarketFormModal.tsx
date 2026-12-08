import { useState } from 'react';
import { Button, Field, Input, Modal, Select, Textarea } from '../../../components';
import { adminPredictionsApi } from '../../../services';
import { KIND_LABELS, KIND_ORDER, SCENARIO_LIMITS, SCENARIO_TEMPLATES, needsLine, parseLine, parseOptions, parseWholeNumber, scenarioProblem } from '../../../utils';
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

/** Adds a question by hand (standard or a custom scenario), or edits one. Mount it only while open. */
export const MarketFormModal = ({ roundId, match, market, onClose }: Props) => {
    const { run, busy } = useAdminPredictionWrite();
    const editing = !!market;
    const [kind, setKind] = useState<PredictionKind>(market?.kind ?? 'TOTAL_OU');
    const [lineText, setLineText] = useState(market?.line !== undefined ? String(market.line) : '');
    const [teamSide, setTeamSide] = useState(market?.team_side ?? 'HOME');
    const [players, setPlayers] = useState<string[]>(market?.featured_player_ids ?? []);
    const [question, setQuestion] = useState(market?.question ?? '');
    const [optionsText, setOptionsText] = useState((market?.options ?? ['Yes', 'No']).join('\n'));
    const [pointsText, setPointsText] = useState(String(market?.points ?? 3));

    const home = match.home.short_name || match.home.name;
    const away = match.away.short_name || match.away.name;
    const line = needsLine(kind) ? parseLine(lineText) : null;
    const lineError = line && !line.ok && lineText !== '' ? line.message : undefined;
    const options = parseOptions(optionsText);
    const points = parseWholeNumber(pointsText, 1, SCENARIO_LIMITS.maxPoints);
    const scenarioError = kind === 'CUSTOM' ? scenarioProblem(question, options, points) : null;
    const valid = (!line || line.ok) && (kind !== 'FIRST_TD' || players.length > 0) && scenarioError === null;

    const save = async () => {
        if (!valid) return;
        const body: PredictionMarketRequest = {
            match_id: match.match_id,
            kind,
            line: line && line.ok ? line.value : undefined,
            team_side: kind === 'TEAM_XP_OU' ? teamSide : undefined,
            featured_player_ids: kind === 'FIRST_TD' ? players : undefined,
            question: kind === 'CUSTOM' ? question.trim() : undefined,
            options: kind === 'CUSTOM' ? options : undefined,
            points: kind === 'CUSTOM' ? (points ?? 3) : undefined,
        };
        const result = await run(
            () => (market ? adminPredictionsApi.updateMarket(market.id, body) : adminPredictionsApi.createMarket(roundId, body)),
            editing ? 'Question updated' : 'Question added',
            editing ? 'Could not update the question' : 'Could not add the question',
        );
        if (result) onClose();
    };

    return (
        <Modal
            open
            onClose={busy ? undefined : onClose}
            maxWidth="lg"
            title={editing ? 'Edit question' : 'Add a question'}
            subtitle={`${home} v ${away}`}
            footer={
                <>
                    <Button variant="secondary" disabled={busy} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button variant="primary" loading={busy} disabled={!valid} onClick={save}>
                        {editing ? 'Save changes' : 'Add question'}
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

                {kind === 'CUSTOM' && (
                    <>
                        {!editing && (
                            <div>
                                <p className="mb-1.5 text-xs font-bold text-gray-500 dark:text-gray-400">Start from an idea, then change anything</p>
                                <div className="flex flex-wrap gap-2">
                                    {SCENARIO_TEMPLATES.map((t) => (
                                        <Button
                                            key={t.question}
                                            size="sm"
                                            variant="outline"
                                            onClick={() => {
                                                setQuestion(t.question);
                                                setOptionsText(t.options.join('\n'));
                                                setPointsText(String(t.points));
                                            }}
                                        >
                                            {t.question}
                                        </Button>
                                    ))}
                                </div>
                            </div>
                        )}
                        <Field label="Question" htmlFor="scenario-question" hint="What fans are asked, e.g. Will there be a safety?">
                            <Input
                                id="scenario-question"
                                value={question}
                                maxLength={SCENARIO_LIMITS.maxQuestion}
                                placeholder="Write the question"
                                onChange={(e) => setQuestion(e.target.value)}
                            />
                        </Field>
                        <Field label="Answers" htmlFor="scenario-options" hint="One per line, 2 to 6. You'll mark which one came true after the match.">
                            <Textarea id="scenario-options" rows={4} value={optionsText} onChange={(e) => setOptionsText(e.target.value)} />
                        </Field>
                        <Field label="Points for a right answer" htmlFor="scenario-points" error={points === null ? `Enter 1 to ${SCENARIO_LIMITS.maxPoints}.` : undefined}>
                            <Input id="scenario-points" inputMode="numeric" value={pointsText} invalid={points === null} onChange={(e) => setPointsText(e.target.value)} />
                        </Field>
                        {scenarioError && question !== '' && <p className="text-xs font-bold text-red-600 dark:text-red-400">{scenarioError}</p>}
                        {editing && (market?.picks ?? 0) === 0 && (
                            <p className="text-xs text-gray-600 dark:text-gray-300">Fans haven't picked on this yet, so you can change it freely.</p>
                        )}
                    </>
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
