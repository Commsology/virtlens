import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import Dial from './Dial';

const charts = vi.hoisted(() => ({ renders: [] as { kind: string; data: unknown; options: Record<string, unknown> }[] }));
vi.mock('@carbon/charts-react', () => ({
  GaugeChart: (p: { data: unknown; options: Record<string, unknown> }) => {
    charts.renders.push({ kind: 'gauge', ...p });
    return <div data-testid="gauge" />;
  },
  LineChart: (p: { data: unknown; options: Record<string, unknown> }) => {
    charts.renders.push({ kind: 'line', ...p });
    return <div data-testid="line" />;
  },
}));

beforeEach(() => {
  charts.renders.length = 0;
});

describe('a dial', () => {
  it('shows the value against its capacity as a gauge of the share used', () => {
    render(<Dial id="cpu" label="CPU" unit="cores" value={0.5} max={2} />);
    expect(screen.getByTestId('dial-cpu-value')).toHaveTextContent('0.5 of 2 cores');
    const g = charts.renders.find((r) => r.kind === 'gauge')!;
    expect(g.data).toEqual([{ group: 'value', value: 25 }]);
  });

  it('never animates, so a refresh does not replay it, and keeps the same element when its value changes', () => {
    const { rerender } = render(<Dial id="cpu" label="CPU" unit="cores" value={0.5} max={2} />);
    const el = screen.getByTestId('dial-cpu');
    rerender(<Dial id="cpu" label="CPU" unit="cores" value={1} max={2} />);
    expect(screen.getByTestId('dial-cpu')).toBe(el);
    expect(screen.getByTestId('dial-cpu-value')).toHaveTextContent('1 of 2 cores');
    for (const r of charts.renders) expect(r.options.animations).toBe(false);
  });

  it('shows a dash and the reason, and no gauge, when there is no figure; never 0', () => {
    render(<Dial id="mem" label="Memory" unit="bytes" value={null} max={null} reason="The VM is not running." />);
    expect(screen.getByTestId('dial-mem-value')).toHaveTextContent('–');
    expect(screen.getByTestId('dial-mem-value')).not.toHaveTextContent('0');
    expect(screen.getByText('The VM is not running.')).toBeInTheDocument();
    expect(screen.queryByTestId('gauge')).toBeNull();
  });

  it('shows a figure with no capacity as a number with its unit', () => {
    render(<Dial id="rx" label="Network in" unit="bytes/s" value={1536} max={null} />);
    expect(screen.getByTestId('dial-rx-value')).toHaveTextContent('1.5 KiB/s');
    expect(screen.queryByTestId('gauge')).toBeNull();
  });

  it('draws the series as a line with no animation when it has points', () => {
    render(<Dial id="cpu" label="CPU" unit="cores" value={0.5} max={2} series={[[1, 0.1], [2, 0.2]]} />);
    const l = charts.renders.find((r) => r.kind === 'line')!;
    expect(l.options.animations).toBe(false);
    expect((l.data as unknown[]).length).toBe(2);
  });

  it('shows a percent dial against 100 and an availability dial as a share', () => {
    render(<Dial id="avail" label="Availability (30 days)" unit="percent" value={99.85} max={100} />);
    expect(screen.getByTestId('dial-avail-value')).toHaveTextContent('99.85 %');
  });

  it('leaves the title to the card, so a gauge never prints it a second time', () => {
    render(<Dial id="cpu" label="CPU" unit="cores" value={0.5} max={2} />);
    const g = charts.renders.find((r) => r.kind === 'gauge')!;
    expect(g.options.title).toBe('');
  });

  it('shows a reason that ends in an address as one sentence and a link, and never prints the address', () => {
    const url = 'https://docs.example.test/storing-and-recording-data#configuring-a-persistent-volume-claim';
    render(
      <Dial
        id="avail"
        label="Availability (30 days)"
        unit="percent"
        value={null}
        max={null}
        reason={`Prometheus keeps too little history. Red Hat describes how to add persistent storage: ${url}`}
      />,
    );
    const card = screen.getByTestId('dial-avail');
    expect(card).not.toHaveTextContent('https://');
    expect(card).toHaveTextContent('Prometheus keeps too little history.');
    const link = screen.getByRole('link', { name: 'Red Hat describes how to add persistent storage' });
    expect(link).toHaveAttribute('href', url);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link.getAttribute('rel')).toContain('noopener');
  });
});
