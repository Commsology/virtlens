import { Button, FileUploader, InlineLoading, InlineNotification, Link, Tag, Tile } from '@carbon/react';
import { useCallback, useEffect, useState } from 'react';
import { clearMigrationFile, fetchMigrationCheck, FIRST_PAGES, uploadMigrationFile, type ListName, type MigrationCheck as Check, type MigrationReport, type Pages } from '../api/migrationCheck';
import ReportTable, { type ReportRow } from '../components/ReportTable';
import { formatBytes, formatTime, NOT_KNOWN } from '../format';

type Report = MigrationReport;
type Finding = Report['unmatched'][number]['findings'][number];

const ref = (r: { namespace: string; name: string }) => `${r.namespace}/${r.name}`;

function findingTags(findings: Finding[]) {
  const n = (c: string) => findings.filter((f) => f.category === c).length;
  const critical = n('Critical');
  const warnings = n('Warning');
  const notes = n('Information');
  if (findings.length === 0) return <span>None</span>;
  return (
    <span className="vl-tags">
      {critical > 0 && <Tag type="red">{`${critical} critical`}</Tag>}
      {warnings > 0 && <Tag type="magenta">{`${warnings} warning${warnings === 1 ? '' : 's'}`}</Tag>}
      {notes > 0 && <Tag type="gray">{`${notes} note${notes === 1 ? '' : 's'}`}</Tag>}
    </span>
  );
}

const tagType = (c: string) => (c === 'Critical' ? 'red' : c === 'Warning' ? 'magenta' : 'gray');

function Summary({ report }: { report: Report }) {
  const s = report.summary;
  const tiles: [string, number][] = [
    ['VMware VMs', s.vmwareVMs],
    ['Matched', s.matched],
    ['Matched with differences', s.withDifferences],
    ['Ambiguous', s.ambiguous],
    ['Not on the cluster', s.unmatched],
    ['On the cluster only', s.openshiftUnmatched],
  ];
  return (
    <section aria-label="Summary" className="vl-check-summary">
      {tiles.map(([label, n]) => (
        <Tile key={label}>
          <p className="cds--type-body-compact-01">{label}</p>
          <p className="cds--type-productive-heading-04">{n}</p>
        </Tile>
      ))}
      {s.templatesLeftOut > 0 && (
        <p className="cds--type-body-compact-01 vl-check-note">
          {`${s.templatesLeftOut} template${s.templatesLeftOut === 1 ? '' : 's'} left out: templates are not migrated.`}
        </p>
      )}
    </section>
  );
}

