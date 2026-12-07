import type { Topology } from '../api/client';

export const NODE_WIDTH = 208;
export const NODE_HEIGHT = 64;

/** The smallest size the diagram opens at: a box's label is 14px, so it is never drawn under about 11px. */
export const READABLE_ZOOM = 0.8;
export const MIN_FRAME_HEIGHT = 384;
export const MAX_FRAME_HEIGHT = 1600;
const FRAME_PADDING = 16;
/** How many boxes with no line make a layout a grid. */
const GRID_AT = 6;

/** Where the diagram opens: its size and place in the frame, and how tall the frame is. */
export interface Fit {
  zoom: number;
  x: number;
  y: number;
  height: number;
}

/**
 * Opens the diagram at the largest size that fits the frame's width, but never under the readable
 * size. The frame is made as tall as the diagram, up to a limit, so that all of it shows at that size
 * without a scroll inside the frame. A diagram too big for that opens at its top left, at the readable
 * size; the person pans it, or presses the fit button to see all of it small.
 */
export function fitDiagram(positions: Map<string, { x: number; y: number }>, frameWidth: number): Fit {
  let width = 0;
  let height = 0;
  for (const p of positions.values()) {
    width = Math.max(width, p.x + NODE_WIDTH);
    height = Math.max(height, p.y + NODE_HEIGHT);
  }
  if (width === 0) return { zoom: 1, x: FRAME_PADDING, y: FRAME_PADDING, height: MIN_FRAME_HEIGHT };
  const zoom = Math.min(1, Math.max(READABLE_ZOOM, (frameWidth - 2 * FRAME_PADDING) / width));
  const shown = width * zoom;
  return {
    zoom,
    x: shown + 2 * FRAME_PADDING <= frameWidth ? (frameWidth - shown) / 2 : FRAME_PADDING,
    y: FRAME_PADDING,
    height: Math.min(MAX_FRAME_HEIGHT, Math.max(MIN_FRAME_HEIGHT, Math.ceil(height * zoom + 2 * FRAME_PADDING))),
  };
}

/** The part of ELK this uses: elkjs in a Web Worker in the browser, the bundled engine in a test. */
export interface Engine {
  layout(graph: never): Promise<unknown>;
}

interface Laid {
  children?: { id: string; x?: number; y?: number }[];
}

/**
 * Places every box of the graph. Boxes run left to right: hubs on the left, what hangs
 * from them to the right. A graph with no lines is packed in rectangles instead, because
 * a layered layout would put every box in one tall column. Lines to boxes that are not
 * in the graph are left out rather than failing the layout.
 */
export async function layoutGraph(graph: Topology, engine: Engine): Promise<Map<string, { x: number; y: number }>> {
  const ids = new Set(graph.nodes.map((n) => n.id));
  const edges = graph.edges.filter((e) => ids.has(e.source) && ids.has(e.target));
  const joined = new Set(edges.flatMap((e) => [e.source, e.target]));
  const alone = graph.nodes.length - joined.size;
  // Separate groups of boxes are put side by side (wide) or one under another (narrow). Many boxes with no
  // line are a grid and want the width; a few groups of boxes, each a hub with what hangs from it, side by
  // side would be wider than the frame at a size that can be read, so they are stacked.
  const aspect = alone >= GRID_AT ? '1.3' : '0.5';
  const request = {
    id: 'root',
    layoutOptions: edges.length
      ? {
          'elk.algorithm': 'layered',
          'elk.direction': 'RIGHT',
          'elk.aspectRatio': aspect,
          'elk.spacing.nodeNode': '12',
          'elk.layered.spacing.nodeNodeBetweenLayers': '96',
          'elk.layered.spacing.edgeNodeBetweenLayers': '24',
        }
      : { 'elk.algorithm': 'rectpacking', 'elk.aspectRatio': '1.6', 'elk.spacing.nodeNode': '12' },
    children: graph.nodes.map((n) => ({ id: n.id, width: NODE_WIDTH, height: NODE_HEIGHT })),
    edges: edges.map((e) => ({ id: e.id, sources: [e.source], targets: [e.target] })),
  };
  const laid = (await engine.layout(request as never)) as Laid;
  const out = new Map<string, { x: number; y: number }>();
  for (const c of laid.children ?? []) out.set(c.id, { x: c.x ?? 0, y: c.y ?? 0 });
  return out;
}
