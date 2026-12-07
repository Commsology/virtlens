// Frames shaped like the console's own pages, for the plugin parts the console draws inside its pages: the cards of
// a tab of Home > Overview, and the VirtLens tab of a VirtualMachine or Node page. They copy the console's layout,
// not its code: nothing here ships.
import type { ComponentType, FunctionComponent, ReactNode } from 'react';
import { useEffect, useRef, useState } from 'react';
import { Breadcrumb, BreadcrumbItem, Grid, GridItem, PageSection, Stack, Tab, Tabs, TabTitleText, Title } from '@patternfly/react-core';
import extensions from '../../console-extensions.json';

type Position = 'LEFT' | 'MAIN' | 'RIGHT';
interface CardExtension {
  type: string;
  properties: { tab?: string; position?: Position; component?: { $codeRef: string } };
}

/** The width of an element, followed as it changes, as the console's dashboard grid reads its own. */
function useWidth(): [React.RefObject<HTMLDivElement>, number] {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    const watch = new ResizeObserver(() => setWidth(el.clientWidth));
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  return [ref, width];
}

// The console's dashboard grid: three columns (3, 6 and 3 of 12) when it is wider than PatternFly's lg breakpoint,
// else the main column on top and the left and right columns side by side under it.
const LG = 992;

/**
 * The VirtLens tab of Home > Overview: the dashboard cards that console-extensions.json puts on it, each in the
 * column its position names. `cards` maps a card's code reference to its component.
 */
export const OverviewFrame: FunctionComponent<{ cards: Record<string, ComponentType> }> = ({ cards }) => {
  const [ref, width] = useWidth();
  const column = (position: Position) => (
    <Stack hasGutter>
      {(extensions as CardExtension[])
        .filter((e) => e.type === 'console.dashboards/card' && e.properties.tab === 'virtlens' && e.properties.position === position)
        .map((e) => {
          const Card = cards[e.properties.component?.$codeRef ?? ''];
          return Card ? <Card key={e.properties.component?.$codeRef} /> : null;
        })}
    </Stack>
  );
  return (
    <>
      <PageSection>
        <Title headingLevel="h1">Overview</Title>
      </PageSection>
      <PageSection type="tabs">
        <Tabs activeKey="virtlens" aria-label="Overview tabs">
          <Tab eventKey="cluster" title={<TabTitleText>Cluster</TabTitleText>} />
          <Tab eventKey="virtlens" title={<TabTitleText>VirtLens</TabTitleText>} />
        </Tabs>
      </PageSection>
      <PageSection isFilled>
        <div ref={ref}>
          {width > LG ? (
            <Grid hasGutter>
              <GridItem span={3}>{column('LEFT')}</GridItem>
              <GridItem span={6}>{column('MAIN')}</GridItem>
              <GridItem span={3}>{column('RIGHT')}</GridItem>
            </Grid>
          ) : (
            <Grid hasGutter>
              <GridItem span={12}>{column('MAIN')}</GridItem>
              <GridItem span={6}>{column('LEFT')}</GridItem>
              <GridItem span={6}>{column('RIGHT')}</GridItem>
            </Grid>
          )}
        </div>
      </PageSection>
    </>
  );
};

/** A resource's page with its horizontal tabs, the VirtLens tab open: the console draws the tab's component under them. */
export const ResourceFrame: FunctionComponent<{ kind: string; list: string; name: string; tabs: string[]; children: ReactNode }> = ({ kind, list, name, tabs, children }) => (
  <>
    <PageSection>
      <Stack hasGutter>
        <Breadcrumb>
          <BreadcrumbItem to="#">{list}</BreadcrumbItem>
          <BreadcrumbItem isActive>{`${kind} details`}</BreadcrumbItem>
        </Breadcrumb>
        <Title headingLevel="h1">{name}</Title>
      </Stack>
    </PageSection>
    <PageSection type="tabs">
      <Tabs activeKey="VirtLens" aria-label={`${kind} tabs`}>
        {[...tabs, 'VirtLens'].map((t) => (
          <Tab key={t} eventKey={t} title={<TabTitleText>{t}</TabTitleText>} />
        ))}
      </Tabs>
    </PageSection>
    {children}
  </>
);
