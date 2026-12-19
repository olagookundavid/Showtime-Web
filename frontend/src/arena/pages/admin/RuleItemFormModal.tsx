import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { Button, Checkbox, Field, Input, Modal, Textarea } from '../../../components';
import { arenaApi } from '../../../services';
import type { ArenaRuleItem } from '../../../types';
import { errorMessage } from '../../utils';
import { invalidateArena } from './seasonHelpers';

const FORM_ID = 'arena-rule-item-form';

interface RuleItemFormModalProps {
  sectionId: string;
  sectionTitle: string;
  /** Leave out to add a rule. */
  item?: ArenaRuleItem;
  onClose: () => void;
}

/** Add a rule, or edit its number, text and place within its section. */
export const RuleItemFormModal = ({ sectionId, sectionTitle, item, onClose }: RuleItemFormModalProps) => {
  const qc = useQueryClient();
  const editing = Boolean(item);
  const [number, setNumber] = useState(item?.number ?? '');
  const [body, setBody] = useState(item?.body ?? '');
  const [sortOrder, setSortOrder] = useState(String(item?.sort_order ?? 0));
  const [active, setActive] = useState(item?.active ?? true);
  const [submitted, setSubmitted] = useState(false);

  const errors = {
    number: number.trim().length < 1 || number.trim().length > 10 ? 'Give the rule a number up to 10 characters, like "1.1".' : '',
    body: body.trim().length < 1 || body.trim().length > 4000 ? 'Give the rule text, up to 4000 characters.' : '',
  };
  const hasErrors = Boolean(errors.number || errors.body);

  const save = useMutation({
    mutationFn: () => {
      const payload = { number: number.trim(), body: body.trim(), sort_order: parseInt(sortOrder, 10) || 0, active };
      return item ? arenaApi.updateRuleItem(item.id, payload) : arenaApi.createRuleItem(sectionId, payload);
    },
    onSuccess: () => {
      toast.success(editing ? 'Rule updated.' : 'Rule added.');
      invalidateArena(qc);
      onClose();
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  return (
    <Modal shape="square"
      open
      onClose={onClose}
      title={editing ? 'Edit rule' : 'Add a rule'}
      subtitle={sectionTitle}
      maxWidth="xl"
      footer={
        <>
          <Button shape="square" variant="outline" onClick={onClose} disabled={save.isPending}>
            Cancel
          </Button>
          <Button shape="square" type="submit" form={FORM_ID} loading={save.isPending}>
            {editing ? 'Save changes' : 'Add rule'}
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
        <Field label="Number" htmlFor="rule-item-number" error={submitted ? errors.number : undefined}>
          <Input shape="square" id="rule-item-number" value={number} maxLength={10} placeholder="1.1" invalid={submitted && Boolean(errors.number)} onChange={(e) => setNumber(e.target.value)} />
        </Field>
        <Field label="Sort order" htmlFor="rule-item-sort" hint="Lower numbers show first within the section." className="sm:col-span-2">
          <Input shape="square" id="rule-item-sort" type="number" value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} />
        </Field>
        <Field label="Rule text" htmlFor="rule-item-body" error={submitted ? errors.body : undefined} hint="One line per point for a rule with sub-points, e.g. the height limits." className="sm:col-span-3">
          <Textarea shape="square" id="rule-item-body" rows={6} value={body} maxLength={4000} invalid={submitted && Boolean(errors.body)} onChange={(e) => setBody(e.target.value)} />
        </Field>
        <div className="sm:col-span-3">
          <Checkbox label="Published" hint="Visible on the public rules page. Leave unchecked to keep this rule as a draft." checked={active} onChange={(e) => setActive(e.target.checked)} />
        </div>
      </form>
    </Modal>
  );
};
