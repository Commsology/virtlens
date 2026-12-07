import { InlineNotification, Link, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import type { HealthFinding, VMFindings } from '../api/client';
import { NOT_KNOWN, webAddress } from '../format';
import { onLinkClick } from '../router';
import PageNotice from './PageNotice';
import { linkOpens, rowHref, SeverityLabel } from './FindingParts';

/** The finding's own object first, then lines about sets of VMs; the API's order (worst first) is kept within each. */
const ownFirst = (findings: HealthFinding[]) => [...findings.filter((f) => f.object), ...findings.filter((f) => !f.object)];

const VM_SET_NOTE = (n: number) => ` Lists ${n} VMs; this VM is one of them.`;

/** The findings as a table. note says, for a line about a set of objects, how many it lists. */
export function FindingRows({ findings, label, note = VM_SET_NOTE }: { findings: HealthFinding[]; label: string; note?: (n: number) => string }) {
  return (
    <Table size="sm" aria-label={label}>
      <TableHead>
        <TableRow>
          {['Severity', 'Check', 'What', 'Fix', 'Read more'].map((h) => (
            <TableHeader key={h}>{h}</TableHeader>
          ))}
        </TableRow>
      </TableHead>
      <TableBody>
        {ownFirst(findings).map((f) => (
          <TableRow key={f.id}>
            <TableCell>
              <SeverityLabel value={f.severity} />
            </TableCell>
            <TableCell>{f.check}</TableCell>
            <TableCell>
              {f.message}
              {!f.object && f.related.length > 0 && <span className="vl-card-note">{note(f.related.length)}</span>}
            </TableCell>
            <TableCell>{f.fix}</TableCell>
            <TableCell>
              {webAddress(f.docUrl) ? (
                <Link href={f.docUrl} target="_blank" rel="noopener noreferrer">
                  Documentation
                </Link>
              ) : (
                NOT_KNOWN
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

/**
 * The findings that concern one VM, and those of the node it runs on. A VM with none of either has no
 * section at all: this never says "healthy", because a check that could not run says nothing. What
 * could not be checked is listed whenever there is something to show, and a failed read says so.
 */
export default function VMFindingsBlock({ findings, error }: { findings: VMFindings | null; error: string | null }) {
  if (error) {
    return (
      <section aria-label="Findings" className="vl-block">
        <InlineNotification kind="error" lowContrast hideCloseButton title="Findings could not be loaded" subtitle={error} />
      </section>
    );
  }
  if (!findings || (findings.findings.length === 0 && findings.nodeFindings.length === 0)) return null;
  const nodeLink = findings.nodeFindings.find((f) => f.link)?.link;
  return (
    <section aria-label="Findings" className="vl-block">
      {findings.notices.length > 0 && (
        <PageNotice title="This list may be incomplete" summary={`${findings.notices.length} ${findings.notices.length === 1 ? 'thing was' : 'things were'} not checked in full.`} details={findings.notices} />
      )}
      {findings.findings.length > 0 && <FindingRows findings={findings.findings} label="Findings about this VM" />}
      {findings.node && findings.nodeFindings.length > 0 && (
        <>
          <h4>
            Findings about its node{' '}
            {nodeLink ? (
              <Link href={rowHref(nodeLink)} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, rowHref(nodeLink))} title={linkOpens(nodeLink, 'it')}>
                {findings.node}
              </Link>
            ) : (
              findings.node
            )}
          </h4>
          <FindingRows findings={findings.nodeFindings} label={`Findings about node ${findings.node}`} />
        </>
      )}
    </section>
  );
}
