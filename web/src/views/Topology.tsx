import {
  Breadcrumb,
  BreadcrumbItem,
  Button,
  DataTable,
  InlineLoading,
  InlineNotification,
  Pagination,
  Select,
  SelectItem,
  SkeletonText,
  Tab,
  TabList,
  TabPanel,
  TabPanels,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TextInput,
} from '@carbon/react';
import { Controls, Handle, Position, ReactFlow, type Edge as FlowEdge, type Node as FlowNode, type NodeProps } from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { api, type Topology as Graph } from '../api/client';
import { navigate, onLinkClick, useLocation } from '../router';
import type { CarbonTheme } from '../theme';
import { elk } from '../topology/elk';
import { fitDiagram, layoutGraph, NODE_HEIGHT, NODE_WIDTH, type Fit } from '../topology/layout';
import {
  boxName, drillHref, drillLabel, KIND_LABEL, readLocation, STATUS_WORD, tableHref, viewHref, VIEWS, type TopologyNode,
} from '../topology/model';

interface BoxData extends Record<string, unknown> {
  box: TopologyNode;
  selected: boolean;
}

function Box({ data }: NodeProps<FlowNode<BoxData>>) {
  const { box, selected } = data;
  return (
    <div className={`vl-topo-box vl-topo-box--${box.status}${selected ? ' vl-topo-box--selected' : ''}`}>
      <Handle type="target" position={Position.Left} isConnectable={false} className="vl-topo-handle" />
      <span className="vl-topo-kind">{KIND_LABEL[box.kind]}</span>
      <span className="vl-topo-label">{box.label}</span>
      <span className="vl-topo-detail">
        {box.detail}
        {STATUS_WORD[box.status] ? <strong className="vl-topo-word">{STATUS_WORD[box.status]}</strong> : null}
      </span>
      <Handle type="source" position={Position.Right} isConnectable={false} className="vl-topo-handle" />
    </div>
  );
}

const nodeTypes = { box: Box };

/** The drill or table link a double-click, or a click on a group, follows. */
const openHref = (n: TopologyNode): string | null => (n.link ? tableHref(n.link) : n.drill ? viewHref(n.drill.view, n.drill.focus, n.drill.group ?? '') : null);

const CLICK_DELAY = 250;
const FALLBACK_WIDTH = 1000;

const sameGraph = (a: Graph, b: Graph): boolean => JSON.stringify(a) === JSON.stringify(b);

/**
 * The topology views. The server builds each graph, grouped so that it never holds
 * more than 300 boxes; this view lays it out with ELK in a Web Worker and draws it with
 * React Flow. Every box has the same things in a table beside the diagram, with real links.
 */
