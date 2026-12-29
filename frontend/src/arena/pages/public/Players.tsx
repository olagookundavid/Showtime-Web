import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { UserGroupIcon } from '@heroicons/react/24/outline';
import { DataTable, Field, Select, type Column } from '../../../components';
import { DivisionGate, EmptyState, PlayerStatDetailTabs, ratingTone } from '../../components';
import { useDivisionClubs, usePlayerStats } from '../../hooks';
import type { ArenaPlayerSeasonStats } from '../../../types';
import { positionRank } from '../../utils';

const byGoals = (a: ArenaPlayerSeasonStats, b: ArenaPlayerSeasonStats) => b.goals - a.goals || b.assists - a.assists;

const squadColumns = (selectedId: string): Column<ArenaPlayerSeasonStats>[] => [
  { header: 'Pos', align: 'center', sortable: true, sortValue: (p) => positionRank(p.position), cell: (p) => p.position },
  {
    header: 'Player',
    sortable: true,
    sortValue: (p) => p.gamertag.toLowerCase(),
    cell: (p) => (
      <span className={`block min-h-11 max-w-36 truncate py-2 font-bold sm:max-w-none ${p.player_id === selectedId ? 'text-sffl-red' : 'text-sffl-navy dark:text-white'}`}>{p.gamertag}</span>
    ),
  },
  { header: 'RR', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', sortable: true, sortValue: (p) => p.avg_rating, cell: (p) => (p.avg_rating === null ? '—' : p.avg_rating.toFixed(1)) },
  { header: 'G', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', sortable: true, sortValue: (p) => p.goals, cell: (p) => p.goals },
  { header: 'A', align: 'center', className: 'tabular font-bold text-sffl-navy dark:text-white', sortable: true, sortValue: (p) => p.assists, cell: (p) => p.assists },
];

/** A squad for the season — one club's, or every club's when browsing "All
 * teams" — with a roster list on the left, and on the right the selected
 * player's season breakdown against their own club's season totals, across
 * the same tabs EA FC shows in-game. */
const SquadStats = ({ squad }: { squad: ArenaPlayerSeasonStats[] }) => {
  const [playerId, setPlayerId] = useState(squad[0]?.player_id ?? '');
  const player = squad.find((p) => p.player_id === playerId) ?? squad[0];
  const columns = useMemo(() => squadColumns(player?.player_id ?? ''), [player?.player_id]);
  // Compare against the player's own club, even when the list spans every club.
  const teamRows = useMemo(() => (player ? squad.filter((p) => p.club_id === player.club_id) : squad), [squad, player]);

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,34rem)_minmax(0,1fr)]">
      <div className="min-w-0 space-y-3">
        <DataTable
          data={squad}
          columns={columns}
          getRowId={(p) => p.player_id}
          searchable={false}
          paginated={false}
          compact
          shape="square"
          stickyHeader
          maxHeight="max-h-[50rem]"
          onRowClick={(p) => setPlayerId(p.player_id)}
          rowClassName={(p) => (p.player_id === player?.player_id ? 'bg-sffl-red/5 dark:bg-sffl-red/10' : 'bg-white dark:bg-gray-800')}
        />
      </div>

      <div className="min-w-0 space-y-4">
        {player ? (
          <>
            <div className="flex items-center gap-4 border-b border-gray-100 pb-4 dark:border-white/10">
              <span className={`flex h-14 w-14 shrink-0 items-center justify-center rounded-full text-lg font-black ${ratingTone(player.avg_rating)}`} aria-hidden="true">
                {player.avg_rating === null ? '—' : player.avg_rating.toFixed(1)}
              </span>
              <div className="min-w-0">
                <Link to={`/esports/players/${player.player_id}`} className="block truncate text-lg font-extrabold text-sffl-navy hover:underline dark:text-white">
                  {player.gamertag}
                </Link>
                <p className="truncate text-xs text-gray-500 dark:text-gray-400">
                  {player.shirt_number ? `#${player.shirt_number} · ` : ''}
                  {player.position} · {player.club_name} · {player.apps} apps{player.motms > 0 ? ` · ${player.motms} MOTM` : ''}
                </p>
              </div>
            </div>

            <PlayerStatDetailTabs key={player.player_id} playerRows={[player]} teamRows={teamRows} showGoalkeeping={player.position === 'GK'} />
          </>
        ) : (
          <p className="p-4 text-sm text-gray-600 dark:text-gray-400">Pick a player on the left to see their stats.</p>
        )}
      </div>
    </div>
  );
};

/** Every club's squad for the season, or every club's players at once: pick
 * a club (or "All teams") and see its roster on the left and a selected
 * player's full season breakdown on the right. */
export const ArenaPlayers = () => {
  const [clubId, setClubId] = useState('');
  const clubs = useDivisionClubs();
  const query = usePlayerStats(clubId || undefined);
  const players = useMemo(() => [...(query.data?.players ?? [])].sort(byGoals), [query.data]);
  const club = clubId ? clubs.data?.find((c) => c.id === clubId) : undefined;

  return (
    <div className="space-y-6">
      <div className="max-w-xs">
        <Field label="Club" htmlFor="player-club">
          <Select shape="square" id="player-club" value={clubId} onChange={(e) => setClubId(e.target.value)}>
            <option value="">All teams</option>
            {(clubs.data ?? []).map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </Select>
        </Field>
      </div>
      <DivisionGate query={query}>
        {clubs.data?.length === 0 ? (
          <EmptyState icon={UserGroupIcon} title="No clubs yet" description="Players appear here once clubs have registered their squads." />
        ) : players.length === 0 ? (
          <EmptyState icon={UserGroupIcon} title="No players found" description={club ? `${club.name} hasn't registered any players yet.` : 'Players appear here once clubs have registered their squads.'} />
        ) : (
          <SquadStats key={clubId} squad={players} />
        )}
      </DivisionGate>
    </div>
  );
};
