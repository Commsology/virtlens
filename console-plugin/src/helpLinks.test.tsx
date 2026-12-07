import { readFileSync } from 'fs';
import { join } from 'path';
import type { ComponentType } from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from './api/client';
import HealthPage from './components/HealthPage';
import NodeTab from './components/NodeTab';
import ReportsPage from './components/ReportsPage';
import VMTab from './components/VMTab';
import VirtLensPage from './components/VirtLensPage';
import { HELP } from './test-help';
import { nodeObject, serveRecorded, vmObject } from './tab-test-utils';
import { recordedHealth, recordedReportList } from './test-utils';

// Every page the plugin adds to the console (a route, or a tab on a page of the console) has a Help link to its
// manual page. The pages are read from console-extensions.json, so a page added there with no Help link fails here,
// and so does one whose id is not in slugs.json's pluginPages (the Go test of the same list says the same from the other side).
const extensions = JSON.parse(readFileSync(join(__dirname, '..', 'console-extensions.json'), 'utf8')) as {
  type: string;
  properties: { path?: string; model?: { kind: string }; component?: { $codeRef: string } };
}[];

const pages = extensions
  .filter((e) => e.type === 'console.page/route' || e.type === 'console.tab/horizontalNav')
  .map((e) => ({
    id: e.type === 'console.page/route' ? (e.properties.path as string).replace(/^\//, '') : `${e.properties.model?.kind.toLowerCase()}-tab`,
    route: e.properties.path,
    code: e.properties.component?.$codeRef as string,
  }));

const components: Record<string, ComponentType<never>> = { VirtLensPage, HealthPage, ReportsPage, VMTab, NodeTab } as never;

const fetchJSON = jest.mocked(consoleFetchJSON);
const serve = () =>
  serveRecorded(fetchJSON, {
    '/api/v1/help': HELP,
    '/api/v1/reports': { reports: recordedReportList },
    '/api/v1/health': recordedHealth,
  });

function show(code: string, route?: string) {
  const Page = components[code] as ComponentType<Record<string, unknown>>;
  if (!Page) throw new Error(`the extensions name ${code}, which this test does not know how to show: add it, with its Help link`);
  const props = code === 'VMTab' ? { obj: vmObject('prod', 'web-01') } : code === 'NodeTab' ? { obj: nodeObject('node-3') } : {};
  return render(
    <MemoryRouter initialEntries={[route ?? '/']}>
      <Route path={route ?? '/'}>
        <Page {...props} />
      </Route>
    </MemoryRouter>,
  );
}

describe('every page of the plugin has a Help link', () => {
  it('reads the pages of the plugin from its extensions', () => {
    expect(pages.map((p) => p.id).sort()).toEqual(['node-tab', 'virtlens', 'virtlens-health', 'virtlens-reports', 'virtualmachine-tab']);
  });

  it.each(pages)('$id: a link to the manual through the console proxy, in a new tab', async ({ id, route, code }) => {
    serve();
    show(code, route);
    const link = await screen.findByRole('link', { name: /^Help: / });
    expect(link).toHaveAttribute('href', expect.stringMatching(new RegExp(`^${API_BASE}/docs/`)));
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(Object.keys(HELP.pluginPages)).toContain(id); // an id slugs.json does not have fails here
  });

  it.each([
    ['virtlens-health', 'HealthPage', '/virtlens-health', 'reference-health-checks'],
    ['node-tab', 'NodeTab', undefined, ''],
    ['virtualmachine-tab', 'VMTab', undefined, ''],
  ])('%s opens the page slugs.json gives it', async (_id, code, route, slug) => {
    serve();
    show(code, route);
    const link = await screen.findByRole('link', { name: /^Help: / });
    expect(link).toHaveAttribute('href', `${API_BASE}/docs/${slug}`);
  });

  it('opens the reference page of the table that the page shows', async () => {
    serve();
    show('VirtLensPage', '/virtlens');
    expect(await screen.findByRole('link', { name: /^Help: Title of table-/ })).toHaveAttribute('href', expect.stringMatching(/\/docs\/table-/));
  });

  it('opens the page of the report that the page shows', async () => {
    serve();
    show('ReportsPage', '/virtlens-reports');
    expect(await screen.findByRole('link', { name: /^Help: Title of report-/ })).toHaveAttribute('href', expect.stringMatching(/\/docs\/report-/));
  });
});
