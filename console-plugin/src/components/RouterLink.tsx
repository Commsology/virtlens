import type { FunctionComponent, ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Button } from '@patternfly/react-core';

interface Props {
  /** The console page to open, in the console's own history. */
  to: string;
  children: ReactNode;
  icon?: ReactNode;
  isInline?: boolean;
}

/** A PatternFly link that opens a page of the console without loading it again. */
const RouterLink: FunctionComponent<Props> = ({ to, children, icon, isInline = true }) => {
  // The router's Link takes the address; PatternFly's Button draws it as a link.
  const target = { to };
  return (
    <Button variant="link" isInline={isInline} component={Link} icon={icon} iconPosition="end" {...target}>
      {children}
    </Button>
  );
};

export default RouterLink;
