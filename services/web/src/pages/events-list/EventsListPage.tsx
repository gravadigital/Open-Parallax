import React from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import Button from '../../components/ui/button/Button';
import Callout from '../../components/ui/callout/Callout';
import EmptyState from '../../components/ui/empty-state/EmptyState';
import FilterTabs from '../../components/ui/filter-tabs/FilterTabs';
import SelectField from '../../components/ui/select-field/SelectField';
import TextField from '../../components/ui/text-field/TextField';
import ViewToggle from '../../components/ui/view-toggle/ViewToggle';
import { GridIcon, ListIcon } from '../../components/ui/icons/Icons';
import EventCollection from '../../components/events/event-collection/EventCollection';
import type { EventView } from '../../components/events/event-collection/EventCollection';
import { useAuth } from '../../context/AuthContext';
import { useT } from '../../i18n';
import { useCategoryNames } from '../../hooks/useCategoryNames';
import { EVENTS_PAGE_SIZE, SEARCH_DEBOUNCE_MS, parseStageFilter } from '../../domain/events';
import type { StageFilter } from '../../domain/events';
import { CATEGORIES, parseCategoryFilter } from '../../domain/categories';
import type { CategoryFilter } from '../../domain/categories';
import { loginPathFor } from '../../domain/redirect';
import { EventService, UserService } from '../../services/api';
import type { EventListPage, MyEvent, StageCounts } from '../../types';
import '../../components/ui/visually-hidden.css';
import './EventsListPage.css';

const RESULTS_ID = 'evl-results';
const HOW_STEPS = ['howStep1', 'howStep2', 'howStep3', 'howStep4'] as const;
const HOW_IT_WORKS_PATH = '/#como-funciona';

/** Vista elegida del listado, recordada en el navegador (EXP-11). */
export const EVENTS_VIEW_KEY = 'openparallax_events_view';

const readView = (): EventView => {
  try {
    return localStorage.getItem(EVENTS_VIEW_KEY) === 'grid' ? 'grid' : 'list';
  } catch {
    return 'list';
  }
};

type ListState = { status: 'loading' | 'ready' | 'error'; data: EventListPage | null };

const parsePage = (raw: string | null): number => {
  const n = Number.parseInt(raw ?? '', 10);
  return Number.isFinite(n) && n >= 1 ? n : 1;
};

