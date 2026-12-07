import { Button, InlineNotification, Layer, MenuButton, MenuItem, MenuItemDivider, Modal, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, TextArea, TextInput } from '@carbon/react';
import { useRef, useState } from 'react';
import { checkView, type ViewProblem } from '../api/views';
import { navigate } from '../router';
import { addView, loadViews, MAX_NAME, persistsViews, removeView, viewFromLink, viewFromState, viewLink, viewSearch, type SavedView } from '../savedViews';
import type { TableState } from '../tableUrl';

type Mode = 'save' | 'import' | 'manage' | null;

/** What the view sets, in a few words, for the manage list. */
function summary(v: SavedView): string {
  const parts = [
    v.q && `search "${v.q}"`,
    v.filters.length > 0 && `${v.filters.length} filter${v.filters.length === 1 ? '' : 's'}`,
    v.sort && `sorted by ${v.sort.split(':')[0]}`,
    v.columns && `${v.columns.length} columns`,
  ].filter(Boolean);
  return parts.length ? parts.join(', ') : 'the whole table';
}

/**
 * The Views menu of a table: apply a saved view, save the current one, import one from a link, manage
 * them. Views live in this browser, per signed-in user. A view is checked by the server before it is
 * applied or kept, so one that names a column this version lacks is reported, never partly applied.
 */
