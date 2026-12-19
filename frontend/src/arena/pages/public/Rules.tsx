import { useQuery } from '@tanstack/react-query';
import { ExclamationTriangleIcon, ScaleIcon } from '@heroicons/react/24/outline';
import { Button, Spinner } from '../../../components';
import { arenaApi } from '../../../services';
import { EmptyState, Panel, Reveal, Stagger, StaggerItem } from '../../components';

/** The league's rulebook: eligibility, gameplay, restarts, results and disputes. */
export const ArenaRules = () => {
  const query = useQuery({ queryKey: ['arena', 'rules'], queryFn: arenaApi.rules });
  const sections = query.data;

  if (query.isLoading) return <Spinner label="Loading the rules" className="py-16" />;

  if (query.isError) {
    return (
      <EmptyState
        icon={ExclamationTriangleIcon}
        title="We couldn't load the rules"
        description="Check your connection and try again."
        action={
          <Button shape="square" variant="navy" onClick={() => query.refetch()}>
            Try again
          </Button>
        }
      />
    );
  }

  if (!sections || sections.length === 0) {
    return (
      <EmptyState
        icon={ScaleIcon}
        title="The rules haven't been published yet"
        description="Check back soon — the organisers are still putting the rulebook together."
      />
    );
  }

  return (
    <div className="space-y-6">
      <p className="text-sm text-gray-600 dark:text-gray-400">
        These rules govern eligibility, gameplay, restarts, results and disputes, and apply to every registered player, manager and team.
      </p>
      <Stagger className="space-y-6">
        {sections.map((section) => (
          <StaggerItem key={section.id}>
            <Reveal>
              <Panel title={`${section.number} ${section.title}`}>
                <ol className="space-y-4">
                  {section.items.map((item) => (
                    <li key={item.id} className="flex gap-3">
                      <span className="shrink-0 font-bold text-sffl-red">{item.number}</span>
                      <p className="min-w-0 whitespace-pre-line text-sm leading-relaxed text-gray-700 dark:text-gray-300">{item.body}</p>
                    </li>
                  ))}
                </ol>
              </Panel>
            </Reveal>
          </StaggerItem>
        ))}
      </Stagger>
    </div>
  );
};
