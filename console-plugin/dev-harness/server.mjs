// Serves the harness page and forwards the console proxy's path to `virtlens serve`, as the console and the
// plugin pod's nginx do in a cluster. Standard library only. Loopback only.
//
//   node server.mjs [port] [back end]      defaults: 11731 http://127.0.0.1:11730
import { createReadStream, existsSync, statSync } from 'node:fs';
import { request, createServer } from 'node:http';
import { extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';

const port = Number(process.argv[2] ?? process.env.HARNESS_PORT ?? 11731);
const backEnd = new URL(process.argv[3] ?? process.env.HARNESS_BACKEND ?? 'http://127.0.0.1:11730');
const PROXY = '/api/proxy/plugin/virtlens/backend';
const dist = fileURLToPath(new URL('./dist/', import.meta.url));
// PatternFly's style sheet and its fonts, of the version the console ships (package.json).
const patternfly = fileURLToPath(new URL('./node_modules/@patternfly/patternfly/', import.meta.url));

const TYPES = { '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2', '.woff': 'font/woff', '.ttf': 'font/ttf', '.svg': 'image/svg+xml', '.png': 'image/png', '.html': 'text/html' };

const PAGE = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>VirtLens plugin harness</title>
<link rel="stylesheet" href="/pf/patternfly.css"><link rel="stylesheet" href="/pf/patternfly-addons.css"></head>
<body><div id="root" style="height:100vh"></div><script src="/harness.js"></script></body>
</html>`;

function forward(req, res) {
  const out = request(
    { host: backEnd.hostname, port: backEnd.port, method: req.method, path: req.url.slice(PROXY.length) || '/', headers: { ...req.headers, host: backEnd.host } },
    (answer) => {
      res.writeHead(answer.statusCode ?? 502, answer.headers);
      answer.pipe(res);
    },
  );
  out.on('error', (e) => {
    res.writeHead(502, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ error: `The harness could not reach virtlens serve at ${backEnd.origin}: ${e.message}` }));
  });
  req.pipe(out);
}

createServer((req, res) => {
  const path = new URL(req.url, 'http://x').pathname;
  if (path.startsWith(`${PROXY}/`)) return forward(req, res);
  const [root, rest] = path.startsWith('/pf/') ? [patternfly, path.slice(4)] : [dist, path];
  const file = normalize(join(root, rest));
  if (file.startsWith(root) && existsSync(file) && statSync(file).isFile()) {
    res.writeHead(200, { 'content-type': TYPES[extname(file)] ?? 'application/octet-stream' });
    return createReadStream(file).pipe(res);
  }
  res.writeHead(200, { 'content-type': 'text/html' });
  res.end(PAGE);
}).listen(port, '127.0.0.1', () => process.stdout.write(`harness on http://127.0.0.1:${port}, back end ${backEnd.origin}\n`));
