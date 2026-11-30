import { CheckCircleIcon, ExclamationTriangleIcon } from '@heroicons/react/24/outline';
import { Button } from '../../components';
import type { ArenaResultReport } from '../../types';
import { Crest } from './Crest';
import { Panel } from './Panel';
import { formatDateTime, reportScore } from '../utils';

interface ReportsPanelProps {
  reports: ArenaResultReport[];
  /** Fills the result form in from a report, for the organiser to check and save. */
  onUse: (report: ArenaResultReport) => void;
}

/** What each club reported for this match, shown above the result form. */
export const ReportsPanel = ({ reports, onUse }: ReportsPanelProps) => {
  const both = reports.length === 2;
  const agree = both && reports[0].home_score === reports[1].home_score && reports[0].away_score === reports[1].away_score && reports[0].penalty_winner === reports[1].penalty_winner;

  return (
    <Panel title="Reported by the clubs">
      <div className="space-y-4">
        {both && (
          <p
            role="status"
            className={`flex items-start gap-2 text-sm font-semibold ${agree ? 'text-emerald-700 dark:text-emerald-300' : 'text-amber-800 dark:text-amber-200'}`}
          >
            {agree ? <CheckCircleIcon className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" /> : <ExclamationTriangleIcon className="mt-0.5 h-5 w-5 shrink-0" aria-hidden="true" />}
            {agree ? 'Both clubs reported the same score.' : 'The clubs reported different scores. Check before you save.'}
          </p>
        )}
        <ul className="divide-y divide-gray-100 border border-gray-200 dark:divide-white/10 dark:border-white/10">
          {reports.map((r) => (
            <li key={r.id} className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0 space-y-1">
                <p className="flex min-w-0 items-center gap-2 font-bold text-sffl-navy dark:text-white">
                  <Crest club={r.club} size="sm" />
                  <span className="truncate">{r.club.name}</span>
                </p>
                <p className="text-sm text-gray-600 dark:text-gray-400">
                  {r.reported_by ? `${r.reported_by}, ` : ''}
                  {formatDateTime(r.updated_at)}
                </p>
                {r.note && <p className="break-words text-sm text-gray-800 dark:text-gray-200">“{r.note}”</p>}
              </div>
              <div className="flex shrink-0 items-center justify-between gap-4 sm:justify-end">
                <div className="text-right">
                  <p className="tabular text-2xl font-black text-sffl-navy dark:text-white">{reportScore(r)}</p>
                  <p className="text-xs text-gray-500 dark:text-gray-400">
                    {r.penalty_winner ? `${r.penalty_winner === 'home' ? 'Home' : 'Away'} won on penalties. ` : ''}
                    {r.stats.length > 0 ? `${r.stats.length} player ${r.stats.length === 1 ? 'line' : 'lines'}` : 'Score only'}
                  </p>
                </div>
                <Button shape="square" variant="secondary" size="sm" onClick={() => onUse(r)}>
                  Use this report
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <p className="text-sm text-gray-600 dark:text-gray-400">Saving the result below settles these reports: one with the same score is marked confirmed, any other is marked replaced.</p>
      </div>
    </Panel>
  );
};
