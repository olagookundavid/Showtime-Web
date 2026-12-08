import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { CheckBadgeIcon, Cog6ToothIcon, PlusIcon, Squares2X2Icon } from '@heroicons/react/24/outline';
import { Button, DashboardPageHeader, Spinner, Tabs } from '../../components';
import { adminPredictionKeys, adminPredictionsApi } from '../../services';
import { NewRoundModal } from './predictions/NewRoundModal';
import { ResultsPanel } from './predictions/ResultsPanel';
import { RoundBuilder } from './predictions/RoundBuilder';
import { RoundsList } from './predictions/RoundsList';
import { SettingsPanel } from './predictions/SettingsPanel';

type Tab = 'results' | 'rounds' | 'settings';

const isTab = (v: string | null): v is Tab => v === 'results' || v === 'rounds' || v === 'settings';

export const AdminPredictions = () => {
    const [params, setParams] = useSearchParams();
    const [newRoundOpen, setNewRoundOpen] = useState(false);
    const roundId = params.get('round');

    // How many finished matches wait for confirmation: the badge on the Results
    // tab, and the tab the page opens on when there is something to confirm.
    const pending = useQuery({
        queryKey: adminPredictionKeys.pending,
        queryFn: adminPredictionsApi.getPendingMatches,
        refetchInterval: 60_000,
    });
    const waiting = pending.data?.length ?? 0;

    const openRound = (id: string) => setParams({ round: id });
    const closeRound = () => setParams({});

    if (roundId) return <RoundBuilder roundId={roundId} onBack={closeRound} />;

    if (pending.isLoading) return <Spinner label="Loading" className="py-16" />;

    const requested = params.get('tab');
    const tab: Tab = isTab(requested) ? requested : waiting > 0 ? 'results' : 'rounds';
    const setTab = (next: Tab) => setParams({ tab: next }, { replace: true });

    return (
        <div className="space-y-4">
            <DashboardPageHeader
                title="Predictions"
                subtitle="Free fan predictions. Build a card for each match day, then confirm each match's results once its stats are in."
                actions={
                    <Button variant="primary" icon={PlusIcon} onClick={() => setNewRoundOpen(true)}>
                        New round
                    </Button>
                }
            />

            <Tabs
                aria-label="Predictions sections"
                value={tab}
                onChange={setTab}
                items={[
                    {
                        value: 'results',
                        icon: CheckBadgeIcon,
                        label: (
                            <span className="inline-flex items-center gap-2">
                                Results to confirm
                                {waiting > 0 && (
                                    <span className="rounded-full bg-sffl-red px-2 py-0.5 text-[11px] font-black text-white">{waiting}</span>
                                )}
                            </span>
                        ),
                    },
                    { value: 'rounds', label: 'Rounds', icon: Squares2X2Icon },
                    { value: 'settings', label: 'Points', icon: Cog6ToothIcon },
                ]}
            />

            {tab === 'results' && <ResultsPanel />}
            {tab === 'rounds' && <RoundsList onOpen={openRound} />}
            {tab === 'settings' && <SettingsPanel />}

            <NewRoundModal
                open={newRoundOpen}
                onClose={() => setNewRoundOpen(false)}
                onCreated={(id) => {
                    setNewRoundOpen(false);
                    openRound(id);
                }}
            />
        </div>
    );
};
