import type { MouseEvent } from 'react';
import { useHistory } from 'react-router-dom';

/**
 * A link's click inside the console: a plain click goes to the path without reloading the console; a click with a
 * modifier key or another button is left to the browser, so it can open a new tab.
 */
export function useFollow(): (path: string) => (e: MouseEvent<HTMLElement>) => void {
  const history = useHistory();
  return (path) => (e) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    history.push(path);
  };
}
