export interface NavItem {
  id: string;
  label: string;
  table?: true; // the item opens a table from the registry, and id is the table id
  report?: true; // the item opens a report: its summary above the table of the same id
  health?: true; // the item opens the Health view
  topology?: true; // the item opens the topology views
  footprint?: true; // the item opens the footprint of VirtLens itself
  checkups?: true; // the item opens the checkups page: its table, and the dialogs that run and delete a checkup when the server allows it
}
export interface NavSection {
  label: string;
  items: NavItem[];
}

const item = (label: string, id = label.toLowerCase().replace(/\s+/g, '-')): NavItem => ({ id, label });

// The groups and order come from docs/architecture.md, "Front end".
export const SECTIONS: NavSection[] = [
  { label: 'Overview', items: [item('Dashboard'), item('Summary'), item('Fleet'), { ...item('Footprint'), footprint: true }] },
  {
    label: 'Inventory',
    items: [
      { ...item('VMs', 'vms'), table: true }, { ...item('Nodes', 'nodes'), table: true }, { ...item('Disks'), table: true },
      { ...item('Network interfaces', 'nics'), table: true }, { ...item('Networks', 'networks'), table: true },
      { ...item('Node network policies', 'nodeNetwork'), table: true }, { ...item('CPU'), table: true },
      { ...item('Memory'), table: true }, { ...item('Node interfaces', 'nodeNics'), table: true }, { ...item('CD-ROMs', 'cdroms'), table: true },
      { ...item('Passed-through devices', 'devices'), table: true }, { ...item('Guest file systems', 'partitions'), table: true }, { ...item('Snapshots', 'snapshots'), table: true },
      { ...item('Orphaned snapshot contents', 'snapshotContents'), table: true }, { ...item('Storage', 'storageClasses'), table: true },
      { ...item('PVCs', 'pvcs'), table: true }, { ...item('DataVolumes', 'dataVolumes'), table: true }, { ...item('Images', 'images'), table: true },
      { ...item('Templates and instance types', 'templates'), table: true }, { ...item('Quotas', 'quotas'), table: true },
      { ...item('Limits', 'limits'), table: true }, { ...item('Migrations', 'migrations'), table: true },
      { ...item('MTV plans', 'mtv'), table: true }, { ...item('Events', 'events'), table: true },
      { ...item('Operators', 'operators'), table: true }, { ...item('Certificates', 'certificates'), table: true }, { ...item('Node failure handling', 'nodeRemediation'), table: true },
    ],
  },
  { label: 'Health', items: [{ ...item('Health'), health: true }] },
  { label: 'Topology', items: [{ ...item('Topology'), topology: true }] },
  {
    label: 'Reports',
    items: [{ ...item('Right-sizing', 'rightsize'), report: true }, { ...item('Licence counts', 'licence'), report: true }, { ...item('Showback'), report: true },
      { ...item('Capacity headroom', 'capacity'), report: true }, { ...item('Node drain readiness', 'drain'), report: true }, { ...item('Drain, VM by VM', 'drainVMs'), table: true },
      { ...item('Backup coverage', 'backups'), report: true }, { ...item('Network policy coverage', 'netPolicies'), report: true }, { ...item('DR and backup status', 'drStatus'), report: true }, { ...item('Who can do what', 'access'), report: true }, { ...item('Checkups'), checkups: true }],
  },
  { label: 'Migration check', items: [item('Migration check')] },
  { label: 'Compare workbooks', items: [item('Compare workbooks')] },
];

export function findItem(id: string): NavItem | undefined {
  return SECTIONS.flatMap((s) => s.items).find((i) => i.id === id);
}
