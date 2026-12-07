import { Link } from '@carbon/react';
import { Launch } from '@carbon/icons-react';
import { MANUAL_CONTENTS, type HelpEntry, type HelpState } from '../api/help';

/** The manual page the map gives a page, or the contents when it gives none (or the map could not be read). */
export function helpEntry(state: HelpState, page: string): HelpEntry {
  return state.status === 'ready' ? (state.help.pages[page] ?? state.help.contents) : MANUAL_CONTENTS;
}

/**
 * The Help link of a page: opens that page's manual page in a new tab. The accessible name says what it opens
 * and that it opens a new tab. A page the manual does not explain yet opens the manual's contents, and the name
 * says so, so a link never goes nowhere. Shows nothing until the map has been read.
 */
export default function HelpLink({ state, page }: { state: HelpState; page: string }) {
  if (state.status === 'loading') return null;
  const entry = helpEntry(state, page);
  const contents = entry.path === MANUAL_CONTENTS.path;
  return (
    <Link
      className="vl-help-link"
      href={entry.path}
      target="_blank"
      rel="noopener noreferrer"
      renderIcon={Launch}
      aria-label={contents ? 'Help: the manual contents (opens in a new tab)' : `Help: ${entry.title}, in the manual (opens in a new tab)`}
    >
      Help
    </Link>
  );
}
