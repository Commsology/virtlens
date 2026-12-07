import { useRef, useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Badge,
  Button,
  Divider,
  Form,
  FormHelperText,
  HelperText,
  HelperTextItem,
  InputGroup,
  InputGroupItem,
  Menu,
  MenuContainer,
  MenuContent,
  MenuFooter,
  MenuGroup,
  MenuItem,
  MenuItemAction,
  MenuList,
  MenuToggle,
  Stack,
  TextInput,
} from '@patternfly/react-core';
import TrashIcon from '@patternfly/react-icons/dist/js/icons/trash-icon';
import { checkView } from '../api/client';
import type { ViewProblem } from '../api/types';
import { addView, loadViews, MAX_NAME, MAX_VIEWS, persistsViews, removeView } from '../savedViews';
import type { Refusal, SavedView } from '../savedViews';
import type { TableState } from '../tableState';

interface Props {
  tableId: string;
  user: string | null;
  /** The view as the address holds it now. */
  state: TableState;
  /** Opens the table with a view's settings. */
  onApply: (next: TableState) => void;
}

const stateOf = (v: SavedView): TableState => ({ q: v.q, filters: v.filters, sort: v.sort, page: 1, pageSize: v.pageSize, columns: v.columns });

/**
 * The saved views of one table, in a menu of the table's toolbar: apply a saved view, delete one, or save the view on
 * screen under a name. Views are kept in this browser for the signed-in user. The back end checks a view against the
 * tables of this version before it is applied, so one that names a column this version lacks is reported, never
 * partly applied.
 */
const SavedViews: FunctionComponent<Props> = ({ tableId, user, state, onApply }) => {
  const { t } = useTranslation('plugin__virtlens');
  const [open, setOpen] = useState(false);
  const [stored, setStored] = useState(() => loadViews(user));
  const [name, setName] = useState('');
  const [refusal, setRefusal] = useState<Refusal | null>(null);
  const [problems, setProblems] = useState<{ list: ViewProblem[]; error?: string } | null>(null);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const views = stored.views.filter((v) => v.table === tableId);

  const refusalText: Record<Refusal, string> = {
    empty: t('Give the view a name.'),
    too_long: t('A name can have at most {{n}} characters.', { n: MAX_NAME }),
    duplicate: t('A view called "{{name}}" already exists for this table.', { name: name.trim() }),
    limit: t('You can keep at most {{n}} views. Delete one first.', { n: MAX_VIEWS }),
    storage: t('This browser would not keep the view (its storage is blocked or full).'),
  };

  const save = () => {
    const result = addView(user, { name, table: tableId, q: state.q, filters: state.filters, sort: state.sort, columns: state.columns, pageSize: state.pageSize });
    if (!result.ok) return setRefusal(result.reason);
    setRefusal(null);
    setName('');
    setStored(loadViews(user));
  };

  const apply = (v: SavedView) => {
    setProblems(null);
    checkView(tableId, stateOf(v)).then(
      (list) => {
        if (list.length > 0) return setProblems({ list });
        setOpen(false);
        onApply(stateOf(v));
      },
      (e: Error) => setProblems({ list: [], error: e.message }),
    );
  };

  const notes = [
    t('Saves this search, filters, sort, columns and page size in this browser, for you only. It saves no rows.'),
    ...(persistsViews(user) ? [] : [t('VirtLens cannot tell who is signed in, so saved views last until you close this page.')]),
    ...(stored.unreadable === 0
      ? []
      : [stored.unreadable === 1 ? t('1 saved view could not be read and was left out.') : t('{{n}} saved views could not be read and were left out.', { n: stored.unreadable })]),
  ];

  const menu = (
    <Menu ref={menuRef} style={{ width: '22rem' }} onSelect={(_e, id) => views.find((v) => v.name === id) && apply(views.find((v) => v.name === id)!)}>
      <section aria-label={t('Saved views')}>
        <MenuContent maxMenuHeight="16rem">
          <MenuGroup label={t('Saved views of this table')} labelHeadingLevel="h3">
            <MenuList>
              {views.length === 0 ? (
                <MenuItem isDisabled itemId="">
                  {t('No saved views for this table.')}
                </MenuItem>
              ) : (
                views.map((v) => (
                  <MenuItem
                    key={v.name}
                    itemId={v.name}
                    actions={
                      <MenuItemAction
                        icon={<TrashIcon />}
                        actionId="delete"
                        aria-label={t('Delete {{name}}', { name: v.name })}
                        onClick={() => {
                          removeView(user, v.table, v.name);
                          setStored(loadViews(user));
                        }}
                      />
                    }
                  >
                    {v.name}
                  </MenuItem>
                ))
              )}
            </MenuList>
          </MenuGroup>
        </MenuContent>
        <Divider />
        <MenuFooter>
          <Stack hasGutter>
            {problems && (
              <Alert component="h3" variant="danger" isInline isPlain title={t('This view does not fit this version')}>
                {problems.error ?? problems.list.map((p) => p.message).join(' ')}
              </Alert>
            )}
            <Form
              onSubmit={(e) => {
                e.preventDefault();
                save();
              }}
            >
              <InputGroup>
                <InputGroupItem isFill>
                  <TextInput
                    aria-label={t('View name')}
                    placeholder={t('View name')}
                    maxLength={MAX_NAME}
                    value={name}
                    validated={refusal ? 'error' : 'default'}
                    onChange={(_e, v) => {
                      setName(v);
                      setRefusal(null);
                    }}
                  />
                </InputGroupItem>
                <InputGroupItem>
                  <Button type="submit" variant="secondary">
                    {t('Save current view')}
                  </Button>
                </InputGroupItem>
              </InputGroup>
              {refusal && (
                <FormHelperText>
                  <HelperText>
                    <HelperTextItem variant="error">{refusalText[refusal]}</HelperTextItem>
                  </HelperText>
                </FormHelperText>
              )}
            </Form>
            <HelperText>
              {notes.map((n) => (
                <HelperTextItem key={n}>{n}</HelperTextItem>
              ))}
            </HelperText>
          </Stack>
        </MenuFooter>
      </section>
    </Menu>
  );

  return (
    <MenuContainer
      isOpen={open}
      onOpenChange={setOpen}
      menu={menu}
      menuRef={menuRef}
      toggleRef={toggleRef}
      shouldFocusFirstItemOnOpen={false}
      popperProps={{ position: 'end' }}
      toggle={
        <MenuToggle ref={toggleRef} onClick={() => setOpen(!open)} isExpanded={open} badge={views.length > 0 ? <Badge isRead aria-hidden="true">{views.length}</Badge> : undefined}>
          {t('Saved views')}
        </MenuToggle>
      }
    />
  );
};

export default SavedViews;
