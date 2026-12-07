import { api } from './client';
import { DEFAULT_PAGE_SIZE } from '../tableUrl';
import type { SavedView } from '../savedViews';

export interface ViewProblem {
  field: string;
  message: string;
}

/** Asks the server whether a view still fits the tables of this version. An empty list means it does. */
export async function checkView(view: Omit<SavedView, 'name'>, signal?: AbortSignal): Promise<ViewProblem[]> {
  const res = await api.GET('/api/v1/views/check', {
    params: {
      query: {
        table: view.table,
        ...(view.q && { q: view.q }),
        ...(view.filters.length && { filter: view.filters }),
        ...(view.sort && { sort: view.sort }),
        ...(view.columns && { columns: view.columns.join(',') }),
        ...(view.pageSize !== DEFAULT_PAGE_SIZE && { pageSize: String(view.pageSize) }),
      },
    },
    signal,
  });
  if (!res.data) throw new Error(`The server could not check the view (HTTP ${res.response.status}).`);
  return res.data.problems;
}