export default function Topology({ version, theme }: { version: number; theme?: CarbonTheme }) {
  const { search } = useLocation();
  const { view, focus, group } = readLocation(search);
  // The answer, and the view it answers: after a click on a group the old diagram is gone at once, not drawn under the new address.
  // The overview leaves out the storage classes that have no claims until the person asks for them.
  const [empty, setEmpty] = useState(false);
  const showEmpty = view === 'overview' && empty;
  const key = `${view}\0${focus}\0${group}\0${showEmpty}`;
  const [loaded, setLoaded] = useState<{ key: string; graph: Graph } | null>(null);
  const [failed, setFailed] = useState<{ key: string; message: string; missing?: boolean } | null>(null);
  const graph = loaded?.key === key ? loaded.graph : null;
  const error = failed?.key === key && !failed.missing ? failed.message : null;
  const missingVM = view === 'vm' && failed?.key === key && failed.missing === true;
  // What the layout engine gave back, and for which graph, so that a graph read since is never drawn at the old places.
  const [laid, setLaid] = useState<{ key: string; graph: Graph; positions: Map<string, { x: number; y: number }> | null; error: string | null } | null>(null);
  // Selection and page belong to a view: they are kept when the same view is read again, and gone when another is opened.
  const [pick, setPick] = useState<{ key: string; id: string | null }>({ key, id: null });
  const [paging, setPaging] = useState<{ key: string; page: number; size: number }>({ key, page: 1, size: 25 });
  const selected = pick.key === key ? pick.id : null;
  const setSelected = (id: string | null) => setPick({ key, id });
  const pageSize = paging.key === key ? paging.size : 25;
  const page = paging.key === key ? paging.page : 1;
  const click = useRef<ReturnType<typeof setTimeout> | null>(null);
  const needsVM = view === 'vm' && !focus;

  useEffect(() => {
    if (needsVM) return;
    const ctl = new AbortController();
    api
      .GET('/api/v1/topology/{view}', {
        params: { path: { view }, query: { focus: focus || undefined, group: group || undefined, showEmpty: showEmpty ? 'true' : undefined } },
        signal: ctl.signal,
      })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (!res.data) {
          // A VM the address names that is not in the inventory is a question to ask again, not a fault.
          setFailed({ key, message: (res.error as { error?: string } | undefined)?.error ?? `The server answered HTTP ${res.response.status}.`, missing: res.response.status === 404 });
          return;
        }
        setFailed(null);
        // An answer with the same content is not a new graph: nothing is laid out again and nothing on screen moves.
        const data = res.data;
        setLoaded((prev) => (prev && prev.key === key && sameGraph(prev.graph, data) ? prev : { key, graph: data }));
      })
      .catch(() => {
        if (!ctl.signal.aborted) setFailed({ key, message: 'The server could not be reached.' });
      });
    return () => ctl.abort();
  }, [key, view, focus, group, showEmpty, version, needsVM]);

  useEffect(() => {
    if (!graph || graph.state !== 'ok' || graph.nodes.length === 0) return;
    let live = true;
    layoutGraph(graph, elk)
      .then((positions) => live && setLaid({ key, graph, positions, error: null }))
      .catch((e) => live && setLaid({ key, graph, positions: null, error: e instanceof Error ? e.message : 'The layout failed.' }));
    return () => {
      live = false;
    };
    // key names the view the graph answers, and graph changes whenever it does.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [graph]);
  // The diagram of this view stays on screen, with its zoom and place, while a changed graph is laid out; it is
  // replaced when the new layout is ready. A different view has no diagram until its own layout is ready.
  const drawn = laid && laid.key === key ? laid : null;
  const positions = drawn?.positions ?? null;
  const layoutError = drawn?.error ?? null;

  const byId = useMemo(() => new Map((drawn?.graph.nodes ?? graph?.nodes ?? []).map((n) => [n.id, n])), [drawn, graph]);
  const shown = needsVM ? null : graph;
  const failure = needsVM ? null : error;
  const frame = useRef<HTMLDivElement>(null);
  // Where the diagram of this view opened. It is worked out once for a view, from the frame's width then,
  // so that a graph read again, or a window resized, never moves what the person is looking at.
  const [fit, setFit] = useState<(Fit & { key: string }) | null>(null);
  const opened = fit?.key === key ? fit : null;
  const here = { view, focus, group };

  const flow = useMemo(() => {
    if (!drawn || !positions) return null;
    const nodes: FlowNode<BoxData>[] = drawn.graph.nodes.map((n) => ({
      id: n.id,
      type: 'box',
      position: positions.get(n.id) ?? { x: 0, y: 0 },
      width: NODE_WIDTH,
      height: NODE_HEIGHT,
      draggable: false,
      ariaLabel: boxName(n),
      data: { box: n, selected: n.id === selected },
    }));
    const edges: FlowEdge[] = drawn.graph.edges.map((e) => ({
      id: e.id, source: e.source, target: e.target, label: e.label || undefined, type: 'smoothstep',
      focusable: false, domAttributes: { 'aria-hidden': true },
    }));
    return { nodes, edges };
  }, [drawn, positions, selected]);

  const hasDiagram = positions !== null;
  useLayoutEffect(() => {
    if (!hasDiagram || opened || !positions) return;
    // The frame has no width while its tab is hidden, and in a test; a width of a page's usual size stands in.
    setFit({ key, ...fitDiagram(positions, frame.current?.getBoundingClientRect().width || FALLBACK_WIDTH) });
  }, [hasDiagram, opened, positions, key]);

  const cancelClick = () => {
    if (click.current) clearTimeout(click.current);
    click.current = null;
  };
  useEffect(() => cancelClick, []);

  // A click on a group or "+N more" drills into it; a click on anything else selects it. The drill waits
  // a moment so that the first click of a double-click does not leave the page before the second.
  const activate = useCallback(
    (n: TopologyNode, now: boolean) => {
      const drill = n.kind === 'group' || n.kind === 'more' ? drillHref(n, here) : null;
      if (!drill) {
        setSelected(n.id);
        return;
      }
      cancelClick();
      if (now) navigate(drill);
      else click.current = setTimeout(() => navigate(drill), CLICK_DELAY);
    },
    // here is rebuilt on each render from three strings.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [view, focus, group],
  );

  const open = (n: TopologyNode) => {
    cancelClick();
    const href = openHref(n);
    if (href) navigate(href);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      setSelected(null);
      return;
    }
    const box = (e.target as HTMLElement).closest<HTMLElement>('.react-flow__node');
    if (e.key === 'Enter' && box?.dataset.id && e.target === box) {
      const n = byId.get(box.dataset.id);
      if (n) activate(n, true);
    }
  };

  const sel = selected ? byId.get(selected) : undefined;
  const dark = theme === 'g100';

  return (
    <div className="vl-topo" onKeyDown={onKeyDown}>
      <div className="vl-topo-controls">
        <Select id="topology-view" labelText="View" value={view} onChange={(e) => navigate(viewHref(e.target.value))}>
          {VIEWS.map((v) => (
            <SelectItem key={v.id} value={v.id} text={v.label} />
          ))}
        </Select>
        {view === 'vm' && (
          <VMForm key={focus} focus={focus} />
        )}
      </div>

      {focus && view !== 'vm' && (
        <nav aria-label="Where you are">
          <Breadcrumb noTrailingSlash aria-label="Where you are path">
            <BreadcrumbItem href={viewHref(view)} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, viewHref(view))}>
              All of this view
            </BreadcrumbItem>
            <BreadcrumbItem
              href={viewHref(view, focus)}
              isCurrentPage={!group}
              onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, viewHref(view, focus))}
            >
              {focus}
            </BreadcrumbItem>
            {group && <BreadcrumbItem isCurrentPage>{group}</BreadcrumbItem>}
          </Breadcrumb>
        </nav>
      )}

      {needsVM && <p className="vl-empty">Choose a VM to see what it depends on: its node, disks, storage classes and networks.</p>}
      {missingVM && <p className="vl-empty">No VM named {focus} is in your inventory. Enter a VM as namespace/name, for example prod/web-01.</p>}
      {failure && <InlineNotification kind="error" lowContrast hideCloseButton title="The topology could not be read." subtitle={failure} />}
      {!shown && !failure && !needsVM && !missingVM && <SkeletonText paragraph lineCount={3} />}

      {shown && shown.state !== 'ok' && (
        <InlineNotification kind="warning" lowContrast hideCloseButton title="This view cannot be drawn." subtitle={shown.message} />
      )}

      {shown && shown.state === 'ok' && (
        <>
          <p className="vl-topo-count">
            Showing {shown.nodes.length} of {shown.totalObjects} objects.
            {shown.grouped ? ' Grouped: a box can stand for several objects; open it to see what is in it.' : ''}
          </p>
          {view === 'overview' && (shown.hiddenEmpty > 0 || showEmpty) && (
            <div className="vl-topo-empty">
              <p className="vl-topo-count">
                {showEmpty
                  ? 'Storage classes with no claims are shown.'
                  : `${shown.hiddenEmpty} storage ${shown.hiddenEmpty === 1 ? 'class with no claims is' : 'classes with no claims are'} hidden.`}
              </p>
              <Button kind="ghost" size="sm" onClick={() => setEmpty(!showEmpty)}>
                {showEmpty ? 'Hide them' : 'Show them'}
              </Button>
            </div>
          )}
          {shown.notes.length > 0 && (
            <ul className="vl-topo-notes" aria-label="About this view">
              {shown.notes.map((n) => (
                <li key={n}>{n}</li>
              ))}
            </ul>
          )}
          {shown.nodes.length === 0 ? (
            <p className="vl-empty">There is nothing to draw in this view.</p>
          ) : (
            <Tabs>
              <TabList aria-label="How to show this view">
                <Tab>Diagram</Tab>
                <Tab>Table</Tab>
              </TabList>
              <TabPanels>
                <TabPanel>
                  {layoutError && (
                    <InlineNotification kind="error" lowContrast hideCloseButton title="The diagram could not be laid out." subtitle={`${layoutError} The Table tab lists the same objects.`} />
                  )}
                  {!flow && !layoutError && <InlineLoading description={`Laying out ${shown.nodes.length} objects…`} />}
                  {flow && (
                    <div
                      ref={frame}
                      className="vl-topo-diagram"
                      style={opened ? { blockSize: opened.height } : undefined}
                      role="region"
                      aria-label={`Topology diagram of ${drawn?.graph.nodes.length ?? 0} objects`}
                    >
                      {opened && <ReactFlow
                        key={key}
                        nodes={flow.nodes}
                        edges={flow.edges}
                        nodeTypes={nodeTypes}
                        nodesDraggable={false}
                        nodesConnectable={false}
                        elementsSelectable={false}
                        edgesFocusable={false}
                        zoomOnDoubleClick={false}
                        // The page scrolls over the diagram; zoom is the buttons, a pinch, or the modifier key with the wheel.
                        zoomOnScroll={false}
                        preventScrolling={false}
                        defaultViewport={{ x: opened.x, y: opened.y, zoom: opened.zoom }}
                        minZoom={0.05}
                        maxZoom={1.5}
                        colorMode={dark ? 'dark' : 'light'}
                        onNodeClick={(_e, n) => {
                          const box = byId.get(n.id);
                          if (box) activate(box, false);
                        }}
                        onNodeDoubleClick={(_e, n) => {
                          const box = byId.get(n.id);
                          if (box) open(box);
                        }}
                      >
                        <Controls showInteractive={false} fitViewOptions={{ padding: 0.05 }} />
                      </ReactFlow>}
                    </div>
                  )}
                  <Legend />
                  {sel && <Panel node={sel} here={here} />}
                </TabPanel>
                <TabPanel>
                  <ObjectsTable graph={shown} here={here} page={page} pageSize={pageSize} onPage={(p, s) => setPaging({ key, page: p, size: s })} />
                </TabPanel>
              </TabPanels>
            </Tabs>
          )}
        </>
      )}
    </div>
  );
}

