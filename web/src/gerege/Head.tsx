import { Link } from 'react-router';

/** Head is the name of a part, and the way to all of it. In Action the parts stand one level lower. */
export function Head({ title, more, as: H = 'h2' }: { title: string; as?: 'h2' | 'h3'; more?: { to: string; text: string; label?: string } }) {
  return (
    <div className="gerege-head">
      <H>{title}</H>
      {more && (
        <Link to={more.to} aria-label={more.label && `${more.label}: ${more.text}`}>
          {more.text}
        </Link>
      )}
    </div>
  );
}
