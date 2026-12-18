import React from 'react';
import { Link, useNavigate } from 'react-router-dom';
import Callout from '../../components/ui/callout/Callout';
import EmptyState from '../../components/ui/empty-state/EmptyState';
import { PlusIcon } from '../../components/ui/icons/Icons';
import EventCollection from '../../components/events/event-collection/EventCollection';
import PendingList from '../../components/events/pending-list/PendingList';
import { useAuth } from '../../context/AuthContext';
import { useT } from '../../i18n';
import { pendingTasks } from '../../domain/events';
import { UserService } from '../../services/api';
import type { MyEvent } from '../../types';
import '../../components/ui/visually-hidden.css';
import './MyEventsPage.css';

type LoadState = { status: 'loading' | 'ready' | 'error'; items: MyEvent[] };

const byCreatedDesc = (a: MyEvent, b: MyEvent): number =>
  b.created_at.localeCompare(a.created_at);

/**
 * Mis eventos (EXP-12), con la disposición de «Mi espacio» de la propuesta visual: arriba lo
 * pendiente y debajo, una sección bajo la otra, donde participa y lo que organiza, con la misma
 * fila del listado de Eventos.
 */
const MyEventsPage: React.FC = () => {
  const { t } = useT();
  const { user } = useAuth();
  const navigate = useNavigate();
  const userId = user?.id ?? null;
  const [state, setState] = React.useState<LoadState>({ status: 'loading', items: [] });
  const requestId = React.useRef(0);

  const load = React.useCallback(() => {
    if (!userId) return;
    const id = ++requestId.current;
    setState({ status: 'loading', items: [] });
    UserService.getMyEvents(userId)
      .then((items) => {
        if (id === requestId.current) setState({ status: 'ready', items });
      })
      .catch(() => {
        if (id === requestId.current) setState({ status: 'error', items: [] });
      });
  }, [userId]);

  React.useEffect(() => {
    load();
    return () => {
      requestId.current += 1;
    };
  }, [load]);

  const organizing = React.useMemo(
    () => state.items.filter((e) => e.role === 'creator').sort(byCreatedDesc),
    [state.items]
  );
  const participating = React.useMemo(
    () => state.items.filter((e) => e.role === 'participant').sort(byCreatedDesc),
    [state.items]
  );
  const tasks = React.useMemo(() => pendingTasks(state.items), [state.items]);

  if (!user) return null;

  const loading = state.status === 'loading';
  const participatingTitle = t('myEvents.participatingTitle');
  const organizingTitle = t('myEvents.organizingTitle');

  return (
    <div className="mye-page">
      <section className="mye-band">
        <div className="mye-wrap mye-band__inner">
          <h1 className="mye-title">{t('myEvents.title')}</h1>
          <Link to="/events/create" className="ui-button ui-button--md mye-band__cta">
            <PlusIcon width={18} height={18} />
            {t('myEvents.create')}
          </Link>
        </div>
      </section>

      <div className="mye-wrap mye-content">
        {state.status === 'error' && (
          <Callout tone="error" action={{ label: t('common.retry'), onClick: load }}>
            {t('myEvents.error')}
          </Callout>
        )}

        {loading && (
          <p role="status" className="ui-visually-hidden">
            {t('myEvents.loading')}
          </p>
        )}

        {state.status === 'ready' && tasks.length > 0 && (
          <section className="mye-section">
            <h2 className="mye-section__title">{t('events.pending.title')}</h2>
            <PendingList tasks={tasks} label={t('events.pending.title')} />
          </section>
        )}

        {state.status !== 'error' && (
          <>
            <section className="mye-section">
              <h2 className="mye-section__title">{participatingTitle}</h2>
              {loading || participating.length > 0 ? (
                <EventCollection
                  variant="participant"
                  caption={participatingTitle}
                  captionHidden
                  rows={participating}
                  userId={userId}
                  loading={loading}
                  skeletonRows={3}
                />
              ) : (
                <EmptyState
                  variant="inline"
                  headingLevel={3}
                  title={t('myEvents.participatingEmpty')}
                  action={{
                    label: t('myEvents.participatingEmptyAction'),
                    onClick: () => navigate('/events'),
                  }}
                />
              )}
            </section>

            <section className="mye-section">
              <h2 className="mye-section__title">{organizingTitle}</h2>
              {loading || organizing.length > 0 ? (
                <EventCollection
                  variant="organizer"
                  caption={organizingTitle}
                  captionHidden
                  rows={organizing}
                  userId={userId}
                  loading={loading}
                  skeletonRows={3}
                  footer={
                    loading ? undefined : (
                      <Link to="/events/create" className="mye-section__link">
                        {t('myEvents.organizingCreate')}
                      </Link>
                    )
                  }
                />
              ) : (
                <EmptyState
                  variant="inline"
                  headingLevel={3}
                  title={t('myEvents.organizingEmpty')}
                  action={{
                    label: t('myEvents.organizingEmptyAction'),
                    onClick: () => navigate('/events/create'),
                  }}
                />
              )}
            </section>
          </>
        )}
      </div>
    </div>
  );
};

export default MyEventsPage;
