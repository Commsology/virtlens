import { act, render, screen, waitFor, within } from '@testing-library/react';
import { axe } from 'jest-axe';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import ReportsCard from './ReportsCard';
import { bareText } from '../test-layout';
import recorded from '../testdata/reports-demo.json';

const fetchJSON = jest.mocked(consoleFetchJSON);

function serve(reply: unknown) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    if (!url.endsWith('/api/v1/reports')) return Promise.reject({ response: { status: 404 } });
    const fail = (reply as { fail?: { status: number } }).fail;
    return fail ? Promise.reject({ response: { status: fail.status } }) : Promise.resolve(reply);
  });
}

const show = () =>
  render(
    <MemoryRouter>
      <ReportsCard />
    </MemoryRouter>,
  );

describe('the reports card', () => {
  it('links to every report the API lists, by its title, in the API order', async () => {
    serve(recorded.list);
    const { container } = show();
    const list = await screen.findByRole('list', { name: 'Reports' });
    const links = within(list).getAllByRole('link');
    expect(links.map((l) => l.textContent)).toEqual(recorded.list.reports.map((r) => r.title));
    recorded.list.reports.forEach((r, i) => expect(links[i]).toHaveAttribute('href', `/virtlens-reports/${r.id}`));
    expect(bareText(container)).toEqual([]);
    expect(await axe(container)).toHaveNoViolations();
  });

  it('shows nothing when the reports cannot be listed: the other cards say why', async () => {
    serve({ fail: { status: 503 } });
    const { container } = show();
    await waitFor(() => expect(fetchJSON).toHaveBeenCalled());
    await act(async () => undefined);
    expect(container).toBeEmptyDOMElement();
  });
});
