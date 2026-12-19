import { useMemo, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { CheckCircleIcon, EyeSlashIcon, PencilSquareIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, DataTable, RowActions, type Column, type RowAction } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaRuleItem, ArenaRuleSection } from '../../../types';
import { EmptyState, StatusBadge } from '../../components';
import { errorMessage } from '../../utils';
import { RuleItemFormModal } from './RuleItemFormModal';
import { RuleSectionFormModal } from './RuleSectionFormModal';
import { invalidateArena } from './seasonHelpers';

type Pending = { kind: 'deleteSection' } | { kind: 'deleteItem'; item: ArenaRuleItem } | { kind: 'toggleItem'; item: ArenaRuleItem };

/** One rule section: its facts and every rule under it, with everything the organiser can do to it. */
export const RuleSectionPanel = ({ section }: { section: ArenaRuleSection }) => {
  const qc = useQueryClient();
  const [editingSection, setEditingSection] = useState(false);
  const [editingItem, setEditingItem] = useState<ArenaRuleItem | 'new' | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);

  const done = (message: string) => {
    toast.success(message);
    invalidateArena(qc);
    setPending(null);
  };
  const failed = (err: unknown) => {
    setPending(null);
    toast.error(errorMessage(err));
  };

  const deleteSection = useMutation({
    mutationFn: () => arenaApi.deleteRuleSection(section.id),
    onSuccess: () => done(`${section.number} ${section.title} deleted.`),
    onError: failed,
  });
  const deleteItem = useMutation({
    mutationFn: (item: ArenaRuleItem) => arenaApi.deleteRuleItem(item.id),
    onSuccess: (_data, item) => done(`Rule ${item.number} deleted.`),
    onError: failed,
  });
  const toggleItem = useMutation({
    mutationFn: (item: ArenaRuleItem) =>
      arenaApi.updateRuleItem(item.id, { number: item.number, body: item.body, sort_order: item.sort_order, active: !item.active }),
    onSuccess: (_data, item) => done(item.active ? `Rule ${item.number} moved to draft.` : `Rule ${item.number} published.`),
    onError: failed,
  });

  const columns = useMemo<Column<ArenaRuleItem>[]>(
    () => [
      { header: 'Number', cell: (it) => <span className="font-bold text-sffl-navy dark:text-white">{it.number}</span> },
      { header: 'Rule', cell: (it) => <p className="min-w-40 max-w-xl whitespace-pre-line text-gray-700 dark:text-gray-300">{it.body}</p> },
      { header: 'Status', cell: (it) => <StatusBadge tone={it.active ? 'success' : 'pending'}>{it.active ? 'Published' : 'Draft'}</StatusBadge> },
      {
        header: 'Actions',
        align: 'right',
        cell: (it) => {
          const actions: RowAction[] = [
            { label: 'Edit', icon: PencilSquareIcon, onSelect: () => setEditingItem(it) },
            {
              label: it.active ? 'Move to draft' : 'Publish',
              icon: it.active ? EyeSlashIcon : CheckCircleIcon,
              onSelect: () => setPending({ kind: 'toggleItem', item: it }),
            },
            { label: 'Delete', icon: TrashIcon, danger: true, onSelect: () => setPending({ kind: 'deleteItem', item: it }) },
          ];
          return <RowActions label={`Actions for rule ${it.number}`} actions={actions} />;
        },
      },
    ],
    [],
  );

  const moreActions: RowAction[] = [{ label: 'Delete section', icon: TrashIcon, danger: true, onSelect: () => setPending({ kind: 'deleteSection' }) }];

  const dialog = (() => {
    switch (pending?.kind) {
      case 'deleteSection':
        return {
          title: `Delete ${section.number} ${section.title}?`,
          description: 'The section and every rule under it are removed from the rulebook. This cannot be undone.',
          label: 'Delete section',
          tone: 'danger' as const,
          icon: TrashIcon,
          busy: deleteSection.isPending,
          run: () => deleteSection.mutate(),
          rows: [['Section', `${section.number} ${section.title}`], ['Rules', String(section.items.length)]] as [string, string][],
        };
      case 'deleteItem':
        return {
          title: `Delete rule ${pending.item.number}?`,
          description: 'This rule is removed from the rulebook. This cannot be undone.',
          label: 'Delete rule',
          tone: 'danger' as const,
          icon: TrashIcon,
          busy: deleteItem.isPending,
          run: () => deleteItem.mutate(pending.item),
          rows: [['Rule', pending.item.number], ['Text', pending.item.body.slice(0, 80) + (pending.item.body.length > 80 ? '...' : '')]] as [string, string][],
        };
      case 'toggleItem':
        return pending.item.active
          ? {
              title: `Move rule ${pending.item.number} to draft?`,
              description: "It's hidden from the public rules page until it's published again.",
              label: 'Move to draft',
              tone: 'warning' as const,
              icon: EyeSlashIcon,
              busy: toggleItem.isPending,
              run: () => toggleItem.mutate(pending.item),
              rows: [['Rule', pending.item.number]] as [string, string][],
            }
          : {
              title: `Publish rule ${pending.item.number}?`,
              description: "It becomes visible on the public rules page.",
              label: 'Publish',
              tone: 'success' as const,
              icon: CheckCircleIcon,
              busy: toggleItem.isPending,
              run: () => toggleItem.mutate(pending.item),
              rows: [['Rule', pending.item.number]] as [string, string][],
            };
      default:
        return null;
    }
  })();

  return (
    <section className="relative min-w-0 overflow-hidden border border-gray-200 bg-white pl-4 shadow-sm dark:border-white/10 dark:bg-white/5 sm:pl-5">
      <span aria-hidden="true" className="absolute inset-y-0 left-0 w-1 bg-sffl-red" />
      <div className="flex flex-wrap items-center justify-between gap-3 pt-4 pb-3 pr-4 sm:pr-5">
        <h2 className="text-xl font-extrabold text-sffl-navy dark:text-white">
          {section.number} {section.title}
        </h2>
        <div className="flex flex-wrap items-center gap-2">
          <Button shape="square" variant="outline" size="sm" icon={PlusIcon} onClick={() => setEditingItem('new')}>
            Add rule
          </Button>
          <Button shape="square" variant="outline" size="sm" icon={PencilSquareIcon} onClick={() => setEditingSection(true)}>
            Edit section
          </Button>
          <RowActions label={`More actions for ${section.number} ${section.title}`} actions={moreActions} />
        </div>
      </div>

      <div className="pb-4 pr-4 sm:pb-5 sm:pr-5">
        {section.items.length === 0 ? (
          <EmptyState icon={PlusIcon} title="No rules in this section yet" description="Add the first rule to get started." />
        ) : (
          <DataTable data={section.items} columns={columns} getRowId={(it) => it.id} searchable={false} paginated={false} compact emptyMessage="No rules in this section yet." />
        )}
      </div>

      {editingSection && <RuleSectionFormModal section={section} onClose={() => setEditingSection(false)} />}
      {editingItem === 'new' && <RuleItemFormModal sectionId={section.id} sectionTitle={`${section.number} ${section.title}`} onClose={() => setEditingItem(null)} />}
      {editingItem && editingItem !== 'new' && (
        <RuleItemFormModal sectionId={section.id} sectionTitle={`${section.number} ${section.title}`} item={editingItem} onClose={() => setEditingItem(null)} />
      )}

      <ConfirmDialog
        open={Boolean(dialog)}
        title={dialog?.title ?? ''}
        description={dialog?.description}
        body={dialog ? <ConfirmSummary rows={dialog.rows} /> : undefined}
        confirmLabel={dialog?.label ?? 'Confirm'}
        tone={dialog?.tone ?? 'warning'}
        icon={dialog?.icon}
        pending={dialog?.busy}
        onConfirm={() => dialog?.run()}
        onCancel={() => setPending(null)}
      />
    </section>
  );
};
