import { ComposedModal, InlineLoading, InlineNotification, ModalBody, ModalHeader, Search } from '@carbon/react';
import { useEffect, useMemo, useState } from 'react';
import { fetchSearch, MIN_QUERY, type SearchHit, type SearchResult } from '../api/search';
import { onLinkClick, navigate } from '../router';

const DEBOUNCE_MS = 250;

interface Props {
  open: boolean;
  /** The text the field starts with, for a search begun in the header. */
  initialQuery: string;
  onClose: () => void;
}

/** What the server last answered, and for which text. */
interface Answer {
  term: string;
  result?: SearchResult;
  message?: string;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** Search across every table. Opens as a dialog, so the focus stays inside it and Escape closes it. */
export default function SearchOverlay({ open, initialQuery, onClose }: Props) {
  if (!open) return null;
  return <Overlay initialQuery={initialQuery} onClose={onClose} />;
}

function Overlay({ initialQuery, onClose }: Omit<Props, 'open'>) {
  const [query, setQuery] = useState(initialQuery);
  const [term, setTerm] = useState(initialQuery.trim());
  const [answer, setAnswer] = useState<Answer | null>(null);
  const [active, setActive] = useState(-1);
  // Whatever had the focus when the search opened gets it back when it closes.
  const [opener] = useState(() => document.activeElement);
  useEffect(() => () => (opener instanceof HTMLElement ? opener.focus() : undefined), [opener]);

  useEffect(() => {
    const id = setTimeout(() => setTerm(query.trim()), initialQuery && query === initialQuery ? 0 : DEBOUNCE_MS);
    return () => clearTimeout(id);
  }, [query, initialQuery]);

  // What is in the field now. An answer is shown only while it is the answer to this text.
  const typed = query.trim();
  const short = typed.length < MIN_QUERY;
  useEffect(() => {
    if (term.length < MIN_QUERY) return;
    const ctl = new AbortController();
    fetchSearch(term, ctl.signal)
      .then((result) => {
        if (ctl.signal.aborted) return;
        setAnswer({ term, result });
        setActive(-1);
      })
      .catch((err) => {
        if (!ctl.signal.aborted) setAnswer({ term, message: err instanceof Error ? err.message : 'The search failed.' });
      });
    return () => ctl.abort();
  }, [term]);

  // From the first keystroke until the answer for this text arrives, the older results are not shown,
  // so Enter and a click cannot open a hit for text that is no longer in the field.
  const fresh = !short && answer?.term === typed;
  const loading = !short && !fresh;
  const result = fresh ? (answer?.result ?? null) : null;
  const hits: SearchHit[] = useMemo(() => result?.groups.flatMap((g) => g.hits) ?? [], [result]);
  const optionId = (i: number) => `vl-search-option-${i}`;

  useEffect(() => {
    if (active >= 0) document.getElementById(optionId(active))?.scrollIntoView?.({ block: 'nearest' });
  }, [active]);

  const go = (hit: SearchHit) => {
    navigate(hit.href);
    onClose();
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case 'Escape':
        // The search field clears itself on Escape; here Escape closes the dialog instead.
        e.preventDefault();
        onClose();
        break;
      case 'ArrowDown':
        e.preventDefault();
        if (hits.length) setActive((i) => (i + 1 >= hits.length ? 0 : i + 1));
        break;
      case 'ArrowUp':
        e.preventDefault();
        if (hits.length) setActive((i) => (i <= 0 ? hits.length - 1 : i - 1));
        break;
      case 'Enter': {
        const hit = hits[active >= 0 ? active : 0];
        if (hit) {
          e.preventDefault();
          go(hit);
        }
        break;
      }
    }
  };

  let announcement = '';
  if (result) {
    announcement = result.total === 0 ? 'No results' : `${plural(result.total, 'result', 'results')} in ${plural(result.groups.length, 'table', 'tables')}`;
  }

  // Where each group's first hit sits in the flat list the arrow keys walk.
  const starts = result ? result.groups.map((_, i) => result.groups.slice(0, i).reduce((n, g) => n + g.hits.length, 0)) : [];
  return (
    <ComposedModal open onClose={onClose} size="md" aria-label="Search" selectorPrimaryFocus="#vl-search-input" className="vl-search-modal">
      <ModalHeader title="Search" />
      <ModalBody>
        <Search
          id="vl-search-input"
          size="lg"
          labelText="Search"
          placeholder="Name, IP address, MAC address, node, namespace or label"
          closeButtonLabelText="Clear search"
          role="combobox"
          aria-autocomplete="list"
          aria-haspopup="listbox"
          aria-expanded={hits.length > 0}
          aria-controls={hits.length > 0 ? 'vl-search-list' : undefined}
          aria-activedescendant={active >= 0 ? optionId(active) : undefined}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onKeyDown}
        />
        <div role="status" className="cds--visually-hidden">
          {announcement}
        </div>
        {short && <p className="vl-search-hint">Type at least {MIN_QUERY} characters. An IP address matches from its start; a MAC address can be written with colons, dashes or none.</p>}
        {loading && <InlineLoading status="active" description="Searching…" />}
        {fresh && answer?.message && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not search" subtitle={answer.message} />}
        {result && result.total === 0 && <p className="vl-search-hint">No results for “{typed}”.</p>}
        {hits.length > 0 && (
          <div id="vl-search-list" role="listbox" aria-label="Search results" className="vl-search-results">
            {result!.groups.map((g, gi) => (
              <div key={g.table} role="group" aria-labelledby={`vl-search-group-${g.table}`} className="vl-search-group">
                <div role="presentation" className="vl-search-group-title">
                  <span id={`vl-search-group-${g.table}`}>{g.title}</span>
                  <span className="vl-search-count"> ({g.total})</span>
                </div>
                {g.hits.map((h, hi) => {
                  const i = starts[gi] + hi;
                  return (
                    <a
                      key={`${h.column}\0${h.href}`}
                      id={optionId(i)}
                      role="option"
                      tabIndex={-1}
                      aria-selected={i === active}
                      href={h.href}
                      className={`vl-search-option${i === active ? ' vl-search-option--active' : ''}`}
                      onClick={(e) => {
                        onLinkClick(e, h.href);
                        if (e.defaultPrevented) onClose();
                      }}
                    >
                      <span className="vl-search-value">{h.value}</span>
                      <span className="vl-search-meta">
                        {h.label}
                        {h.rows > 1 ? ` · ${h.rows} rows` : ''}
                      </span>
                    </a>
                  );
                })}
              </div>
            ))}
          </div>
        )}
        {result?.truncated && (
          <p className="vl-search-hint">
            Showing the best {hits.length} of {result.total}. Narrow the search to see the rest.
          </p>
        )}
      </ModalBody>
    </ComposedModal>
  );
}
