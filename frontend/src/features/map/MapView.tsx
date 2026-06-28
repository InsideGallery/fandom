import { defaultLang } from '@/app/routes';
import { SiteMapCanvas } from './SiteMapCanvas';
import { useWikiGraph } from './useWikiGraph';

type MapViewProps = {
  lang?: string;
  onNavigate?: (slug: string) => void;
};

export function MapView({ lang = defaultLang, onNavigate }: MapViewProps) {
  const { data, isLoading, error } = useWikiGraph();

  return (
    <div className="map-view" data-testid="map-view">
      <h1 className="map-view-title">Карта мира</h1>
      {isLoading ? <div className="empty-note">Загрузка карты.</div> : null}
      {!isLoading && error ? <div className="empty-note">{error}</div> : null}
      {!isLoading && !error && data ? (
        <div className="map-view-canvas-wrap">
          <SiteMapCanvas graph={data} lang={lang} onNavigate={onNavigate} />
        </div>
      ) : null}
    </div>
  );
}
