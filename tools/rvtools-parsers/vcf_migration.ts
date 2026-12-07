// Runs vcf_migration's RVTools parser (src/services/parser/excelParser.ts) on a
// workbook and prints what it reported as one line of JSON. Run by
// tools/check-rvtools-parsers.sh on a copy of that repository's src folder.
import { readFileSync } from 'node:fs';
import { parseRVToolsFile } from './src/services/parser/excelParser';

const path = process.argv[2];
const file = new File([readFileSync(path)], path.split('/').pop() as string);
const r = await parseRVToolsFile(file);
console.log(
  JSON.stringify({
    parser: 'vcf_migration',
    success: r.success,
    errors: r.errors,
    warnings: r.warnings,
    vms: r.data?.vInfo.length ?? 0,
    hosts: r.data?.vHost.length ?? 0,
    disks: r.data?.vDisk.length ?? 0,
    nics: r.data?.vNetwork.length ?? 0,
    datastores: r.data?.vDatastore.length ?? 0,
    snapshots: r.data?.vSnapshot.length ?? 0,
  }),
);
