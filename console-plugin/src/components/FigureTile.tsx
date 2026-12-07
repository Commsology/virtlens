import type { FunctionComponent, ReactNode } from 'react';
import { Card, CardBody, Content, Flex, FlexItem, Stack, StackItem } from '@patternfly/react-core';
import { NotKnown } from './CellView';
import RouterLink from './RouterLink';

interface Props {
  /** What the figure counts; the tile is named by it and its link says it. */
  label: string;
  /** The figure, already written; null when it is not known. */
  value: string | null;
  /** Why the figure is not known. */
  reason?: string;
  /** What the figure leaves out or how it is counted. */
  note?: string;
  /** The page that lists what the figure counts. */
  to?: string;
  /** A status icon drawn before the figure. */
  icon?: ReactNode;
  /** Take the whole height of the row, so tiles side by side are of one height. */
  isFullHeight?: boolean;
}

/** One headline figure as a small card: the figure large, with its icon, and under it what it counts as a link to those rows. */
const FigureTile: FunctionComponent<Props> = ({ label, value, reason, note, to, icon, isFullHeight }) => (
  <Card isCompact isFullHeight={isFullHeight} role="group" aria-label={label}>
    <CardBody>
      <Stack hasGutter>
        <StackItem>
          <Flex alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapSm' }} flexWrap={{ default: 'nowrap' }}>
            {icon && <FlexItem>{icon}</FlexItem>}
            <FlexItem>
              <Content component="p" className="pf-v6-u-font-size-2xl">
                {value === null ? <NotKnown /> : value}
              </Content>
            </FlexItem>
          </Flex>
        </StackItem>
        <StackItem>{to ? <RouterLink to={to}>{label}</RouterLink> : <Content component="p">{label}</Content>}</StackItem>
        {value === null && reason && (
          <StackItem>
            <Content component="small">{reason}</Content>
          </StackItem>
        )}
        {note && (
          <StackItem>
            <Content component="small">{note}</Content>
          </StackItem>
        )}
      </Stack>
    </CardBody>
  </Card>
);

export default FigureTile;
