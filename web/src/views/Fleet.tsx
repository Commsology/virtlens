import { ContentSwitcher, InlineNotification, Search, SkeletonText, Switch, TreeNode, TreeView } from '@carbon/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../api/client';
import type { CarbonTheme } from '../theme';
import VMPage from './VMPage';

const LAST = 'virtlens.fleet.last';
const WIDTH = 'virtlens.fleet.width';
const GROUP = 'virtlens.fleet.group';
const MIN = 200;
const MAX = 640;
const DEFAULT_WIDTH = 320;
const STEP = 16;
const PAGE = 100;

type Group = 'namespace' | 'node';
interface Vm {
  id: string;
  ns: string;
  name: string;
  node: string | null;
}

function load(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
function save(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // Storage can be blocked; the choice then lasts for this page only.
  }
}
const clamp = (n: number) => Math.min(MAX, Math.max(MIN, n));

/** Every VM the caller may read, read a page of 500 at a time. */
async function loadVMs(signal: AbortSignal): Promise<Vm[]> {
  const out: Vm[] = [];
  for (let page = 1; ; page++) {
    const res = await api.GET('/api/v1/tables/{id}', { params: { path: { id: 'vms' }, query: { page, pageSize: 500 } }, signal });
    if (!res.data) throw new Error((res.error as { error?: string } | undefined)?.error ?? `The server answered HTTP ${res.response.status}.`);
    for (const r of res.data.rows) {
      const c = r.cells;
      out.push({ id: r.id, ns: String(c.namespace ?? ''), name: String(c.name ?? ''), node: typeof c.node === 'string' && c.node ? c.node : null });
    }
    if (out.length >= res.data.total || res.data.rows.length === 0) return out;
  }
}

