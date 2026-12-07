import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@patternfly/react-core';
import ExternalLinkAltIcon from '@patternfly/react-icons/dist/js/icons/external-link-alt-icon';
import { API_BASE, getHelp } from '../api/client';
import type { Help, HelpEntry } from '../api/types';
import { useLoad } from '../useLoad';

const CONTENTS = '/docs/';

const isText = (x: unknown): x is string => typeof x === 'string';
const isEntry = (e: unknown): e is HelpEntry => {
  const entry = e as HelpEntry | null;
  // A manual page is under /docs/. An address that is not, from whatever source, is not made into a link.
  return isText(entry?.path) && entry.path.startsWith(CONTENTS) && !entry.path.includes('//') && !entry.path.includes('..') && isText(entry.title);
};
const isGroup = (g: unknown): g is Record<string, HelpEntry> => typeof g === 'object' && g !== null && !Array.isArray(g) && Object.values(g).every(isEntry);
const isHelp = (h: unknown): h is Help => {
  const help = h as Help | null;
  return !!help && isEntry(help.contents) && isGroup(help.tables) && isGroup(help.reports) && isGroup(help.pages) && isGroup(help.pluginPages);
};

export interface HelpLinkProps {
  /** The id of the plugin page in the help map (slugs.json's pluginPages). */
  page: string;
  /** The table the page shows, if it shows one: its reference page is the one to open. */
  table?: string;
  /** The report the page shows, if it shows one. */
  report?: string;
}

/**
 * The Help link of a page of the plugin: opens its manual page in a new tab, through the console's proxy (the
 * same path as the plugin's other calls, with the back end's own address in front). A table or report page opens
 * that table's or report's page; a page the manual does not explain opens the manual's contents, and the name
 * says so, so a link never goes nowhere. Shows nothing until the map has been read.
 */
const HelpLink: FunctionComponent<HelpLinkProps> = ({ page, table, report }) => {
  const { t } = useTranslation('plugin__virtlens');
  const load = useLoad(getHelp, []);
  if (load.state === 'loading') return null;
  const help = load.state === 'ok' && isHelp(load.value) ? load.value : null;
  const entry = (table !== undefined ? help?.tables[table] : undefined) ?? (report !== undefined ? help?.reports[report] : undefined) ?? help?.pluginPages[page] ?? help?.contents;
  const path = entry?.path ?? CONTENTS;
  const label =
    path === CONTENTS ? t('Help: the manual contents (opens in a new tab)') : t('Help: {{title}}, in the manual (opens in a new tab)', { title: entry?.title });
  return (
    <Button
      variant="link"
      isInline
      component="a"
      href={`${API_BASE}${path}`}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={label}
      icon={<ExternalLinkAltIcon />}
      iconPosition="end"
    >
      {t('Help')}
    </Button>
  );
};

export default HelpLink;
