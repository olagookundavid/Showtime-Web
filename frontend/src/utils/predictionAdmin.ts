import type { PredictionKind, PredictionPoints } from '../types';

// Fan predictions, admin side: validation and labels for the round builder.
// Pure helpers; the server re-checks everything (domain.ValidateMarket).

/** Kinds that take an over/under line. */
export const LINE_KINDS: PredictionKind[] = ['TOTAL_OU', 'MATCH_XP_OU', 'TEAM_XP_OU'];

export const needsLine = (kind: PredictionKind): boolean => LINE_KINDS.includes(kind);

export const KIND_LABELS: Record<PredictionKind, string> = {
    MATCH_RESULT: 'Winner and margin',
    TOTAL_OU: 'Total points over/under',
    MATCH_XP_OU: 'Match extra points over/under',
    TEAM_XP_OU: 'Team extra points over/under',
    FIRST_SCORE: 'First score',
    FIRST_TD: 'First touchdown scorer',
    CUSTOM: 'Custom scenario (write your own)',
};

/** Market kinds in the order the builder offers them. */
export const KIND_ORDER: PredictionKind[] = [
    'MATCH_RESULT',
    'TOTAL_OU',
    'FIRST_SCORE',
    'FIRST_TD',
    'MATCH_XP_OU',
    'TEAM_XP_OU',
    'CUSTOM',
];

/** Starting points for a custom scenario: the admin can change every word. */
export const SCENARIO_TEMPLATES: { question: string; options: string[]; points: number }[] = [
    { question: 'Will there be a safety?', options: ['Yes', 'No'], points: 6 },
    { question: 'Will a pick-six be scored?', options: ['Yes', 'No'], points: 5 },
    { question: 'Will the match be decided by one score or less?', options: ['Yes', 'No'], points: 3 },
    { question: 'Which team gets the most sacks?', options: ['Home', 'Away', 'Level'], points: 4 },
];

/** One option per line, trimmed, blanks dropped. */
export const parseOptions = (text: string): string[] =>
    text
        .split('\n')
        .map((o) => o.trim())
        .filter((o) => o !== '');

export const SCENARIO_LIMITS = { minOptions: 2, maxOptions: 6, maxQuestion: 140, maxOption: 40, maxPoints: 50 } as const;

/** What's wrong with a scenario as written, or null when it can be saved. */
export const scenarioProblem = (question: string, options: string[], points: number | null): string | null => {
    if (question.trim() === '') return 'Write the question.';
    if (question.trim().length > SCENARIO_LIMITS.maxQuestion) return `Keep the question under ${SCENARIO_LIMITS.maxQuestion} characters.`;
    if (options.length < SCENARIO_LIMITS.minOptions || options.length > SCENARIO_LIMITS.maxOptions) {
        return `Give between ${SCENARIO_LIMITS.minOptions} and ${SCENARIO_LIMITS.maxOptions} answers, one per line.`;
    }
    if (options.some((o) => o.length > SCENARIO_LIMITS.maxOption)) return `Keep each answer under ${SCENARIO_LIMITS.maxOption} characters.`;
    if (new Set(options.map((o) => o.toLowerCase())).size !== options.length) return 'Two answers are the same.';
    if (points === null) return `Points must be a whole number from 1 to ${SCENARIO_LIMITS.maxPoints}.`;
    return null;
};

/** A line must be a half point (0.5, 38.5): a whole-number result can then never land exactly on it. */
export const isHalfPointLine = (n: number): boolean =>
    Number.isFinite(n) && n >= 0 && Math.abs(n - Math.floor(n) - 0.5) < 1e-9;

/** Parses the line box. Returns the number, or a message to show under the field. */
export const parseLine = (text: string): { ok: true; value: number } | { ok: false; message: string } => {
    const trimmed = text.trim();
    if (trimmed === '') return { ok: false, message: 'Enter a line, like 38.5.' };
    const n = Number(trimmed);
    if (!isHalfPointLine(n)) return { ok: false, message: 'The line must end in .5, like 38.5.' };
    return { ok: true, value: n };
};

export const POINT_FIELDS: { key: keyof PredictionPoints; label: string; hint?: string; min: number }[] = [
    { key: 'winner', label: 'Correct winner', min: 0 },
    { key: 'margin_band', label: 'Correct margin band', hint: 'Bonus on top of a correct winner.', min: 0 },
    { key: 'total_ou', label: 'Total points over/under', min: 0 },
    { key: 'match_xp_ou', label: 'Match extra points over/under', min: 0 },
    { key: 'team_xp_ou', label: 'Team extra points over/under', min: 0 },
    { key: 'first_score', label: 'First score', min: 0 },
    { key: 'first_td', label: 'First touchdown scorer', min: 0 },
    { key: 'banker_multiplier', label: 'Banker multiplier', hint: 'Points on the banked pick are multiplied by this.', min: 1 },
];

/** Whole non-negative numbers only, at least `min`. Returns the number or null. */
export const parseWholeNumber = (text: string, min = 0, max = 1000): number | null => {
    const trimmed = text.trim();
    if (!/^\d+$/.test(trimmed)) return null;
    const n = Number(trimmed);
    return n >= min && n <= max ? n : null;
};
