import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { CheckCircleIcon, ClipboardDocumentCheckIcon, PencilSquareIcon, XCircleIcon } from '@heroicons/react/24/outline';
import { ConfirmDialog, ConfirmSummary, DataTable, Field, RowActions, Textarea, type Column } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaReportGroup, ArenaResultReport } from '../../../types';
import { Crest, EmptyState, Panel, StatusBadge, type StatusTone } from '../../components';
import { useReportQueue } from '../../hooks';
import { errorMessage, formatDateTime, formatKickoffTime, formatMatchDate, matchRound, reportScore } from '../../utils';

interface QueueRow extends ArenaReportGroup {
  id: string;
  fixture: string;
  round: string;
}

type Pending = { kind: 'accept'; row: QueueRow; report: ArenaResultReport } | { kind: 'reject'; row: QueueRow; report: ArenaResultReport };

const NO_ROWS: QueueRow[] = [];

const agreement = (g: ArenaReportGroup): { label: string; tone: StatusTone } => {
  if (g.agree) return { label: 'Both clubs agree', tone: 'success' };
  if (g.reports.length > 1) return { label: 'The clubs disagree', tone: 'danger' };
  return { label: 'One club has reported', tone: 'info' };
};

const detail = (r: ArenaResultReport) => (r.stats.length > 0 ? `${r.stats.length} player ${r.stats.length === 1 ? 'line' : 'lines'}` : 'score only');

