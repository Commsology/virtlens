import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import ELK from 'elkjs/lib/elk.bundled.js';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Topology as Graph } from '../api/client';
import Topology from './Topology';

// The real engine runs in a Web Worker; jsdom has none, so the bundled engine stands in.
const engine = vi.hoisted(() => ({ current: null as null | { layout: (g: never) => Promise<unknown> } }));
vi.mock('../topology/elk', () => ({ elk: { layout: (g: never) => engine.current!.layout(g) } }));

type N = Graph['nodes'][number];
const n = (over: Partial<N> & Pick<N, 'id' | 'kind' | 'label'>): N => ({ detail: '', status: 'ok', count: 0, link: null, drill: null, ...over });

const GRAPH: Graph = {
  view: 'node', focus: '', group: '', title: 'Nodes and the VMs on them', state: 'ok', message: '', totalObjects: 1669, hiddenEmpty: 0, grouped: true,
  notes: ['337 VMs are not on a node (stopped, or not placed yet), so this view does not draw them.'],
  nodes: [
    n({ id: 'node:node-1', kind: 'node', label: 'node-1', detail: '40 VMs', status: 'ok', link: { table: 'nodes', filters: ['name:eq:node-1'] }, drill: { view: 'node', focus: 'node-1' } }),
    n({ id: 'group:node:node-1/prod', kind: 'group', label: 'prod', detail: '38 VMs', status: 'error', count: 38, link: { table: 'vms', filters: ['node:eq:node-1', 'namespace:eq:prod'] }, drill: { view: 'node', focus: 'node-1', group: 'prod' } }),
    n({ id: 'vm:dev/web-01', kind: 'vm', label: 'dev/web-01', detail: 'Running', link: { table: 'vms', filters: ['namespace:eq:dev', 'name:eq:web-01'] }, drill: { view: 'vm', focus: 'dev/web-01' } }),
    n({ id: 'more:node:node-1', kind: 'more', label: '+2 more VMs', detail: 'not drawn here', status: 'unknown', count: 2, link: { table: 'vms', filters: ['node:eq:node-1'] }, drill: { view: 'node', focus: 'node-1' } }),
  ],
  edges: [
    { id: 'a', source: 'node:node-1', target: 'group:node:node-1/prod', label: '' },
    { id: 'b', source: 'node:node-1', target: 'vm:dev/web-01', label: '' },
    { id: 'c', source: 'node:node-1', target: 'more:node:node-1', label: '' },
  ],
};

let calls: string[];
function serve(make: (url: URL) => Graph | Response) {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request) => {
      calls.push(input.url.replace(window.location.origin, ''));
      const out = make(new URL(input.url));
      return out instanceof Response ? out : new Response(JSON.stringify(out), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
}

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  globalThis.DOMMatrixReadOnly ??= class {
    m22 = 1;
  } as unknown as typeof DOMMatrixReadOnly;
  engine.current = new ELK();
  window.history.replaceState(null, '', '/topology');
  serve(() => GRAPH);
});

const diagram = () => screen.findByRole('region', { name: /Topology diagram/ });
const nodeBox = async (label: RegExp) => within(await diagram()).findByRole('group', { name: label });

