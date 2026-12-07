import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route, useLocation } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from '../api/client';
import SearchBox from './SearchBox';
import VirtLensPage from './VirtLensPage';
import { recordedRows, recordedTables } from '../test-utils';

// Table ids are the API's: the hits are written from the recorded list, never from a name typed here.
const [first, second] = recordedTables.map((t) => t.id);
const HREF_A = `/${first}?filter=name:eq:web-01&filter=namespace:eq:prod`;
const HREF_B = `/${first}?filter=labels:eq:app=web`;

const fetchJSON = jest.mocked(consoleFetchJSON);

const answer = {
  total: 7,
  truncated: true,
  groups: [
    {
      table: first,
      title: 'Virtual machines',
      total: 3,
      hits: [
        { column: 'name', label: 'Name', value: 'web-01', rows: 1, href: HREF_A, vm: 'prod/web-01' },
        { column: 'labels', label: 'Labels', value: 'app=web', rows: 4, href: HREF_B },
      ],
    },
    { table: second, title: 'Network interfaces', total: 4, hits: [{ column: 'mac', label: 'MAC address', value: '52:54:00:aa:bb:cc', rows: 1, href: `/${second}?filter=mac:eq:52:54:00:aa:bb:cc` }] },
  ],
};

const Where = () => <div data-testid="where">{useLocation().pathname + useLocation().search}</div>;

const searched: string[] = [];
function serve(reply: unknown | (() => Promise<unknown>)) {
  searched.length = 0;
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const path = url.slice(API_BASE.length);
    if (path.startsWith('/api/v1/search')) {
      searched.push(path);
      return typeof reply === 'function' ? (reply as () => Promise<unknown>)() : Promise.resolve(reply);
    }
    if (path === '/api/v1/tables') return Promise.resolve({ tables: recordedTables });
    return Promise.resolve(recordedRows[decodeURIComponent(path.split('?')[0].replace('/api/v1/tables/', ''))]);
  });
}

const renderBox = () =>
  render(
    <MemoryRouter>
      <SearchBox />
      <Where />
    </MemoryRouter>,
  );
const type = async (text: string) => {
  await userEvent.type(screen.getByRole('textbox', { name: 'Search every table' }), `${text}{enter}`);
};

describe('search in the console', () => {
  it('asks the back end for the text and lists the hits by table with what matched and how many rows share it', async () => {
    serve(answer);
    renderBox();
    await type('web');
    expect(searched).toEqual(['/api/v1/search?q=web']);
    const vms = await screen.findByRole('group', { name: /Virtual machines/ });
    expect(within(vms).getAllByRole('link').map((l) => l.textContent)).toEqual(['web-01Name', 'app=webLabels · 4 rows']);
    expect(screen.getByRole('group', { name: /Network interfaces/ })).toBeInTheDocument();
    expect(screen.getByText('Showing the best 3 of 7. Narrow the search to see the rest.')).toBeInTheDocument();
  });

  it('opens a hit on the plugin page of its table, with the filter the back end wrote, without leaving the console', async () => {
    serve(answer);
    renderBox();
    await type('web');
    const link = await screen.findByRole('link', { name: /web-01/ });
    expect(link).toHaveAttribute('href', `/virtlens${HREF_A}`);
    await userEvent.click(link);
    expect(screen.getByTestId('where')).toHaveTextContent(`/virtlens${HREF_A}`);
  });

  it('makes no link of an address that is not a table of this app, and never goes to another site', async () => {
    serve({
      total: 2,
      truncated: false,
      groups: [{ table: first, title: 'Virtual machines', total: 2, hits: [{ column: 'name', label: 'Name', value: 'evil', rows: 1, href: 'https://example.com/x' }, { column: 'name', label: 'Name', value: 'odd', rows: 1, href: '//example.com/x' }] }],
    });
    renderBox();
    await type('evil');
    await screen.findByText('evil');
    expect(screen.queryAllByRole('link')).toHaveLength(0);
  });

  it('does not ask for fewer than two characters, and says so', async () => {
    serve(answer);
    renderBox();
    await type('w');
    expect(searched).toEqual([]);
    expect(screen.getByText('Type at least 2 characters.')).toBeInTheDocument();
  });

  it('says there is no result, and never that nothing exists', async () => {
    serve({ total: 0, truncated: false, groups: [] });
    renderBox();
    await type('zzzz');
    expect(await screen.findByText('No results for “zzzz”.')).toBeInTheDocument();
  });

  it('shows the back end sentence when the search is refused, and the next search works', async () => {
    serve(() => Promise.reject({ response: { status: 429 }, json: { error: 'Too many searches. Try again in a minute.' } }));
    renderBox();
    await type('web');
    expect(await screen.findByText('Too many searches. Try again in a minute.')).toBeInTheDocument();
    serve(answer);
    await userEvent.clear(screen.getByRole('textbox'));
    await type('web');
    expect(await screen.findByRole('group', { name: /Virtual machines/ })).toBeInTheDocument();
    expect(screen.queryByText('Too many searches. Try again in a minute.')).toBeNull();
  });

  it('shows only the answer to the text that was asked last', async () => {
    let first: (v: unknown) => void = () => undefined;
    serve(() => new Promise((r) => (first = r)));
    renderBox();
    await type('web');
    serve({ total: 0, truncated: false, groups: [] });
    await userEvent.clear(screen.getByRole('textbox'));
    await type('db');
    expect(await screen.findByText('No results for “db”.')).toBeInTheDocument();
    first(answer);
    await waitFor(() => expect(screen.queryByRole('group', { name: /Virtual machines/ })).toBeNull());
    expect(screen.getByText('No results for “db”.')).toBeInTheDocument();
  });

  it('has no accessibility violations with results shown', async () => {
    serve(answer);
    const { container } = renderBox();
    await type('web');
    await screen.findByRole('group', { name: /Virtual machines/ });
    expect(await axe(container)).toHaveNoViolations();
  });

  it('is on the inventory page', async () => {
    serve(answer);
    render(
      <MemoryRouter initialEntries={['/virtlens']}>
        <Route path="/virtlens">
          <VirtLensPage />
        </Route>
      </MemoryRouter>,
    );
    expect(await screen.findByRole('textbox', { name: 'Search every table' })).toBeInTheDocument();
  });
});
