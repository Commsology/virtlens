import { useState } from 'react';
import type { CSSProperties, FunctionComponent, MouseEvent, Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { useHistory } from 'react-router-dom';
import { MenuToggle, Nav, NavExpandable, NavItem, NavList, Select, SelectGroup, SelectList, SelectOption } from '@patternfly/react-core';
import type { MenuToggleElement } from '@patternfly/react-core';
import { HEALTH_PAGE } from '../catalogue';
import type { ChooserGroup } from '../catalogue';
import { useFollow } from '../useFollow';

export interface TableChooserProps {
  groups: ChooserGroup[];
  /** The path of the page on screen: a table's, a report's or the Health page's. */
  current: string | null;
}

// The chooser sits beside a compact table, so its entries are closer together than the console's own navigation.
const COMPACT = {
  '--pf-v6-c-nav__link--PaddingBlockStart': 'var(--pf-t--global--spacer--xs)',
  '--pf-v6-c-nav__link--PaddingBlockEnd': 'var(--pf-t--global--spacer--xs)',
  paddingBlockStart: 0,
} as CSSProperties;

/**
 * The table chooser beside the table: Health, then each group of tables, collapsed except the group of the one on
 * screen. A person may open any other group; choosing a table opens its page.
 */
export const ChooserNav: FunctionComponent<TableChooserProps> = ({ groups, current }) => {
  const { t } = useTranslation('plugin__virtlens');
  // The console's navigation types the click as a form event; it is the link's mouse click.
  const follow = useFollow();
  return (
    // Keyed by the page, so a group someone opened closes again when they go elsewhere.
    <Nav key={current ?? ''} aria-label={t('Tables and reports')} style={COMPACT}>
      <NavList>
        <NavItem to={HEALTH_PAGE} isActive={current === HEALTH_PAGE} onClick={(e) => follow(HEALTH_PAGE)(e as unknown as MouseEvent<HTMLElement>)}>
          {t('Health')}
        </NavItem>
        {groups.map((g) => {
          const here = g.items.some((i) => i.path === current);
          return (
            <NavExpandable key={g.title} title={g.title || t('Other tables')} groupId={g.title} isActive={here} isExpanded={here}>
              {g.items.map((i) => (
                <NavItem key={i.id} to={i.path} groupId={g.title} itemId={i.id} isActive={i.path === current} onClick={(e) => follow(i.path)(e as unknown as MouseEvent<HTMLElement>)}>
                  {i.title}
                </NavItem>
              ))}
            </NavExpandable>
          );
        })}
      </NavList>
    </Nav>
  );
};

/** The same choice as one grouped list, for a window too narrow to keep the chooser beside the table. */
export const ChooserSelect: FunctionComponent<TableChooserProps> = ({ groups, current }) => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const [open, setOpen] = useState(false);
  const title = current === HEALTH_PAGE ? t('Health') : (groups.flatMap((g) => g.items).find((i) => i.path === current)?.title ?? t('Choose a table'));
  return (
    <Select
      isOpen={open}
      selected={current}
      onOpenChange={setOpen}
      onSelect={(_e, value) => {
        setOpen(false);
        if (typeof value === 'string') history.push(value);
      }}
      isScrollable
      maxMenuHeight="60vh"
      toggle={(ref: Ref<MenuToggleElement>) => (
        <MenuToggle ref={ref} isFullWidth isExpanded={open} onClick={() => setOpen(!open)} aria-label={t('Choose a table or report: {{title}}', { title })}>
          {title}
        </MenuToggle>
      )}
    >
      <SelectList>
        <SelectOption value={HEALTH_PAGE} isSelected={current === HEALTH_PAGE}>
          {t('Health')}
        </SelectOption>
      </SelectList>
      {groups.map((g) => {
        const titleId = `virtlens-chooser-${g.title || 'other'}`;
        return (
          <SelectGroup key={g.title} label={g.title || t('Other tables')} labelHeadingLevel="h3" titleId={titleId} role="group" aria-labelledby={titleId}>
            <SelectList>
              {g.items.map((i) => (
                <SelectOption key={i.id} value={i.path} isSelected={i.path === current}>
                  {i.title}
                </SelectOption>
              ))}
            </SelectList>
          </SelectGroup>
        );
      })}
    </Select>
  );
};
