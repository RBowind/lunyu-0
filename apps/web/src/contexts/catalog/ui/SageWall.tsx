import { Link } from 'react-router';
import type { Sage } from '../domain/sage';
import { resolvePortrait } from './portraitAssets';

function SageFace({
  sage,
  index,
  eagerCount,
  priority,
}: {
  sage: Sage;
  index: number;
  eagerCount: number;
  priority: boolean;
}) {
  const portrait = resolvePortrait(sage.portraitUrl);
  return (
    <>
      {portrait === undefined ? (
        <span className="ly-sage__portrait" aria-hidden="true" />
      ) : (
        <img
          className="ly-sage__portrait"
          src={portrait}
          alt=""
          width={76}
          height={76}
          loading={index < eagerCount ? 'eager' : 'lazy'}
          fetchPriority={priority && index === 0 ? 'high' : 'auto'}
        />
      )}
      <span className="ly-sage__name">{sage.name}</span>
      <span className="ly-sage__title">{sage.title}</span>
      <span className="ly-visually-hidden">{sage.lifeLabel}</span>
    </>
  );
}

export function SageWall({
  sages,
  stale = false,
  onUnavailable,
  eagerCount = 3,
  priority = false,
}: {
  sages: readonly Sage[];
  stale?: boolean;
  onUnavailable?: ((sage: Sage) => void) | undefined;
  eagerCount?: number;
  priority?: boolean;
}) {
  return (
    <div className={stale ? 'ly-wall is-stale' : 'ly-wall'}>
      {sages.map((sage, index) =>
        stale ? (
          <button
            className="ly-sage"
            type="button"
            key={sage.id}
            onClick={() => {
              onUnavailable?.(sage);
            }}
          >
            <SageFace sage={sage} index={index} eagerCount={eagerCount} priority={priority} />
          </button>
        ) : (
          <Link className="ly-sage" key={sage.id} to={`/sages/${String(sage.id)}`}>
            <SageFace sage={sage} index={index} eagerCount={eagerCount} priority={priority} />
          </Link>
        ),
      )}
    </div>
  );
}
