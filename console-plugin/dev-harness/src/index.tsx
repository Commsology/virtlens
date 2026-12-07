// The harness page: the plugin's real pages inside a frame shaped like the OpenShift console's (masthead,
// side navigation, main area). The server loads PatternFly's style sheet. It is for looking at the pages, not a copy
// of the console: nothing here ships.
import { render } from 'react-dom';
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import { BrowserRouter, Link, Route, Switch, useLocation } from 'react-router-dom';
import {
  Masthead,
  MastheadBrand,
  MastheadContent,
  MastheadMain,
  Nav,
  NavExpandable,
  NavItem,
  NavList,
  Page,
  PageSidebar,
  PageSidebarBody,
} from '@patternfly/react-core';
import english from '../../locales/en/plugin__virtlens.json';
import VirtLensPage from '../../src/components/VirtLensPage';
import HealthPage from '../../src/components/HealthPage';
import ReportsPage from '../../src/components/ReportsPage';
import FindingsCard from '../../src/components/FindingsCard';
import EstateCard from '../../src/components/EstateCard';
import ReportsCard from '../../src/components/ReportsCard';
import VMTab from '../../src/components/VMTab';
import NodeTab from '../../src/components/NodeTab';
import { OverviewFrame, ResourceFrame } from './consoleFrames';

// ?theme=dark when the page is opened draws it in the dark theme, as the console does with this class.
if (new URLSearchParams(window.location.search).get('theme') === 'dark') document.documentElement.classList.add('pf-v6-theme-dark');

void i18n.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: 'en',
  defaultNS: 'plugin__virtlens',
  ns: ['plugin__virtlens'],
  resources: { en: { plugin__virtlens: english } },
  keySeparator: false,
  nsSeparator: '~',
  interpolation: { escapeValue: false },
});

const PAGES = [
  { path: '/virtlens', title: 'Inventory tables' },
  { path: '/virtlens-health', title: 'Health' },
  { path: '/virtlens-reports', title: 'Reports' },
];

// The parts of the plugin the console draws inside its own pages: the overview cards and the two tabs, on a VM and a
// node of the fixture bundle.
const CARDS = { EstateCard, FindingsCard, ReportsCard };
const Overview = () => <OverviewFrame cards={CARDS} />;
const VMPage = () => (
  <ResourceFrame kind="VirtualMachine" list="VirtualMachines" name="vm-034" tabs={['Overview', 'Metrics', 'YAML', 'Configuration', 'Events', 'Console', 'Snapshots', 'Diagnostics']}>
    <VMTab obj={{ metadata: { namespace: 'ns-23', name: 'vm-034' } }} />
  </ResourceFrame>
);
const NodePage = () => (
  <ResourceFrame kind="Node" list="Nodes" name="ibm-worker-001" tabs={['Overview', 'Details', 'YAML', 'Pods', 'Logs', 'Events', 'Terminal']}>
    <NodeTab obj={{ metadata: { name: 'ibm-worker-001' } }} />
  </ResourceFrame>
);

const Sidebar = () => {
  const location = useLocation();
  const here = (path: string) => location.pathname === path || location.pathname.startsWith(`${path}/`);
  return (
    <PageSidebar>
      <PageSidebarBody>
        <Nav aria-label="Console">
          <NavList>
            <NavExpandable title="Home" isExpanded>
              <NavItem isActive={here('/overview')}>
                <Link to="/overview">Overview</Link>
              </NavItem>
            </NavExpandable>
            <NavExpandable title="Workloads" />
            <NavExpandable title="Virtualization" isExpanded>
              <NavItem isActive={here('/vm-tab')}>
                <Link to="/vm-tab">VirtualMachines</Link>
              </NavItem>
            </NavExpandable>
            <NavExpandable title="VirtLens" isExpanded>
              {PAGES.map((p) => (
                <NavItem key={p.path} isActive={here(p.path)}>
                  <Link to={p.path}>{p.title}</Link>
                </NavItem>
              ))}
            </NavExpandable>
            <NavExpandable title="Networking" />
            <NavExpandable title="Storage" />
            <NavExpandable title="Compute" isExpanded>
              <NavItem isActive={here('/node-tab')}>
                <Link to="/node-tab">Nodes</Link>
              </NavItem>
            </NavExpandable>
          </NavList>
        </Nav>
      </PageSidebarBody>
    </PageSidebar>
  );
};

const Header = (
  <Masthead>
    <MastheadMain>
      <MastheadBrand>
        <strong>Console (development harness)</strong>
      </MastheadBrand>
    </MastheadMain>
    <MastheadContent />
  </Masthead>
);

const App = () => (
  <BrowserRouter>
    <Page masthead={Header} sidebar={<Sidebar />} isManagedSidebar>
      <Switch>
        <Route path="/virtlens-health" component={HealthPage} />
        <Route path="/virtlens-reports" component={ReportsPage} />
        <Route path="/virtlens" component={VirtLensPage} />
        <Route path="/overview" component={Overview} />
        <Route path="/vm-tab" component={VMPage} />
        <Route path="/node-tab" component={NodePage} />
      </Switch>
    </Page>
  </BrowserRouter>
);

render(<App />, document.getElementById('root'));