/** The scores clubs have sent in, for an organiser to confirm, edit or turn down. */
export const ReportQueue = () => {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data, isLoading } = useReportQueue();
  const [pending, setPending] = useState<Pending | null>(null);
  const [reason, setReason] = useState('');

  const rows = useMemo<QueueRow[]>(
    () =>
      (data?.groups ?? []).map((g) => ({
        ...g,
        id: g.match.id,
        fixture: `${g.match.home?.name ?? 'To be decided'} v ${g.match.away?.name ?? 'To be decided'}`,
        round: matchRound(g.match),
      })),
    [data],
  );

  const close = () => {
    setPending(null);
    setReason('');
  };

  const accept = useMutation({
    mutationFn: (r: ArenaResultReport) => arenaApi.acceptReport(r.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      toast.success('Result confirmed. The table and leaderboards are updated.');
      close();
    },
    onError: (err) => {
      toast.error(errorMessage(err));
      close();
    },
  });
  const reject = useMutation({
    mutationFn: (r: ArenaResultReport) => arenaApi.rejectReport(r.id, reason),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      toast.success('Report turned down. The club can see why and send a new one.');
      close();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const columns = useMemo<Column<QueueRow>[]>(
    () => [
      {
        header: 'Match',
        accessor: 'fixture',
        sortable: true,
        cell: (r) => (
          <Link to={`/e-sports/admin/results/${r.id}`} className="flex min-h-11 items-center gap-2 font-bold text-sffl-navy hover:underline dark:text-white">
            {r.match.home && <Crest club={r.match.home} size="sm" />}
            <span className="max-w-64 truncate">{r.fixture}</span>
            {r.match.away && <Crest club={r.match.away} size="sm" />}
          </Link>
        ),
      },
      { header: 'Round', accessor: 'round', sortValue: (r) => (r.match.stage === 'league' ? r.match.matchweek : 1000 + r.match.matchweek), sortable: true },
      {
        header: 'Kick-off (WAT)',
        sortValue: (r) => r.match.kickoff_at ?? '',
        sortable: true,
        cell: (r) => (r.match.kickoff_at ? `${formatMatchDate(r.match.kickoff_at)}, ${formatKickoffTime(r.match.kickoff_at)}` : 'To be confirmed'),
      },
      {
        header: 'Reported scores',
        cell: (r) => (
          <ul className="space-y-1 py-1">
            {r.reports.map((x) => (
              <li key={x.id} className="whitespace-nowrap text-sm">
                <span className="font-semibold text-gray-700 dark:text-gray-300">{x.club.short}</span>{' '}
                <span className="tabular font-black text-sffl-navy dark:text-white">{reportScore(x)}</span>
                <span className="text-gray-500 dark:text-gray-400"> · {detail(x)}</span>
              </li>
            ))}
          </ul>
        ),
      },
      {
        header: 'Check',
        cell: (r) => {
          const a = agreement(r);
          return <StatusBadge tone={a.tone}>{a.label}</StatusBadge>;
        },
      },
      {
        header: 'Actions',
        align: 'right',
        cell: (r) => (
          <RowActions
            label={`Actions for ${r.fixture}`}
            actions={[
              ...r.reports.map((x) => ({
                label: `Confirm ${x.club.name}'s report (${reportScore(x)})`,
                icon: CheckCircleIcon,
                onSelect: () => setPending({ kind: 'accept', row: r, report: x }),
              })),
              { label: 'Open and edit the result', icon: PencilSquareIcon, onSelect: () => navigate(`/e-sports/admin/results/${r.id}`) },
              ...r.reports.map((x) => ({
                label: `Turn down ${x.club.name}'s report`,
                icon: XCircleIcon,
                danger: true,
                onSelect: () => setPending({ kind: 'reject', row: r, report: x }),
              })),
            ]}
          />
        ),
      },
    ],
    [navigate],
  );

  if (!isLoading && rows.length === 0) {
    return (
      <Panel title="Nothing to confirm">
        <EmptyState
          icon={ClipboardDocumentCheckIcon}
          title="No club has reported a score that is waiting for you"
          description="When a player or manager reports a match, it appears here. Confirm it with one click, or open the match to change anything first."
        />
      </Panel>
    );
  }

  const target = pending?.report;
  return (
    <>
      <DataTable
        data={rows.length ? rows : NO_ROWS}
        columns={columns}
        loading={isLoading}
        getRowId={(r) => r.id}
        searchPlaceholder="Search by club or matchweek"
        emptyMessage="No reports are waiting."
        itemsPerPage={20}
      />

      <ConfirmDialog
        open={pending?.kind === 'accept'}
        title="Confirm this score?"
        description="It becomes the match's result and the table, form and leaderboards update. For a knockout match, the winner moves into the next round."
        confirmLabel="Confirm result"
        tone="success"
        icon={CheckCircleIcon}
        pending={accept.isPending}
        body={
          pending &&
          target && (
            <ConfirmSummary
              rows={[
                ['Match', pending.row.fixture],
                ['Reported by', `${target.club.name}${target.reported_by ? ` (${target.reported_by})` : ''}`],
                ['Score', `${reportScore(target)}${target.penalty_winner ? `, ${target.penalty_winner === 'home' ? 'home' : 'away'} won on penalties` : ''}`],
                ['Player numbers', detail(target)],
                ['Sent', formatDateTime(target.updated_at)],
              ]}
            />
          )
        }
        onConfirm={() => target && accept.mutate(target)}
        onCancel={close}
      />

      <ConfirmDialog
        open={pending?.kind === 'reject'}
        title="Turn this report down?"
        description="The club sees your reason and can send a new report. The match keeps waiting for a result."
        confirmLabel="Turn down"
        tone="warning"
        icon={XCircleIcon}
        pending={reject.isPending}
        body={
          pending &&
          target && (
            <div className="space-y-3">
              <ConfirmSummary rows={[['Match', pending.row.fixture], ['Reported by', target.club.name], ['Score', reportScore(target)]]} />
              <Field label="Reason" htmlFor="report-reject-reason" hint="Required. Say what to fix, for example which score is wrong.">
                <Textarea shape="square" id="report-reject-reason" rows={3} maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
              </Field>
            </div>
          )
        }
        onConfirm={() => {
          if (!reason.trim()) {
            toast.error('Say why, so the club knows what to fix.');
            return;
          }
          if (target) reject.mutate(target);
        }}
        onCancel={close}
      />
    </>
  );
};
