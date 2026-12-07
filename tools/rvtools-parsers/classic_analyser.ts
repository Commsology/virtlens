// Runs classic_analyser's RVTools parser (src/services/rvtools/parse.ts) on a
// workbook and prints what it reported as one line of JSON. A thrown error is
// reported as an error, as the importer would. Run by
// tools/check-rvtools-parsers.sh on a copy of that repository's src folder.
import { readFileSync } from 'node:fs';
import { parseRVToolsWorkbook } from './src/services/rvtools/parse';

const path = process.argv[2];
try {
  const r = parseRVToolsWorkbook(new Uint8Array(readFileSync(path)));
  console.log(
    JSON.stringify({
      parser: 'classic_analyser',
      success: true,
      errors: [],
      warnings: r.warnings,
      vms: r.guests.length,
      hosts: r.hosts.length,
      disks: r.disks.length,
      datastores: r.datastores.length,
      memory: r.memory.length,
    }),
  );
} catch (e) {
  console.log(JSON.stringify({ parser: 'classic_analyser', success: false, errors: [String(e)], warnings: [] }));
}
