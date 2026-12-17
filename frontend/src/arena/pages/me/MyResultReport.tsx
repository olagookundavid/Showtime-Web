import { useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { ClipboardDocumentListIcon } from '@heroicons/react/24/outline';
import { ButtonLink, Spinner } from '../../../components';
import { arenaApi } from '../../../services';
import { ArenaPageIntro, EmptyState, Panel, Reveal, ResultEntryForm } from '../../components';
import { errorMessage } from '../../utils';

/** The report screen for one of the user's club's matches. */
export const ArenaMyResultReport = () => {
  const { matchId = '' } = useParams();

  // Always fetch fresh: the form starts from the club's saved report.
  const { data, isLoading, error } = useQuery({
    queryKey: ['arena', 'my-report-form', matchId],
    queryFn: () => arenaApi.myReportForm(matchId),
    enabled: !!matchId,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    retry: false,
  });

  if (isLoading) return <Spinner label="Loading match" className="py-16" />;

  if (!data) {
    return (
      <div className="space-y-6">
        <ArenaPageIntro title="Report Result" subtitle="This match could not be opened." back={{ to: '/e-sports/me/results', label: 'Report Results' }} />
        <Reveal>
          <Panel title="Match unavailable">
            <EmptyState
              icon={ClipboardDocumentListIcon}
              title="You can't report this match"
              description={error ? errorMessage(error) : 'Only the players and the manager of the two clubs can report its result.'}
              action={<ButtonLink shape="square" to="/e-sports/me/results">Back to your matches</ButtonLink>}
            />
          </Panel>
        </Reveal>
      </div>
    );
  }

  return <ResultEntryForm key={data.match.id} form={data} mode="report" report={data.report} lockReason={data.locked ? data.lock_reason : ''} />;
};
