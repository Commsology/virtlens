import { Button, FileUploader, InlineLoading, InlineNotification, Tile } from '@carbon/react';
import { useEffect, useRef, useState } from 'react';
import { compareWorkbooks, fetchDiffToken, type WorkbookDiff } from '../api/workbookDiff';
import ReportTable, { type ReportRow } from '../components/ReportTable';

type Side = WorkbookDiff['old'];
type Vm = WorkbookDiff['added'][number];

const ref = (v: { namespace: string; name: string }) => (v.namespace ? `${v.namespace}/${v.name}` : v.name);
const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const shownValue = (v: string) => (v === '' ? 'Not known' : v);

function Summary({ diff }: { diff: WorkbookDiff }) {
  const tiles: [string, number][] = [
    ['Added', diff.summary.added],
    ['Removed', diff.summary.removed],
    ['Changed', diff.summary.changed],
    ['Unchanged', diff.summary.unchanged],
  ];
  const line = (label: string, s: Side) => `${label}: ${s.fileName || 'file'}, ${s.cluster ? `cluster ${s.cluster}` : 'cluster not named'}, ${plural(s.vms, 'VM', 'VMs')}.`;
  return (
    <section aria-label="Summary" className="vl-check-summary">
      {tiles.map(([label, n]) => (
        <Tile key={label}>
          <p className="cds--type-body-compact-01">{label}</p>
          <p className="cds--type-productive-heading-04">{n}</p>
        </Tile>
      ))}
      <p className="cds--type-body-compact-01 vl-check-note">{`${line('Older', diff.old)} ${line('Newer', diff.new)}`}</p>
    </section>
  );
}

function Problems({ label, side }: { label: string; side: Side }) {
  if (side.issueCount === 0) return null;
  return (
    <>
      <InlineNotification
        kind="warning"
        lowContrast
        hideCloseButton
        title={`The ${label} workbook may be incomplete`}
        subtitle={`Its own Issues sheet lists ${plural(side.issueCount, 'problem', 'problems')} reading the cluster, so it may not include every VM.`}
      />
      <ul className="vl-check-findings">
        {side.issues.map((i, n) => (
          <li key={n}>{`${i.where}: ${i.problem}. ${i.detail}`}</li>
        ))}
      </ul>
    </>
  );
}

function VmList({ title, heading, vms, total, cut }: { title: string; heading: string; vms: Vm[]; total: number; cut: boolean }) {
  const [state, setState] = useState({ page: 1, size: 10 });
  if (total === 0) return null;
  const rows: ReportRow[] = vms.slice((state.page - 1) * state.size, state.page * state.size).map((v) => ({
    id: v.uid,
    name: ref(v),
    cells: { vm: ref(v), uid: v.uid },
  }));
  return (
    <>
      <h2>{heading}</h2>
      {cut && <p className="cds--type-body-compact-01">{`Showing the first ${vms.length} of ${total}. The command virtlens diff lists them all.`}</p>}
      <ReportTable
        title={title}
        headers={[
          { key: 'vm', header: 'VM' },
          { key: 'uid', header: 'UID' },
        ]}
        rows={rows}
        total={vms.length}
        page={state.page}
        pageSize={state.size}
        onPage={(page, size) => setState({ page: size === state.size ? page : 1, size })}
      />
    </>
  );
}

