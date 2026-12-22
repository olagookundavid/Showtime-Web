import { useState, type KeyboardEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { EnvelopeIcon, UserCircleIcon } from '@heroicons/react/24/outline';
import { Button, Input, Spinner } from '../../components';
import { useDebounced } from '../../hooks';
import { arenaApi } from '../../services';
import type { ArenaAccount, ArenaAccountChoice } from '../../types';

const NO_ACCOUNTS: ArenaAccount[] = [];
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

interface AccountPickerProps {
  id: string;
  /** What the person is being chosen to be: decides which existing accounts are already taken. */
  kind: 'manager' | 'player';
  value: ArenaAccountChoice | null;
  onChange: (choice: ArenaAccountChoice | null) => void;
  invalid?: boolean;
}

/** Why an account can't be picked for this role, or "". */
const takenReason = (a: ArenaAccount, kind: 'manager' | 'player') => {
  if (kind === 'manager' && a.manages_club) return `Already manages ${a.manages_club}`;
  if (kind === 'player' && a.player) return `Already linked to ${a.player}`;
  return '';
};

/**
 * Choose a Showtime account by searching its name or email. Arena only accepts
 * Showtime accounts, so an email with no account can still be chosen: the person
 * is then emailed a link to sign up. Shows the choice once made, with a way to change it.
 */
export const AccountPicker = ({ id, kind, value, onChange, invalid = false }: AccountPickerProps) => {
  const [search, setSearch] = useState('');
  const term = useDebounced(search.trim(), 250);

  const results = useQuery({
    queryKey: ['arena', 'admin', 'accounts', term],
    queryFn: () => arenaApi.searchAccounts(term),
    enabled: !value && term.length >= 2,
  });
  const accounts = results.data ?? NO_ACCOUNTS;

  if (value) {
    const account = 'account' in value ? value.account : null;
    const invitedEmail = 'email' in value ? value.email : '';
    return (
      <div className="flex flex-wrap items-center gap-3 border border-gray-200 bg-gray-50 p-3 dark:border-white/10 dark:bg-white/5">
        {account ? <UserCircleIcon className="h-6 w-6 shrink-0 text-gray-500" aria-hidden="true" /> : <EnvelopeIcon className="h-6 w-6 shrink-0 text-amber-600" aria-hidden="true" />}
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-bold text-sffl-navy dark:text-white">{account ? account.name || account.email : invitedEmail}</p>
          <p className="break-words text-xs text-gray-600 dark:text-gray-400">
            {account ? account.email : 'No Showtime account yet. We will email them a link to sign up.'}
          </p>
        </div>
        <Button shape="square" size="sm" variant="secondary" onClick={() => onChange(null)}>
          Change
        </Button>
      </div>
    );
  }

  const typed = search.trim().toLowerCase();
  const exact = accounts.some((a) => a.email.toLowerCase() === typed);
  const canInvite = EMAIL.test(typed) && !exact && !results.isFetching;
  const settled = term.length >= 2 && term === search.trim() && !results.isFetching;

  const pick = (a: ArenaAccount) => {
    if (takenReason(a, kind)) return;
    onChange({ account: a });
  };
  const firstFree = accounts.find((a) => !takenReason(a, kind));
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Enter') return;
    // Enter picks the best match instead of submitting the form.
    e.preventDefault();
    if (firstFree) pick(firstFree);
    else if (canInvite) onChange({ email: typed });
  };

  const row = 'flex min-h-11 w-full items-center gap-3 px-3 py-2 text-left hover:bg-gray-50 focus-visible:bg-gray-50 dark:hover:bg-white/10';

  return (
    <div className="space-y-2">
      <Input
        shape="square"
        id={id}
        type="text"
        role="combobox"
        aria-expanded={term.length >= 2}
        aria-controls={`${id}-results`}
        autoComplete="off"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        onKeyDown={onKeyDown}
        invalid={invalid}
        placeholder="Search by name or email"
      />
      {term.length >= 2 && (
        <ul id={`${id}-results`} role="listbox" className="max-h-64 divide-y divide-gray-100 overflow-y-auto border border-gray-200 bg-white dark:divide-white/10 dark:border-white/10 dark:bg-transparent">
          {results.isFetching && (
            <li>
              <Spinner size="sm" label="Searching" className="flex-row py-3" />
            </li>
          )}
          {accounts.map((a) => {
            const reason = takenReason(a, kind);
            return (
              <li key={a.id} role="option" aria-selected="false" aria-disabled={!!reason}>
                <button type="button" disabled={!!reason} onClick={() => pick(a)} className={`${row} disabled:cursor-not-allowed disabled:opacity-60`}>
                  <UserCircleIcon className="h-5 w-5 shrink-0 text-gray-400" aria-hidden="true" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-sffl-navy dark:text-white">{a.name || a.email}</span>
                    <span className="block truncate text-xs text-gray-600 dark:text-gray-400">{a.email}</span>
                  </span>
                  {reason && <span className="shrink-0 text-xs font-semibold text-amber-700 dark:text-amber-400">{reason}</span>}
                </button>
              </li>
            );
          })}
          {canInvite && (
            <li role="option" aria-selected="false">
              <button type="button" onClick={() => onChange({ email: typed })} className={row}>
                <EnvelopeIcon className="h-5 w-5 shrink-0 text-amber-600" aria-hidden="true" />
                <span className="min-w-0 flex-1">
                  <span className="block break-words text-sm font-semibold text-sffl-navy dark:text-white">Invite {typed}</span>
                  <span className="block text-xs text-gray-600 dark:text-gray-400">No Showtime account yet. They get an email to sign up.</span>
                </span>
              </button>
            </li>
          )}
          {settled && accounts.length === 0 && !canInvite && (
            <li className="px-3 py-3 text-sm text-gray-600 dark:text-gray-400">No account matches. To invite someone new, type their full email address.</li>
          )}
        </ul>
      )}
    </div>
  );
};
