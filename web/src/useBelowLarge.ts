import { useEffect, useState } from 'react';

// Carbon's large breakpoint (66rem). Below it the side menu is closed and a table has less than 50rem.
// The window's width is read, not a media query, so that it follows the rem the style sheet uses.
const LARGE_REM = 66;

const isBelowLarge = () => window.innerWidth < LARGE_REM * (parseFloat(getComputedStyle(document.documentElement).fontSize) || 16);

export function useBelowLarge(): boolean {
  const [below, setBelow] = useState(isBelowLarge);
  useEffect(() => {
    const onResize = () => setBelow(isBelowLarge());
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);
  return below;
}
