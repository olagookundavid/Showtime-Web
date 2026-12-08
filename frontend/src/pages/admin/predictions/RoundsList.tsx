import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ArrowTopRightOnSquareIcon, PencilSquareIcon } from '@heroicons/react/24/outline';
import { DataTable, PredictionRoundStatusBadge, RowActions, type Column } from '../../../components';
import { adminPredictionKeys, adminPredictionsApi } from '../../../services';
import { formatKickoff } from '../../../utils';
import type { PredictionRoundSummary } from '../../../types';

const NO_ROUNDS: PredictionRoundSummary[] = [];

interface Props {
    onOpen: (roundId: string) => void;
}

/** Every round, drafts included. A round's name opens its builder. */
export const RoundsList = ({ onOpen }: Props) => {
    const { data, isLoading } = useQuery({
        queryKey: adminPredictionKeys.rounds,
        queryFn: adminPredictionsApi.getRounds,
    });

    const columns = useMemo<Column<PredictionRoundSummary>[]>(
        () => [
            {
                header: 'Round',
                sortable: true,
                sortValue: (r) => r.name.toLowerCase(),
                cell: (r) => (
                    <Link
                        to={`/admin/predictions?round=${r.id}`}
                        className="font-bold text-sffl-red hover:underline"
                    >
                        {r.name}
                    </Link>
                ),
            },
            { header: 'Status', cell: (r) => <PredictionRoundStatusBadge status={r.status} /> },
            { header: 'Matches', align: 'right', accessor: 'match_count' },
            { header: 'Fans playing', align: 'right', accessor: 'players' },
            {
                header: 'First kickoff',
                sortable: true,
                sortValue: (r) => r.first_kickoff ?? '',
                cell: (r) => (r.first_kickoff ? formatKickoff(r.first_kickoff) : '—'),
            },
            {
                header: 'Actions',
                align: 'right',
                cell: (r) => (
                    <RowActions
                        label={`Actions for ${r.name}`}
                        actions={[
                            { label: 'Open builder', icon: PencilSquareIcon, onSelect: () => onOpen(r.id) },
                            ...(r.status !== 'DRAFT'
                                ? [{ label: 'View public card', icon: ArrowTopRightOnSquareIcon, href: `/predict/${r.id}` }]
                                : []),
                        ]}
                    />
                ),
            },
        ],
        [onOpen],
    );

    return (
        <DataTable
            data={data ?? NO_ROUNDS}
            columns={columns}
            loading={isLoading}
            searchable={false}
            getRowId={(r) => r.id}
            emptyMessage="No rounds yet. Create the first one to build a card."
        />
    );
};
