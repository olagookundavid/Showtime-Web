import type { ReactNode } from 'react';
import { motion } from 'motion/react';

interface RevealProps {
  children: ReactNode;
  className?: string;
  /** Stagger this block's own entrance behind others on the same page. */
  delay?: number;
}

/**
 * Fades and slides a block up the first time it scrolls into view. Runs once;
 * `ArenaRouteScope`'s `<MotionConfig reducedMotion="user">` turns this into a
 * plain, instant appearance for `prefers-reduced-motion: reduce`.
 */
export const Reveal = ({ children, className, delay = 0 }: RevealProps) => (
  <motion.div
    className={className}
    initial={{ opacity: 0, y: 16 }}
    whileInView={{ opacity: 1, y: 0 }}
    viewport={{ once: true, amount: 0.2 }}
    transition={{ duration: 0.5, delay, ease: 'easeOut' }}
  >
    {children}
  </motion.div>
);
