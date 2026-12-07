import { useLayoutEffect, useRef, useState } from 'react';
import type { FunctionComponent, ReactNode } from 'react';

const EDGE = {
  overflowX: 'auto',
  border: 'var(--pf-t--global--border--width--divider--default) solid var(--pf-t--global--border--color--default)',
  borderRadius: 'var(--pf-t--global--border--radius--small)',
} as const;

/**
 * The box a wide table sits in. A table wider than the room it has scrolls sideways inside the box, which then shows
 * its edges, so the page itself never scrolls sideways. A table that fits is left alone: a box that scrolls would stop
 * its header from sticking while the page scrolls. `children` draws the table; it is told whether the table fits.
 */
const TableBox: FunctionComponent<{ watch: unknown; children: (fits: boolean) => ReactNode }> = ({ watch, children }) => {
  const box = useRef<HTMLDivElement>(null);
  const [wider, setWider] = useState(false);
  useLayoutEffect(() => {
    const el = box.current;
    const table = el?.querySelector('table');
    if (!el || !table) return undefined;
    const measure = () => setWider(table.scrollWidth > el.clientWidth + 1);
    measure();
    if (typeof ResizeObserver !== 'function') return undefined;
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    observer.observe(table);
    return () => observer.disconnect();
  }, [watch]);
  return (
    <div ref={box} style={wider ? EDGE : undefined}>
      {children(!wider)}
    </div>
  );
};

export default TableBox;
