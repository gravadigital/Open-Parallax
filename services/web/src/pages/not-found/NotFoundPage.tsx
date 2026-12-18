import React from 'react';
import { Link, useNavigate } from 'react-router-dom';
import Button from '../../components/ui/button/Button';
import EmptyState from '../../components/ui/empty-state/EmptyState';
import { SearchIcon } from '../../components/ui/icons/Icons';
import { useT } from '../../i18n';
import './NotFoundPage.css';

export interface NotFoundPageProps {
  /**
   * The event page without a session (EXP-10): the event may be private, so it also offers to sign
   * in and come back to this path (with its invitation link, if it was entered through one).
   */
  loginPath?: string;
}

/** Ruta `*`: lo que se buscaba no existe (o no está disponible); siempre ofrece una salida. */
const NotFoundPage: React.FC<NotFoundPageProps> = ({ loginPath }) => {
  const { t } = useT();
  const navigate = useNavigate();
  const columnRef = React.useRef<HTMLDivElement>(null);
  const documentTitle = t('notFound.documentTitle');

  React.useEffect(() => {
    const previous = document.title;
    document.title = documentTitle;
    return () => {
      document.title = previous;
    };
  }, [documentTitle]);

  React.useEffect(() => {
    const heading = columnRef.current?.querySelector('h1');
    if (heading) {
      heading.setAttribute('tabindex', '-1');
      heading.focus();
    }
  }, []);

  return (
    <div className="nf-page">
      <div className="nf-page__column" ref={columnRef}>
        <EmptyState
          variant="page"
          icon={<SearchIcon />}
          title={t('notFound.title')}
          description={t(loginPath ? 'notFound.descriptionSignIn' : 'notFound.description')}
          action={
            loginPath
              ? { label: t('notFound.signIn'), onClick: () => navigate(loginPath) }
              : { label: t('notFound.goToEvents'), onClick: () => navigate('/events') }
          }
        />
        {loginPath && (
          <Button variant="secondary" className="nf-page__secondary" onClick={() => navigate('/events')}>
            {t('notFound.goToEvents')}
          </Button>
        )}
        <Link to="/" className="nf-page__link">
          {t('notFound.backHome')}
        </Link>
      </div>
    </div>
  );
};

export default NotFoundPage;
