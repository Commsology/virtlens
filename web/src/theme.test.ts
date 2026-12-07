import { describe, expect, it } from 'vitest';
import { loadChoice, resolveTheme, saveChoice } from './theme';

describe('resolveTheme', () => {
  it('follows the OS when the choice is system', () => {
    expect(resolveTheme('system', true)).toBe('g100');
    expect(resolveTheme('system', false)).toBe('g10');
  });
  it('ignores the OS when pinned', () => {
    expect(resolveTheme('light', true)).toBe('g10');
    expect(resolveTheme('dark', false)).toBe('g100');
  });
});

describe('theme choice storage', () => {
  it('defaults to system', () => {
    expect(loadChoice()).toBe('system');
  });
  it('remembers a pinned choice', () => {
    saveChoice('dark');
    expect(loadChoice()).toBe('dark');
  });
  it('ignores a stored value it does not know', () => {
    localStorage.setItem('virtlens.theme', 'purple');
    expect(loadChoice()).toBe('system');
  });
  it('survives storage that throws', () => {
    const real = Storage.prototype.getItem;
    Storage.prototype.getItem = () => {
      throw new Error('blocked');
    };
    try {
      expect(loadChoice()).toBe('system');
    } finally {
      Storage.prototype.getItem = real;
    }
  });
});