const EventsListPage: React.FC = () => {
  const { t } = useT();
  const { user } = useAuth();
  const navigate = useNavigate();
  const categoryNames = useCategoryNames();
  const [searchParams, setSearchParams] = useSearchParams();

  const userId = user?.id ?? null;
  const stage: StageFilter = parseStageFilter(searchParams.get('stage'));
  const category: CategoryFilter = parseCategoryFilter(searchParams.get('category'));
  const urlQuery = (searchParams.get('q') ?? '').trim();
  const page = parsePage(searchParams.get('page'));

  const [view, setView] = React.useState<EventView>(readView);
  const [query, setQuery] = React.useState(urlQuery);
  const lastCommitted = React.useRef(urlQuery);
  const [list, setList] = React.useState<ListState>({ status: 'loading', data: null });
  const [counts, setCounts] = React.useState<StageCounts | null>(null);
  const [listTick, setListTick] = React.useState(0);
  const [myEvents, setMyEvents] = React.useState<MyEvent[]>([]);
  const listRequest = React.useRef(0);

  // ---------- Listado público ----------
  React.useEffect(() => {
    const id = ++listRequest.current;
    setList((prev) => ({ status: 'loading', data: prev.data }));
    const params: Parameters<typeof EventService.listEvents>[0] = { page, limit: EVENTS_PAGE_SIZE };
    if (urlQuery) params.q = urlQuery;
    if (stage !== 'all') params.stage = stage;
    if (category !== 'all') params.category = category;
    EventService.listEvents(params)
      .then((result) => {
        if (id !== listRequest.current) return;
        setList({ status: 'ready', data: result });
        setCounts(result.stageCounts);
      })
      .catch(() => {
        if (id !== listRequest.current) return;
        setList({ status: 'error', data: null });
      });
    return () => {
      listRequest.current += 1;
    };
  }, [stage, category, urlQuery, page, listTick]);

  // ---------- Mis eventos (solo con sesión): resuelven la acción de cada fila (EXP-06) ----------
  React.useEffect(() => {
    if (!userId) return;
    let active = true;
    UserService.getMyEvents(userId)
      .then((items) => {
        if (active) setMyEvents(items);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, [userId]);

  // ---------- Búsqueda con debounce ----------
  const commitQuery = React.useCallback(
    (value: string) => {
      const trimmed = value.trim();
      lastCommitted.current = trimmed;
      if (trimmed === (searchParams.get('q') ?? '').trim()) return;
      const next = new URLSearchParams(searchParams);
      if (trimmed) next.set('q', trimmed);
      else next.delete('q');
      next.delete('page');
      setSearchParams(next, { replace: true });
    },
    [searchParams, setSearchParams]
  );

  React.useEffect(() => {
    const handle = setTimeout(() => commitQuery(query), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(handle);
  }, [query, commitQuery]);

  // Navegación atrás/adelante: la URL manda sobre el texto local.
  React.useEffect(() => {
    if (urlQuery === lastCommitted.current) return;
    lastCommitted.current = urlQuery;
    setQuery(urlQuery);
  }, [urlQuery]);

  const setFilter = (key: 'stage' | 'category', value: string): void => {
    const next = new URLSearchParams(searchParams);
    if (value === 'all') next.delete(key);
    else next.set(key, value);
    next.delete('page');
    setSearchParams(next);
  };

  const goToPage = (target: number): void => {
    const next = new URLSearchParams(searchParams);
    if (target > 1) next.set('page', String(target));
    else next.delete('page');
    setSearchParams(next);
  };

  const clearFilters = (): void => {
    lastCommitted.current = '';
    setQuery('');
    setSearchParams({});
  };

  const clearSearch = (): void => {
    setQuery('');
    commitQuery('');
  };

  const changeView = (next: EventView): void => {
    setView(next);
    try {
      localStorage.setItem(EVENTS_VIEW_KEY, next);
    } catch {
      // Sin almacenamiento la vista vale solo para esta visita.
    }
  };

  // ---------- Derivados ----------
  const myEventsById = React.useMemo(
    () => Object.fromEntries(myEvents.map((e) => [e.id, e])) as Record<string, MyEvent>,
    [myEvents]
  );
  const createPath = userId ? '/events/create' : loginPathFor('/events/create');
  const total = counts ? counts.participation + counts.voting + counts.results : 0;
  const filtersActive = stage !== 'all' || category !== 'all' || urlQuery !== '';

  const tabOptions = [
    { value: 'all', label: t('events.list.filterAll'), count: counts ? total : undefined },
    { value: 'participation', label: t('events.list.filterParticipation'), count: counts?.participation },
    { value: 'voting', label: t('events.list.filterVoting'), count: counts?.voting },
    { value: 'results', label: t('events.list.filterResults'), count: counts?.results },
  ].map((option) => ({
    ...option,
    accessibleLabel:
      option.count === undefined
        ? undefined
        : t('events.list.filterAccessible', { label: option.label, count: option.count }),
  }));

  const categoryOptions = [
    { value: 'all', label: t('category.filterAll') },
    ...CATEGORIES.map((id) => ({ value: id, label: categoryNames[id] })),
  ];

  const data = list.data;
  const pagination = data?.pagination;
  const stageOrder: Record<EventListPage['items'][number]['stage'], number> = {
    participation: 0,
    voting: 1,
    results: 2,
    creation: 3,
  };
  const orderedItems = data?.items.slice().sort((left, right) => stageOrder[left.stage] - stageOrder[right.stage]);

  return (
    <div className="evl-page">
      <section className="evl-band">
        <div className="evl-wrap evl-band__inner">
          <div className="evl-band__copy">
            {counts && <p className="evl-eyebrow">{t('events.list.eyebrow', { count: total })}</p>}
            <h1 className="evl-title">{t('events.list.title')}</h1>
            <p className="evl-subtitle">
              {userId ? t('events.list.subtitle') : t('events.list.subtitleGuest')}
            </p>
          </div>
          <Link to={createPath} className="ui-button ui-button--md evl-band__cta">
            {t('events.list.createGuest')}
          </Link>
        </div>
      </section>

      <section className="evl-section">
        <div className="evl-wrap evl-content">
          <nav className="evl-how" aria-label={t('events.list.howTitle')}>
            <ol className="evl-how__steps">
              {HOW_STEPS.map((key, index) => (
                <li key={key} className="evl-how__step">
                  <span className="evl-how__number" aria-hidden="true">
                    {index + 1}
                  </span>
                  {t(`events.list.${key}` as const)}
                </li>
              ))}
            </ol>
            <Link to={HOW_IT_WORKS_PATH} className="evl-how__link">
              {t('events.list.howLink')} →
            </Link>
          </nav>

          {/* Dos filas fijas, del ancho del listado: qué se ve (etapa) y cómo (lista o cuadrícula);
              debajo, la búsqueda y la categoría. */}
          <div className="evl-toolbar">
            <div className="evl-toolbar__row">
              <div className="evl-filters">
                <FilterTabs
                  options={tabOptions}
                  value={stage}
                  onChange={(value) => setFilter('stage', value)}
                  loading={list.status === 'loading' && !counts}
                  controls={RESULTS_ID}
                  label={t('events.list.filtersLabel')}
                />
              </div>
              <div className="evl-view">
                <ViewToggle<EventView>
                  label={t('events.list.viewLabel')}
                  value={view}
                  onChange={changeView}
                  options={[
                    { value: 'grid', label: t('events.list.viewGrid'), icon: <GridIcon /> },
                    { value: 'list', label: t('events.list.viewList'), icon: <ListIcon /> },
                  ]}
                />
              </div>
            </div>
            <div className="evl-toolbar__row evl-toolbar__row--search">
              <div className="evl-search">
                <TextField
                  variant="search"
                  label={t('events.list.searchLabel')}
                  placeholder={t('events.list.searchPlaceholder')}
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  onClear={clearSearch}
                  clearLabel={t('events.list.searchClear')}
                />
              </div>
              <SelectField
                className="evl-category"
                label={t('category.filterLabel')}
                labelHidden
                options={categoryOptions}
                value={category}
                onChange={(value) => setFilter('category', value)}
              />
            </div>
          </div>

          <p className="ui-visually-hidden" aria-live="polite">
            {list.status === 'ready' && pagination
              ? t('events.list.resultsCount', { count: pagination.total })
              : ''}
          </p>

          <div id={RESULTS_ID} className="evl-results">
            {list.status === 'loading' && (
              <>
                <p role="status" className="ui-visually-hidden">
                  {t('events.list.loading')}
                </p>
                <EventCollection
                  variant="public"
                  caption={t('events.list.title')}
                  captionHidden
                  rows={[]}
                  userId={userId}
                  loading
                  skeletonRows={5}
                />
              </>
            )}
            {list.status === 'error' && (
              <Callout
                tone="error"
                action={{ label: t('common.retry'), onClick: () => setListTick((n) => n + 1) }}
              >
                {t('events.list.error')}
              </Callout>
            )}
            {list.status === 'ready' && data && data.items.length === 0 && (
              <EmptyState
                variant="inline"
                headingLevel={2}
                title={filtersActive ? t('events.list.noMatches') : t('events.list.noEvents')}
                action={
                  filtersActive
                    ? { label: t('events.list.clearFilters'), onClick: clearFilters }
                    : { label: t('events.list.createGuest'), onClick: () => navigate(createPath) }
                }
              />
            )}
            {list.status === 'ready' && data && data.items.length > 0 && (
              <EventCollection
                view={view}
                variant="public"
                caption={t('events.list.title')}
                captionHidden
                rows={orderedItems ?? []}
                userId={userId}
                myEventsById={myEventsById}
              />
            )}
            {list.status === 'ready' && pagination && pagination.totalPages > 1 && (
              <nav className="evl-pagination" aria-label={t('events.list.paginationLabel')}>
                <Button
                  variant="tertiary"
                  size="sm"
                  disabled={pagination.page <= 1}
                  onClick={() => goToPage(pagination.page - 1)}
                >
                  {t('events.list.previous')}
                </Button>
                <span className="evl-pagination__text">
                  {t('events.list.pageOf', { page: pagination.page, total: pagination.totalPages })}
                </span>
                <Button
                  variant="tertiary"
                  size="sm"
                  disabled={pagination.page >= pagination.totalPages}
                  onClick={() => goToPage(pagination.page + 1)}
                >
                  {t('events.list.next')}
                </Button>
              </nav>
            )}
          </div>
        </div>
      </section>
    </div>
  );
};

export default EventsListPage;
