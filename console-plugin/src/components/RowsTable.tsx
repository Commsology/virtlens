import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Stack } from '@patternfly/react-core';
import { Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import type { Column, Row } from '../api/types';
import { CellView, cutAs, ONE_LINE } from './CellView';
import TableBox from './TableBox';

export interface RowsTableProps {
  /** The table's title and columns, as the API gives them. */
  title: string;
  columns: Column[];
  rows: Row[];
  /** Keys of columns to show although the API does not make them default. */
  alsoShow?: string[];
  /** The API's sentence about what the table leaves out, and the state it comes with. */
  state?: 'ok' | 'not_installed' | 'refused' | 'partial';
  stateMessage?: string;
  /** Names the alert, so the table can be described by it. */
  noteId: string;
  /** The level of the alert's heading, one below the section's. */
  alertLevel?: 'h3' | 'h4';
  onOpen: (path: string) => void;
  /** Times in the browser's zone, with the zone named. */
  localTime?: boolean;
}

/**
 * Rows of one of the API's tables, as the API gives them: the default columns in the API's order,
 * each cell as text, a cell that is not known as a dash that says so. A name is cut as the inventory tables cut theirs,
 * never wrapped; a sentence wraps, as it is read whole. A table wider than its room scrolls inside its own box. It holds no knowledge of which table it shows.
 */
const RowsTable: FunctionComponent<RowsTableProps> = ({ title, columns, rows, alsoShow = [], state, stateMessage, noteId, alertLevel = 'h3', onOpen, localTime }) => {
  const { t } = useTranslation('plugin__virtlens');
  const shown = columns.filter((c) => c.default || alsoShow.includes(c.key));
  const note = stateMessage ? noteId : undefined;
  return (
    <Stack hasGutter>
      {stateMessage && (
        <Alert id={noteId} variant={state === 'partial' ? 'warning' : 'info'} component={alertLevel} isInline title={state === 'partial' ? t('Not every cell could be filled') : t('Some of this table is not shown')}>
          {stateMessage}
        </Alert>
      )}
      <TableBox watch={`${rows.length}:${shown.map((c) => c.key).join(',')}`}>
        {() => (
          <Table aria-label={title} aria-describedby={note} variant="compact">
            <Thead>
              <Tr>
                {shown.map((c) => (
                  <Th key={c.key} tooltip={c.help} modifier="nowrap">
                    {c.label}
                  </Th>
                ))}
              </Tr>
            </Thead>
            <Tbody>
              {rows.map((row) => (
                <Tr key={row.id}>
                  {shown.map((c, index) => (
                    <Td key={c.key} dataLabel={c.label} modifier={ONE_LINE.has(c.type) ? 'nowrap' : undefined}>
                      <CellView column={c} table={{ columns }} row={row} onOpen={onOpen} localTime={localTime} truncate={cutAs(c, index) === 'name' ? 'name' : undefined} />
                    </Td>
                  ))}
                </Tr>
              ))}
            </Tbody>
          </Table>
        )}
      </TableBox>
    </Stack>
  );
};

export default RowsTable;
