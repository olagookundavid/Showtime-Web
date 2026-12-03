import { useEffect, useId, useRef } from 'react';
import { Link } from 'react-router-dom';
import { AnimatePresence, motion } from 'motion/react';
import { XMarkIcon } from '@heroicons/react/24/outline';
import { useScrollLock } from '../../hooks';
import type { ArenaNavItem } from './arenaNav';

interface ArenaMoreDrawerProps {
  open: boolean;
  onClose: () => void;
  items: ArenaNavItem[];
}

/** Groups a flat nav list by its `eyebrow`, keeping each group's first-seen order. */
const groupByEyebrow = (items: ArenaNavItem[]) => {
  const groups = new Map<string, ArenaNavItem[]>();
  items.forEach((item) => {
    const group = groups.get(item.eyebrow) ?? [];
    group.push(item);
    groups.set(item.eyebrow, group);
  });
  return [...groups.entries()];
};

/** The full nav, as a slide-in drawer — opened by the navbar's hamburger (tablet) or the bottom nav's "More" (phone). */
export const ArenaMoreDrawer = ({ open, onClose, items }: ArenaMoreDrawerProps) => {
  const drawerId = useId();
  const closeButtonRef = useRef<HTMLButtonElement>(null);
  useScrollLock(open);

  useEffect(() => {
    if (!open) return;
    closeButtonRef.current?.focus({ preventScroll: true });
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  return (
    <AnimatePresence>
      {open && (
        <>
          <motion.div
            aria-hidden="true"
            onClick={onClose}
            className="fixed inset-0 z-60 bg-black/50 backdrop-blur-sm"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.25 }}
          />
          <motion.div
            id={drawerId}
            role="dialog"
            aria-modal="true"
            aria-label="Arena menu"
            className="fixed inset-y-0 left-0 z-60 flex w-72 max-w-[85vw] flex-col bg-sffl-navy shadow-2xl"
            initial={{ x: '-100%' }}
            animate={{ x: 0 }}
            exit={{ x: '-100%' }}
            transition={{ duration: 0.3, ease: 'easeOut' }}
          >
            <div className="flex h-16 shrink-0 items-center justify-between gap-2 border-b-2 border-sffl-red pl-4 pr-2">
              <span className="text-lg font-black italic uppercase tracking-tighter text-white">
                CLUBS<span className="text-sffl-red">ARENA</span>
              </span>
              <button
                ref={closeButtonRef}
                type="button"
                onClick={onClose}
                aria-label="Close menu"
                className="inline-flex h-11 w-11 items-center justify-center text-white"
              >
                <XMarkIcon className="h-6 w-6" aria-hidden="true" />
              </button>
            </div>
            <nav aria-label="Arena" className="flex-1 overflow-y-auto px-2 py-3">
              {groupByEyebrow(items).map(([eyebrow, group]) => (
                <div key={eyebrow} className="mb-4">
                  <p className="px-3 pb-1 text-[11px] font-bold uppercase tracking-widest text-sffl-gold">{eyebrow}</p>
                  {group.map((item) => (
                    <Link
                      key={item.to}
                      to={item.to}
                      onClick={onClose}
                      className="flex min-h-11 items-center gap-3 rounded-lg px-3 py-2 text-sm font-bold text-white/90 hover:bg-white/10"
                    >
                      {item.icon && <item.icon className="h-5 w-5 shrink-0 text-sffl-red" aria-hidden="true" />}
                      {item.title}
                    </Link>
                  ))}
                </div>
              ))}
            </nav>
          </motion.div>
        </>
      )}
    </AnimatePresence>
  );
};