describe('the topology view', () => {
  it('asks for the view the address names, with its focus and group, and says how many objects it holds', async () => {
    window.history.replaceState(null, '', '/topology?view=node&focus=node-1&group=prod');
    render(<Topology version={0} />);
    await diagram();
    expect(calls).toContain('/api/v1/topology/node?focus=node-1&group=prod');
    expect(screen.getByText(/Showing 4 of 1669 objects/)).toBeInTheDocument();
  });

  it('says what the view leaves out, and that some boxes stand for several objects', async () => {
    render(<Topology version={0} />);
    expect(await screen.findByText(/337 VMs are not on a node/)).toBeInTheDocument();
    expect(screen.getByText(/Grouped: a box can stand for several objects/)).toBeInTheDocument();
  });

  it('draws one box for each node of the graph, named for what it is', async () => {
    render(<Topology version={0} />);
    expect(await nodeBox(/Node node-1/)).toBeInTheDocument();
    expect(await nodeBox(/Group prod, 38 VMs/)).toBeInTheDocument();
    expect(await nodeBox(/VM dev\/web-01, Running/)).toBeInTheDocument();
    expect(await nodeBox(/\+2 more VMs/)).toBeInTheDocument();
  });

  it('draws an object only the cluster\'s object graph names with its Kubernetes kind, and says the graph was used', async () => {
    window.history.replaceState(null, '', '/topology?view=vm&focus=dev%2Fweb-01');
    serve(() => ({
      ...GRAPH,
      view: 'vm',
      focus: 'dev/web-01',
      grouped: false,
      totalObjects: 2,
      notes: ["2 objects were read from the cluster's object graph and added to what the VM's spec names; a line labelled depends on is the graph's own."],
      objectGraph: { state: 'ok', reason: '', added: 2 },
      nodes: [
        n({ id: 'vm:dev/web-01', kind: 'vm', label: 'dev/web-01', detail: 'Running', link: { table: 'vms', filters: ['name:eq:web-01'] } }),
        n({ id: 'obj:Pod:dev/virt-launcher-web-01-x7k2p', kind: 'object', label: 'dev/virt-launcher-web-01-x7k2p', detail: 'Pod', status: 'neutral' }),
      ],
      edges: [{ id: 'e', source: 'vm:dev/web-01', target: 'obj:Pod:dev/virt-launcher-web-01-x7k2p', label: 'depends on' }],
    }));
    render(<Topology version={0} />);
    expect(await nodeBox(/Other object dev\/virt-launcher-web-01-x7k2p, Pod/)).toBeInTheDocument();
    expect(screen.getByText(/read from the cluster's object graph/)).toBeInTheDocument();
  });

  it('shows the colour of a box as a word as well, so colour is never the only signal', async () => {
    render(<Topology version={0} />);
    const group = await nodeBox(/Group prod/);
    expect(within(group).getByText('Problem')).toBeInTheDocument();
    expect(within(await nodeBox(/\+2 more/)).getByText('Not known')).toBeInTheDocument();
  });

  it('opens the table filtered to what a box stands for when it is double-clicked', async () => {
    render(<Topology version={0} />);
    fireEvent.doubleClick(await nodeBox(/Group prod/));
    expect(window.location.pathname + window.location.search).toBe('/vms?filter=node:eq:node-1&filter=namespace:eq:prod');
  });

  it('a click on a group drills into it, and a click on a VM only selects it', async () => {
    render(<Topology version={0} />);
    fireEvent.click(await nodeBox(/VM dev\/web-01/));
    expect(window.location.search).toBe('');
    const panel = screen.getByRole('region', { name: 'Selected object' });
    expect(within(panel).getByText('dev/web-01')).toBeInTheDocument();
    fireEvent.click(await nodeBox(/Group prod/));
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe('/topology?view=node&focus=node-1&group=prod'));
  });

  it('can be worked from the keyboard: Enter selects a box, and the panel opens the table or the view inside', async () => {
    const user = userEvent.setup();
    render(<Topology version={0} />);
    const vm = await nodeBox(/VM dev\/web-01/);
    vm.focus();
    await user.keyboard('{Enter}');
    const panel = screen.getByRole('region', { name: 'Selected object' });
    await user.click(within(panel).getByRole('link', { name: 'Open in the table' }));
    expect(window.location.pathname + window.location.search).toBe('/vms?filter=namespace:eq:dev&filter=name:eq:web-01');
  });

  it('the panel offers the dependencies of a VM', async () => {
    const user = userEvent.setup();
    render(<Topology version={0} />);
    (await nodeBox(/VM dev\/web-01/)).focus();
    await user.keyboard('{Enter}');
    const panel = screen.getByRole('region', { name: 'Selected object' });
    await user.click(within(panel).getByRole('link', { name: 'Show what this VM depends on' }));
    expect(window.location.pathname + window.location.search).toBe('/topology?view=vm&focus=dev%2Fweb-01');
  });

  it('Escape clears the selection', async () => {
    const user = userEvent.setup();
    render(<Topology version={0} />);
    (await nodeBox(/VM dev\/web-01/)).focus();
    await user.keyboard('{Enter}');
    expect(screen.getByRole('region', { name: 'Selected object' })).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('region', { name: 'Selected object' })).not.toBeInTheDocument();
  });

  it('has a table of the same objects, each with real links to its table and its inside', async () => {
    const user = userEvent.setup();
    render(<Topology version={0} />);
    await diagram();
    await user.click(screen.getByRole('tab', { name: 'Table' }));
    const table = screen.getByRole('table', { name: 'Objects in this view' });
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows).toHaveLength(GRAPH.nodes.length);
    const group = within(table).getByRole('row', { name: /prod/ });
    expect(within(group).getByRole('link', { name: 'Open in the table' })).toHaveAttribute('href', '/vms?filter=node:eq:node-1&filter=namespace:eq:prod');
    expect(within(group).getByRole('link', { name: 'Show what is inside' })).toHaveAttribute('href', '/topology?view=node&focus=node-1&group=prod');
    expect(within(group).getByText('Problem')).toBeInTheDocument();
    expect(within(group).getByText('node-1')).toBeInTheDocument(); // what it hangs from
  });

  it('draws nothing and says why when the view cannot be read, never an empty cluster', async () => {
    serve(() => ({ ...GRAPH, state: 'refused', message: 'The Nodes table cannot be read, so this view cannot be drawn.', nodes: [], edges: [], notes: [], totalObjects: 0, grouped: false }));
    render(<Topology version={0} />);
    expect(await screen.findByText(/The Nodes table cannot be read/)).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: /Topology diagram/ })).not.toBeInTheDocument();
  });

  it('says so when the answer could not be read, never an empty diagram', async () => {
    serve(() => new Response(JSON.stringify({ error: 'The inventory is not loaded.' }), { status: 503, headers: { 'Content-Type': 'application/json' } }));
    render(<Topology version={0} />);
    expect(await screen.findByText(/could not be read/)).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: /Topology diagram/ })).not.toBeInTheDocument();
  });

  it('says a graph with no objects is empty, which is not a failure', async () => {
    serve(() => ({ ...GRAPH, nodes: [], edges: [], notes: [], totalObjects: 0, grouped: false }));
    render(<Topology version={0} />);
    expect(await screen.findByText('There is nothing to draw in this view.')).toBeInTheDocument();
  });

  it('changing the view changes the address and asks again', async () => {
    const user = userEvent.setup();
    render(<Topology version={0} />);
    await diagram();
    await user.selectOptions(screen.getByLabelText('View'), 'storage');
    expect(window.location.search).toBe('?view=storage');
    await waitFor(() => expect(calls).toContain('/api/v1/topology/storage'));
  });

  it('the VM view asks which VM, and shows its dependencies', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/topology?view=vm');
    render(<Topology version={0} />);
    expect(await screen.findByText(/Choose a VM/)).toBeInTheDocument();
    expect(calls.filter((c) => c.includes('/topology/vm'))).toEqual([]);
    await user.type(screen.getByLabelText('VM (namespace/name)'), 'dev/web-01');
    await user.click(screen.getByRole('button', { name: 'Show dependencies' }));
    expect(window.location.search).toBe('?view=vm&focus=dev%2Fweb-01');
    await waitFor(() => expect(calls).toContain('/api/v1/topology/vm?focus=dev%2Fweb-01'));
  });

  it('a VM that is not in the inventory is an empty state that asks again, not a red error', async () => {
    window.history.replaceState(null, '', '/topology?view=vm&focus=vms%2Fns-23');
    serve(() => new Response(JSON.stringify({ error: 'Nothing like that is in your inventory.' }), { status: 404, headers: { 'Content-Type': 'application/json' } }));
    const { container } = render(<Topology version={0} />);
    expect(await screen.findByText(/No VM named vms\/ns-23 is in your inventory/)).toBeInTheDocument();
    expect(screen.queryByText(/could not be read/)).not.toBeInTheDocument();
    expect(container.querySelector('.cds--inline-notification--error')).toBeNull();
    expect(screen.getByLabelText('VM (namespace/name)')).toHaveValue('vms/ns-23');
  });

  it('an answer that is not a missing VM is still an error', async () => {
    window.history.replaceState(null, '', '/topology?view=vm&focus=dev%2Fweb-01');
    serve(() => new Response(JSON.stringify({ error: 'The inventory is not loaded.' }), { status: 503, headers: { 'Content-Type': 'application/json' } }));
    render(<Topology version={0} />);
    expect(await screen.findByText(/could not be read/)).toBeInTheDocument();
  });

  it('a focus has a way back to the whole view', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/topology?view=node&focus=node-1&group=prod');
    render(<Topology version={0} />);
    await diagram();
    const crumbs = screen.getByRole('navigation', { name: 'Where you are' });
    expect(within(crumbs).getByText('prod')).toBeInTheDocument();
    await user.click(within(crumbs).getByRole('link', { name: 'node-1' }));
    expect(window.location.search).toBe('?view=node&focus=node-1');
    await user.click(within(screen.getByRole('navigation', { name: 'Where you are' })).getByRole('link', { name: 'All of this view' }));
    expect(window.location.search).toBe('?view=node');
  });

  it('takes the old diagram away at once when a group is opened, instead of drawing it under the new address', async () => {
    let release: () => void = () => {};
    const slow = new Promise<void>((r) => (release = r));
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request) => {
        const u = new URL(input.url);
        if (u.searchParams.get('group')) await slow;
        const out = u.searchParams.get('group') ? { ...GRAPH, group: 'prod', nodes: GRAPH.nodes.slice(0, 2), edges: [], totalObjects: 2, grouped: false } : GRAPH;
        return new Response(JSON.stringify(out), { status: 200, headers: { 'Content-Type': 'application/json' } });
      }),
    );
    render(<Topology version={0} />);
    fireEvent.click(await nodeBox(/Group prod/));
    await waitFor(() => expect(window.location.search).toContain('group=prod'));
    expect(screen.queryByRole('region', { name: /Topology diagram/ })).not.toBeInTheDocument();
    release();
    expect(await screen.findByRole('region', { name: /Topology diagram of 2 objects/ })).toBeInTheDocument();
  });

  it('reads again when the inventory is refreshed', async () => {
    const { rerender } = render(<Topology version={0} />);
    await diagram();
    const before = calls.length;
    rerender(<Topology version={1} />);
    await waitFor(() => expect(calls.length).toBeGreaterThan(before));
  });

  it('a refresh that changes nothing does not lay out again, flash the loading text or lose the selection', async () => {
    const layout = vi.fn((g: unknown) => new ELK().layout(g as never));
    engine.current = { layout };
    const { rerender } = render(<Topology version={0} />);
    const region = await diagram();
    fireEvent.click(await nodeBox(/VM dev\/web-01/));
    const before = calls.length;
    rerender(<Topology version={1} />);
    await waitFor(() => expect(calls.length).toBeGreaterThan(before));
    expect(screen.queryByText(/Laying out/)).not.toBeInTheDocument();
    expect(await diagram()).toBe(region);
    expect(layout).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('region', { name: 'Selected object' })).toBeInTheDocument();
  });

  it('a refresh that changes the graph keeps the diagram and the selection on screen while the new layout is worked out', async () => {
    let calls2 = 0;
    let finish: () => void = () => {};
    engine.current = {
      layout: (g) => {
        calls2++;
        const done = new ELK().layout(g);
        return calls2 === 1 ? done : new Promise((r) => (finish = () => r(done)));
      },
    };
    const { rerender } = render(<Topology version={0} />);
    const region = await diagram();
    fireEvent.click(await nodeBox(/VM dev\/web-01/));
    const bigger = { ...GRAPH, totalObjects: 1670, nodes: [...GRAPH.nodes, n({ id: 'vm:dev/new', kind: 'vm', label: 'dev/new', detail: 'Running' })] };
    serve(() => bigger);
    rerender(<Topology version={1} />);
    await waitFor(() => expect(calls2).toBe(2));
    expect(screen.queryByText(/Laying out/)).not.toBeInTheDocument();
    expect(screen.getByRole('region', { name: /Topology diagram of 4 objects/ })).toBe(region);
    finish();
    expect(await screen.findByRole('region', { name: /Topology diagram of 5 objects/ })).toBe(region);
    expect(screen.getByRole('region', { name: 'Selected object' })).toBeInTheDocument();
  });

  it('hands the whole graph to the layout engine once, not once for each box', async () => {
    const layout = vi.fn((g: unknown) => new ELK().layout(g as never));
    engine.current = { layout };
    render(<Topology version={0} />);
    await diagram();
    expect(layout).toHaveBeenCalledTimes(1);
    const sent = layout.mock.calls[0][0] as { children: unknown[] };
    expect(sent.children).toHaveLength(GRAPH.nodes.length);
  });

  it('says it is laying out while the engine works, and does not freeze the page', async () => {
    let finish: (v: unknown) => void = () => {};
    engine.current = { layout: (g) => new Promise((r) => (finish = (v) => r(v ?? new ELK().layout(g)))) };
    render(<Topology version={0} />);
    expect(await screen.findByText(/Laying out 4 objects/)).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: /Topology diagram/ })).not.toBeInTheDocument();
    finish(undefined);
    await diagram();
  });

  describe('the overview and its empty storage classes', () => {
    const OVERVIEW: Graph = {
      ...GRAPH, view: 'overview', title: 'The cluster at a glance', totalObjects: 2, hiddenEmpty: 35, grouped: false, notes: [],
      nodes: [GRAPH.nodes[0], n({ id: 'sc:fast', kind: 'storageClass', label: 'fast', detail: '3 claims', status: 'neutral', drill: { view: 'storage', focus: 'fast' } })],
      edges: [],
    };
    const withEmpty: Graph = {
      ...OVERVIEW, totalObjects: 3, hiddenEmpty: 0,
      nodes: [...OVERVIEW.nodes, n({ id: 'sc:idle', kind: 'storageClass', label: 'idle', detail: '0 claims', status: 'neutral', drill: { view: 'storage', focus: 'idle' } })],
    };

    it('says how many storage classes with no claims are hidden, and shows them when asked', async () => {
      serve((url) => (url.searchParams.get('showEmpty') === 'true' ? withEmpty : OVERVIEW));
      render(<Topology version={0} />);
      expect(await screen.findByText(/35 storage classes with no claims are hidden/)).toBeInTheDocument();
      expect(screen.getByText(/Showing 2 of 2 objects/)).toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: 'Show them' }));
      expect(await screen.findByText(/Showing 3 of 3 objects/)).toBeInTheDocument();
      expect(calls).toContain('/api/v1/topology/overview?showEmpty=true');
      expect(screen.queryByText(/are hidden/)).not.toBeInTheDocument();
    });

    it('hides them again on request', async () => {
      serve((url) => (url.searchParams.get('showEmpty') === 'true' ? withEmpty : OVERVIEW));
      render(<Topology version={0} />);
      await userEvent.click(await screen.findByRole('button', { name: 'Show them' }));
      await userEvent.click(await screen.findByRole('button', { name: 'Hide them' }));
      expect(await screen.findByText(/35 storage classes with no claims are hidden/)).toBeInTheDocument();
    });

    it('says one storage class, not one storage classes', async () => {
      serve(() => ({ ...OVERVIEW, hiddenEmpty: 1 }));
      render(<Topology version={0} />);
      expect(await screen.findByText(/1 storage class with no claims is hidden/)).toBeInTheDocument();
    });

    it('offers no control when no storage class is empty', async () => {
      serve(() => ({ ...OVERVIEW, hiddenEmpty: 0 }));
      render(<Topology version={0} />);
      await screen.findByText(/Showing 2 of 2 objects/);
      expect(screen.queryByRole('button', { name: /Show them|Hide them/ })).not.toBeInTheDocument();
    });
  });
});