export default function SavedViews({
  tableId,
  user,
  currentState,
  visibleColumns,
  onProblems,
}: {
  tableId: string;
  user: string;
  currentState: () => TableState;
  visibleColumns: string[];
  onProblems: (shown: { name: string; problems: ViewProblem[] } | null) => void;
}) {
  const [stored, setStored] = useState(() => loadViews(user));
  const [mode, setMode] = useState<Mode>(null);
  const [name, setName] = useState('');
  const [link, setLink] = useState('');
  const [nameError, setNameError] = useState('');
  const [linkError, setLinkError] = useState('');
  const [problems, setProblems] = useState<ViewProblem[]>([]);
  const [copied, setCopied] = useState<{ name: string; ok: boolean; link: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const home = useRef<HTMLDivElement>(null);
  const views = stored.views.filter((v) => v.table === tableId);

  const reload = () => setStored(loadViews(user));
  const close = () => {
    setMode(null);
    setName('');
    setLink('');
    setNameError('');
    setLinkError('');
    setProblems([]);
    setCopied(null);
    setTimeout(() => home.current?.querySelector('button')?.focus(), 0);
  };
  const open = (m: Mode) => {
    onProblems(null);
    setMode(m);
  };

  const apply = async (v: SavedView) => {
    onProblems(null);
    try {
      const found = await checkView(v);
      if (found.length > 0) onProblems({ name: v.name, problems: found });
      else navigate(`/${v.table}${viewSearch(v) ? `?${viewSearch(v)}` : ''}`);
    } catch (err) {
      onProblems({ name: v.name, problems: [{ field: 'table', message: err instanceof Error ? err.message : 'The view could not be checked.' }] });
    }
  };

  const save = () => {
    const result = addView(user, viewFromState(name, tableId, currentState(), visibleColumns));
    if (!result.ok) return setNameError(result.reason);
    reload();
    close();
  };

  const importView = async () => {
    setNameError('');
    setLinkError('');
    setProblems([]);
    const read = viewFromLink(link);
    if (!read.ok) return setLinkError(read.reason);
    if (name.trim() === '') return setNameError('Give the view a name.');
    setBusy(true);
    try {
      const found = await checkView(read.view);
      if (found.length > 0) return setProblems(found);
      const result = addView(user, { ...read.view, name });
      if (!result.ok) return setNameError(result.reason);
      reload();
      close();
    } catch (err) {
      setLinkError(err instanceof Error ? err.message : 'The view could not be checked.');
    } finally {
      setBusy(false);
    }
  };

  const copy = async (v: SavedView) => {
    const text = viewLink(window.location.origin, v);
    try {
      await navigator.clipboard.writeText(text);
      setCopied({ name: v.name, ok: true, link: text });
    } catch {
      setCopied({ name: v.name, ok: false, link: text });
    }
  };

  return (
    <div ref={home} className="vl-views">
      <MenuButton label="Views" kind="ghost" menuAlignment="bottom-end">
        {views.map((v) => (
          <MenuItem key={v.name} label={v.name} onClick={() => void apply(v)} />
        ))}
        {views.length > 0 && <MenuItemDivider />}
        <MenuItem label="Save current view…" onClick={() => open('save')} />
        <MenuItem label="Import a view…" onClick={() => open('import')} />
        <MenuItem label="Manage views…" onClick={() => open('manage')} />
        {!persistsViews(user) && <MenuItem label="Sign in to keep saved views" disabled />}
      </MenuButton>
      {mode === 'save' && (
        <Modal open size="sm" modalHeading="Save view" primaryButtonText="Save" secondaryButtonText="Cancel" onRequestClose={close} onRequestSubmit={save}>
          <p className="vl-views-note">Saves this search, filters, sort, columns and page size in this browser, for you only. It saves no rows.</p>
          <TextInput
            id="view-name"
            labelText="Name"
            value={name}
            maxLength={MAX_NAME}
            invalid={nameError !== ''}
            invalidText={nameError}
            onChange={(e) => {
              setName(e.target.value);
              setNameError('');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                save();
              }
            }}
            data-modal-primary-focus
          />
        </Modal>
      )}
      {mode === 'import' && (
        <Modal
          open
          size="sm"
          modalHeading="Import a view"
          primaryButtonText="Import"
          secondaryButtonText="Cancel"
          primaryButtonDisabled={busy}
          onRequestClose={close}
          onRequestSubmit={() => void importView()}
        >
          <p className="vl-views-note">Paste the link of a table someone shared. Only the table and its settings are read; the server checks them against this version before the view is kept.</p>
          <TextArea
            id="view-link"
            labelText="Link"
            rows={3}
            value={link}
            invalid={linkError !== ''}
            invalidText={linkError}
            onChange={(e) => {
              setLink(e.target.value);
              setLinkError('');
            }}
            data-modal-primary-focus
          />
          <TextInput
            id="view-import-name"
            labelText="Name"
            value={name}
            maxLength={MAX_NAME}
            invalid={nameError !== ''}
            invalidText={nameError}
            onChange={(e) => {
              setName(e.target.value);
              setNameError('');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !busy) {
                e.preventDefault();
                void importView();
              }
            }}
          />
          {problems.length > 0 && (
            <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="This view does not fit this version" subtitle={problems.map((p) => p.message).join(' ')} />
          )}
        </Modal>
      )}
      {mode === 'manage' && (
        <Modal open passiveModal size="md" modalHeading="Manage views" onRequestClose={close}>
          {stored.unreadable > 0 && (
            <p className="vl-views-note">{`${stored.unreadable} saved view${stored.unreadable === 1 ? '' : 's'} could not be read and ${stored.unreadable === 1 ? 'was' : 'were'} left out.`}</p>
          )}
          {views.length === 0 ? (
            <p>No saved views for this table.</p>
          ) : (
            // A modal puts its content one layer up, which makes the red Delete text too dim on a table row in the dark theme.
            <Layer level={0}>
            <Table size="sm" aria-label="Saved views of this table">
              <TableHead>
                <TableRow>
                  <TableHeader>Name</TableHeader>
                  <TableHeader>Sets</TableHeader>
                  <TableHeader>Actions</TableHeader>
                </TableRow>
              </TableHead>
              <TableBody>
                {views.map((v) => (
                  <TableRow key={v.name}>
                    <TableCell>{v.name}</TableCell>
                    <TableCell>{summary(v)}</TableCell>
                    <TableCell>
                      <Button kind="ghost" size="sm" aria-label={`Copy link to ${v.name}`} onClick={() => void copy(v)}>
                        Copy link
                      </Button>
                      <Button
                        kind="danger--ghost"
                        size="sm"
                        aria-label={`Delete ${v.name}`}
                        onClick={() => {
                          removeView(user, v.table, v.name);
                          reload();
                        }}
                      >
                        Delete
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            </Layer>
          )}
          <div aria-live="polite">
            {copied?.ok && <p className="vl-views-note">{`Link copied for ${copied.name}.`}</p>}
            {copied && !copied.ok && (
              <>
                <p className="vl-views-note">Could not copy. Select the link below and copy it.</p>
                <TextInput id="view-copy-link" labelText={`Link to ${copied.name}`} readOnly value={copied.link} onFocus={(e) => e.target.select()} />
              </>
            )}
          </div>
        </Modal>
      )}
    </div>
  );
}
