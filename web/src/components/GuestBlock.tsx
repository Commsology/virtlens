import { InlineNotification, SkeletonText, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import { useEffect, useState } from 'react';
import { api, type VMGuest } from '../api/client';
import { formatBytes, formatTime, NOT_KNOWN } from '../format';

const dash = (v: string | number | null | undefined) => (v === null || v === undefined || v === '' ? NOT_KNOWN : String(v));
const percent = (p: number | null) => (p === null ? NOT_KNOWN : `${Number.parseFloat(p.toFixed(1))} %`);

function message(error: unknown, status?: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  if (error instanceof Error) return error.message;
  return status ? `The server answered HTTP ${status}.` : 'The server could not be reached.';
}

/** A part the agent was asked for and did not answer: the reason, in words, never an empty table. */
function Refusal({ title, reason }: { title: string; reason?: string }) {
  return <InlineNotification className="vl-guest-refusal" kind="warning" lowContrast hideCloseButton role="status" title={title} subtitle={reason ?? ''} />;
}

interface Props {
  ns: string;
  name: string;
  /** Changes when the data should be read again. */
  version?: number;
}

/** What the VM's guest agent reports: operating system, logged-in users and file systems. */
export default function GuestBlock({ ns, name, version = 0 }: Props) {
  const [guest, setGuest] = useState<VMGuest | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/vms/{ns}/{name}/guest', { params: { path: { ns, name } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setGuest(res.data);
          setError(null);
        } else setError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [ns, name, version]);

  const info = guest?.info;
  const asked = guest?.state === 'ok';
  const fs = guest?.fileSystems;
  const sizeNote = fs?.items.find((f) => f.sizeNote)?.sizeNote;
  return (
    <section aria-label="Guest details" className="vl-block">
      <h3>Guest details</h3>
      {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the guest" subtitle={error} />}
      {!error && !guest && <SkeletonText paragraph lineCount={3} />}
      {guest && !asked && <p>{guest.reason}</p>}
      {guest && asked && info && fs && (
        <>
          {info.state === 'ok' ? (
            <dl className="vl-facts">
              {(
                [
                  ['Operating system', info.os.prettyName ?? info.os.name],
                  ['Kernel', info.os.kernelRelease],
                  ['Architecture', info.os.machine],
                  ['Agent version', info.agentVersion],
                  ['Hostname', info.hostname],
                  ['Time zone', info.timezone],
                ] as [string, string | undefined][]
              ).map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd>{dash(v)}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <Refusal title="Guest OS not shown." reason={info.reason} />
          )}

          <h4>Logged-in users</h4>
          {guest.users.state !== 'ok' ? (
            <Refusal title="Users not shown." reason={guest.users.reason} />
          ) : guest.users.items.length === 0 ? (
            <p>No user is logged in.</p>
          ) : (
            <Table size="sm" aria-label="Logged-in users">
              <TableHead>
                <TableRow>
                  {['User', 'Domain', 'Logged in since'].map((h) => (
                    <TableHeader key={h}>{h}</TableHeader>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {guest.users.items.map((u, i) => (
                  <TableRow key={`${u.name}-${i}`}>
                    <TableCell>{u.name}</TableCell>
                    <TableCell>{dash(u.domain)}</TableCell>
                    <TableCell>{u.loginTime ? formatTime(u.loginTime) : NOT_KNOWN}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}

          <h4>File systems</h4>
          {fs.state !== 'ok' && <Refusal title={fs.source === 'metrics' ? 'The guest agent was not read.' : 'File systems not shown.'} reason={fs.reason} />}
          {fs.items.length === 0 ? (
            fs.state === 'ok' && <p>{fs.reason ?? 'The guest agent listed no file systems.'}</p>
          ) : (
            <>
              <p className="vl-card-note vl-guest-source">{fs.source === 'metrics' ? 'From the metrics virt-handler publishes, as old as the last scrape.' : 'From the guest agent.'}</p>
              <Table size="sm" aria-label="Guest file systems">
                <TableHead>
                  <TableRow>
                    {['Mount point', 'Type', 'Disk', 'Capacity', 'Used', 'Free', 'Free %'].map((h) => (
                      <TableHeader key={h}>{h}</TableHeader>
                    ))}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {fs.items.map((f, i) => (
                    <TableRow key={`${f.mountPoint}-${i}`}>
                      <TableCell>{dash(f.mountPoint)}</TableCell>
                      <TableCell>{dash(f.fsType)}</TableCell>
                      <TableCell>{dash(f.diskName)}</TableCell>
                      <TableCell>{f.capacityBytes === null ? NOT_KNOWN : formatBytes(f.capacityBytes)}</TableCell>
                      <TableCell>{f.usedBytes === null ? NOT_KNOWN : formatBytes(f.usedBytes)}</TableCell>
                      <TableCell>{f.freeBytes === null ? NOT_KNOWN : formatBytes(f.freeBytes)}</TableCell>
                      <TableCell>{percent(f.freePercent)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {sizeNote && (
                <p className="vl-card-note">
                  Capacity and Used are not known for {[...new Set(fs.items.filter((f) => f.sizeNote).map((f) => dash(f.mountPoint)))].join(', ')}. {sizeNote}
                </p>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