/** The VMs as a tree by namespace or by node, with the page of the chosen VM beside it. */
export default function Fleet({ version, takenAt, pollMs, theme }: { version: number; takenAt?: string; pollMs?: number; theme?: CarbonTheme }) {
  const [vms, setVms] = useState<Vm[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [group, setGroup] = useState<Group>(load(GROUP) === 'node' ? 'node' : 'namespace');
  const [search, setSearch] = useState('');
  // Which groups are open. The tree's own memory is lost whenever its children are made again, so it is kept here.
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  // How many VMs of each group are drawn: a hundred, and a hundred more at each click.
  const [shownCount, setShownCount] = useState<Readonly<Record<string, number>>>({});
  const [last, setLast] = useState<string | null>(load(LAST));
  const [width, setWidth] = useState(() => clamp(Number(load(WIDTH)) || DEFAULT_WIDTH));
  const drag = useRef<{ x: number; w: number } | null>(null);

  const dataKey = takenAt ?? String(version);
  useEffect(() => {
    const ctl = new AbortController();
    loadVMs(ctl.signal)
      .then((v) => {
        if (ctl.signal.aborted) return;
        setVms(v);
        setError(null);
      })
      .catch((e) => !ctl.signal.aborted && setError(e instanceof Error ? e.message : 'The VMs could not be read.'));
    return () => ctl.abort();
  }, [dataKey]);

  const selected = useMemo(() => vms?.find((v) => v.id === last) ?? null, [vms, last]);

  const groups = useMemo(() => {
    const q = search.trim().toLowerCase();
    const shown = (vms ?? []).filter((v) => !q || v.name.toLowerCase().includes(q) || v.ns.toLowerCase().includes(q));
    const by = new Map<string, Vm[]>();
    for (const v of shown) {
      const key = group === 'namespace' ? v.ns : (v.node ?? 'Not running');
      const list = by.get(key);
      if (list) list.push(v);
      else by.set(key, [v]);
    }
    return [...by.entries()]
      .sort(([a], [b]) => (a === 'Not running' ? 1 : b === 'Not running' ? -1 : a.localeCompare(b)))
      .map(([key, list]) => [key, list.sort((x, y) => x.name.localeCompare(y.name))] as const);
  }, [vms, search, group]);

  const choose = useCallback((id: string) => {
    setLast(id);
    save(LAST, id);
  }, []);

  const toggle = (key: string, to?: boolean) =>
    setOpen((prev) => {
      const next = new Set(prev);
      if (to ?? !prev.has(key)) next.add(key);
      else next.delete(key);
      return next;
    });

  const resize = (w: number) => {
    const next = clamp(w);
    setWidth(next);
    save(WIDTH, String(next));
  };

  return (
    <div className="vl-fleet">
      <div className="vl-fleet-tree" style={{ inlineSize: width }}>
        <ContentSwitcher
          size="sm"
          selectedIndex={group === 'namespace' ? 0 : 1}
          onChange={(e) => {
            setGroup(e.name as Group);
            save(GROUP, String(e.name));
          }}
        >
          <Switch name="namespace" text="Namespace" />
          <Switch name="node" text="Node" />
        </ContentSwitcher>
        <Search size="sm" labelText="Search VMs" placeholder="Search VMs" value={search} onChange={(e: { target: { value: string } }) => setSearch(e.target.value)} />
        {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the VMs" subtitle={error} />}
        {!vms && !error && <SkeletonText paragraph lineCount={6} />}
        {vms && (
          <TreeView
            key={`${group}-${search !== ''}`}
            label="VMs"
            hideLabel
            size="xs"
            selected={selected ? [`vm:${selected.id}`] : []}
            onSelect={(_e: unknown, node: { id?: string }) => {
              if (node.id?.startsWith('vm:')) choose(node.id.slice(3));
              // A click on a group's name opens or closes it, as the arrow beside it does.
              else if (node.id?.startsWith('group:')) toggle(node.id.slice('group:'.length));
              else if (node.id?.startsWith('more:')) {
                const key = node.id.slice('more:'.length);
                setShownCount((prev) => ({ ...prev, [key]: (prev[key] ?? PAGE) + PAGE }));
              }
            }}
          >
            {groups.map(([key, list]) => {
              const isOpen = search !== '' || open.has(key) || (!!selected && (group === 'namespace' ? selected.ns : (selected.node ?? 'Not running')) === key);
              // Only an open group draws its VMs, and a hundred of them at a time: the tree is a plain list, so a
              // large estate would otherwise be thousands of rows. The chosen VM is always drawn.
              const at = selected ? list.findIndex((v) => v.id === selected.id) : -1;
              const count = Math.max(shownCount[key] ?? PAGE, at + 1);
              const left = list.length - count;
              return (
                <TreeNode
                  key={key}
                  id={`group:${key}`}
                  label={`${key} (${list.length})`}
                  isExpanded={isOpen}
                  onToggle={(_e: unknown, node: { isExpanded?: boolean }) => toggle(key, node.isExpanded)}
                >
                  {isOpen
                    ? [
                        ...list.slice(0, count).map((v) => <TreeNode key={v.id} id={`vm:${v.id}`} label={v.name} value={v.id} />),
                        ...(left > 0 ? [<TreeNode key="more" id={`more:${key}`} label={`Show ${Math.min(PAGE, left)} more (${left} left)`} value={key} />] : []),
                      ]
                    : []}
                </TreeNode>
              );
            })}
          </TreeView>
        )}
        {vms && groups.length === 0 && <p className="vl-empty">No VM matches the search.</p>}
      </div>
      <div
        className="vl-fleet-split"
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize the tree"
        aria-valuenow={width}
        aria-valuemin={MIN}
        aria-valuemax={MAX}
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'ArrowRight') resize(width + STEP);
          else if (e.key === 'ArrowLeft') resize(width - STEP);
          else return;
          e.preventDefault();
        }}
        onPointerDown={(e) => {
          drag.current = { x: e.clientX, w: width };
          e.currentTarget.setPointerCapture?.(e.pointerId);
        }}
        onPointerMove={(e) => drag.current && resize(drag.current.w + e.clientX - drag.current.x)}
        onPointerUp={() => (drag.current = null)}
      />
      <div className="vl-fleet-page">
        {selected ? <VMPage key={selected.id} ns={selected.ns} name={selected.name} version={version} embedded pollMs={pollMs} theme={theme} /> : vms && <p className="vl-empty">Choose a VM in the tree.</p>}
      </div>
    </div>
  );
}
