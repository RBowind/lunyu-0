import { Link } from 'react-router';
import type { Sage } from '../domain/sage';
import { resolvePortrait } from './portraitAssets';

export function SageWall({ sages }: { sages: readonly Sage[] }) {
  return (
    <div className="ly-wall">
      {sages.map((sage, index) => {
        const portrait = resolvePortrait(sage.portraitUrl);
        return (
          <Link className="ly-sage" key={sage.id} to={`/sages/${String(sage.id)}`}>
            {portrait === undefined ? (
              <span className="ly-sage__portrait" aria-hidden="true" />
            ) : (
              <img
                className="ly-sage__portrait"
                src={portrait}
                alt=""
                width={76}
                height={76}
                loading={index < 3 ? 'eager' : 'lazy'}
                fetchPriority={index === 0 ? 'high' : 'auto'}
              />
            )}
            <span className="ly-sage__name">{sage.name}</span>
            <span className="ly-sage__title">{sage.title}</span>
            <span className="ly-visually-hidden">{sage.lifeLabel}</span>
          </Link>
        );
      })}
    </div>
  );
}
