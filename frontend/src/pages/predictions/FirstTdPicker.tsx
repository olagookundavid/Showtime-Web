import { CheckIcon } from '@heroicons/react/24/outline';
import { Modal, PlayerAvatar } from '../../components';
import type { PredictionMarketView, PredictionMatchView, PredictionPlayerOption } from '../../types';

interface Props {
    open: boolean;
    market: PredictionMarketView;
    match: PredictionMatchView;
    /** The chosen player id, "OTHER" or "NONE". */
    value: string | undefined;
    onSelect: (playerId: string) => void;
    onClose: () => void;
}

const Row = ({ selected, onClick, children }: { selected: boolean; onClick: () => void; children: React.ReactNode }) => (
    <button
        type="button"
        aria-pressed={selected}
        onClick={onClick}
        className={`flex w-full min-h-14 items-center gap-3 rounded-xl border-2 px-3 py-2 text-left transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-sffl-red ${
            selected
                ? 'border-sffl-red bg-sffl-red/5 dark:bg-sffl-red/15'
                : 'border-gray-200 bg-white hover:border-sffl-red/60 dark:border-gray-600 dark:bg-gray-800'
        }`}
    >
        {children}
        {selected && <CheckIcon className="ml-auto h-5 w-5 shrink-0 text-sffl-red" aria-hidden="true" />}
    </button>
);

const PlayerRow = ({ player, teamName, selected, onClick }: { player: PredictionPlayerOption; teamName: string; selected: boolean; onClick: () => void }) => (
    <Row selected={selected} onClick={onClick}>
        <PlayerAvatar name={player.name} image={player.image} size="md" />
        <span className="min-w-0">
            <span className="block truncate text-sm font-black text-sffl-navy dark:text-white">{player.name}</span>
            <span className="block truncate text-xs text-gray-500 dark:text-gray-400">
                #{player.jersey_number} {player.position ? `${player.position} ` : ''}
                {teamName ? `for ${teamName}` : ''}
            </span>
        </span>
    </Row>
);

/** Who scores the first touchdown: the featured players, anyone else, or nobody. */
export const FirstTdPicker = ({ open, market, match, value, onSelect, onClose }: Props) => {
    const players = market.players ?? [];
    const teamName = (side: string) =>
        side === 'HOME' ? match.home.short_name || match.home.name : side === 'AWAY' ? match.away.short_name || match.away.name : '';
    const groups = [
        { side: 'HOME', list: players.filter((p) => p.team_side === 'HOME') },
        { side: 'AWAY', list: players.filter((p) => p.team_side === 'AWAY') },
        { side: '', list: players.filter((p) => p.team_side !== 'HOME' && p.team_side !== 'AWAY') },
    ].filter((g) => g.list.length > 0);

    return (
        <Modal
            open={open}
            onClose={onClose}
            maxWidth="md"
            title="First touchdown scorer"
            subtitle={`${match.home.short_name || match.home.name} v ${match.away.short_name || match.away.name} · +${market.points}`}
        >
            <div className="space-y-4">
                {groups.map((g) => (
                    <div key={g.side || 'other'} className="space-y-2">
                        {g.side && (
                            <p className="text-xs font-black text-gray-500 dark:text-gray-400">{teamName(g.side)}</p>
                        )}
                        {g.list.map((p) => (
                            <PlayerRow
                                key={p.id}
                                player={p}
                                teamName={teamName(p.team_side)}
                                selected={value === p.id}
                                onClick={() => onSelect(p.id)}
                            />
                        ))}
                    </div>
                ))}
                <div className="space-y-2">
                    <Row selected={value === 'OTHER'} onClick={() => onSelect('OTHER')}>
                        <span className="text-sm font-black text-sffl-navy dark:text-white">Any other player</span>
                    </Row>
                    <Row selected={value === 'NONE'} onClick={() => onSelect('NONE')}>
                        <span className="text-sm font-black text-sffl-navy dark:text-white">No touchdown</span>
                    </Row>
                </div>
            </div>
        </Modal>
    );
};
