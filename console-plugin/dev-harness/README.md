# Console plugin harness

Draws the console plugin's real pages in a browser, so you can look at them and check their layout without an
OpenShift console. Development only: it is not part of the plugin image (`.dockerignore` leaves it out), and the
plugin's lint, type check and message check do not read it.

What it is made of:

- `src/index.tsx`: a page shaped like the console (masthead, side navigation, main area) with the plugin's
  Inventory tables, Health and Reports pages in it.
- `src/consoleFrames.tsx`: the console's Home > Overview tab, with the plugin's dashboard cards in the columns
  `console-extensions.json` gives them (`/overview`), and a VirtualMachine and a Node page with the VirtLens tab open
  (`/vm-tab` on ns-23/vm-034, `/node-tab` on ibm-worker-001).
- `src/sdk.ts`: the console SDK's two fetch functions over the browser's `fetch`.
- `server.mjs`: serves the page and PatternFly's style sheet, and forwards the console proxy's path
  (`/api/proxy/plugin/virtlens/backend/...`) to `virtlens serve`. Standard library only, loopback only.
- `@patternfly/patternfly` 6.2.3: the style sheet of the version the OpenShift 4.21 console ships. The style
  sheets the PatternFly components import are left out of the bundle, because the installed react-styles can be
  newer than the console's and then draws controls without their borders.
- `shots.spec.ts` and `layout.spec.ts`: Playwright runs that take screenshots and check the layout.

## Run it

On the build server, not the Mac (heavy). From the repository root, with Go and Node 22:

```
go build -o virtlens ./cmd/virtlens
cd console-plugin && npm ci --ignore-scripts
cd dev-harness && npm ci --ignore-scripts && npm run build
npx playwright test layout.spec.ts     # the layout check
npx playwright test shots.spec.ts      # screenshots in out/
```

Playwright starts `virtlens serve --fixture ../../fixtures/lab-2026-11-21.tar.gz` on port 11730 and the harness
on port 11731, and stops both when the run ends. Its Chromium must already be installed
(`npx playwright install chromium` once, where the network allows it).

Settings, all optional: `VIRTLENS_BIN` (the binary), `VIRTLENS_FIXTURE` (the bundle), `VIRTLENS_PORT` and
`HARNESS_PORT`; for the screenshots `SHOTS=vms,health` (pages), `SHOT_WIDTHS=1568,768` and `SHOT_DIR`.

To look at a page by hand, start the two servers yourself and open `http://127.0.0.1:11731/virtlens/vms`; add
`?theme=dark` for the dark theme.

## What the layout check checks

For each page in `pages.ts`, at 1920, 1568, 1280 and 768 px, in the light and dark themes:

- no two controls overlap;
- every column heading shows its whole name;
- the page never scrolls sideways (a wide table scrolls inside its own box);
- a name in the first column of the page's table is one line and, when cut, keeps at least 24 characters.

For the overview cards and the two tabs, also at 1024 px: no two blocks (cards, alerts, tables, headings, text,
buttons) are closer than 8 px; every piece of text is held by a PatternFly component; no card cuts off its contents;
no finding of the overview card takes more than two lines; and overview cards side by side start at one height.

## Screenshots

`shots.spec.ts` writes, per page, width and theme: the first screen (`<page>-<width>-<theme>.png`), the whole page
(`-tall.png`) and, for the VMs table, the Export menu open (`-export.png`), the Saved views menu open
(`-views.png`) and a search across every table (`-search.png`). Look at them at full size.
