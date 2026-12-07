import { ActionableNotification, ClickableTile, InlineNotification, SkeletonText, Tile } from '@carbon/react';
import { useEffect, useState } from 'react';
import { fetchDashboard, type Dashboard as DashboardData, type DashboardCard } from '../api/dashboard';
import BarChart from '../components/BarChart';
import { splitNotice } from '../components/NoticeText';
import { NOT_KNOWN } from '../format';
import { onLinkClick } from '../router';
import type { CarbonTheme } from '../theme';

function Card({ card }: { card: DashboardCard }) {
  const known = card.value !== null && card.value !== undefined;
  const body = (
    <>
      <span className="vl-card-label">{card.label}</span>
      <span className="vl-card-value" data-testid={`card-${card.id}-value`}>
        {known ? card.value : NOT_KNOWN}
        {known && card.total !== undefined && <span className="vl-card-total"> of {card.total}</span>}
      </span>
      {!known && (
        <span className="vl-card-note" data-testid={`card-${card.id}-reason`}>
          <strong>Not known.</strong> {card.reason}
        </span>
      )}
      {card.note && <span className="vl-card-note">{card.note}</span>}
    </>
  );
  if (!known || !card.href) {
    return <Tile className="vl-card" data-testid={`card-${card.id}`}>{body}</Tile>;
  }
  return (
    <ClickableTile
      className="vl-card"
      data-testid={`card-${card.id}`}
      href={card.href}
      // A keyboard press on the link arrives as a click too, so only mouse events are handled here.
      onClick={(e) => 'button' in e && onLinkClick(e, card.href!)}
    >
      {body}
    </ClickableTile>
  );
}

// What may need someone's attention comes first; every other card is a key figure.
const ATTENTION = ['findings', 'oldSnapshots'];

function Cards({ cards, heading, id }: { cards: DashboardCard[]; heading: string; id: string }) {
  if (cards.length === 0) return null;
  return (
    <section className="vl-section" aria-labelledby={id}>
      <h2 id={id} className="vl-section-title">{heading}</h2>
      <div className="vl-cards">
        {cards.map((c) => (
          <Card key={c.id} card={c} />
        ))}
      </div>
    </section>
  );
}

/** version changes when the data should be read again. */
export default function Dashboard({ version, theme }: { version: number; theme: CarbonTheme }) {
  const [data, setData] = useState<DashboardData | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Once the page has said that metrics are loading it keeps the line's space, so nothing moves when they arrive.
  const [sawLoading, setSawLoading] = useState(false);

  useEffect(() => {
    const ctl = new AbortController();
    fetchDashboard(ctl.signal)
      .then((d) => {
        setData(d);
        if (d.metricsLoading) setSawLoading(true);
        setError(null);
      })
      .catch((err) => {
        if (!ctl.signal.aborted) setError(err instanceof Error ? err.message : 'The dashboard could not be read.');
      });
    return () => ctl.abort();
  }, [version]);

  if (error && !data) {
    return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the dashboard" subtitle={error} />;
  }
  if (!data) return <SkeletonText paragraph lineCount={3} />;
  return (
    <div data-testid="dashboard">
      {(data.metricsLoading || sawLoading) && (
        <div className="vl-loading-slot" data-testid="dashboard-loading-slot">
          {data.metricsLoading && (
            <InlineNotification
              className="vl-loading-line"
              data-testid="dashboard-loading"
              kind="info"
              lowContrast
              hideCloseButton
              role="status"
              title="Metrics are loading."
              subtitle="Figures that need them show – for now."
            />
          )}
        </div>
      )}
      {error && <InlineNotification kind="error" lowContrast role="alert" title="Could not refresh the dashboard" subtitle={error} />}
      {data.notices.map((n) => {
        const { body, label, href } = splitNotice(n);
        return href ? (
          <ActionableNotification
            key={n}
            inline
            className="vl-history-notice"
            data-testid="dashboard-notice"
            kind="warning"
            lowContrast
            hideCloseButton
            role="status"
            title="Less history than reports need"
            subtitle={body}
            actionButtonLabel={label}
            onActionButtonClick={() => window.open(href, '_blank', 'noopener,noreferrer')}
          />
        ) : (
          <InlineNotification key={n} className="vl-history-notice" data-testid="dashboard-notice" kind="warning" lowContrast hideCloseButton role="status" title="Less history than reports need" subtitle={body} />
        );
      })}
      <Cards id="vl-attention" heading="Needs attention" cards={data.cards.filter((c) => ATTENTION.includes(c.id))} />
      <Cards id="vl-figures" heading="Key figures" cards={data.cards.filter((c) => !ATTENTION.includes(c.id))} />
      <section className="vl-section" aria-labelledby="vl-detail">
        <h2 id="vl-detail" className="vl-section-title">Detail</h2>
        <div className="vl-charts">
          {data.charts.map((c) => (
            <BarChart key={c.id} chart={c} theme={theme} />
          ))}
        </div>
      </section>
    </div>
  );
}
