import { readdirSync, readFileSync, statSync } from 'fs';
import { join } from 'path';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import NodeTab from './components/NodeTab';
import VMTab from './components/VMTab';
import { nodeObject, serveRecorded, vmObject } from './tab-test-utils';

// The plugin pod's nginx forwards only the routes in the chart's one list. A tab that asks for
// anything else would be refused by the pod in a real console and work here, so this reads the
// chart's own list and checks every address the tabs ask for against it.
const chart = join(__dirname, '..', '..', 'deploy', 'helm', 'virtlens');
const walk = (dir: string): string[] => readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : [join(dir, n)]));
const helpers = readFileSync(walk(chart).find((p) => p.endsWith('_helpers.tpl')) as string, 'utf8');
const list = /define "virtlens\.pluginRoutes" -}}\n(.+)\n\{\{- end -\}\}/.exec(helpers)?.[1];
const forwarded = new RegExp(`^/api/v1/(?:${list})$`);

const fetchJSON = jest.mocked(consoleFetchJSON);

describe('the chart forwards every route the tabs read', () => {
  it('has the list to check against', () => {
    expect(list).toBeDefined();
    expect(forwarded.test('/api/v1/tables')).toBe(true);
    expect(forwarded.test('/api/v1/refresh')).toBe(false);
  });

  it('forwards each address the VM tab asks for, with the pod events too', async () => {
    const served = serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <VMTab obj={vmObject('prod', 'web-01')} />
      </MemoryRouter>,
    );
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Include pod events' }));
    await waitFor(() => expect(served.requested.some((p) => p.includes('podEvents'))).toBe(true));
    expect(served.requested.length).toBeGreaterThanOrEqual(5);
    for (const path of served.requested) expect(path.split('?')[0]).toMatch(forwarded);
  });

  it('forwards each address the node tab asks for', async () => {
    const served = serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <NodeTab obj={nodeObject('node-3')} />
      </MemoryRouter>,
    );
    await screen.findByRole('grid', { name: 'Virtual machines' });
    expect(served.requested.length).toBeGreaterThanOrEqual(6);
    for (const path of served.requested) expect(path.split('?')[0]).toMatch(forwarded);
  });
});
