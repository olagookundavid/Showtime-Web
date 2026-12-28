import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { ExclamationTriangleIcon, UserMinusIcon, UserPlusIcon, XMarkIcon } from '@heroicons/react/24/outline';
import { Button, ConfirmDialog, ConfirmSummary, Field, Modal } from '../../../components';
import { usePermissions } from '../../../hooks';
import { arenaApi } from '../../../services';
import type { ArenaAccountChoice, ArenaClub, ArenaClubManager, ArenaInvite } from '../../../types';
import { AccountPicker, EmptyState, InviteConfirmDialog, Panel, PendingInviteNote } from '../../components';
import { errorMessage, inviteSentMessage, inviteeOf } from '../../utils';

const NO_MANAGERS: ArenaClubManager[] = [];
const NO_INVITES: ArenaInvite[] = [];

type PendingAction = { kind: 'remove'; manager: ArenaClubManager } | { kind: 'cancel'; invite: ArenaInvite };

const managerLabel = (m: ArenaClubManager) => m.name || m.email;
const places = (n: number) => `${n} manager ${n === 1 ? 'place' : 'places'}`;

/** Add one more manager: search a Showtime account, or invite an email with no account. Mount only while open. */
const AddManagerModal = ({ club, onClose }: { club: ArenaClub; onClose: () => void }) => {
  const qc = useQueryClient();
  const [choice, setChoice] = useState<ArenaAccountChoice | null>(null);
  const [confirmingInvite, setConfirmingInvite] = useState(false);
  const [submitted, setSubmitted] = useState(false);
  const inviting = choice && 'email' in choice ? choice.email : '';

  const mutation = useMutation({
    mutationFn: () => arenaApi.addClubManager(club.id, inviteeOf(choice)),
    onSuccess: (c) => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      if (inviting) toast(inviteSentMessage(inviting, 'manager'), { duration: 10000 });
      else if (choice && 'account' in choice) toast.success(`${choice.account.name || choice.account.email} now manages ${c.name}.`);
      onClose();
    },
    onError: (err) => {
      setConfirmingInvite(false);
      toast.error(errorMessage(err));
    },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setSubmitted(true);
    if (!choice) return;
    if (inviting) setConfirmingInvite(true);
    else mutation.mutate();
  };

  return (
    <>
      <Modal
        shape="square"
        open
        onClose={mutation.isPending ? undefined : onClose}
        title="Add a manager"
        subtitle={`They can pick team sheets, make offers and report results for ${club.name}, alongside any other managers.`}
        maxWidth="md"
        footer={
          <>
            <Button shape="square" variant="secondary" onClick={onClose} disabled={mutation.isPending}>
              Cancel
            </Button>
            <Button shape="square" type="submit" form="arena-manager-form" loading={mutation.isPending}>
              {inviting ? 'Send invite' : 'Add manager'}
            </Button>
          </>
        }
      >
        <form id="arena-manager-form" onSubmit={submit} noValidate className="space-y-3">
          <Field
            label="Manager"
            htmlFor="manager-search"
            hint="Search for a Showtime account by name or email. For someone without one, type their email to invite them."
            error={submitted && !choice ? 'Choose a manager.' : ''}
          >
            <AccountPicker id="manager-search" kind="manager" value={choice} onChange={setChoice} invalid={submitted && !choice} />
          </Field>
          {inviting && <p className="text-sm text-gray-600 dark:text-gray-400">The invite holds a manager place until they sign up, or until you cancel it.</p>}
        </form>
      </Modal>
      <InviteConfirmDialog
        open={confirmingInvite}
        pending={mutation.isPending}
        email={inviting}
        rows={[['Club', club.name], ['Role', 'Manager']]}
        onConfirm={() => mutation.mutate()}
        onCancel={() => setConfirmingInvite(false)}
      />
    </>
  );
};

/**
 * A club's managers and open manager invites. How many a club may have is set on
 * the current season; every manager and every invite takes one place.
 */
