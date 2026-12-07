import { Link } from "@carbon/react";

/** The foot of every page (a div, not a footer element: inside the app's main region a footer is not a landmark): a link to the manual that the server carries at /docs. A plain link, so the browser loads the manual page. */
export default function ManualFooter() {
  return (
    <div className="vl-footer" data-testid="manual-footer">
      <Link href="/docs/">Manual</Link>
    </div>
  );
}
