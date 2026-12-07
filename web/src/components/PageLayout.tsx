import { Link } from '@carbon/react';
import type { ReactNode } from 'react';

/** One section of an object page: a heading, anything that belongs beside the heading, and the blocks. */
export function PageGroup({ id, title, actions, children }: { id: string; title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <div id={id} className="vl-group">
      <div className="vl-group-head">
        <h2>{title}</h2>
        {actions}
      </div>
      {children}
    </div>
  );
}

/** A row of links that scroll the page to its sections. */
export function JumpList({ items }: { items: { id: string; label: string }[] }) {
  return (
    <nav aria-label="On this page" className="vl-jump">
      <ul>
        {items.map((i) => (
          <li key={i.id}>
            <Link
              href={`#${i.id}`}
              onClick={(e: React.MouseEvent<HTMLElement>) => {
                e.preventDefault();
                document.getElementById(i.id)?.scrollIntoView({ block: 'start' });
              }}
            >
              {i.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** The few facts a person looks for first, above the sections. Each value is already text or a link. */
export function KeyFacts({ facts }: { facts: [string, ReactNode][] }) {
  return (
    <div role="group" aria-label="Key facts" className="vl-keyfacts">
      <dl>
        {facts.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
