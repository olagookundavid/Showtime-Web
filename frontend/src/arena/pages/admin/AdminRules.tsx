import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { PlusIcon, ScaleIcon } from '@heroicons/react/24/outline';
import { Button, DashboardPageHeader, Spinner } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaRuleSection } from '../../../types';
import { EmptyState, Reveal, Stagger, StaggerItem } from '../../components';
import { errorMessage } from '../../utils';
import { RuleSectionFormModal } from './RuleSectionFormModal';
import { RuleSectionPanel } from './RuleSectionPanel';

const NO_SECTIONS: ArenaRuleSection[] = [];

/** The league's rulebook: every section and every rule under it, with full control to add, edit, draft or delete. */
export const ArenaAdminRules = () => {
  const [creating, setCreating] = useState(false);
  const { data, isLoading, error, refetch } = useQuery({ queryKey: ['arena', 'admin', 'rules'], queryFn: arenaApi.adminRules });
  const sections = data ?? NO_SECTIONS;

  return (
    <div className="flex flex-col gap-6">
      <DashboardPageHeader
        title="Rules"
        subtitle="The eligibility, gameplay and dispute rules shown on the public rules page."
        actions={
          <Button shape="square" icon={PlusIcon} onClick={() => setCreating(true)}>
            Add section
          </Button>
        }
      />

      {isLoading ? (
        <Spinner label="Loading the rules" className="py-16" />
      ) : error ? (
        <Reveal>
          <EmptyState
            icon={ScaleIcon}
            title="The rules could not be loaded"
            description={errorMessage(error)}
            action={<Button shape="square" variant="outline" onClick={() => refetch()}>Try again</Button>}
          />
        </Reveal>
      ) : sections.length === 0 ? (
        <Reveal>
          <EmptyState
            icon={ScaleIcon}
            title="No rule sections yet"
            description='A section is a numbered heading in the rulebook, like "1.0 Administration and eligibility". Add the first one to get started.'
            action={<Button shape="square" icon={PlusIcon} onClick={() => setCreating(true)}>Add the first section</Button>}
          />
        </Reveal>
      ) : (
        <Stagger className="flex flex-col gap-4">
          {sections.map((section) => (
            <StaggerItem key={section.id}>
              <RuleSectionPanel section={section} />
            </StaggerItem>
          ))}
        </Stagger>
      )}

      {creating && <RuleSectionFormModal onClose={() => setCreating(false)} />}
    </div>
  );
};
