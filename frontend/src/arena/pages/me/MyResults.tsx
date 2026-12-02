import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { ArrowUturnLeftIcon, CalendarDaysIcon, ClipboardDocumentCheckIcon, PencilSquareIcon, ShieldCheckIcon } from '@heroicons/react/24/outline';
import { ConfirmDialog, ConfirmSummary, DashboardPageHeader, DataTable, RowActions, Spinner, type Column } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaReportableMatch } from '../../../types';
import { Crest, EmptyState, Panel, StatusBadge, type StatusTone } from '../../components';
import { errorMessage, formatKickoffTime, formatMatchDate, matchRound } from '../../utils';

const NO_MATCHES: ArenaReportableMatch[] = [];

interface Status {
  label: string;
  tone: StatusTone;
}

/** Where a match stands for the reporting club. */
const statusOf = (m: ArenaReportableMatch): Status => {
  if (m.report?.status === 'pending') return { label: 'Sent, waiting for an organiser', tone: 'info' };
  if (m.report?.status === 'rejected') return { label: 'Turned down, please resend', tone: 'danger' };
  if (m.can_report) return { label: 'Ready for your report', tone: 'pending' };
  return { label: 'Opens at kick-off', tone: 'neutral' };
};

const fixtureOf = (m: ArenaReportableMatch) => `${m.home?.name ?? 'To be decided'} v ${m.away?.name ?? 'To be decided'}`;

export const ArenaMyResults = () => {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({ queryKey: ['arena', 'my-results'], queryFn: arenaApi.myResults });
  const [withdrawing, setWithdrawing] = useState<ArenaReportableMatch | null>(null);

  const withdraw = useMutation({
    mutationFn: (m: ArenaReportableMatch) => arenaApi.withdrawReport(m.report!.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      toast.success('Your report was withdrawn.');
      setWithdrawing(null);
    },
    onError: (err) => {
      toast.error(errorMessage(err));
      setWithdrawing(null);
    },
  });

  const columns = useMemo<Column<ArenaReportableMatch>[]>(
    () => [
      {
        header: 'Match',
        sortValue: (m) => fixtureOf(m),
        cell: (m) => (
          <Link to={`/arena/me/results/${m.id}`} className="flex min-h-11 items-center gap-2 font-bold text-sffl-navy hover:underline dark:text-white">
            {m.home && <Crest club={m.home} size="sm" />}
            <span className="max-w-64 truncate">{fixtureOf(m)}</span>
            {m.away && <Crest club={m.away} size="sm" />}
          </Link>
        ),
      },
      { header: 'Round', cell: (m) => matchRound(m) },
      {
        header: 'Kick-off (WAT)',
        sortValue: (m) => m.kickoff_at ?? '',
        cell: (m) => (m.kickoff_at ? `${formatMatchDate(m.kickoff_at)}, ${formatKickoffTime(m.kickoff_at)}` : 'To be confirmed'),
      },
      {
        header: 'Your report',
        cell: (m) => {
          const s = statusOf(m);
          return (
            <span className="block space-y-1">
              <StatusBadge tone={s.tone}>{s.label}</StatusBadge>
              {m.report && (
                <span className="block text-sm text-gray-600 dark:text-gray-400">
                  You reported {m.report.home_score} - {m.report.away_score}
                  {m.report.status === 'rejected' && m.report.review_note ? `. ${m.report.review_note}` : ''}
                </span>
              )}
            </span>
          );
        },
      },
      {
        header: 'Actions',
        align: 'right',
        cell: (m) => (
          <RowActions
            label={`Actions for ${fixtureOf(m)}`}
            actions={[
              {
                label: m.report?.status === 'pending' ? 'Update report' : 'Report result',
                icon: PencilSquareIcon,
                disabled: !m.can_report,
                hint: m.can_report ? undefined : m.lock_reason,
                onSelect: () => navigate(`/arena/me/results/${m.id}`),
              },
              {
                label: 'Withdraw report',
                icon: ArrowUturnLeftIcon,
                danger: true,
                disabled: m.report?.status !== 'pending',
                hint: m.report?.status === 'pending' ? undefined : 'You have no report waiting',
                onSelect: () => setWithdrawing(m),
              },
            ]}
          />
        ),
      },
    ],
    [navigate],
  );

  if (isLoading) return <Spinner label="Loading your matches" className="py-16" />;

  if (!data?.club) {
    return (
      <div className="space-y-6">
        <DashboardPageHeader title="Report Results" subtitle="Tell us the score of your club's matches." />
        <Panel title="You're not on a club yet">
          <EmptyState
            icon={ShieldCheckIcon}
            title="Only players and managers can report a result"
            description="Once you sign for a club, or manage one, its matches appear here. Browse the clubs, then ask a manager for an offer."
            action={
              <Link to="/arena/clubs" className="font-bold text-sffl-red underline">
                Browse clubs
              </Link>
            }
          />
        </Panel>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <DashboardPageHeader
        title="Report Results"
        subtitle={`Tell us the score of ${data.club.name}'s matches after you play them. An organiser checks each report before it counts.`}
      />
      <Panel title={`${data.club.name}: matches without a result`} flush>
        <DataTable
          data={data.matches.length ? data.matches : NO_MATCHES}
          columns={columns}
          searchable={false}
          paginated={false}
          getRowId={(m) => m.id}
          emptyMessage="Nothing is waiting for a result. When your club has a match that needs one, it appears here."
        />
      </Panel>
      <p className="flex items-start gap-2 text-sm text-gray-600 dark:text-gray-400">
        <CalendarDaysIcon className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />
        Both clubs can report the same match. If your scores agree it is quick for the organiser to confirm. Goals, assists and ratings are optional.
      </p>
      <ConfirmDialog
        open={!!withdrawing}
        title="Withdraw this report?"
        description="The organiser will no longer see it. You can send a new one any time before the match has a result."
        confirmLabel="Withdraw report"
        tone="warning"
        icon={ClipboardDocumentCheckIcon}
        pending={withdraw.isPending}
        body={withdrawing?.report && <ConfirmSummary rows={[['Match', fixtureOf(withdrawing)], ['Your report', `${withdrawing.report.home_score} - ${withdrawing.report.away_score}`]]} />}
        onConfirm={() => withdrawing && withdraw.mutate(withdrawing)}
        onCancel={() => setWithdrawing(null)}
      />
    </div>
  );
};