function VMForm({ focus }: { focus: string }) {
  const [field, setField] = useState(focus);
  return (
    <form
      className="vl-topo-vm"
      onSubmit={(e) => {
        e.preventDefault();
        if (field.trim()) navigate(viewHref('vm', field.trim()));
      }}
    >
      <TextInput id="topology-vm" labelText="VM (namespace/name)" value={field} onChange={(e) => setField(e.target.value)} placeholder="prod/web-01" />
      <Button type="submit" kind="tertiary" size="md">
        Show dependencies
      </Button>
    </form>
  );
}

function Legend() {
  return (
    <ul className="vl-topo-legend" aria-label="What the colours mean">
      {(['ok', 'warning', 'error', 'off', 'unknown'] as const).map((s) => (
        <li key={s}>
          <span className={`vl-topo-swatch vl-topo-box--${s}`} aria-hidden="true" />
          {STATUS_WORD[s]}
        </li>
      ))}
    </ul>
  );
}

function Panel({ node, here }: { node: TopologyNode; here: { view: string; focus: string; group: string } }) {
  const drill = drillHref(node, here);
  const table = node.link ? tableHref(node.link) : null;
  return (
    <section className="vl-topo-panel" aria-label="Selected object">
      <h2>{node.label}</h2>
      <p>
        {KIND_LABEL[node.kind]}
        {node.detail ? `, ${node.detail}` : ''}
        {STATUS_WORD[node.status] ? `. ${STATUS_WORD[node.status]}.` : ''}
      </p>
      <div className="vl-topo-actions">
        {table && (
          <Button kind="tertiary" size="sm" href={table} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, table)}>
            Open in the table
          </Button>
        )}
        {drill && (
          <Button kind="tertiary" size="sm" href={drill} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, drill)}>
            {drillLabel(node)}
          </Button>
        )}
        {!table && !drill && <span>No table lists this object.</span>}
      </div>
    </section>
  );
}

