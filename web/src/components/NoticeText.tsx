const ADDRESS = /https?:\/\/[^\s]+/;

/**
 * A notice's sentence split into what it says and the address it ends in, with
 * the words that introduce the address as the label for it. The address itself
 * is never printed.
 */
export function splitNotice(text: string): { body: string; label: string; href: string } {
  const found = ADDRESS.exec(text);
  if (!found) return { body: text, label: '', href: '' };
  const before = text.slice(0, found.index).replace(/[\s:]+$/, '');
  const cut = before.lastIndexOf('. ');
  const body = cut >= 0 ? before.slice(0, cut + 1) : '';
  const label = cut >= 0 ? before.slice(cut + 2) : before;
  return { body, label: label || 'Read more', href: found[0] };
}
