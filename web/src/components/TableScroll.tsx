import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import '../tables.scss';

/**
 * The scroll area of a table: it scrolls sideways when the table is wider than the page, a keyboard can reach it,
 * and an edge shows on each side that has more to scroll to.
 */
export default function TableScroll({ title, children }: { title: string; children: ReactNode }) {
  const area = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ before: false, after: false });
  const measure = useCallback(() => {
    const el = area.current;
    if (!el) return;
    const before = el.scrollLeft > 1;
    const after = el.scrollLeft + el.clientWidth < el.scrollWidth - 1;
    setMore((m) => (m.before === before && m.after === after ? m : { before, after }));
  }, []);
  useEffect(() => {
    measure();
    const el = area.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    if (el.firstElementChild) watch.observe(el.firstElementChild);
    return () => watch.disconnect();
  }, [measure, children]);
  return (
    <div className="vl-table-frame" data-more-before={more.before} data-more-after={more.after}>
      <div
        ref={area}
        className="vl-table-scroll"
        role="region"
        aria-label={`${title}, scrolls sideways when it is wider than the page`}
        tabIndex={0}
        onScroll={measure}
      >
        {children}
      </div>
    </div>
  );
}
