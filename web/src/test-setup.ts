import '@testing-library/jest-dom/vitest';
import { cleanup, configure } from '@testing-library/react';
import { afterEach } from 'vitest';

// jsdom has no ResizeObserver; Carbon's TextArea creates one.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

// findBy* and waitFor poll until their condition holds, so a longer limit costs nothing when the machine is idle.
// The default 1 s gave up while a loaded machine was still rendering the page, and the test failed on a condition
// that would have held a moment later. The test timeout is raised to match (see vite.config.ts).
configure({ asyncUtilTimeout: 8000 });

afterEach(() => {
  cleanup();
  localStorage.clear();
});
