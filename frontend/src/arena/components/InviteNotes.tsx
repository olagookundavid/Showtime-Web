import { EnvelopeIcon } from '@heroicons/react/24/outline';
import { ConfirmDialog, ConfirmSummary } from '../../components';
import type { ArenaInvite } from '../../types';
import { INVITE_ROLE as WHO, formatDateOnly } from '../utils';


/** A pending invite, shown wherever the person would otherwise appear. */
export const PendingInviteNote = ({ invite, kind }: { invite: ArenaInvite; kind: keyof typeof WHO }) => (
  <p className="flex items-start gap-2 border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-400/30 dark:bg-amber-400/10 dark:text-amber-200">
    <EnvelopeIcon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
    <span className="min-w-0 break-words">
      Waiting for <strong>{invite.email}</strong> to sign up. We emailed them a link on {formatDateOnly(invite.created_at.slice(0, 10))}. They become {WHO[kind]} once they sign up with that email and verify it.
    </span>
  </p>
);

interface InviteConfirmProps {
  open: boolean;
  pending: boolean;
  email: string;
  /** What the person is being invited to, e.g. "manage Lagos Lions". */
  rows: [label: string, value: string | undefined][];
  onConfirm: () => void;
  onCancel: () => void;
}

/** Sending an email is a key action, so it is confirmed first. Render it outside any Modal. */
export const InviteConfirmDialog = ({ open, pending, email, rows, onConfirm, onCancel }: InviteConfirmProps) => (
  <ConfirmDialog
    open={open}
    title="Email a sign-up invite?"
    description={`There is no Showtime account for ${email} yet. Clubs Arena only works with Showtime accounts, so we will email them a link to create one. They are set up automatically once they sign up with that email and verify it.`}
    confirmLabel="Send invite"
    tone="info"
    icon={EnvelopeIcon}
    pending={pending}
    body={<ConfirmSummary rows={[...rows, ['Invite sent to', email]]} />}
    onConfirm={onConfirm}
    onCancel={onCancel}
  />
);
