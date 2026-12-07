import ELK from 'elkjs/lib/elk.bundled.js';
import { describe, expect, it } from 'vitest';
import type { Topology } from '../api/client';
import { fitDiagram, layoutGraph, MAX_FRAME_HEIGHT, MIN_FRAME_HEIGHT, NODE_HEIGHT, NODE_WIDTH, READABLE_ZOOM } from './layout';

type N = Topology['nodes'][number];
const node = (id: string, kind = 'vm'): N => ({ id, kind, label: id, detail: '', status: 'ok', count: 0, link: null, drill: null });
const graph = (nodes: N[], edges: Topology['edges']): Topology => ({
  view: 'node', focus: '', group: '', title: '', state: 'ok', message: '', notes: [], totalObjects: nodes.length, hiddenEmpty: 0, grouped: false, nodes, edges,
});

// 6 hubs with 49 leaves each: the size of a full node view.
function big(): Topology {
  const nodes: N[] = [];
  const edges: Topology['edges'] = [];
  for (let h = 0; h < 6; h++) {
    nodes.push(node(`hub${h}`, 'node'));
    for (let l = 0; l < 49; l++) {
      nodes.push(node(`vm${h}-${l}`));
      edges.push({ id: `e${h}-${l}`, source: `hub${h}`, target: `vm${h}-${l}`, label: '' });
    }
  }
  return graph(nodes, edges);
}

describe('laying a graph out with ELK', () => {
  it('gives every node a position, with hubs to the left of what hangs from them', async () => {
    const g = big();
    const at = await layoutGraph(g, new ELK());
    expect(at.size).toBe(g.nodes.length);
    for (const p of at.values()) {
      expect(Number.isFinite(p.x) && Number.isFinite(p.y)).toBe(true);
    }
    for (const e of g.edges) expect(at.get(e.source)!.x).toBeLessThan(at.get(e.target)!.x);
  });

  it('never puts two boxes on top of each other', async () => {
    const g = big();
    const at = await layoutGraph(g, new ELK());
    const boxes = [...at.values()];
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i];
        const b = boxes[j];
        const apart = a.x + NODE_WIDTH <= b.x || b.x + NODE_WIDTH <= a.x || a.y + NODE_HEIGHT <= b.y || b.y + NODE_HEIGHT <= a.y;
        if (!apart) throw new Error(`boxes ${i} and ${j} overlap`);
      }
    }
  });

  it('stacks hubs above each other when side by side would be too wide to read in a frame', async () => {
    const nodes: N[] = [];
    const edges: Topology['edges'] = [];
    for (let h = 0; h < 3; h++) {
      nodes.push(node(`hub${h}`, 'node'));
      for (let l = 0; l < 20; l++) {
        nodes.push(node(`vm${h}-${l}`));
        edges.push({ id: `e${h}-${l}`, source: `hub${h}`, target: `vm${h}-${l}`, label: '' });
      }
    }
    const at = await layoutGraph(graph(nodes, edges), new ELK());
    expect(fitDiagram(at, 1000).zoom).toBeGreaterThan(READABLE_ZOOM);
  });

  it('keeps a wide arrangement when it is readable: a graph of many unconnected boxes is a grid, not a column', async () => {
    const nodes = Array.from({ length: 30 }, (_, i) => node(`a${i}`, 'storageClass'));
    const at = await layoutGraph(graph(nodes, []), new ELK());
    const xs = new Set([...at.values()].map((p) => p.x));
    expect(xs.size).toBeGreaterThan(2);
    expect(fitDiagram(at, 1000).zoom).toBeGreaterThanOrEqual(READABLE_ZOOM);
  });

  it('lays out a graph with no nodes, and with nodes that have no edges', async () => {
    expect((await layoutGraph(graph([], []), new ELK())).size).toBe(0);
    expect((await layoutGraph(graph([node('a'), node('b')], []), new ELK())).size).toBe(2);
  });

  it('ignores an edge that names a node that is not there rather than failing the layout', async () => {
    const at = await layoutGraph(graph([node('a')], [{ id: 'x', source: 'a', target: 'gone', label: '' }]), new ELK());
    expect(at.size).toBe(1);
  });
});

describe('fitting a diagram into its frame at a size that can be read', () => {
  const at = (...xy: [number, number][]) => new Map(xy.map(([x, y], i) => [`n${i}`, { x, y }]));

  it('shows a small diagram at full size, centred, in a frame no smaller than the minimum', () => {
    const f = fitDiagram(at([0, 0], [NODE_WIDTH + 100, 0]), 1000);
    expect(f.zoom).toBe(1);
    expect(f.height).toBe(MIN_FRAME_HEIGHT);
    expect(f.x).toBeGreaterThan(0);
  });

  it('shrinks a wide diagram to the frame width when the text is still readable', () => {
    const w = (1000 - 32) / 0.9;
    const f = fitDiagram(at([0, 0], [w - NODE_WIDTH, 0]), 1000);
    expect(f.zoom).toBeCloseTo(0.9, 5);
    expect(f.zoom).toBeGreaterThanOrEqual(READABLE_ZOOM);
  });

  it('never shrinks below the readable size: a wider diagram runs past the frame and starts at its left edge', () => {
    const f = fitDiagram(at([0, 0], [5000, 0]), 1000);
    expect(f.zoom).toBe(READABLE_ZOOM);
    expect(f.x).toBeLessThanOrEqual(32);
  });

  it('makes the frame as tall as the diagram, so that all of it shows', () => {
    const rows = 14;
    const f = fitDiagram(at(...Array.from({ length: rows }, (_, i): [number, number] => [0, i * (NODE_HEIGHT + 12)])), 1000);
    const content = ((rows - 1) * (NODE_HEIGHT + 12) + NODE_HEIGHT) * f.zoom;
    expect(f.height).toBeGreaterThanOrEqual(content);
    expect(f.height).toBeLessThanOrEqual(MAX_FRAME_HEIGHT);
  });

  it('caps the frame height; a taller diagram starts at its top', () => {
    const f = fitDiagram(at([0, 0], [0, 20000]), 1000);
    expect(f.height).toBe(MAX_FRAME_HEIGHT);
    expect(f.y).toBeLessThanOrEqual(32);
  });

  it('copes with a graph that has no boxes', () => {
    const f = fitDiagram(new Map(), 1000);
    expect(f.zoom).toBe(1);
    expect(f.height).toBe(MIN_FRAME_HEIGHT);
  });
});
