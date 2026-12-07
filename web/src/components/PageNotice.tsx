import { ActionableNotification } from '@carbon/react';
import { useState } from 'react';

/**
 * The sentences of a notice with empty text and repeats removed, and with any
 * sentence dropped that another one already holds whole, so the same wording
 * is never shown twice.
 */
export function tidy(texts: string[]): string[] {
  const trimmed = [...new Set(texts.map((t) => t.trim()).filter((t) => t !== ''))];
  return trimmed.filter((t) => !trimmed.some((other) => other !== t && other.includes(t)));
}

interface Props {
  kind?: 'warning' | 'info';
  /** What is incomplete, in one short sentence. */
  title: string;
  /** An optional second short sentence. */
  summary?: string;
  /** The reasons and the long wording, shown when the reader asks. */
  details: string[];
  testId?: string;
}

/** The one notice a page shows about what is incomplete; the detail is behind "Show details". */
export default function PageNotice({ kind = 'warning', title, summary, details, testId }: Props) {
  const [open, setOpen] = useState(false);
  const items = tidy(details);
  return (
    <div className="vl-notice" data-testid={testId}>
      <ActionableNotification
        inline
        kind={kind}
        lowContrast
        hideCloseButton
        role="status"
        title={title}
        subtitle={summary ?? ''}
        actionButtonLabel={items.length > 0 ? (open ? 'Hide details' : 'Show details') : ''}
        onActionButtonClick={() => setOpen(!open)}
      />
      {items.length > 0 && (
        <div className="vl-notice-panel" hidden={!open}>
          <ul>
            {items.map((t) => (
              <li key={t}>{t}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
