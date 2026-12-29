import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { DataTable, Tabs, type Column } from '../../components';
import type { ArenaClubRef, ArenaPlayerStat } from '../../types';
import { positionRank } from '../utils';
import { PlayerStatDetailTabs } from './PlayerStatDetailTabs';
import { ratingTone } from './ratingTone';
import { StatusBadge } from './StatusBadge';

type Side = 'home' | 'away';

const listColumns = (selectedId: string): Column<ArenaPlayerStat>[] => [
  { header: 'Pos', align: 'center', sortable: true, sortValue: (s) => positionRank(s.position ?? ''), cell: (s) => s.position || '—' },
  {
    header: 'Player',
    cell: (s) => (
      <span className={`block min-h-11 max-w-36 truncate py-2 font-bold sm:max-w-none ${s.player_id === selectedId ? 'text-sffl-red' : 'text-sffl-navy dark:text-white'}`}>{s.gamertag}</span>
    ),
  },
  { header: 'RR', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', cell: (s) => (s.rating === null ? '—' : s.rating.toFixed(1)) },
  { header: 'G', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', cell: (s) => s.goals },
  { header: 'A', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', cell: (s) => s.assists },
];

const defaultPlayerId = (side: ArenaPlayerStat[]): string => {
  const motm = side.find((s) => s.motm);
  if (motm) return motm.player_id;
  const top = [...side].sort((a, b) => (b.rating ?? -1) - (a.rating ?? -1))[0];
  return top?.player_id ?? '';
};

interface MatchPlayerStatsPanelProps {
  stats: ArenaPlayerStat[];
  home: ArenaClubRef;
  away: ArenaClubRef;
}

/** The match's player stats: a squad list per club, and the selected player's
 * full breakdown across the same categories EA FC shows in-game. */
export const MatchPlayerStatsPanel = ({ stats, home, away }: MatchPlayerStatsPanelProps) => {
  const bySide = useMemo(
    () => ({
      home: stats.filter((s) => s.club_id === home.id),
      away: stats.filter((s) => s.club_id === away.id),
    }),
    [stats, home.id, away.id],
  );

  const [side, setSide] = useState<Side>('home');
  const [playerId, setPlayerId] = useState(() => defaultPlayerId(bySide.home));

  const sideClub = side === 'home' ? home : away;
  const sideStats = bySide[side];
  const player = sideStats.find((s) => s.player_id === playerId) ?? sideStats[0];

  const changeSide = (next: Side) => {
    setSide(next);
    setPlayerId(defaultPlayerId(bySide[next]));
  };

  const columns = useMemo(() => listColumns(player?.player_id ?? ''), [player?.player_id]);

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,34rem)_minmax(0,1fr)]">
      <div className="min-w-0 space-y-3">
        <Tabs
          aria-label="Club"
          items={[
            { value: 'home' as Side, label: home.name },
            { value: 'away' as Side, label: away.name },
          ]}
          value={side}
          onChange={changeSide}
          fill
        />
        {sideStats.length === 0 ? (
          <p className="p-4 text-sm text-gray-600 dark:text-gray-400">No player stats recorded for {sideClub.name}.</p>
        ) : (
          <DataTable
            data={sideStats}
            columns={columns}
            getRowId={(s) => s.player_id}
            searchable={false}
            paginated={false}
            compact
            shape="square"
            onRowClick={(s) => setPlayerId(s.player_id)}
            rowClassName={(s) => (s.player_id === player?.player_id ? 'bg-sffl-red/5 dark:bg-sffl-red/10' : 'bg-white dark:bg-gray-800')}
          />
        )}
      </div>

      <div className="min-w-0 space-y-4">
        {player ? (
          <>
            <div className="flex items-center gap-4 border-b border-gray-100 pb-4 dark:border-white/10">
              <span className={`flex h-14 w-14 shrink-0 items-center justify-center rounded-full text-lg font-black ${ratingTone(player.rating)}`} aria-hidden="true">
                {player.rating === null ? '—' : player.rating.toFixed(1)}
              </span>
              <div className="min-w-0">
                <Link to={`/esports/players/${player.player_id}`} className="block truncate text-lg font-extrabold text-sffl-navy hover:underline dark:text-white">
                  {player.gamertag}
                </Link>
                {player.motm && <StatusBadge tone="success">Man of the match</StatusBadge>}
              </div>
            </div>

            <PlayerStatDetailTabs playerRows={[player]} teamRows={sideStats} />
          </>
        ) : (
          <p className="p-4 text-sm text-gray-600 dark:text-gray-400">Pick a player on the left to see their stats.</p>
        )}
      </div>
    </div>
  );
};
