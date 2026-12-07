import { API_BASE } from './api/client';
import { formatCell, formatLocalTime } from './format';
import answers from './testdata/vmtab-demo.json';
import { recordedTables } from './test-utils';

// The recorded answers of the routes the VM and node tabs read, from `virtlens serve --demo`,
// by the address after the proxy's prefix. The tables list is the one recorded for the page.
const recorded = answers as unknown as Record<string, unknown>;

export const recordedAnswers: Record<string, unknown> = { ...recorded, '/api/v1/tables': { tables: recordedTables } };

export type Failure = { status: number; json?: { error: string } };

export interface Served {
  /** Every address the code asked for, in order. */
  requested: string[];
}

/**
 * Makes the console's fetch answer from the recorded answers, with the changes given: a value
 * replaces the recorded answer, a Failure makes that request fail as the console's does. An
 * address with no recorded answer fails with 404, so code that asks for something the answers
 * do not hold is seen.
 */
export function serveRecorded(fetchJSON: jest.Mock, changes: Record<string, unknown | Failure> = {}): Served {
  const served: Served = { requested: [] };
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const path = url.slice(API_BASE.length);
    served.requested.push(path);
    const answer = path in changes ? changes[path] : recordedAnswers[path];
    if (answer === undefined) return Promise.reject({ response: { status: 404 }, json: { error: 'No recorded answer.' } });
    const failure = answer as Failure;
    if (typeof failure === 'object' && failure !== null && 'status' in failure && Object.keys(failure).every((k) => k === 'status' || k === 'json')) {
      return Promise.reject({ response: { status: failure.status }, json: failure.json });
    }
    return Promise.resolve(answer);
  });
  return served;
}

/** What the console gives a tab on a VM's page. */
export const vmObject = (namespace: string, name: string) => ({ apiVersion: 'kubevirt.io/v1', kind: 'VirtualMachine', metadata: { namespace, name } });

/** What the console gives a tab on a node's page. */
export const nodeObject = (name: string) => ({ apiVersion: 'v1', kind: 'Node', metadata: { name } });

/** The runs of digits in a text: 2026-11-19 09:00 UTC has 2026, 11, 19, 09 and 00; 1.5 has 1 and 5. */
export const digitRuns = (text: string): string[] => text.match(/\d+/g) ?? [];

/**
 * Every run of digits that a reader may meet because the API sent it: those in the answers
 * themselves and those in the ways a number of the answers is written (binary units, durations,
 * rounded figures, thousands separators, days in a window of seconds).
 */
export function digitsOfAnswers(answers: unknown[]): Set<string> {
  const allowed = new Set<string>();
  const add = (text: string) => digitRuns(text).forEach((d) => allowed.add(d));
  const walk = (value: unknown): void => {
    if (typeof value === 'number') {
      add(String(value));
      add(value.toLocaleString('en-US'));
      add(String(Math.round(value)));
      add(value.toFixed(1));
      add(value.toFixed(2));
      add(String(Math.round(value / 86400)));
      add(formatCell(value, 'bytes'));
      add(formatCell(value, 'duration'));
      add(formatCell(value, 'cores'));
      add(formatCell(value, 'ratio'));
    } else if (typeof value === 'string') {
      add(value);
      if (/^\d{4}-\d\d-\d\dT/.test(value)) {
        add(formatCell(value, 'time'));
        add(formatLocalTime(value));
      }
    } else if (Array.isArray(value)) value.forEach(walk);
    else if (value && typeof value === 'object') Object.values(value).forEach(walk);
  };
  answers.forEach(walk);
  return allowed;
}

/** The runs of digits in a text that no answer accounts for. */
export const unexplainedDigits = (text: string, allowed: Set<string>): string[] => digitRuns(text).filter((d) => !allowed.has(d));

/** The runs of digits in each piece of text on the page, so that neighbouring cells do not run together. */
export function unexplainedDigitsOn(root: HTMLElement, allowed: Set<string>): string[] {
  const found: string[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) found.push(...unexplainedDigits(n.textContent ?? '', allowed));
  return found;
}