function ChangedList({ diff }: { diff: WorkbookDiff }) {
  const [state, setState] = useState({ page: 1, size: 10 });
  const s = diff.summary;
  if (s.changed === 0) return null;
  const rows: ReportRow[] = diff.changed.slice((state.page - 1) * state.size, state.page * state.size).map((c) => ({
    id: c.uid,
    name: ref(c),
    cells: { vm: ref(c), uid: c.uid, changes: plural(c.changes.length + (c.more ?? 0), 'column', 'columns') },
    detail: (
      <>
        <table className="vl-check-pairs" aria-label={`Changes to ${ref(c)}`}>
          <thead>
            <tr>
              <th>Column</th>
              <th>Older</th>
              <th>Newer</th>
            </tr>
          </thead>
          <tbody>
            {c.changes.map((ch, i) => (
              <tr key={`${i}-${ch.column}`}>
                <td>{ch.column}</td>
                <td>{shownValue(ch.old)}</td>
                <td>{shownValue(ch.new)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {(c.more ?? 0) > 0 && <p className="cds--type-body-compact-01">{`${c.more} more ${c.more === 1 ? 'change' : 'changes'} of this VM ${c.more === 1 ? 'is' : 'are'} not shown.`}</p>}
      </>
    ),
  }));
  const more = diff.moreChanges ?? 0;
  return (
    <>
      <h2>Changed</h2>
      {more > 0 && <p className="cds--type-body-compact-01">{`${more} more ${more === 1 ? 'change' : 'changes'} of the VMs listed (at most 50 for each VM) ${more === 1 ? 'is' : 'are'} not shown. The command virtlens diff lists them all.`}</p>}
      {diff.truncated.changed && <p className="cds--type-body-compact-01">{`Showing the first ${diff.changed.length} of ${s.changed}. The command virtlens diff lists them all.`}</p>}
      <ReportTable
        title="Changed VMs"
        headers={[
          { key: 'vm', header: 'VM' },
          { key: 'uid', header: 'UID' },
          { key: 'changes', header: 'What changed' },
        ]}
        rows={rows}
        total={diff.changed.length}
        page={state.page}
        pageSize={state.size}
        onPage={(page, size) => setState({ page: size === state.size ? page : 1, size })}
      />
    </>
  );
}

function Notes({ diff }: { diff: WorkbookDiff }) {
  const none = diff.onlyOld.length + diff.onlyNew.length + diff.notCompared.length + diff.ambiguous.length === 0 && diff.old.noUID + diff.new.noUID === 0;
  if (none) return null;
  return (
    <>
      <h2>What was not compared</h2>
      {diff.onlyOld.length > 0 && <p>{`Columns not in the newer workbook, so not compared: ${diff.onlyOld.join(', ')}.`}</p>}
      {diff.onlyNew.length > 0 && <p>{`Columns not in the older workbook, so not compared: ${diff.onlyNew.join(', ')}.`}</p>}
      {diff.old.noUID + diff.new.noUID > 0 && <p>{`Rows with no UID cannot be matched: ${diff.old.noUID} in the older workbook, ${diff.new.noUID} in the newer.`}</p>}
      {diff.notCompared.length > 0 && (
        <ul className="vl-check-findings">
          {diff.notCompared.map((n) => (
            <li key={n.column}>
              <strong>{n.column}</strong> {n.reason}
            </li>
          ))}
        </ul>
      )}
      {diff.ambiguous.length > 0 && (
        <ul className="vl-check-findings">
          {diff.ambiguous.map((a) => (
            <li key={`${a.side}|${a.uid}`}>{`UID ${a.uid}: ${a.count} rows of the ${a.side === 'old' ? 'older' : 'newer'} workbook hold it, so VirtLens does not guess which is the VM.`}</li>
          ))}
          {(diff.moreAmbiguous ?? 0) > 0 && <li>{`${diff.moreAmbiguous} more UIDs that more than one row holds are not listed.`}</li>}
        </ul>
      )}
    </>
  );
}

function Results({ diff }: { diff: WorkbookDiff }) {
  const s = diff.summary;
  // The result arrives after a button press, so focus goes to its heading: the person
  // using a screen reader or the keyboard lands on it, not on a page that looks unchanged.
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), [diff]);
  return (
    <>
      <h2 ref={heading} tabIndex={-1}>
        Differences
      </h2>
      <Summary diff={diff} />
      {diff.warnings.map((w) => (
        <InlineNotification key={w} kind="warning" lowContrast hideCloseButton title="Check these are the right files" subtitle={w} />
      ))}
      <Problems label="older" side={diff.old} />
      <Problems label="newer" side={diff.new} />
      {s.added + s.removed + s.changed === 0 && <p className="vl-empty">No VM was added, removed or changed among the columns both workbooks have.</p>}
      <VmList title="Added VMs" heading="Added" vms={diff.added} total={s.added} cut={diff.truncated.added} />
      <VmList title="Removed VMs" heading="Removed" vms={diff.removed} total={s.removed} cut={diff.truncated.removed} />
      <ChangedList diff={diff} />
      <Notes diff={diff} />
    </>
  );
}

/** Compare two workbooks exported by VirtLens: the VMs added, removed and changed, matched by UID. */
export default function CompareWorkbooks() {
  const [token, setToken] = useState<string | null>(null);
  const [older, setOlder] = useState<File | null>(null);
  const [newer, setNewer] = useState<File | null>(null);
  const [diff, setDiff] = useState<WorkbookDiff | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const ctl = new AbortController();
    fetchDiffToken(ctl.signal)
      .then((t) => !ctl.signal.aborted && setToken(t))
      .catch((err: unknown) => !ctl.signal.aborted && setError(err instanceof Error ? err.message : 'The page could not be set up.'));
    return () => ctl.abort();
  }, []);

  const run = async () => {
    if (!token || !older || !newer || busy) return;
    setBusy(true);
    setError(null);
    setDiff(null);
    try {
      setDiff(await compareWorkbooks(older, newer, token));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The comparison failed.');
    } finally {
      setBusy(false);
    }
  };

  const picker = (label: string, set: (f: File | null) => void) => (
    <FileUploader
      labelTitle={label}
      labelDescription="An .xlsx workbook exported by VirtLens, 50 MB at most."
      buttonLabel="Choose file"
      buttonKind="tertiary"
      accept={['.xlsx']}
      filenameStatus="edit"
      multiple={false}
      disabled={!token}
      onChange={(e: React.SyntheticEvent<HTMLElement>) => set((e.target as HTMLInputElement).files?.[0] ?? null)}
      onDelete={() => set(null)}
    />
  );

  return (
    <div className="vl-check">
      <p>
        Choose two workbooks exported by VirtLens, the older first. VirtLens lists the VMs that were added, removed and changed between them, matched by UID, and the columns that changed. A column
        only one workbook has is not compared. The files are read in memory and are not saved.
      </p>
      {picker('Older workbook', setOlder)}
      {picker('Newer workbook', setNewer)}
      <div>
        <Button kind="primary" disabled={!token || !older || !newer || busy} onClick={() => void run()}>
          Compare
        </Button>
      </div>
      <div aria-live="polite">
        {busy && <InlineLoading status="active" description="Reading the files…" />}
        {error && <InlineNotification kind="error" lowContrast role="alert" title="Could not compare the files" subtitle={error} onCloseButtonClick={() => setError(null)} />}
        {diff && <Results diff={diff} />}
      </div>
    </div>
  );
}
