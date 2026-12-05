import { randomUUID } from 'node:crypto';
import { runSQL } from './database';

// 议题 17：预置一场 500 条消息的群聊，用来量首屏与滚动。消息与轮次直接落库，
// 不写鱼元流水，余额与计费口径不参与性能测量。
const SEATS = [41, 56, 20, 27, 17, 16, 39, 51] as const;
const ROUNDS = 56;
const MESSAGE_COUNT = 500;

type SeedOwner = {
  readonly kind: 'guest' | 'account';
  readonly key: string;
};

export type SeededGroupHistory = {
  readonly conversationId: string;
  readonly messageCount: number;
};

function quote(value: string): string {
  return "'" + value.split("'").join("''") + "'";
}

function minutesAgo(minutes: number): string {
  return "now() - interval '" + String(minutes) + " minutes'";
}

function question(round: number): string {
  return '第 ' + String(round) + ' 问：一个人怎样才算真的把一件事想清楚？';
}

function answer(round: number, seat: number): string {
  return (
    '第 ' +
    String(round) +
    ' 轮第 ' +
    String(seat) +
    ' 位：先把问题说清，再分辨哪些是事实、哪些只是习惯；能复述自己的理由，才算想清楚了一点。'
  );
}

/**
 * 500 = 55 轮 ×（1 句提问 + 8 位应答）+ 末轮（1 句提问 + 4 位应答）。
 * conversation.seats 固定为 8 位，消息 seq 从 1 连续到 500，轮次 seq 从 1 连续到 56。
 */
export function seedGroupHistory(owner: SeedOwner): SeededGroupHistory {
  const conversationId = randomUUID();
  const rounds: string[] = [];
  const messages: string[] = [];
  let seq = 0;

  for (let round = 1; round <= ROUNDS; round += 1) {
    const roundId = randomUUID();
    const seatCount = round === ROUNDS ? 4 : SEATS.length;
    const baseMinutes = (ROUNDS - round) * 10;
    rounds.push(
      '(' +
        [
          quote(roundId),
          quote(conversationId),
          String(round),
          quote('seed-' + String(round)),
          quote('question'),
          'null',
          quote(question(round)),
          quote('settled'),
          '0',
          minutesAgo(baseMinutes + 3),
          minutesAgo(baseMinutes),
          minutesAgo(baseMinutes),
        ].join(', ') +
        ')',
    );

    seq += 1;
    messages.push(
      '(' +
        [
          quote(randomUUID()),
          quote(conversationId),
          quote(roundId),
          String(seq),
          quote('user'),
          'null',
          'null',
          quote(question(round)),
          quote('done'),
          'null',
          minutesAgo(baseMinutes + 2),
        ].join(', ') +
        ')',
    );

    for (let seat = 1; seat <= seatCount; seat += 1) {
      seq += 1;
      const createdAt = minutesAgo(baseMinutes + 2 - seat * 0.2);
      messages.push(
        '(' +
          [
            quote(randomUUID()),
            quote(conversationId),
            quote(roundId),
            String(seq),
            quote('sage'),
            String(SEATS[seat - 1] ?? 41),
            String(seat),
            quote(answer(round, seat)),
            quote('done'),
            createdAt,
            createdAt,
          ].join(', ') +
          ')',
      );
    }
  }

  if (seq !== MESSAGE_COUNT) {
    throw new Error('预置消息数不是 500：' + String(seq));
  }

  const seatsLiteral = "'{" + SEATS.join(',') + "}'";
  const script = [
    'begin;',
    'insert into conversations (id, kind, owner_type, owner_key, sage_id, seats, created_at, last_activity_at) values (' +
      [
        quote(conversationId),
        quote('group'),
        quote(owner.kind),
        quote(owner.key),
        'null',
        seatsLiteral,
        minutesAgo(ROUNDS * 10 + 60),
        minutesAgo(1),
      ].join(', ') +
      ');',
    'insert into rounds (id, conversation_id, seq, request_id, trigger, mention_sage_id, user_input, status, charged_count, created_at, updated_at, settled_at) values ' +
      rounds.join(',\n') +
      ';',
    'insert into messages (id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status, first_text_at, created_at) values ' +
      messages.join(',\n') +
      ';',
    'commit;',
  ].join('\n');

  runSQL(script);

  return { conversationId, messageCount: MESSAGE_COUNT };
}
