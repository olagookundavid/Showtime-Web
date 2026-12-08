import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { MagnifyingGlassIcon, XMarkIcon } from '@heroicons/react/24/outline';
import { Button, Checkbox, Input, Spinner } from '../../../components';
import { adminPredictionsApi } from '../../../services';
import type { PredictionPlayerOption } from '../../../types';

interface Props {
    matchId: string;
    homeName: string;
    awayName: string;
    selectedIds: string[];
    /** Players already featured, so ones not on the sheet still show a name. */
    knownPlayers?: PredictionPlayerOption[];
    onChange: (ids: string[]) => void;
}

interface Candidate {
    id: string;
    name: string;
    jersey: number;
    position: string;
    team: string;
}

/**
 * Chooses the named options on a first-touchdown market from the match's team
 * sheets. Fans can only pick from these (anyone else is "Other player"), and
 * the server voids a pick on someone who is not on the sheet on the day.
 */
export const FeaturedPlayersEditor = ({ matchId, homeName, awayName, selectedIds, knownPlayers = [], onChange }: Props) => {
    const [search, setSearch] = useState('');
    const sheet = useQuery({
        queryKey: ['predictionMatchPlayers', matchId],
        queryFn: () => adminPredictionsApi.getMatchPlayers(matchId),
        retry: false,
    });

    const candidates = useMemo<Candidate[]>(
        () =>
            (sheet.data ?? []).map((p) => ({
                id: p.id,
                name: p.name,
                jersey: p.jersey_number,
                position: p.position,
                team: p.team_side === 'AWAY' ? awayName : homeName,
            })),
        [sheet.data, homeName, awayName],
    );

    const nameOf = (id: string) =>
        candidates.find((c) => c.id === id)?.name ?? knownPlayers.find((p) => p.id === id)?.name ?? 'Unknown player';

    const query = search.trim().toLowerCase();
    const visible = query
        ? candidates.filter((c) => c.name.toLowerCase().includes(query) || String(c.jersey) === query)
        : candidates;

    const toggle = (id: string, on: boolean) =>
        onChange(on ? [...selectedIds.filter((x) => x !== id), id] : selectedIds.filter((x) => x !== id));

    return (
        <div className="space-y-3">
            <div>
                <p className="mb-1.5 text-sm font-bold text-gray-700 dark:text-gray-200">
                    Featured players ({selectedIds.length})
                </p>
                {selectedIds.length === 0 ? (
                    <p className="text-xs text-gray-500 dark:text-gray-400">None yet. Tick players below. A first-touchdown market needs at least one.</p>
                ) : (
                    <div className="flex flex-wrap gap-1.5">
                        {selectedIds.map((id) => (
                            <Button
                                key={id}
                                size="sm"
                                variant="secondary"
                                icon={XMarkIcon}
                                iconPosition="right"
                                aria-label={`Remove ${nameOf(id)}`}
                                onClick={() => toggle(id, false)}
                            >
                                {nameOf(id)}
                            </Button>
                        ))}
                    </div>
                )}
            </div>

            {sheet.isLoading ? (
                <Spinner label="Loading team sheets" size="sm" className="py-4" />
            ) : sheet.isError ? (
                <p className="rounded-lg bg-amber-50 p-3 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                    Could not load the team sheets for this match. Please try again.
                </p>
            ) : candidates.length === 0 ? (
                <p className="rounded-lg bg-amber-50 p-3 text-xs font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                    No team sheets for this match yet, so there are no players to feature. Save both team sheets under Matches first.
                </p>
            ) : (
                <>
                    <Input
                        icon={MagnifyingGlassIcon}
                        type="search"
                        placeholder="Search by name or shirt number"
                        aria-label="Search players"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                    />
                    <div className="max-h-64 overflow-y-auto rounded-lg border border-gray-200 px-3 dark:border-gray-700">
                        {visible.length === 0 ? (
                            <p className="py-4 text-center text-xs text-gray-500 dark:text-gray-400">No player matches that search.</p>
                        ) : (
                            visible.map((c) => (
                                <Checkbox
                                    key={c.id}
                                    label={c.name}
                                    hint={`#${c.jersey}${c.position ? ` ${c.position}` : ''} · ${c.team}`}
                                    checked={selectedIds.includes(c.id)}
                                    onChange={(e) => toggle(c.id, e.target.checked)}
                                />
                            ))
                        )}
                    </div>
                </>
            )}
        </div>
    );
};
