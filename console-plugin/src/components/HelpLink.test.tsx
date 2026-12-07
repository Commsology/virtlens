import { render, screen } from '@testing-library/react';
import { axe } from 'jest-axe';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from '../api/client';
import { HELP } from '../test-help';
import HelpLink from './HelpLink';

const fetchJSON = jest.mocked(consoleFetchJSON);

function serve(answer: unknown | Error) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) =>
    url === `${API_BASE}/api/v1/help` ? (answer instanceof Error ? Promise.reject(answer) : Promise.resolve(answer)) : Promise.reject({ response: { status: 404 } }),
  );
}

describe('the Help link of the plugin', () => {
  it('opens the manual page of a table through the console proxy, in a new tab, and says so in its name', async () => {
    serve(HELP);
    const [id, { path, title }] = Object.entries(HELP.tables)[0];
    render(
      <main>
        <HelpLink page="virtlens" table={id} />
      </main>,
    );
    const link = await screen.findByRole('link', { name: `Help: ${title}, in the manual (opens in a new tab)` });
    expect(link).toHaveAttribute('href', `${API_BASE}${path}`);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(link).toHaveTextContent('Help');
    expect(await axe(document.body)).toHaveNoViolations();
  });

  it('opens the page of a report, and falls back to the page of the plugin page when the table or report is not in the map', async () => {
    serve(HELP);
    const [id, { path }] = Object.entries(HELP.reports)[0];
    const { rerender } = render(<HelpLink page="virtlens-reports" report={id} />);
    expect(await screen.findByRole('link', { name: /^Help: / })).toHaveAttribute('href', `${API_BASE}${path}`);
    rerender(<HelpLink page="virtlens-reports" report="no-such-report" />);
    expect(await screen.findByRole('link', { name: /Title of reference-reports/ })).toHaveAttribute('href', `${API_BASE}/docs/reference-reports`);
  });

  it('opens the contents, and says so, for a page the manual does not explain or one the map does not know', async () => {
    serve(HELP);
    const { rerender } = render(<HelpLink page="node-tab" />);
    expect(await screen.findByRole('link', { name: 'Help: the manual contents (opens in a new tab)' })).toHaveAttribute('href', `${API_BASE}/docs/`);
    rerender(<HelpLink page="no-such-page" />);
    expect(await screen.findByRole('link', { name: /manual contents/ })).toHaveAttribute('href', `${API_BASE}/docs/`);
  });

  it.each([
    ['the back end does not answer', new Error('down')],
    ['the answer is not a help map', { dashboard: 1 }],
    ['the answer has pages that are not entries', { contents: { path: '/docs/', title: 'x' }, tables: {}, reports: {}, pages: {}, pluginPages: { x: 5 } }],
  ])('opens the contents when %s', async (_name, answer) => {
    serve(answer);
    render(<HelpLink page="virtlens-health" />);
    expect(await screen.findByRole('link', { name: /manual contents/ })).toHaveAttribute('href', `${API_BASE}/docs/`);
  });

  it('shows nothing while the map is read', () => {
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(() => new Promise(() => undefined));
    render(<HelpLink page="virtlens" />);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it.each(['https://elsewhere.example/x', '//elsewhere.example/x', '/api/v1/session', '/docs/../api/v1/session', 'docs/x'])(
    'never makes an address from %s, which is not a page of the manual',
    async (path) => {
      serve({ ...HELP, pluginPages: { virtlens: { path, title: 'Elsewhere' } } });
      render(<HelpLink page="virtlens" />);
      expect(await screen.findByRole('link', { name: /manual contents/ })).toHaveAttribute('href', `${API_BASE}/docs/`);
    },
  );
});
