import {
  ComposedModal,
  InlineNotification,
  Link,
  ModalBody,
  ModalHeader,
  SkeletonText,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@carbon/react';
import { Launch } from '@carbon/icons-react';
import { useEffect, useState } from 'react';
import { api, type Table as TableDef, type VMDetail } from '../api/client';
import { formatBytes, formatCell, NOT_KNOWN, webAddress } from '../format';
import { onLinkClick } from '../router';

const dash = (v: string | number | null | undefined) => (v === null || v === undefined || v === '' ? NOT_KNOWN : String(v));

function message(error: unknown, status?: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  if (error instanceof Error) return error.message;
  return status ? `The server answered HTTP ${status}.` : 'The server could not be reached.';
}

/** A side drawer with one VM's specs, disks and network interfaces. version changes when the data should be read again. */
export default function VMDrawer({ vmId, def, version = 0, onClose }: { vmId: string; def: TableDef; version?: number; onClose: () => void }) {
  const [ns, name] = vmId.split('/');
  const [detail, setDetail] = useState<VMDetail | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/vms/{ns}/{name}', { params: { path: { ns, name } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setDetail(res.data);
          setError(null);
        } else {
          setError(message(res.error, res.response.status));
        }
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [ns, name, version]);

  const consoleUrl = webAddress(detail?.cells.console);
  return (
    <ComposedModal open size="sm" className="vl-drawer" aria-label={`VM ${name}`} onClose={onClose} preventCloseOnClickOutside={false}>
      <ModalHeader title={name} label={ns} closeModal={onClose} />
      {/* Focus starts in the body, not on the close button: that button's tooltip would take the first Escape. */}
      <ModalBody hasScrollingContent aria-label={`Details of ${name}`} data-modal-primary-focus>
        {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not load the VM" subtitle={error} />}
        {!detail && !error && <SkeletonText paragraph lineCount={6} />}
        {detail && (
          <>
            <section aria-label="Full page">
              <Link href={`/vms/${ns}/${name}`} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, `/vms/${ns}/${name}`)}>
                Open the full page of {name}
              </Link>
            </section>
            <section aria-label="Console">
              {consoleUrl ? (
                <Link href={consoleUrl} target="_blank" rel="noopener noreferrer" renderIcon={Launch}>
                  Open {name} in the OpenShift console
                </Link>
              ) : (
                <p>No console link: the console address could not be read.</p>
              )}
            </section>
            {detail.notes.length > 0 && (
              <section aria-label="Notes">
                <h3>Notes</h3>
                <ul>
                  {detail.notes.map((n) => (
                    <li key={n.title}>
                      <strong>{n.title}</strong> <span>{n.text}</span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <section aria-label="Specs">
              <h3>Specs</h3>
              <dl className="vl-specs">
                {def.columns
                  .filter((c) => c.key !== 'console' && c.key !== 'name')
                  .map((c) => (
                    <div key={c.key}>
                      <dt>{c.label}</dt>
                      <dd>{formatCell(detail.cells[c.key] as string | number | null | undefined, c.type)}</dd>
                    </div>
                  ))}
              </dl>
            </section>
            <section aria-label="Disks">
              <h3>Disks</h3>
              <Table size="sm" aria-label="Disks">
                <TableHead>
                  <TableRow>
                    {['Disk', 'Bus', 'Type', 'Source', 'Size'].map((h) => (
                      <TableHeader key={h}>{h}</TableHeader>
                    ))}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {detail.disks.map((d) => (
                    <TableRow key={d.name}>
                      <TableCell>{d.name}</TableCell>
                      <TableCell>{dash(d.bus)}</TableCell>
                      <TableCell>{dash(d.type)}</TableCell>
                      <TableCell>{dash(d.source)}</TableCell>
                      <TableCell>{d.capacityBytes === null ? NOT_KNOWN : formatBytes(d.capacityBytes)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </section>
            <section aria-label="Network interfaces">
              <h3>Network interfaces</h3>
              <Table size="sm" aria-label="Network interfaces">
                <TableHead>
                  <TableRow>
                    {['Name', 'Model', 'Binding', 'Network', 'MAC', 'IPs'].map((h) => (
                      <TableHeader key={h}>{h}</TableHeader>
                    ))}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {detail.nics.map((n) => (
                    <TableRow key={n.name}>
                      <TableCell>{n.name}</TableCell>
                      <TableCell>{dash(n.model)}</TableCell>
                      <TableCell>{dash(n.binding)}</TableCell>
                      <TableCell>{dash(n.network)}</TableCell>
                      <TableCell>{dash(n.mac)}</TableCell>
                      <TableCell>{n.ips.length ? n.ips.join(', ') : NOT_KNOWN}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </section>
          </>
        )}
      </ModalBody>
    </ComposedModal>
  );
}
