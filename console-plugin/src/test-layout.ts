/**
 * The pieces of text under `root` that no PatternFly component holds: each is drawn as the browser's bare default,
 * not as the console draws text. The page frame (Page, PageSection) does not count as holding text.
 */
export function bareText(root: HTMLElement): string[] {
  const held = (el: Element | null): boolean => {
    for (let e = el; e && e !== root.parentElement; e = e.parentElement) {
      if ([...e.classList].some((c) => c.startsWith('pf-v6-c-') && !c.startsWith('pf-v6-c-page') && !c.includes('__'))) return true;
      if (e.classList.contains('pf-v6-screen-reader')) return true;
    }
    return false;
  };
  const found: string[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const text = (n.textContent ?? '').trim();
    if (text && !held(n.parentElement)) found.push(text.slice(0, 60));
  }
  return found;
}
