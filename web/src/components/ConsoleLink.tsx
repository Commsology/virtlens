import { Link } from '@carbon/react';
import { Launch } from '@carbon/icons-react';

const TEXT = 'Open in the OpenShift console';

/**
 * The link to an object's page in the OpenShift console. It reads as short words; the whole address is the hover
 * text and part of the accessible name, so it is never printed. With no address it says so, which is not a dash.
 */
export default function ConsoleLink({ url }: { url: string | null }) {
  return (
    <section aria-label="Console">
      {url ? (
        <Link href={url} title={url} aria-label={`${TEXT} (${url})`} target="_blank" rel="noopener noreferrer" renderIcon={Launch}>
          {TEXT}
        </Link>
      ) : (
        <p>No console link: the console address could not be read.</p>
      )}
    </section>
  );
}
