# Filter a VirtLens table with key:value search tokens

Type words and key:value tokens in the search box of any VirtLens table to filter its rows, and put a minus sign in front of a word or token to exclude rows.

![Filter a VirtLens table with key-value tokens: a diagram of You, Search box, Tokens such as ns:data, Table rows kept, drawn inside Your browser, VirtLens.](images/search-tokens.drawio.svg)

[Download the diagram](images/search-tokens.drawio.svg) to open and edit it in draw.io.

Bold labels show how a search works. Grey frames show the surrounding context.

1. You type text and tokens.
2. VirtLens reads each key and value.
3. The table keeps the matching rows.

## Terms used in this page

- **Token**: a word of the form `key:value`, such as `status:running`. It filters one column.
- **Key**: the column's key, such as `status` or `node`. Each table's manual page gives the key of every column on its "Key" line.
- **Negation**: a minus sign directly in front of a word or token. It keeps the rows that do not match.
- **Hint**: a line titled "Search hint" at the top of the table. It says which part of the search text VirtLens could not use.

## Write a search

The search box of a table says "Search ..., or use key:value and -key:value". The text is cut at spaces. Each part does one of these:

| Part | What it does | Example |
| --- | --- | --- |
| A plain word | Keeps rows where some cell contains the word, without regard to capital letters. Plain words that are next to each other are read as one phrase. | `web 01` |
| A quoted phrase | Keeps rows where some cell contains the phrase, spaces included. | `"web 01"` |
| `key:value` | Keeps rows whose column `key` matches `value`. | `node:worker-1` |
| `-word` or `-key:value` | Keeps rows that do not match. | `-ns:dev` |

Every part must be true for a row to stay, so `status:running node:worker-1 -ns:dev` shows running VMs on `worker-1` that are not in `dev`. The search box and the filters that you set from the column menus work together. A token appears as a filter in the page's address, so a copied address keeps the search.

A value with spaces goes in double quotes: `name:"web 01"`. Inside quotes, write `\"` for a quote and `\\` for a backslash.

## What a token matches

How a token compares depends on the kind of column:

- **A column with a fixed set of values**, such as `status`: the cell must equal the value, without regard to capital letters. Write several values with commas to accept any of them: `status:running,stopped`.
- **A text column**, such as `name` or `node`: the cell must contain the value.
- **A number column**, such as vCPUs: the cell must equal the number. Write `>=4` for at least 4 and `<=4` for at most 4. A column of bytes also takes quantities such as `16Gi`.

`ns` is a short name for the key `namespace`. A cell that VirtLens does not know never matches a token, and it does not match a token with a minus sign either: a missing value is not treated as "not equal". The row leaves the results in both cases. A cell that holds a list, such as the addresses of a VM or its labels, matches when one whole item of the list equals the value.

## When VirtLens cannot use a part

VirtLens never refuses a search because of one bad part. It leaves the part out or searches it as plain text, and the "Search hint" line says which:

- An unknown key, such as `colour:red`, is searched as plain text. The hint lists the keys of this table.
- A column that cannot be searched by key is left out.
- An empty value, such as `status:`, a number column given text, a backslash that is not followed by a comma or backslash, and a quoted phrase with nothing in it are left out.
- A quote that is never closed makes everything after it one quoted value.

A word with more than one colon, such as an address or a time, and a word that starts a URL are plain text and are never read as tokens.

Limits: the text may have at most 512 characters and 20 parts, and a view may carry at most 20 filters. Over the first two, the table answers with an error that names the limit.

## Next steps

- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find a VM in VirtLens by name, address or status](tutorial-find-a-vm.md)