function ObjectsTable({
  graph, here, page, pageSize, onPage,
}: {
  graph: Graph;
  here: { view: string; focus: string; group: string };
  page: number;
  pageSize: number;
  onPage: (page: number, pageSize: number) => void;
}) {
  const labels = useMemo(() => new Map(graph.nodes.map((n) => [n.id, n.label])), [graph]);
  const from = useMemo(() => {
    const m = new Map<string, string[]>();
    for (const e of graph.edges) m.set(e.target, [...(m.get(e.target) ?? []), labels.get(e.source) ?? e.source]);
    return m;
  }, [graph, labels]);
  const nodes = graph.nodes.slice((page - 1) * pageSize, page * pageSize);
  const headers = ['Object', 'Kind', 'Status', 'Detail', 'Hangs from', 'Open'];
  return (
    <TableContainer>
      <DataTable rows={nodes.map((n) => ({ id: n.id }))} headers={headers.map((h) => ({ key: h, header: h }))}>
        {({ getTableProps }: { getTableProps: () => object }) => (
          <Table {...getTableProps()} aria-label="Objects in this view">
            <TableHead>
              <TableRow>
                {headers.map((h) => (
                  <TableHeader key={h}>{h}</TableHeader>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {nodes.map((n) => {
                const table = n.link ? tableHref(n.link) : null;
                const drill = drillHref(n, here);
                return (
                  <TableRow key={n.id}>
                    <TableCell>{n.label}</TableCell>
                    <TableCell>{KIND_LABEL[n.kind] || 'More'}</TableCell>
                    <TableCell>{STATUS_WORD[n.status] || '–'}</TableCell>
                    <TableCell>{n.detail || '–'}</TableCell>
                    <TableCell>{(from.get(n.id) ?? []).join(', ') || '–'}</TableCell>
                    <TableCell>
                      <span className="vl-topo-links">
                        {table && (
                          <a href={table} onClick={(e) => onLinkClick(e, table)}>
                            Open in the table
                          </a>
                        )}
                        {drill && (
                          <a href={drill} onClick={(e) => onLinkClick(e, drill)}>
                            {drillLabel(n)}
                          </a>
                        )}
                        {!table && !drill && '–'}
                      </span>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </DataTable>
      <Pagination
        page={page}
        pageSize={pageSize}
        pageSizes={[25, 50, 100]}
        totalItems={graph.nodes.length}
        onChange={({ page: p, pageSize: s }: { page: number; pageSize: number }) => onPage(p, s)}
      />
    </TableContainer>
  );
}
