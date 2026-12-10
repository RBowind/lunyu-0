import type { Sage } from '../domain/sage';
import { SEA_GROUPS } from '../domain/seaGroups';

export const ROUNDTABLE_SEATS = SEA_GROUPS.filter((group) => group.type === 'original');

export const ROUNDTABLE_SEAT_COUNT = ROUNDTABLE_SEATS.length;

export function pickRoundTableSeats(sages: readonly Sage[]): readonly Sage[] {
  const picked: Sage[] = [];
  for (const group of ROUNDTABLE_SEATS) {
    const seat = sages.find(
      (sage) => sage.seaGroup === group.key && sage.characterType === group.type,
    );
    if (seat !== undefined) picked.push(seat);
  }
  return picked;
}
