# Save, import and share a view of a VirtLens table

A saved view keeps a table's search, filters, sort, columns and page size under a name, so you can open the same view again or send it to someone as a link.

![Save, import and share a view of a VirtLens table: a diagram of Table with filters, Saved view, View file, A colleague, drawn inside VirtLens, Your computer.](images/saved-views.drawio.svg)

[Download the diagram](images/saved-views.drawio.svg) to open and edit it in draw.io.

Bold labels show what a view does. Grey frames show the surrounding context.

1. The table holds your filters and columns.
2. Save keeps them as a view.
3. Export writes a view file.
4. A colleague imports the file.

## Terms used in this page

- **View**: one table with the settings that shape it: search text, filters, sort order, visible columns and page size. A view holds no rows.
- **Link**: the web address of the table with the view's settings in it. Opening it shows the view.

## Save a view

1. Shape the table: type a search, add filters, sort, and choose the columns.
2. Choose "Views" in the table's toolbar, then "Save current view...".
3. Type a name and choose "Save".

VirtLens saves the settings in this browser, for you only. It saves no rows, so the view shows the current rows of the cluster each time. The page number is not saved.

A name has at most 60 characters. Two views of one table cannot have names that differ only in capital letters. You can keep at most 50 views in all.

To open a view, choose "Views" and then its name. The table takes the view's settings.

## Where views are kept

Views are kept in the browser's own storage, under the name of the signed-in user. Another person on the same browser does not see them. Another browser, or the same browser after its site data is cleared, does not have them. When nobody is signed in, such as in demo mode, "Views" says "Sign in to keep saved views", and views last only until the page is closed. If the browser blocks or fills its storage, VirtLens says it would not keep the view.

## Share a view

1. Choose "Views", then "Manage views...".
2. In the row of the view, choose "Copy link to" the view.
3. Send the link.

If the browser does not allow copying, the dialog shows the link in a box. Select it and copy it yourself.

The link names the table and the settings. It holds no data and no credential. Whoever opens it must sign in to VirtLens and sees only the rows that their own account may read.

## Import a view

1. Choose "Views", then "Import a view...".
2. Paste the link and type a name.
3. Choose "Import".

VirtLens reads only the table and the settings from the link. It ignores the host, a page number, an open VM and anything else in the address. The server then checks the table and every column, filter and sort against this version of VirtLens. When one does not fit, such as a column that this version lacks, the dialog says "This view does not fit this version" with the reason, and nothing is kept.

## Delete a view

In "Manage views...", choose "Delete" in the row of the view.

## Next steps

- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
