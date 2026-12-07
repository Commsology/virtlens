import { useRef, useState } from 'react';
import type { FunctionComponent, MouseEvent, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useHistory } from 'react-router-dom';
import {
  Alert,
  Button,
  Content,
  Flex,
  HelperText,
  HelperTextItem,
  List,
  ListItem,
  Panel,
  PanelMain,
  PanelMainBody,
  SearchInput,
  Spinner,
  Stack,
  StackItem,
  Title,
  Toolbar,
  ToolbarContent,
  ToolbarItem,
} from '@patternfly/react-core';
import TimesIcon from '@patternfly/react-icons/dist/js/icons/times-icon';
import { searchAll } from '../api/client';
import type { SearchResult } from '../api/types';

/** The fewest characters the back end searches for; it answers a shorter text with a 400. */
const MIN_QUERY = 2;

const PAGE = '/virtlens';

// The back end writes a hit's address as the table filtered to the rows that share it, as a path and a query
// The plugin keeps that table under its own page. An address of any other shape is not made into a link.
const TABLE_ADDRESS = /^\/[A-Za-z0-9_-]+(?:\?[^#]*)?$/;

type Answer = { term: string; result?: SearchResult; error?: string };

/**
 * Search across every table, from the page's own box, with the page's actions at the right of the same row. The hits
 * open in a panel under the row; a hit opens the table it was found in, filtered to the rows that share it.
 */
const SearchBox: FunctionComponent<{ actions?: ReactNode }> = ({ actions }) => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const [text, setText] = useState('');
  const [short, setShort] = useState(false);
  const [answer, setAnswer] = useState<Answer | null>(null);
  const [busy, setBusy] = useState(false);
  // Only the answer to the text asked last is shown.
  const latest = useRef(0);

  const run = (value: string) => {
    const term = value.trim();
    const mine = ++latest.current;
    setAnswer(null);
    if ([...term].length < MIN_QUERY) {
      setShort(true);
      setBusy(false);
      return;
    }
    setShort(false);
    setBusy(true);
    searchAll(term).then(
      (result) => {
        if (mine !== latest.current) return;
        setBusy(false);
        setAnswer({ term, result });
      },
      (e: Error) => {
        if (mine !== latest.current) return;
        setBusy(false);
        setAnswer({ term, error: e.message });
      },
    );
  };

  const clear = () => {
    latest.current++;
    setText('');
    setShort(false);
    setBusy(false);
    setAnswer(null);
  };

  const follow = (path: string) => (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    history.push(path);
  };

  const result = answer?.result;
  const shown = result?.groups.reduce((n, g) => n + g.hits.length, 0) ?? 0;
  const open = busy || short || !!answer;
  return (
    <section aria-label={t('Search')}>
      <Toolbar hasNoPadding>
        <ToolbarContent>
          <ToolbarItem style={{ flex: '1 1 auto', maxWidth: '480px' }}>
            <div
              style={{ width: '100%' }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') run(text);
              }}
            >
              <SearchInput
                aria-label={t('Search every table')}
                placeholder={t('Name, IP address, MAC address, node, namespace or label')}
                value={text}
                onChange={(_e, v) => setText(v)}
                onClear={clear}
              />
            </div>
          </ToolbarItem>
          {actions && <ToolbarItem align={{ default: 'alignEnd' }}>{actions}</ToolbarItem>}
        </ToolbarContent>
      </Toolbar>
      {open && (
        <Panel variant="bordered" isScrollable style={{ marginBlockStart: 'var(--pf-t--global--spacer--sm)', maxWidth: '960px' }}>
          <PanelMain maxHeight="24rem">
            <PanelMainBody>
              <Flex justifyContent={{ default: 'justifyContentSpaceBetween' }} alignItems={{ default: 'alignItemsCenter' }} flexWrap={{ default: 'nowrap' }}>
                <Title headingLevel="h2" size="md">
                  {answer ? t('Search results for “{{text}}”', { text: answer.term }) : t('Search')}
                </Title>
                <Button variant="plain" aria-label={t('Close the search results')} icon={<TimesIcon />} onClick={clear} />
              </Flex>
              {short && <HelperText><HelperTextItem>{t('Type at least {{n}} characters.', { n: MIN_QUERY })}</HelperTextItem></HelperText>}
              {busy && <Spinner size="md" aria-label={t('Searching')} />}
              {answer?.error && (
                <Alert component="h3" variant="danger" isInline isPlain title={t('Could not search')}>
                  {answer.error}
                </Alert>
              )}
              {result && result.total === 0 && <Content component="p">{t('No results for “{{text}}”.', { text: answer.term })}</Content>}
              <Stack hasGutter>
                {result?.groups.map((g) => (
                  <StackItem key={g.table}>
                    <div role="group" aria-labelledby={`virtlens-search-${g.table}`}>
                      <Title headingLevel="h3" size="md" id={`virtlens-search-${g.table}`}>{`${g.title} (${g.total})`}</Title>
                      <List isPlain>
                        {g.hits.map((h) => {
                          const path = TABLE_ADDRESS.test(h.href) ? `${PAGE}${h.href}` : null;
                          const where = h.rows > 1 ? `${h.label} · ${t('{{n}} rows', { n: h.rows })}` : h.label;
                          const body = (
                            <>
                              <span>{h.value}</span>
                              <span style={{ color: 'var(--pf-t--global--text--color--subtle)', marginInlineStart: 'var(--pf-t--global--spacer--sm)' }}>{where}</span>
                            </>
                          );
                          return (
                            <ListItem key={`${h.column}\0${h.href}\0${h.value}`}>
                              {path ? (
                                <a href={path} onClick={follow(path)} style={{ textDecoration: 'none' }}>
                                  {body}
                                </a>
                              ) : (
                                body
                              )}
                            </ListItem>
                          );
                        })}
                      </List>
                    </div>
                  </StackItem>
                ))}
              </Stack>
              {result?.truncated && (
                <HelperText>
                  <HelperTextItem>{t('Showing the best {{shown}} of {{total}}. Narrow the search to see the rest.', { shown, total: result.total })}</HelperTextItem>
                </HelperText>
              )}
            </PanelMainBody>
          </PanelMain>
        </Panel>
      )}
    </section>
  );
};

export default SearchBox;