function matchedRows(report: Report): ReportRow[] {
  return report.matched.map((m) => ({
    id: `${m.vmware}|${ref(m.openshift)}`,
    name: m.vmware,
    cells: {
      vmware: m.vmware,
      openshift: ref(m.openshift),
      method: m.method,
      differences: m.differences.length === 0 ? 'None' : `${m.differences.length} difference${m.differences.length === 1 ? '' : 's'}`,
    },
    detail: (
      <div className="vl-check-detail">
        <p className="cds--type-body-compact-01">{`Matched because ${m.via}.`}</p>
        {m.differences.length > 0 ? (
          <table className="vl-check-pairs" aria-label={`Differences for ${m.vmware}`}>
            <thead>
              <tr>
                <th>What</th>
                <th>VMware</th>
                <th>OpenShift</th>
              </tr>
            </thead>
            <tbody>
              {m.differences.map((d) => (
                <tr key={d.field}>
                  <td>{d.field}</td>
                  <td>{d.vmware}</td>
                  <td>{d.openshift}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p>Nothing that was compared differs.</p>
        )}
        {m.notCompared.length > 0 && <p className="cds--type-body-compact-01">{`Not compared, because one side does not know it: ${m.notCompared.join(', ')}.`}</p>}
      </div>
    ),
  }));
}

function unmatchedRows(report: Report): ReportRow[] {
  const sourceOf = new Map(report.rules.map((r) => [r.id, r.source]));
  return report.unmatched.map((u) => ({
    id: u.vmware,
    name: u.vmware,
    cells: {
      vmware: u.vmware,
      os: u.os || NOT_KNOWN,
      vcpus: u.vcpus === null ? NOT_KNOWN : String(u.vcpus),
      memory: u.memoryMiB === null ? NOT_KNOWN : formatBytes(u.memoryMiB * 1024 * 1024),
      instanceType: u.instanceType,
      findings: findingTags(u.findings),
    },
    detail: (
      <div className="vl-check-detail">
        <p>{`Disk bus: ${u.diskBus}`}</p>
        <p>{`Network model: ${u.nicModel}`}</p>
        {u.findings.length === 0 ? (
          <p>No rule applies to this VM.</p>
        ) : (
          <ul className="vl-check-findings">
            {u.findings.map((f) => (
              <li key={f.id}>
                <Tag type={tagType(f.category)}>{f.category}</Tag> <strong>{f.label}</strong>
                <span>{` ${f.detail} `}</span>
                <Link href={sourceOf.get(f.id)} target="_blank" rel="noreferrer noopener">
                  Forklift policy
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    ),
  }));
}

function Results({ check, pages, onPage }: { check: Check; pages: Pages; onPage: (list: ListName, page: number, size: number) => void }) {
  const report = check.report!;
  const s = report.summary;
  const paging = (list: ListName, total: number) => ({ total, page: pages.page[list], pageSize: pages.pageSize, onPage: (p: number, size: number) => onPage(list, p, size) });
  return (
    <>
      <Summary report={report} />
      <h2>Matched</h2>
      {s.matched === 0 ? (
        <p className="vl-empty">No VMware VM was matched to a VM on the cluster.</p>
      ) : (
        <ReportTable
          title="Matched VMs"
          headers={[
            { key: 'vmware', header: 'VMware VM' },
            { key: 'openshift', header: 'OpenShift VM' },
            { key: 'method', header: 'Matched by' },
            { key: 'differences', header: 'Differences' },
          ]}
          rows={matchedRows(report)}
          {...paging('matched', s.matched)}
        />
      )}
      {s.ambiguous > 0 && (
        <>
          <h2>Ambiguous</h2>
          <p className="cds--type-body-compact-01">More than one VM fits. VirtLens does not choose between them.</p>
          <ReportTable
            title="Ambiguous VMs"
            headers={[
              { key: 'vmware', header: 'VMware VM' },
              { key: 'method', header: 'Fits by' },
              { key: 'candidates', header: 'VMs on the cluster that fit' },
              { key: 'reason', header: 'Why it is not matched' },
            ]}
            rows={report.ambiguous.map((a, i) => ({
              id: `${a.vmware}|${i}`,
              name: a.vmware,
              cells: { vmware: a.vmware, method: a.method, candidates: a.candidates.map(ref).join(', '), reason: a.reason },
            }))}
            {...paging('ambiguous', s.ambiguous)}
          />
        </>
      )}
      <h2>Not on the cluster</h2>
      <p className="cds--type-body-compact-01">
        Each rule comes from Forklift&apos;s VMware validation policies and links to its policy file. Open a row to see the findings, the disk bus and the network model Forklift writes.
      </p>
      {s.unmatched === 0 ? (
        <p className="vl-empty">Every VMware VM in the file was matched or is ambiguous.</p>
      ) : (
        <ReportTable
          title="VMware VMs not on the cluster"
          headers={[
            { key: 'vmware', header: 'VMware VM' },
            { key: 'os', header: 'Guest OS' },
            { key: 'vcpus', header: 'vCPUs' },
            { key: 'memory', header: 'Memory' },
            { key: 'instanceType', header: 'Likely instance type' },
            { key: 'findings', header: 'Findings' },
          ]}
          rows={unmatchedRows(report)}
          {...paging('unmatched', s.unmatched)}
        />
      )}
      <h2>On the cluster only</h2>
      {s.openshiftUnmatched === 0 ? (
        <p className="vl-empty">Every VM you can read on the cluster was matched or is ambiguous.</p>
      ) : (
        <ReportTable
          title="VMs on the cluster that are not in the file"
          headers={[
            { key: 'vm', header: 'OpenShift VM' },
            { key: 'status', header: 'Status' },
            { key: 'source', header: 'Source' },
          ]}
          rows={report.openshiftUnmatched.map((o) => ({
            id: ref(o),
            name: ref(o),
            cells: { vm: ref(o), status: o.status || NOT_KNOWN, source: o.source || NOT_KNOWN },
          }))}
          {...paging('openshiftUnmatched', s.openshiftUnmatched)}
        />
      )}
      <h2>What this cannot check</h2>
      <p className="cds--type-body-compact-01">These rules of the same policies need data an RVTools file does not hold, so a VM they would flag is not flagged here.</p>
      <ul className="vl-check-findings">
        {report.notChecked.map((n) => (
          <li key={n}>{n}</li>
        ))}
      </ul>
    </>
  );
}

/** Match an RVTools file from vCenter to the VMs on the cluster and read it as a readiness report. */
export default function MigrationCheck({ version }: { version: number }) {
  const [check, setCheck] = useState<Check | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<'reading' | 'uploading' | null>('reading');
  // Bumped after each upload so the same file can be chosen again.
  const [pick, setPick] = useState(0);
  const [pages, setPages] = useState<Pages>(FIRST_PAGES);

  useEffect(() => {
    const ctl = new AbortController();
    fetchMigrationCheck(pages, ctl.signal)
      .then((c) => !ctl.signal.aborted && setCheck(c))
      .catch((err: unknown) => !ctl.signal.aborted && setError(err instanceof Error ? err.message : 'The check could not be read.'))
      .finally(() => !ctl.signal.aborted && setBusy((b) => (b === 'reading' ? null : b)));
    return () => ctl.abort();
  }, [version, pages]);

  const send = useCallback(
    async (file: File) => {
      if (!check || busy === 'uploading') return;
      setBusy('uploading');
      setError(null);
      try {
        setCheck(await uploadMigrationFile(file, check.csrfToken));
        setPages(FIRST_PAGES);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'The upload failed.');
      } finally {
        setBusy(null);
        setPick((n) => n + 1);
      }
    },
    [check, busy],
  );

  const clear = async () => {
    if (!check) return;
    setError(null);
    try {
      await clearMigrationFile(check.csrfToken);
      setCheck({ loaded: false, csrfToken: check.csrfToken });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The file could not be cleared.');
    }
  };

  const scope = check?.scope;
  return (
    <div className="vl-check">
      <p>
        Upload the RVTools export from the old vCenter. VirtLens matches each VMware VM to a VM on this cluster, by BIOS UUID, then MAC address, then name, and shows what
        differs. VMs with no match are read as a readiness report. The file is read in memory and is not saved; it is forgotten when you sign out or press Clear file.
      </p>
      <FileUploader
        key={pick}
        labelTitle="RVTools file"
        labelDescription="An .xlsx export, 50 MB at most."
        buttonLabel="Choose file"
        buttonKind="tertiary"
        accept={['.xlsx']}
        filenameStatus="edit"
        multiple={false}
        disabled={!check}
        onChange={(e: React.SyntheticEvent<HTMLElement>) => {
          const f = (e.target as HTMLInputElement).files?.[0];
          if (f) void send(f);
        }}
      />
      {busy === 'uploading' && <InlineLoading status="active" description="Reading the file…" />}
      {error && <InlineNotification kind="error" lowContrast role="alert" title="Could not use the file" subtitle={error} onCloseButtonClick={() => setError(null)} />}
      {check?.loaded && check.report && (
        <>
          <p className="cds--type-body-compact-01">
            {`${check.fileName || 'The file'}, read ${check.uploadedAt ? formatTime(check.uploadedAt) : ''}. Sheets read: ${(check.sheets ?? []).join(', ')}.`}{' '}
            <Button kind="ghost" size="sm" onClick={() => void clear()}>
              Clear file
            </Button>
          </p>
          {scope && !scope.fullRead && scope.namespaces > 0 && (
            <InlineNotification
              kind="info"
              lowContrast
              hideCloseButton
              title="Matched only against what you can read"
              subtitle={`The VMware VMs are matched only against the VMs in the ${scope.namespaces} namespace${scope.namespaces === 1 ? '' : 's'} you can read. A VM listed as not on the cluster may be in another namespace.`}
            />
          )}
          <Results
            check={check}
            pages={pages}
            onPage={(list, page, size) =>
              setPages((p) => (size !== p.pageSize ? { pageSize: size, page: FIRST_PAGES.page } : { ...p, page: { ...p.page, [list]: page } }))
            }
          />
        </>
      )}
    </div>
  );
}
