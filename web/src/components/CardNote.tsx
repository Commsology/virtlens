import { Button } from '@carbon/react';
import { splitNotice } from './NoticeText';

/**
 * A short note on a card. When the text ends in an address, the card shows the sentence and a link button named
 * by the words that introduce the address; the address itself is never printed, so it cannot run out of the card.
 */
export default function CardNote({ text }: { text: string }) {
  const { body, label, href } = splitNotice(text);
  return (
    <>
      {body && <span className="vl-card-note">{body}</span>}
      {href && (
        <Button className="vl-card-link" kind="ghost" size="sm" href={href} target="_blank" rel="noopener noreferrer">
          {label}
        </Button>
      )}
    </>
  );
}