export const ClubManagersPanel = ({ club }: { club: ArenaClub }) => {
  const qc = useQueryClient();
  const { canView } = usePermissions();
  const [adding, setAdding] = useState(false);
  const [pending, setPending] = useState<PendingAction | null>(null);

  const managers = club.managers ?? NO_MANAGERS;
  const invites = club.pending_invites ?? NO_INVITES;
  const limit = club.manager_limit ?? 1;
  const used = managers.length + invites.length;
  const full = used >= limit;
  const over = used > limit;

  const onFail = (err: unknown) => {
    toast.error(errorMessage(err));
    setPending(null);
  };
  const remove = useMutation({
    mutationFn: (m: ArenaClubManager) => arenaApi.removeClubManager(club.id, m.user_id),
    onSuccess: (_, m) => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      toast.success(`${managerLabel(m)} no longer manages ${club.name}.`);
      setPending(null);
    },
    onError: onFail,
  });
  const cancel = useMutation({
    mutationFn: (inv: ArenaInvite) => arenaApi.cancelManagerInvite(club.id, inv.email),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['arena'] });
      toast.success('Invite cancelled.');
      setPending(null);
    },
    onError: onFail,
  });

  const seasonLink = canView('arena_seasons') && (
    <Link to="/esports/admin/seasons" className="font-bold text-sffl-red hover:underline">
      season settings
    </Link>
  );

  return (
    <>
      <Panel title="Managers">
        {used === 0 ? (
          <EmptyState
            icon={UserPlusIcon}
            title="No manager yet"
            description="Without a manager, nobody can pick this club's team or make offers. Search for their Showtime account, or invite them by email."
            action={
              <Button shape="square" icon={UserPlusIcon} onClick={() => setAdding(true)}>
                Add a manager
              </Button>
            }
          />
        ) : (
          <div className="space-y-4">
            <p className="text-sm text-gray-600 dark:text-gray-400">
              <span className="font-bold text-sffl-navy dark:text-white">
                {used} of {places(limit)}
              </span>{' '}
              used this season. Every manager can pick team sheets, make offers and report results.
            </p>

            <ul className="divide-y divide-gray-200 border border-gray-200 dark:divide-white/10 dark:border-white/10">
              {managers.map((m) => (
                <li key={m.user_id} className="flex min-w-0 flex-wrap items-center justify-between gap-3 px-4 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-base font-bold text-sffl-navy dark:text-white">{managerLabel(m)}</p>
                    {m.name && m.email && <p className="truncate text-sm text-gray-600 dark:text-gray-400">{m.email}</p>}
                  </div>
                  <Button shape="square" size="sm" variant="outline" icon={UserMinusIcon} onClick={() => setPending({ kind: 'remove', manager: m })}>
                    Remove
                  </Button>
                </li>
              ))}
              {invites.map((inv) => (
                <li key={inv.email} className="space-y-2 px-4 py-3">
                  <PendingInviteNote invite={inv} kind="manager" />
                  <Button shape="square" size="sm" variant="outline" icon={XMarkIcon} onClick={() => setPending({ kind: 'cancel', invite: inv })}>
                    Cancel invite
                  </Button>
                </li>
              ))}
            </ul>

            {full && (
              <p className="flex items-start gap-2 border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-400/30 dark:bg-amber-400/10 dark:text-amber-200">
                <ExclamationTriangleIcon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <span className="min-w-0 break-words">
                  {over ? (
                    <>
                      This club has {used} managers and invites, but this season allows {limit}. Everyone keeps access, but nobody new can be added until it's under the
                      limit.
                    </>
                  ) : (
                    <>This club is using all its manager places for this season. Remove a manager or cancel an invite to add someone else.</>
                  )}{' '}
                  {seasonLink ? <>You can also raise the limit in the {seasonLink}.</> : 'An organiser can also raise the limit for the season.'}
                </span>
              </p>
            )}

            <Button shape="square" icon={UserPlusIcon} disabled={full} onClick={() => setAdding(true)}>
              Add a manager
            </Button>
          </div>
        )}
      </Panel>

      {adding && <AddManagerModal club={club} onClose={() => setAdding(false)} />}

      <ConfirmDialog
        open={pending?.kind === 'remove'}
        title="Remove this manager?"
        description={`They lose access to ${club.name}'s team sheets, offers and results straight away. Any other managers keep theirs.`}
        confirmLabel="Remove manager"
        tone="warning"
        icon={UserMinusIcon}
        pending={remove.isPending}
        body={pending?.kind === 'remove' && <ConfirmSummary rows={[['Club', club.name], ['Manager', managerLabel(pending.manager)]]} />}
        onConfirm={() => pending?.kind === 'remove' && remove.mutate(pending.manager)}
        onCancel={() => setPending(null)}
      />
      <ConfirmDialog
        open={pending?.kind === 'cancel'}
        title="Cancel this invite?"
        description="They won't become a manager when they sign up, and the manager place is freed. You can invite them again later."
        confirmLabel="Cancel invite"
        tone="warning"
        icon={XMarkIcon}
        pending={cancel.isPending}
        body={pending?.kind === 'cancel' && <ConfirmSummary rows={[['Club', club.name], ['Invited', pending.invite.email]]} />}
        onConfirm={() => pending?.kind === 'cancel' && cancel.mutate(pending.invite)}
        onCancel={() => setPending(null)}
      />
    </>
  );
};
