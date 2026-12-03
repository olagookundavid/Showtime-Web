import type { ReactNode } from 'react';
import { motion, type Variants } from 'motion/react';

const container: Variants = {
  hidden: {},
  show: { transition: { staggerChildren: 0.07 } },
};

const item: Variants = {
  hidden: { opacity: 0, y: 14 },
  show: { opacity: 1, y: 0, transition: { duration: 0.4, ease: 'easeOut' } },
};

interface StaggerProps {
  children: ReactNode;
  className?: string;
}

/** Wraps a grid/list of `StaggerItem`s so they step in one after another the first time they're visible. */
export const Stagger = ({ children, className }: StaggerProps) => (
  <motion.div
    className={className}
    initial="hidden"
    whileInView="show"
    viewport={{ once: true, amount: 0.15 }}
    variants={container}
  >
    {children}
  </motion.div>
);

/** One entry in a `Stagger` list/grid. */
export const StaggerItem = ({ children, className }: StaggerProps) => (
  <motion.div className={className} variants={item}>
    {children}
  </motion.div>
);
