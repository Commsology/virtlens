import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { navigate, useLocation } from './router';

beforeEach(() => window.history.replaceState(null, '', '/'));

describe('router', () => {
  it('follows pushState navigation without a page load', () => {
    const { result } = renderHook(() => useLocation());
    expect(result.current).toEqual({ pathname: '/', search: '' });
    act(() => navigate('/vms?sort=name:asc'));
    expect(result.current).toEqual({ pathname: '/vms', search: '?sort=name:asc' });
    expect(window.location.pathname).toBe('/vms');
  });

  it('replace does not add a history entry', () => {
    const before = window.history.length;
    const { result } = renderHook(() => useLocation());
    act(() => navigate('/vms?page=2', { replace: true }));
    expect(result.current.search).toBe('?page=2');
    expect(window.history.length).toBe(before);
  });

  it('follows the back button', () => {
    const { result } = renderHook(() => useLocation());
    act(() => navigate('/vms'));
    act(() => {
      window.history.replaceState(null, '', '/nodes');
      window.dispatchEvent(new PopStateEvent('popstate'));
    });
    expect(result.current.pathname).toBe('/nodes');
  });
});
