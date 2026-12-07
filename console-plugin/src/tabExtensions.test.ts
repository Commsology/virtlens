import pkg from '../package.json';
import extensions from '../console-extensions.json';

type Extension = { type: string; properties: Record<string, unknown> };
const tabs = (extensions as Extension[]).filter((e) => e.type === 'console.tab/horizontalNav');
const tabFor = (kind: string) => tabs.find((t) => (t.properties.model as { kind: string }).kind === kind);

describe('the tabs on the console resource pages', () => {
  it('adds one tab to a VirtualMachine page, with the model the console matches it by', () => {
    expect(tabFor('VirtualMachine')?.properties.model).toEqual({ group: 'kubevirt.io', version: 'v1', kind: 'VirtualMachine' });
  });

  it('adds one tab to a Node page, with the core group the console gives its own kinds', () => {
    expect(tabFor('Node')?.properties.model).toEqual({ group: 'core', version: 'v1', kind: 'Node' });
  });

  it('adds exactly these two tabs', () => {
    expect(tabs).toHaveLength(2);
  });

  it('names each tab VirtLens, at its own address, with a message of the plugin namespace', () => {
    for (const t of tabs) {
      expect(t.properties.page).toEqual({ name: '%plugin__virtlens~VirtLens%', href: 'virtlens' });
    }
  });

  it('points each tab at a module the package exposes', () => {
    const exposed = pkg.consolePlugin.exposedModules as Record<string, string>;
    expect(tabs.map((t) => (t.properties.component as { $codeRef: string }).$codeRef).sort()).toEqual(['NodeTab', 'VMTab']);
    expect(exposed.VMTab).toBe('./components/VMTab');
    expect(exposed.NodeTab).toBe('./components/NodeTab');
  });
});
