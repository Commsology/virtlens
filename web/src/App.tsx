import {
  ActionableNotification,
  Breadcrumb,
  BreadcrumbItem,
  Button,
  Content,
  GlobalTheme,
  Header,
  HeaderGlobalAction,
  HeaderGlobalBar,
  HeaderMenuButton,
  HeaderName,
  HeaderPanel,
  InlineLoading,
  InlineNotification,
  Link,
  RadioButton,
  RadioButtonGroup,
  Search,
  SideNav,
  SideNavItems,
  SideNavLink,
  SideNavMenu,
  SideNavMenuItem,
  SkeletonText,
  SkipToContent,
} from "@carbon/react";
import { Csv, Download, Logout, Renew, Report, Settings, Table, TableSplit } from "@carbon/icons-react";
import { lazy, Suspense, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import InventoryTable from "./components/InventoryTable";
import StatusBanners from "./components/StatusBanners";
import { downloadCsv, downloadRVToolsWorkbook, downloadWorkbook } from "./api/export";
import ExportDialog from "./components/ExportDialog";
import {
  fetchSession,
  signOut,
  SignedOutError,
  type Session,
} from "./api/session";
import { forgetUnnamedRates } from "./api/reports";
import { isClusterSignIn, onSignedOut } from "./api/signedOut";
import { ALL_CLUSTERS, chooseCluster, setCluster, useCluster } from "./api/cluster";
import { fetchStatus, refreshNow, type Status } from "./api/status";
import { clusterShown } from "./api/clusterName";
import PrometheusStatus from "./components/PrometheusStatus";
import ClusterSwitcher from "./components/ClusterSwitcher";
import ManualFooter from "./components/ManualFooter";
import HelpLink from "./components/HelpLink";
import { useHelp } from "./api/help";
import { helpPageId } from "./help";
import ClusterOverview from "./views/ClusterOverview";
import SearchOverlay from "./components/SearchOverlay";
import { findItem, SECTIONS, type NavItem } from "./nav";
import { navigate, onLinkClick, useLocation } from "./router";
import {
  DEFAULT_PAGE_SIZE,
  parseTableState,
  serializeTableState,
} from "./tableUrl";
import HealthAcross from "./views/HealthAcross";
import HealthView from "./views/HealthView";
import LoginPage from "./views/LoginPage";
import MigrationCheck from "./views/MigrationCheck";
import CompareWorkbooks from "./views/CompareWorkbooks";
import Checkups from "./views/Checkups";
import ReportAcross from "./views/ReportAcross";
import ReportPage from "./views/ReportPage";
import Summary from "./views/Summary";
import ObjectPage, { type ObjectKind } from "./views/ObjectPage";
import Footprint from "./views/Footprint";
import VMPage from "./views/VMPage";
import type { ThemeChoice } from "./theme";
import { useThemeChoice } from "./useTheme";
import "./app.scss";

// The charts library is large; it loads with the dashboard, not with every page.
const Dashboard = lazy(() => import("./views/Dashboard"));
const Fleet = lazy(() => import("./views/Fleet"));
const Topology = lazy(() => import("./views/Topology"));

/** The namespace and name of a VM page's path, /vms/<ns>/<name>; null for any other path. */
function vmPath(pathname: string): { ns: string; name: string } | null {
  const parts = pathname.split("/").filter(Boolean);
  if (parts.length !== 3 || parts[0] !== "vms") return null;
  try {
    return {
      ns: decodeURIComponent(parts[1]),
      name: decodeURIComponent(parts[2]),
    };
  } catch {
    return null;
  }
}

/** The page of one node or storage class, /nodes/<name> or /storageClasses/<name>; null for any other path. */
function objectPath(pathname: string): { kind: ObjectKind; name: string; table: string; title: string } | null {
  const parts = pathname.split("/").filter(Boolean);
  if (parts.length !== 2) return null;
  const found =
    parts[0] === "nodes"
      ? { kind: "node" as const, table: "nodes", title: "Nodes" }
      : parts[0] === "storageClasses"
        ? { kind: "storageClass" as const, table: "storageClasses", title: "Storage" }
        : null;
  if (!found) return null;
  try {
    return { ...found, name: decodeURIComponent(parts[1]) };
  } catch {
    return null;
  }
}

const MENU_BUTTON_ID = "vl-menu-button";
const SIDE_NAV_ID = "vl-side-nav";
// How often the status is asked again while the cluster has not been read yet.
const STATUS_POLL_MS = 1500;

function NavLink({
  item,
  currentId,
  menu,
}: {
  item: NavItem;
  currentId?: string;
  menu?: boolean;
}) {
  const active = currentId === item.id;
  const Link = menu ? SideNavMenuItem : SideNavLink;
  return (
    <Link
      href={`/${item.id}`}
      onClick={(e: React.MouseEvent<HTMLElement>) =>
        onLinkClick(e, `/${item.id}`)
      }
      aria-current={active ? "page" : undefined}
      isActive={active}
    >
      {item.label}
    </Link>
  );
}

type Phase =
  | { kind: "loading" }
  | { kind: "in"; session: Session }
  | { kind: "out"; ended: boolean }
  | { kind: "failed" };

function useDismissOnEscapeOrOutsidePress(
  open: boolean,
  close: () => void,
  button: RefObject<HTMLElement | null>,
  panel: RefObject<HTMLElement | null>,
) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      close();
      button.current?.focus();
    };
    const onPress = (e: MouseEvent) => {
      const target = e.target as Node;
      if (panel.current?.contains(target) || button.current?.contains(target)) return;
      close();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("mousedown", onPress);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("mousedown", onPress);
    };
  }, [open, close, button, panel]);
}

