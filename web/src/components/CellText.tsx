import { Toggletip, ToggletipButton, ToggletipContent } from '@carbon/react';
import { Information } from '@carbon/icons-react';
import '../tables.scss';

/** A value longer than this is cut to two lines, with the full text in a toggle tip. */
export const LONG_FROM = 48;

/** True when a table cell's text is long enough to be cut. */
export const isLong = (value: unknown): value is string => typeof value === 'string' && value.length > LONG_FROM;

/** What a name or an id is truncated to: never broken over lines, with the whole value as hover text. */
export function NameText({ value }: { value: string }) {
  return (
    <span className="vl-cell-name" title={value}>
      {value}
    </span>
  );
}

/** A plain text value: whole on one line when short, two lines and a toggle tip with the full text when long. */
export default function CellText({ value }: { value: string }) {
  if (!isLong(value)) return <span className="vl-cell-text">{value}</span>;
  return (
    <div className="vl-cell-long">
      <span className="vl-cell-clamp">{value}</span>
      <Toggletip align="bottom-end">
        <ToggletipButton label="Show the full text">
          <Information />
        </ToggletipButton>
        <ToggletipContent>
          <p>{value}</p>
        </ToggletipContent>
      </Toggletip>
    </div>
  );
}
