import { Children, Fragment, isValidElement } from 'react';
import type { FunctionComponent, ReactNode } from 'react';
import { Card, CardBody, CardTitle, Stack, StackItem, Title } from '@patternfly/react-core';

/** The pieces of a part, with the fragments opened, so each is spaced from the next. */
function pieces(children: ReactNode): ReactNode[] {
  return Children.toArray(children).flatMap((c) => (isValidElement<{ children?: ReactNode }>(c) && c.type === Fragment ? pieces(c.props.children) : [c]));
}

/** One part of a VirtLens tab: a card with the part's heading, each of its pieces spaced from the next. */
const TabSection: FunctionComponent<{ title: string; children: ReactNode }> = ({ title, children }) => (
  <Card component="section" aria-label={title}>
    <CardTitle>
      <Title headingLevel="h2" size="lg">
        {title}
      </Title>
    </CardTitle>
    <CardBody>
      <Stack hasGutter>
        {pieces(children).map((piece, i) => (
          <StackItem key={isValidElement(piece) && piece.key !== null ? piece.key : i}>{piece}</StackItem>
        ))}
      </Stack>
    </CardBody>
  </Card>
);

export default TabSection;
