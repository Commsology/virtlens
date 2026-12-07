import ELK from 'elkjs/lib/elk-api';
import ElkWorker from 'elkjs/lib/elk-worker.min.js?worker';

let engine: InstanceType<typeof ELK> | null = null;

/**
 * The layout engine, with its work done in a Web Worker so that laying out three
 * hundred boxes never blocks the page. The worker is started by the first layout,
 * not when the page loads.
 */
export const elk = {
  layout(graph: never): Promise<unknown> {
    engine ??= new ELK({ workerFactory: () => new ElkWorker() });
    return engine.layout(graph);
  },
};
