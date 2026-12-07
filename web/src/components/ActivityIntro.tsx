import { Button } from '@carbon/react';
import { useState } from 'react';
import { tidy } from './PageNotice';

interface Props {
  /** What the introduction says: two short sentences at most. */
  sentences: string[];
  /** The long wording and any raw error, shown when the reader asks. */
  details: string[];
}

// A sentence longer than this is cut to two lines; its whole text is under Show details.
const SHORT_SENTENCE = 120;

/** The introduction of the Activity section: two short sentences in body size; the rest is behind "Show details". */
export default function ActivityIntro({ sentences, details }: Props) {
  const [open, setOpen] = useState(false);
  const shown = sentences.slice(0, 2);
  const more = tidy([...details, ...sentences.slice(2), ...shown.filter((t) => t.length > SHORT_SENTENCE)]);
  return (
    <div role="group" aria-label="About this list" className="vl-activity-intro">
      {shown.map((t) => (
        <p key={t} className="cds--type-body-02 vl-intro-sentence" data-testid="activity-sentence" title={t}>
          {t}
        </p>
      ))}
      {more.length > 0 && (
        <>
          <Button kind="ghost" size="sm" onClick={() => setOpen(!open)} aria-expanded={open}>
            {open ? 'Hide details' : 'Show details'}
          </Button>
          <div className="vl-notice-panel" data-testid="activity-details" hidden={!open}>
            <ul>
              {more.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
          </div>
        </>
      )}
    </div>
  );
}
