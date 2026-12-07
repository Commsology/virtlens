import { render } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DashboardChart } from '../api/dashboard';
import BarChart from './BarChart';

interface Axis {
  ticks: { values?: number[]; number?: number };
}
interface Options {
  axes: { bottom: Axis; left: Axis };
  grid?: { x?: { numberOfTicks?: number } };
}
const seen: Options[] = [];

vi.mock('@carbon/charts-react', () => {
  const Stub = ({ options }: { options: Options }) => {
    seen.push(options);
    return null;
  };
  return { SimpleBarChart: Stub, GroupedBarChart: Stub };
});
vi.mock('@carbon/charts-react/styles.css', () => ({}));

const counts = (id: string, values: number[], unit?: string): DashboardChart => ({
  id,
  title: id,
  state: 'ok',
  unit,
  points: values.map((value, i) => ({ label: `n-${i}`, value })),
});

const ticksOf = (chart: DashboardChart): Axis['ticks'] => {
  seen.length = 0;
  render(<BarChart chart={chart} theme="g10" />);
  return seen[seen.length - 1]!.axes.bottom.ticks;
};

beforeEach(() => {
  seen.length = 0;
});

describe('the count axis of a bar chart', () => {
  it.each([
    [[1], [0, 1]],
    [[2, 1], [0, 1, 2]],
    [[3, 1], [0, 1, 2, 3]],
    [[5], [0, 1, 2, 3, 4, 5]],
    [[7], [0, 2, 4, 6]],
    [[40, 3], [0, 10, 20, 30, 40]],
    [[0, 0], [0, 1]],
  ])('draws only whole-number ticks for %j', (values, want) => {
    const ticks = ticksOf(counts('vmsPerNode', values));
    expect(ticks.values).toEqual(want);
    expect(ticks.values!.every(Number.isInteger)).toBe(true);
  });

  it.each([[1], [2], [3], [4], [7], [40]])('asks for no more grid lines than the largest value %i, so their steps are whole', (max) => {
    seen.length = 0;
    render(<BarChart chart={counts('vmsPerNode', [max])} theme="g10" />);
    const n = seen[seen.length - 1]!.grid?.x?.numberOfTicks;
    expect(n).toBeGreaterThanOrEqual(1);
    expect(n).toBeLessThanOrEqual(Math.min(5, max));
  });

  it('applies to a grouped chart, using the largest value of any bar', () => {
    const chart: DashboardChart = {
      id: 'g',
      title: 'g',
      state: 'ok',
      unit: 'count',
      points: [
        { label: 'a', group: 'x', value: 2 },
        { label: 'a', group: 'y', value: 3 },
      ],
    };
    expect(ticksOf(chart).values).toEqual([0, 1, 2, 3]);
  });

  it('leaves percent and byte charts on Carbon\'s own ticks', () => {
    for (const unit of ['%', 'bytes']) {
      const ticks = ticksOf(counts('x', [0.5, 1.5], unit));
      expect(ticks.values).toBeUndefined();
      expect(ticks.number).toBe(5);
    }
  });
});
