import { Fragment } from 'react';
import type { Sage } from '../domain/sage';
import {
  groupSagesBySea,
  SEA_GROUP_NUMERALS,
  SEA_GROUPS,
  type SeaGroup,
} from '../domain/seaGroups';
import { SageWall } from './SageWall';

function groupTitleId(group: SeaGroup): string {
  return `sea-group-${group.key}`;
}

function SeaGroupHead({ group }: { group: SeaGroup }) {
  return (
    <header className="ly-sea-group__head">
      <span className="ly-sea-group__badge" aria-hidden="true">
        {SEA_GROUP_NUMERALS[group.order]}
      </span>
      <h3 className="ly-sea-group__title" id={groupTitleId(group)}>
        {group.label}
      </h3>
      <span className="ly-sea-group__label-en" aria-hidden="true">
        {group.labelEn}
      </span>
      <p className="ly-sea-group__description">{group.description}</p>
      <span className="ly-sea-group__count">{group.seats} 位</span>
    </header>
  );
}

function SeaDivider() {
  return (
    <div className="ly-sea-divider" role="separator">
      论鱼八海
    </div>
  );
}

export function SeaGroups({
  sages,
  stale = false,
  onUnavailable,
}: {
  sages: readonly Sage[];
  stale?: boolean;
  onUnavailable?: (sage: Sage) => void;
}) {
  return (
    <div className="ly-sea-groups">
      {groupSagesBySea(sages).map(({ group, sages: groupSages }) => (
        <Fragment key={group.key}>
          {group.order === 1 ? <SeaDivider /> : null}
          <section className="ly-sea-group" aria-labelledby={groupTitleId(group)}>
            <SeaGroupHead group={group} />
            {groupSages.length === 0 ? (
              <p className="ly-sea-group__empty">这一海还没有智者</p>
            ) : (
              <SageWall
                sages={groupSages}
                stale={stale}
                onUnavailable={onUnavailable}
                eagerCount={group.order < 2 ? group.seats : 0}
                priority={group.order === 0}
              />
            )}
          </section>
        </Fragment>
      ))}
    </div>
  );
}

export function SeaGroupsLoading() {
  return (
    <div className="ly-sea-groups" aria-busy="true">
      {SEA_GROUPS.map((group) => (
        <Fragment key={group.key}>
          {group.order === 1 ? <SeaDivider /> : null}
          <section className="ly-sea-group" aria-labelledby={groupTitleId(group)}>
            <SeaGroupHead group={group} />
            <div className="ly-wall">
              {Array.from({ length: group.seats }, (_, index) => (
                <div className="ly-sage" key={index}>
                  <span className="ly-skeleton ly-skeleton--circle is-breathing" />
                  <span className="ly-skeleton ly-skeleton--line ly-skeleton--name" />
                </div>
              ))}
            </div>
          </section>
        </Fragment>
      ))}
    </div>
  );
}
