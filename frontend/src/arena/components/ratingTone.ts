/** Tailwind classes for a rating badge, from red (poor) to emerald (great). */
export const ratingTone = (r: number | null) => {
  if (r === null) return 'bg-gray-200 text-gray-600 dark:bg-white/10 dark:text-gray-300';
  if (r >= 8) return 'bg-emerald-500 text-white';
  if (r >= 7) return 'bg-emerald-400 text-sffl-navy';
  if (r >= 6) return 'bg-amber-400 text-sffl-navy';
  return 'bg-red-500 text-white';
};
