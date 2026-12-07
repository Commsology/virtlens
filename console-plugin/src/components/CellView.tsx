import type { CSSProperties, FunctionComponent, MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Label, Tooltip, Truncate } from '@patternfly/react-core';
import type { Cell, Column, Row, TableDef } from '../api/types';
import { formatCell, formatLocalTime, NOT_KNOWN, webAddress } from '../format';
import { eqFilter, parseTableState, serializeTableState } from '../tableState';

/** Where a link cell leads: the table the API names, filtered to the cell's value. Null when it leads nowhere. */
function linkPath(column: Column, value: string, cells: Row['cells']): string | null {
  let target = column.linkTable && column.linkColumn ? { table: column.linkTable, namespaced: false } : null;
  if (column.linkKindColumn) {
    const kind = cells[column.linkKindColumn];
    target = typeof kind === 'string' ? (column.linkKinds?.[kind] ?? null) : null;
  }
  if (!target) return null;
  const filters = [eqFilter(column.linkColumn ?? 'name', value)];
  const namespace = cells.namespace;
  if (column.linkKindColumn && target.namespaced && typeof namespace === 'string' && namespace) filters.unshift(eqFilter('namespace', namespace));
  return `/virtlens/${encodeURIComponent(target.table)}?${serializeTableState({ ...parseTableState(''), filters })}`;
}

export const NotKnown: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  return (
    <span>
      <span aria-hidden="true">{NOT_KNOWN}</span>
      <span className="pf-v6-screen-reader">{t('Not known')}</span>
    </span>
  );
};

export interface CellViewProps {
  column: Column;
  table: Pick<TableDef, 'columns'>;
  row: Row;
  onOpen: (path: string) => void;
  /** Show a time in the browser's zone with the zone named, not in UTC. */
  localTime?: boolean;
  /**
   * Cut a text that does not fit with an ellipsis, the whole of it in a tooltip, and never wrap it: a name to no fewer
   * than 24 characters, any other text to no fewer than 12.
   */
  truncate?: 'name' | 'text';
}

// Numbers, sizes, times and labels are short and read best on one line. Names and other text are cut with an
// ellipsis (the whole value in a tooltip) when the table runs out of room, a name (the first column, or a link to
// another table) never to fewer than 24 characters.
export const ONE_LINE = new Set(['int', 'bytes', 'cores', 'ratio', 'duration', 'time', 'badge']);

/** How the cell of a column at this place in a table is cut when the table runs out of room: not at all for a short value. */
export const cutAs = (column: Column, index: number): CellViewProps['truncate'] =>
  ONE_LINE.has(column.type) ? undefined : index === 0 || column.type === 'link' ? 'name' : 'text';

// The fewest characters a cut text keeps: a short value is never cut, so its column is no wider than it needs.
const keeps = (s: string, chars: number) => ({ '--pf-v6-c-truncate--MinWidth': `${Math.min(chars, [...s].length)}ch` }) as CSSProperties;

export const CellView: FunctionComponent<CellViewProps> = ({ column, table, row, onOpen, localTime, truncate }) => {
  const value: Cell | undefined = row.cells[column.key];
  if (value === null || value === undefined) return <NotKnown />;
  const text = localTime && column.type === 'time' && typeof value === 'string' ? formatLocalTime(value) : formatCell(value, column.type);
  const shown = (s: string) => (truncate ? <Truncate content={s} style={keeps(s, truncate === 'name' ? 24 : 12)} /> : s);

  if (column.type === 'url') {
    const href = webAddress(value);
    return href ? (
      <a href={href} target="_blank" rel="noopener noreferrer">
        {shown(href)}
      </a>
    ) : (
      <NotKnown />
    );
  }
  if (column.type === 'link') {
    const path = linkPath(column, String(value), row.cells);
    if (path) {
      const follow = (e: MouseEvent<HTMLAnchorElement>) => {
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        onOpen(path);
      };
      return (
        <a href={path} onClick={follow}>
          {shown(text)}
        </a>
      );
    }
    return <>{shown(text)}</>;
  }
  if (column.type === 'badge') return <Label isCompact>{text}</Label>;

  const via = column.lowerBoundColumn;
  if (via && row.cells[via] !== null && row.cells[via] !== undefined) {
    const reason = table.columns.find((c) => c.key === via)?.help ?? 'This count may be higher.';
    // The reason is in text a screen reader reads and in a tooltip a keyboard reaches, not in a title.
    return (
      <span>
        <Tooltip content={reason} aria="none">
          <span tabIndex={0}>{text}+</span>
        </Tooltip>
        <span className="pf-v6-screen-reader"> {reason}</span>
      </span>
    );
  }
  return <>{shown(text)}</>;
};