export default function App() {
  const { choice, setChoice, theme } = useThemeChoice();
  const location = useLocation();
  const cluster = useCluster();
  const help = useHelp();
  const route = location.pathname.split("/")[1] || "dashboard";
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  // The side menu is always shown on a large screen; below that it is closed until the menu button opens it.
  const [menuOpen, setMenuOpen] = useState(false);
  const [reportOpen, setReportOpen] = useState(false);
  const [exporting, setExporting] = useState<"workbook" | "rvtools" | "csv" | null>(null);
  const [exportError, setExportError] = useState<string | null>(null);
  // Clusters the file just saved does not hold (an all-clusters export when some are not signed in).
  const [exportLeft, setExportLeft] = useState<string[]>([]);
  const [signOutFailed, setSignOutFailed] = useState(false);
  const [statusState, setStatus] = useState<Status | null>(null);
  // Whether the status has answered at all, so a name still to come is told from a name there is none of.
  const [statusAnswered, setStatusAnswered] = useState(false);
  // Bumped while the cluster has not been read yet, to ask the status again.
  const [statusAsk, setStatusAsk] = useState(0);
  // Bumped on every refresh, by timer or by the button; tables read again when it changes.
  const [version, setVersion] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshError, setRefreshError] = useState<string | null>(null);
  // The search overlay, and the text typed in the header field that opened it.
  const [search, setSearch] = useState<{ open: boolean; seed: string }>({
    open: false,
    seed: "",
  });

  // Take a session the server gave. On a server of several clusters it also settles which cluster to look at.
  const adopt = (session: Session, switchTo?: string) => {
    if (!session.multiCluster) setCluster("");
    else if (switchTo) setCluster(switchTo);
    else {
      const names = (session.clusters ?? []).map((c) => c.name);
      setCluster(chooseCluster(names, (session.clusters ?? []).filter((c) => c.signedIn).map((c) => c.name), window.location.search));
    }
    setPhase({ kind: "in", session });
  };

  useEffect(() => {
    const ctl = new AbortController();
    fetchSession(ctl.signal)
      .then((session) => !ctl.signal.aborted && adopt(session))
      .catch((err) => {
        if (ctl.signal.aborted) return;
        if (err instanceof SignedOutError) {
          setPhase({ kind: "out", ended: err.ended });
          return;
        }
        console.error(err);
        setPhase({ kind: "failed" });
      });
    return () => ctl.abort();
  }, []);

  const session = phase.kind === "in" ? phase.session : null;
  const multi = !!session?.multiCluster;
  const clusters = useMemo(() => session?.clusters ?? [], [session]);
  const active = multi ? clusters.find((c) => c.name === cluster) : undefined;
  const signedInCluster = clusters.find((c) => c.signedIn);
  // Who is signed in, and with which CSRF token, is per cluster on a server of several.
  const user = multi ? (cluster === ALL_CLUSTERS ? signedInCluster?.user : active?.user) : session?.user;
  const csrfToken = multi ? (cluster === ALL_CLUSTERS ? signedInCluster?.csrfToken : active?.csrfToken) : session?.csrfToken;
  // The cluster on screen has no session: its sign-in is shown in place of its views.
  const needsSignIn = multi && (cluster === ALL_CLUSTERS ? !signedInCluster : !active?.signedIn);

  // Look at another cluster. A cluster named in the address is dropped from it, so it does not pull the page back.
  const pick = (name: string) => {
    setCluster(name);
    const q = new URLSearchParams(window.location.search);
    if (q.has("cluster")) {
      q.delete("cluster");
      navigate(window.location.pathname + (q.size ? `?${q}` : ""), { replace: true });
    }
  };
  // A link to a page of one cluster (from a row of the all-clusters table) names it in the address.
  useEffect(() => {
    if (!multi) return;
    const named = new URLSearchParams(location.search).get("cluster");
    if (named && (named === ALL_CLUSTERS || clusters.some((c) => c.name === named))) setCluster(named);
  }, [location.search, multi, clusters]);

  // Escape, or a press anywhere outside an open header panel and its button, closes the panel. Escape
  // also gives focus back to the button that opened it.
  const exportButtonRef = useRef<HTMLButtonElement>(null);
  const exportPanelRef = useRef<HTMLDivElement>(null);
  const settingsButtonRef = useRef<HTMLButtonElement>(null);
  const settingsPanelRef = useRef<HTMLDivElement>(null);
  useDismissOnEscapeOrOutsidePress(exportOpen, () => setExportOpen(false), exportButtonRef, exportPanelRef);
  useDismissOnEscapeOrOutsidePress(settingsOpen, () => setSettingsOpen(false), settingsButtonRef, settingsPanelRef);

  // Any request that finds a session gone ends whatever view is open on the login page. With several
  // clusters only that cluster's session is gone, so the sessions are read again and the page asks
  // for the sign-in of the cluster on screen.
  const multiRef = useRef(false);
  useEffect(() => {
    multiRef.current = multi;
  }, [multi]);
  useEffect(
    () =>
      onSignedOut(() => {
        if (!multiRef.current) {
          setPhase({ kind: "out", ended: true });
          return;
        }
        fetchSession()
          .then((s) => setPhase({ kind: "in", session: s }))
          .catch(() => setPhase({ kind: "failed" }));
      }),
    [],
  );

  // Ctrl-K, or Cmd-K on a Mac, opens the search from anywhere in the app.
  useEffect(() => {
    if (!session) return;
    const onKey = (e: KeyboardEvent) => {
      if (
        (e.ctrlKey || e.metaKey) &&
        !e.altKey &&
        !e.shiftKey &&
        e.key.toLowerCase() === "k"
      ) {
        e.preventDefault();
        setSearch((s) => (s.open ? s : { open: true, seed: "" }));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [session]);

  // The status is about one cluster; with all of them, or before sign-in to the one on screen, there is none.
  const statusWanted = !!session && !needsSignIn && cluster !== ALL_CLUSTERS;
  const status = statusWanted ? statusState : null;
  useEffect(() => {
    if (!statusWanted) return;
    const ctl = new AbortController();
    fetchStatus(ctl.signal)
      .then((s) => {
        if (ctl.signal.aborted) return;
        setStatus(s);
        setStatusAnswered(true);
      })
      .catch(() => !ctl.signal.aborted && setStatusAnswered(true));
    return () => ctl.abort();
  }, [statusWanted, session, version, cluster, statusAsk]);

  // The session and the first status are read before the cluster is, so they hold no name the cluster gives.
  // Ask the status again until the first read is done.
  const firstReadPending = status?.state === "loading";
  useEffect(() => {
    if (!firstReadPending) return;
    const id = setTimeout(() => setStatusAsk((n) => n + 1), STATUS_POLL_MS);
    return () => clearTimeout(id);
  }, [firstReadPending, statusAsk]);

  // Read again on the server's interval. State lives in the URL and in the table
  // component, so nothing is reset: only the data underneath changes.
  const interval = status?.refreshIntervalSeconds ?? 0;
  useEffect(() => {
    if (!session || interval <= 0) return;
    const id = setInterval(() => setVersion((v) => v + 1), interval * 1000);
    return () => clearInterval(id);
  }, [session, interval]);

  // Looking at another cluster reads everything again.
  const lastCluster = useRef(cluster);
  useEffect(() => {
    if (lastCluster.current === cluster) return;
    lastCluster.current = cluster;
    setVersion((v) => v + 1);
  }, [cluster]);

  // Carbon's types for the header action leave out disabled, which the button underneath honours.
  const busy = { disabled: refreshing, "aria-busy": refreshing };

  const refresh = async () => {
    if (refreshing || !csrfToken) return;
    setRefreshing(true);
    setRefreshError(null);
    try {
      setStatus(await refreshNow(csrfToken));
      setVersion((v) => v + 1);
    } catch (err) {
      setRefreshError(
        err instanceof Error ? err.message : "The refresh failed.",
      );
    } finally {
      setRefreshing(false);
    }
  };
  const shown = session && !multi ? clusterShown(session.cluster, status, statusAnswered) : null;
  const clusterName =
    phase.kind === "loading"
      ? "Loading"
      : multi
        ? cluster === ALL_CLUSTERS
          ? "All clusters"
          : cluster
        : (shown?.name ?? "cluster not known");
  const canSignOut =
    !!user &&
    !session?.demo &&
    !(multi ? active?.singleUser : session?.singleUser) &&
    !!csrfToken;

  const leave = async () => {
    setSignOutFailed(false);
    try {
      // Ending the sessions of all clusters takes the CSRF token of each, comma-separated.
      const tokens = cluster === ALL_CLUSTERS ? clusters.filter((c) => c.signedIn && !c.singleUser).map((c) => c.csrfToken).join(",") : csrfToken!;
      if (await signOut(tokens, multi ? cluster : undefined)) {
        forgetUnnamedRates();
        if (multi) adopt(await fetchSession(), cluster);
        else setPhase({ kind: "out", ended: false });
        return;
      }
    } catch (err) {
      console.error(err);
    }
    setSignOutFailed(true);
  };

  const closeMenu = () => {
    setMenuOpen(false);
    document.getElementById(MENU_BUTTON_ID)?.focus();
  };

  // Opening moves focus into the menu, to the current page when it is listed; Escape closes it.
  useEffect(() => {
    if (!menuOpen) return;
    const nav = document.getElementById(SIDE_NAV_ID);
    (
      nav?.querySelector<HTMLElement>("a[aria-current=page]") ??
      nav?.querySelector<HTMLElement>("a, button")
    )?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") closeMenu();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [menuOpen]);

  const vm = vmPath(location.pathname);
  const object = objectPath(location.pathname);
  const current = findItem(route) ?? findItem("dashboard");
  const helpPage = helpPageId({
    signedOut: needsSignIn,
    vm: vm !== null,
    object: object !== null,
    allClusters: cluster === ALL_CLUSTERS,
    hasSession: session !== null,
    item: current ?? { id: "dashboard" },
  });

  // The CSV of the table on screen: its search, filters and sort from the address.
  // A column choice, if the address holds one, is kept; otherwise every column goes in.
  const csvHref =
    (current?.table && !vm && !object) || current?.report
      ? `/api/v1/tables/${current.id}.csv?${serializeTableState({ ...parseTableState(location.search), page: 1, pageSize: DEFAULT_PAGE_SIZE })}`
      : null;

  const runExport = async (
    kind: "workbook" | "rvtools" | "csv",
    save: () => Promise<string[]>,
  ) => {
    if (exporting) return;
    setExporting(kind);
    setExportError(null);
    setExportLeft([]);
    try {
      const left = await save();
      setExportLeft(left);
      setExportOpen(false);
    } catch (err) {
      setExportError(err instanceof Error ? err.message : "The export failed.");
    } finally {
      setExporting(null);
    }
  };

  if (phase.kind === "out") {
    return (
      <GlobalTheme theme={theme}>
        <Header aria-label="VirtLens">
          <HeaderName href="/" prefix="">
            VirtLens
          </HeaderName>
        </Header>
        <main id="main-content" className="vl-login-main">
          <div className="vl-page-head">
            <HelpLink state={help} page="sign-in" />
          </div>
          {isClusterSignIn() ? (
            phase.ended ? (
              <ActionableNotification
                inline
                kind="info"
                lowContrast
                hideCloseButton
                title="Your sign-in ended."
                subtitle="Sign in again."
                actionButtonLabel="Sign in"
                onActionButtonClick={() => window.location.reload()}
              />
            ) : (
              <ActionableNotification
                inline
                kind="error"
                lowContrast
                hideCloseButton
                title="Sign-in through the cluster failed."
                subtitle="Reload the page. If it happens again, sign out of the cluster console and sign in again."
                actionButtonLabel="Reload"
                onActionButtonClick={() => window.location.reload()}
              />
            )
          ) : (
            <LoginPage onSignedIn={(s) => adopt(s)} />
          )}
        </main>
        <ManualFooter />
      </GlobalTheme>
    );
  }

  return (
    <GlobalTheme theme={theme}>
      <Header aria-label="VirtLens">
        <SkipToContent />
        <HeaderMenuButton
          id={MENU_BUTTON_ID}
          aria-label="Open menu"
          aria-expanded={menuOpen}
          aria-controls={SIDE_NAV_ID}
          isActive={menuOpen}
          onClick={() => (menuOpen ? closeMenu() : setMenuOpen(true))}
        />
        <HeaderName
          href="/"
          prefix=""
          onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, "/")}
        >
          VirtLens
        </HeaderName>
        <HeaderGlobalBar>
          <Search
            className="vl-header-search"
            size="sm"
            labelText="Search all tables"
            placeholder="Search (Ctrl+K)"
            closeButtonLabelText="Clear search"
            type="text"
            aria-haspopup="dialog"
            value=""
            onClick={() => setSearch({ open: true, seed: "" })}
            onChange={(e) =>
              e.target.value && setSearch({ open: true, seed: e.target.value })
            }
          />
          {multi ? (
            <ClusterSwitcher
              clusters={clusters}
              value={cluster}
              onChange={pick}
            />
          ) : (
            <span className="vl-cluster vl-cluster-name" data-testid="cluster-name">
              {clusterName}
            </span>
          )}
          {shown?.address && (
            <span className="vl-cluster vl-cluster-address vl-header-detail" data-testid="cluster-address">
              {shown.address}
            </span>
          )}
          {user && (
            <span className="vl-cluster vl-header-detail" data-testid="user-name">
              {user.name}
            </span>
          )}
          <PrometheusStatus metrics={status?.metrics} />
          {status?.takenAt && (
            <span className="vl-cluster vl-header-detail" data-testid="data-age">
              Data from {new Date(status.takenAt).toLocaleTimeString()}
            </span>
          )}
          {status?.refreshable && csrfToken && (
            <HeaderGlobalAction
              aria-label="Refresh"
              {...busy}
              onClick={() => void refresh()}
              tooltipAlignment="end"
            >
              <Renew size={20} />
            </HeaderGlobalAction>
          )}
          {canSignOut && (
            <HeaderGlobalAction
              aria-label="Sign out"
              onClick={() => void leave()}
              tooltipAlignment="end"
            >
              <Logout size={20} />
            </HeaderGlobalAction>
          )}
          <HeaderGlobalAction
            ref={exportButtonRef}
            aria-label="Export"
            isActive={exportOpen}
            onClick={() => {
              setExportOpen((o) => !o);
              setSettingsOpen(false);
            }}
            tooltipAlignment="end"
          >
            <Download size={20} />
          </HeaderGlobalAction>
          <HeaderGlobalAction
            ref={settingsButtonRef}
            aria-label="Settings"
            isActive={settingsOpen}
            onClick={() => {
              setSettingsOpen((o) => !o);
              setExportOpen(false);
            }}
            tooltipAlignment="end"
          >
            <Settings size={20} />
          </HeaderGlobalAction>
        </HeaderGlobalBar>
        <HeaderPanel ref={exportPanelRef} aria-label="Export panel" expanded={exportOpen}>
          <ul className="vl-settings vl-export">
            <li className="vl-export-item">
              <Button
                kind="ghost"
                size="lg"
                renderIcon={Table}
                iconDescription=""
                disabled={exporting !== null}
                aria-busy={exporting === "workbook"}
                onClick={() => void runExport("workbook", downloadWorkbook)}
              >
                Workbook (all tables)
              </Button>
              {exporting === "workbook" && (
                <InlineLoading status="active" description="Building workbook…" />
              )}
            </li>
            <li className="vl-export-item">
              <Button
                kind="ghost"
                size="lg"
                renderIcon={TableSplit}
                iconDescription=""
                disabled={exporting !== null}
                aria-busy={exporting === "rvtools"}
                onClick={() => void runExport("rvtools", downloadRVToolsWorkbook)}
              >
                Workbook (RVTools layout)
              </Button>
              {exporting === "rvtools" && (
                <InlineLoading status="active" description="Building workbook…" />
              )}
            </li>
            <li className="vl-export-item">
              <Button
                kind="ghost"
                size="lg"
                renderIcon={Csv}
                iconDescription=""
                disabled={!csvHref || exporting !== null}
                aria-busy={exporting === "csv"}
                aria-describedby={csvHref ? undefined : "vl-export-csv-reason"}
                onClick={() =>
                  csvHref &&
                  void runExport("csv", () =>
                    downloadCsv(csvHref, `${current?.id}.csv`),
                  )
                }
              >
                This table as CSV
              </Button>
              {exporting === "csv" && (
                <InlineLoading status="active" description="Building CSV…" />
              )}
              {!csvHref && (
                <span id="vl-export-csv-reason" className="vl-export-reason">
                  Open a table to export it
                </span>
              )}
            </li>
            <li className="vl-export-item">
              <Button
                kind="ghost"
                size="lg"
                renderIcon={Report}
                iconDescription=""
                disabled={cluster === ALL_CLUSTERS}
                aria-describedby={cluster === ALL_CLUSTERS ? "vl-export-report-reason" : undefined}
                onClick={() => {
                  setExportOpen(false);
                  setReportOpen(true);
                }}
              >
                Report…
              </Button>
              {cluster === ALL_CLUSTERS && (
                <span id="vl-export-report-reason" className="vl-export-reason">
                  Choose one cluster to build a report
                </span>
              )}
            </li>
          </ul>
        </HeaderPanel>
        <HeaderPanel ref={settingsPanelRef} aria-label="Settings panel" expanded={settingsOpen}>
          <div className="vl-settings">
            <RadioButtonGroup
              legendText="Theme"
              name="theme"
              orientation="vertical"
              valueSelected={choice}
              onChange={(value) => setChoice(value as ThemeChoice)}
            >
              <RadioButton
                id="theme-system"
                labelText="Follow system"
                value="system"
              />
              <RadioButton id="theme-light" labelText="Light" value="light" />
              <RadioButton id="theme-dark" labelText="Dark" value="dark" />
            </RadioButtonGroup>
            <p className="vl-settings-about">
              <Link href="/third-party-notices.txt" target="_blank" rel="noreferrer">
                Third-party notices
              </Link>
            </p>
          </div>
        </HeaderPanel>
        <SideNav
          id={SIDE_NAV_ID}
          expanded={menuOpen}
          isChildOfHeader
          aria-label="Side navigation"
          onOverlayClick={closeMenu}
          onClick={(e: React.MouseEvent<HTMLElement>) => {
            if ((e.target as HTMLElement).closest("a")) closeMenu();
          }}
        >
          <SideNavItems>
            {SECTIONS.map((section) =>
              section.items.length === 1 &&
              section.items[0].label === section.label ? (
                <NavLink
                  key={section.label}
                  item={section.items[0]}
                  currentId={current?.id}
                />
              ) : (
                // Only the group of the current page starts open. The key makes
                // the menu start again when the page moves into or out of the
                // group, so the others close; a group opened by hand stays
                // open while the user stays in the same group.
                <SideNavMenu
                  key={`${section.label}:${section.items.some((it) => it.id === current?.id)}`}
                  title={section.label}
                  isActive={section.items.some((it) => it.id === current?.id)}
                  defaultExpanded={section.items.some((it) => it.id === current?.id)}
                >
                  {section.items.map((it) => (
                    <NavLink
                      key={it.id}
                      item={it}
                      currentId={current?.id}
                      menu
                    />
                  ))}
                </SideNavMenu>
              ),
            )}
          </SideNavItems>
        </SideNav>
      </Header>
      <Content id="main-content">
        {signOutFailed && (
          <InlineNotification
            kind="error"
            lowContrast
            role="alert"
            title="Could not sign out"
            subtitle="Try again. You are still signed in."
            onCloseButtonClick={() => setSignOutFailed(false)}
          />
        )}
        {exportLeft.length > 0 && (
          <InlineNotification
            kind="warning"
            lowContrast
            role="status"
            title="The file does not hold every cluster"
            subtitle={`Left out: ${exportLeft.join("; ")}. The file says so on its Issues sheet, or in the header of the CSV answer; it is not the whole estate.`}
            onCloseButtonClick={() => setExportLeft([])}
          />
        )}
        {exportError && (
          <InlineNotification
            kind="error"
            lowContrast
            role="alert"
            title="Could not export"
            subtitle={exportError}
            onCloseButtonClick={() => setExportError(null)}
          />
        )}
        {refreshError && (
          <InlineNotification
            kind="error"
            lowContrast
            role="alert"
            title="Could not refresh"
            subtitle={refreshError}
            onCloseButtonClick={() => setRefreshError(null)}
          />
        )}
        <StatusBanners
          key={clusterName}
          status={status}
          cluster={clusterName}
        />
        {vm && (
          <Breadcrumb noTrailingSlash>
            <BreadcrumbItem
              href="/vms"
              onClick={(e: React.MouseEvent<HTMLElement>) =>
                onLinkClick(e, "/vms")
              }
            >
              Virtual machines
            </BreadcrumbItem>
            <BreadcrumbItem
              href={`/vms?filter=namespace:eq:${vm.ns}`}
              onClick={(e: React.MouseEvent<HTMLElement>) =>
                onLinkClick(e, `/vms?filter=namespace:eq:${vm.ns}`)
              }
            >
              {vm.ns}
            </BreadcrumbItem>
          </Breadcrumb>
        )}
        {object && (
          <Breadcrumb noTrailingSlash>
            <BreadcrumbItem
              href={`/${object.table}`}
              onClick={(e: React.MouseEvent<HTMLElement>) =>
                onLinkClick(e, `/${object.table}`)
              }
            >
              {object.title}
            </BreadcrumbItem>
          </Breadcrumb>
        )}
        <div className="vl-page-head">
          {needsSignIn ? null : vm || object ? (
            <h1>{vm ? vm.name : object!.name}</h1>
          ) : (
            current?.id !== "summary" && <h1>{current?.label}</h1>
          )}
          <HelpLink state={help} page={helpPage} />
        </div>
        {needsSignIn ? (
          <LoginPage
            key={cluster}
            clusters={clusters.map((c) => c.name)}
            cluster={cluster === ALL_CLUSTERS ? clusters.find((c) => !c.signedIn)?.name : cluster}
            onSignedIn={(s, to) => adopt(s, to)}
          />
        ) : cluster === ALL_CLUSTERS && !session ? (
          <SkeletonText paragraph lineCount={3} />
        ) : cluster === ALL_CLUSTERS && session && !vm && current?.health ? (
          <HealthAcross version={version} user={user?.name} onSignIn={pick} />
        ) : cluster === ALL_CLUSTERS && session && !vm && current?.report ? (
          <ReportAcross key={current.id} id={current.id} version={version} user={user?.name} onSignIn={pick} />
        ) : cluster === ALL_CLUSTERS && session && (vm || object || !current?.table) ? (
          <ClusterOverview session={session} onOpen={pick} />
        ) : vm ? (
          <VMPage
            key={`${vm.ns}/${vm.name}`}
            ns={vm.ns}
            name={vm.name}
            version={version}
            theme={theme}
          />
        ) : object ? (
          <ObjectPage
            key={`${object.kind}/${object.name}`}
            kind={object.kind}
            name={object.name}
            version={version}
          />
        ) : current?.id === "fleet" ? (
          <Suspense fallback={<SkeletonText paragraph lineCount={3} />}>
            <Fleet version={version} takenAt={status?.takenAt} theme={theme} />
          </Suspense>
        ) : current?.table ? (
          <InventoryTable
            key={`${current.id}:${cluster}`}
            tableId={current.id}
            version={version}
            user={user?.name}
            onSignIn={pick}
          />
        ) : current?.report ? (
          <ReportPage
            key={current.id}
            id={current.id}
            version={version}
            user={user?.name}
          />
        ) : current?.checkups ? (
          <Checkups
            key={current.id}
            enabled={session?.checkupsEnabled === true}
            csrfToken={session?.csrfToken ?? ""}
            version={version}
            user={session?.user?.name}
          />
        ) : current?.health ? (
          <HealthView version={version} />
        ) : current?.topology ? (
          <Suspense fallback={<SkeletonText paragraph lineCount={3} />}>
            <Topology version={version} theme={theme} />
          </Suspense>
        ) : current?.id === "dashboard" ? (
          <Suspense fallback={<SkeletonText paragraph lineCount={3} />}>
            <Dashboard version={version} theme={theme} />
          </Suspense>
        ) : current?.footprint ? (
          <Footprint status={status} />
        ) : current?.id === "summary" ? (
          <Summary
            version={version}
            clusterName={clusterName}
            clusterAddress={shown?.address}
            takenAt={status?.takenAt}
          />
        ) : current?.id === "migration-check" ? (
          <MigrationCheck version={version} />
        ) : current?.id === "compare-workbooks" ? (
          <CompareWorkbooks />
        ) : (
          <p className="vl-empty">Nothing to show here yet.</p>
        )}
        <ManualFooter />
      </Content>
      <SearchOverlay
        open={search.open}
        initialQuery={search.seed}
        onClose={() => setSearch((s) => ({ ...s, open: false }))}
      />
      <ExportDialog open={reportOpen} onClose={() => setReportOpen(false)} />
    </GlobalTheme>
  );
}
