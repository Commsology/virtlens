import {
  DataTable,
  Pagination,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableExpandHeader,
  TableExpandRow,
  TableExpandedRow,
  TableHead,
  TableHeader,
  TableRow,
} from '@carbon/react';
import CellText, { isLong } from './CellText';
import TableScroll from './TableScroll';
import { useId, type ComponentProps, type ReactNode } from 'react';

export interface ReportRow {
  id: string;
  /** Text or elements for each header key. */
  cells: Record<string, ReactNode>;
  /** What opens under the row. A table with no row that has detail has no expand column. */
  detail?: ReactNode;
  /** The row's name, for the expand button's label. */
  name: string;
}

const PAGE_SIZES = [10, 25, 50, 100, 200];

interface Props {
  title: string;
  headers: { key: string; header: string }[];
  /** The rows of this page only; the server sends a page at a time. */
  rows: ReportRow[];
  /** How many rows the whole list has. */
  total: number;
  page: number;
  pageSize: number;
  onPage: (page: number, pageSize: number) => void;
}

/** A table of read-only rows, one page at a time, with an optional detail under each row. */
export default function ReportTable({ title, headers, rows, total, page, pageSize, onPage }: Props) {
  // Each table's expand cells name their own header; the default id would repeat on the page.
  const expandHeader = `expand-${useId()}`;
  const expandable = rows.some((r) => r.detail);
  const shown = rows;
  const hasLong = shown.some((r) => Object.values(r.cells).some(isLong));
  const byId = new Map(shown.map((r) => [r.id, r]));
  return (
    <div>
      <DataTable
        size="md"
        rows={shown.map((r) => ({ id: r.id, ...Object.fromEntries(Object.keys(r.cells).map((k) => [k, typeof r.cells[k] === 'string' ? r.cells[k] : ''])) }))}
        headers={headers}
      >
        {({ rows: drows, headers: dheaders, getTableProps, getHeaderProps, getRowProps }) => (
          <TableContainer>
            <TableScroll title={title}>
            <Table {...getTableProps()} aria-label={title} className={hasLong ? 'vl-rows-two-lines' : undefined}>
              <TableHead>
                <TableRow>
                  {expandable && <TableExpandHeader id={expandHeader} aria-label="Expand" />}
                  {dheaders.map((h) => {
                    const { key, ...props } = getHeaderProps({ header: h });
                    return (
                      <TableHeader key={key} {...props}>
                        {h.header}
                      </TableHeader>
                    );
                  })}
                </TableRow>
              </TableHead>
              <TableBody>
                {drows.map((row) => {
                  const src = byId.get(row.id)!;
                  const cells = dheaders.map((h) => <TableCell key={h.key}>{isLong(src.cells[h.key]) ? <CellText value={src.cells[h.key] as string} /> : src.cells[h.key]}</TableCell>);
                  if (!src.detail) {
                    return (
                      <TableRow key={row.id}>
                        {expandable && <TableCell />}
                        {cells}
                      </TableRow>
                    );
                  }
                  const { key, ...props } = getRowProps({ row });
                  return (
                    <ExpandPair key={key} props={props} expandHeader={expandHeader} label={`Expand ${src.name}`} cells={cells} columns={dheaders.length + 1} open={!!row.isExpanded}>
                      {src.detail}
                    </ExpandPair>
                  );
                })}
              </TableBody>
            </Table>
            </TableScroll>
          </TableContainer>
        )}
      </DataTable>
      {total > PAGE_SIZES[0] && (
        <Pagination
          page={page}
          pageSize={pageSize}
          pageSizes={PAGE_SIZES}
          totalItems={total}
          onChange={({ page: p, pageSize: s }: { page: number; pageSize: number }) => onPage(p, s)}
        />
      )}
    </div>
  );
}

function ExpandPair({
  props,
  expandHeader,
  label,
  cells,
  columns,
  open,
  children,
}: {
  props: Omit<ComponentProps<typeof TableExpandRow>, 'children' | 'aria-label'>;
  expandHeader: string;
  label: string;
  cells: ReactNode;
  columns: number;
  open: boolean;
  children: ReactNode;
}) {
  return (
    <>
      <TableExpandRow {...props} expandHeader={expandHeader} aria-label={label}>
        {cells}
      </TableExpandRow>
      {open && <TableExpandedRow colSpan={columns}>{children}</TableExpandedRow>}
    </>
  );
}
