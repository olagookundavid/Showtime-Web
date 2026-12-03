import { useEffect, useRef, useState } from 'react';
import { animate, useInView, useReducedMotion } from 'motion/react';

/**
 * Counts a number up from 0 to `value` over ~800ms the first time its ref is
 * scrolled into view. Returns the ref to attach and the number to render.
 * Non-finite or non-numeric `value`s (a dash placeholder, a string stat)
 * render as-is with no animation.
 */
export const useCountUp = <T extends HTMLElement = HTMLParagraphElement>(value: number) => {
  const ref = useRef<T>(null);
  const inView = useInView(ref, { once: true, amount: 0.4 });
  const reduceMotion = useReducedMotion();
  const [animated, setAnimated] = useState(0);

  useEffect(() => {
    if (!inView || !Number.isFinite(value) || reduceMotion) return;
    const controls = animate(0, value, {
      duration: 0.8,
      ease: 'easeOut',
      onUpdate: (v) => setAnimated(Math.round(v)),
    });
    return () => controls.stop();
  }, [inView, value, reduceMotion]);

  if (!Number.isFinite(value)) return { ref, display: value };
  return { ref, display: reduceMotion ? value : inView ? animated : 0 };
};
