import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import PrometheusStatus from './PrometheusStatus';

describe('PrometheusStatus', () => {
  it('says connected', () => {
    render(<PrometheusStatus metrics={{ state: 'connected' }} />);
    expect(screen.getByTestId('prometheus-status')).toHaveTextContent('Metrics: connected');
  });

  it('says no data and why', () => {
    render(<PrometheusStatus metrics={{ state: 'no_data', reason: 'Prometheus answered but has no kubevirt_vmi_info.' }} />);
    const el = screen.getByTestId('prometheus-status');
    expect(el).toHaveTextContent('Metrics: no data');
    expect(el).toHaveTextContent('Prometheus answered but has no kubevirt_vmi_info.');
  });

  it('says unreachable and why', () => {
    render(<PrometheusStatus metrics={{ state: 'unreachable', reason: 'Prometheus did not answer.' }} />);
    const el = screen.getByTestId('prometheus-status');
    expect(el).toHaveTextContent('Metrics: unreachable');
    expect(el).toHaveTextContent('Prometheus did not answer.');
  });

  it('shows nothing when the server reads no metrics', () => {
    render(<PrometheusStatus metrics={undefined} />);
    expect(screen.queryByTestId('prometheus-status')).toBeNull();
  });

  it('never relies on colour alone: each state has its own words', () => {
    const words = (state: 'connected' | 'no_data' | 'unreachable') => {
      const { unmount } = render(<PrometheusStatus metrics={{ state }} />);
      const text = screen.getByTestId('prometheus-status').textContent;
      unmount();
      return text;
    };
    expect(new Set([words('connected'), words('no_data'), words('unreachable')]).size).toBe(3);
  });
});
