import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { Button, Field, Input, Modal } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaRuleSection } from '../../../types';
import { errorMessage } from '../../utils';
import { invalidateArena } from './seasonHelpers';

const FORM_ID = 'arena-rule-section-form';

interface RuleSectionFormModalProps {
  /** Leave out to add a section. */
  section?: ArenaRuleSection;
  onClose: () => void;
}

/** Add a rule section, or edit its number, title and place in the rulebook. */
export const RuleSectionFormModal = ({ section, onClose }: RuleSectionFormModalProps) => {
  const qc = useQueryClient();
  const editing = Boolean(section);
  const [number, setNumber] = useState(section?.number ?? '');
  const [title, setTitle] = useState(section?.title ?? '');
  const [sortOrder, setSortOrder] = useState(String(section?.sort_order ?? 0));
  const [submitted, setSubmitted] = useState(false);

  const errors = {
    number: number.trim().length < 1 || number.trim().length > 10 ? 'Give the section a number up to 10 characters, like "1.0".' : '',
    title: title.trim().length < 2 || title.trim().length > 120 ? 'Give the section a title of 2 to 120 characters.' : '',
  };
  const hasErrors = Boolean(errors.number || errors.title);

  const save = useMutation({
    mutationFn: () => {
      const body = { number: number.trim(), title: title.trim(), sort_order: parseInt(sortOrder, 10) || 0 };
      return section ? arenaApi.updateRuleSection(section.id, body) : arenaApi.createRuleSection(body);
    },
    onSuccess: (saved) => {
      toast.success(editing ? 'Section updated.' : `"${saved.title}" added.`);
      invalidateArena(qc);
      onClose();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  return (
    <Modal shape="square"
      open
      onClose={onClose}
      title={editing ? 'Edit section' : 'Add a section'}
      subtitle={editing ? section?.title : 'A numbered heading in the rulebook, e.g. "1.0 Administration and eligibility"'}
      maxWidth="lg"
      footer={
        <>
          <Button shape="square" variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button shape="square" type="submit" form={FORM_ID} loading={save.isPending}>
            {editing ? 'Save changes' : 'Add section'}
          </Button>
        </>
      }
    >
      <form
        id={FORM_ID}
        noValidate
        className="grid grid-cols-1 gap-4 sm:grid-cols-3"
        onSubmit={(e) => {
          e.preventDefault();
          setSubmitted(true);
          if (!hasErrors) save.mutate();
        }}
      >
        <Field label="Number" htmlFor="rule-section-number" error={submitted ? errors.number : undefined}>
          <Input shape="square" id="rule-section-number" value={number} maxLength={10} placeholder="1.0" invalid={submitted && Boolean(errors.number)} onChange={(e) => setNumber(e.target.value)} />
        </Field>
        <Field label="Title" htmlFor="rule-section-title" error={submitted ? errors.title : undefined} className="sm:col-span-2">
          <Input
            shape="square"
            id="rule-section-title"
            value={title}
            maxLength={120}
            placeholder="Administration and eligibility"
            invalid={submitted && Boolean(errors.title)}
            onChange={(e) => setTitle(e.target.value)}
          />
        </Field>
        <Field label="Sort order" htmlFor="rule-section-sort" hint="Lower numbers show first. Sections already share this order." className="sm:col-span-3">
          <Input shape="square" id="rule-section-sort" type="number" value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} />
        </Field>
      </form>
    </Modal>
  );
};
