// Further review pictures a parent can switch on.
import type { ListeningCard } from "../api/types.gen";
import { plural, timeText } from "../listening-period";
import type { ListeningKind } from "../listening";
import { m } from "../paraglide/messages.js";
import { clockTime } from "../time-format";
import { bar, figureBoxes, rankedRows } from "./cards-main";
import { css, NIGHT, SEA, TEAL } from "./contrast";
import { brand, heading, kicker, sub, times } from "./frame";
import { COVER, INNER, LEFT, type Pen } from "./pen";
import { lookOf, namedCards, type Scene } from "./scene";

export function howFar(pen: Pen, scene: Scene): void {
  pen.fill(TEAL);
  const cards = scene.report.played.filter((card) => !card.hidden && card.card_id),
    done = cards.filter((card) => card.finishes > 0);
  const part = cards.filter((card) => card.finishes === 0 && card.reached > 0);
  let y =
    heading(
      pen,
      m.review_how_far(),
      m.review_how_far_title({ finished: done.length, part: part.length }),
      brand(pen, scene),
      1,
    ) + 12;
  if (done.length) y = finishedRow(pen, scene, done, y) + 12;
  const rows = part.slice(0, pen.shape === "story" ? 6 : pen.tight ? 2 : 4),
    more = part.length - rows.length,
    step = 46;
  rows.forEach((card, i) => {
    const top = y + i * step,
      look = lookOf(scene, card.card_id),
      right = m.review_of({ reached: card.reached, chapters: card.chapters });
    pen.cover(look, scene.icon, { x: LEFT, y: top, width: 25 });
    pen.text(look.title, LEFT + 36, top + 3, { size: 14, weight: 700, width: 190, lines: 1 });
    bar(
      pen,
      { x: LEFT + 36, y: top + 27, width: 190, height: 6 },
      card.reached / Math.max(1, card.chapters),
      false,
      true,
    );
    pen.text(right, LEFT + INNER, top + 10, {
      size: 12,
      weight: 600,
      body: true,
      align: "right",
      width: 80,
    });
  });
  const legend = part.length ? m.review_chapters_note() : "";
  if (y + rows.length * step < pen.bottom - 12)
    sub(
      pen,
      more > 0 ? `${m.review_more_part({ count: more })} · ${legend}` : legend,
      y + rows.length * step - 6,
      1,
    );
}

function finishedRow(pen: Pen, scene: Scene, done: ListeningCard[], y: number): number {
  const width = pen.tight ? 30 : 40,
    shown = done.slice(0, 4);
  shown.forEach((card, i) => {
    const x = LEFT + i * (width + 10);
    pen.cover(lookOf(scene, card.card_id), scene.icon, { x, y, width });
    pen.badge("✓", x + width - 2, y + 2, 16);
  });
  const x = LEFT + shown.length * (width + 10) + 4,
    room = LEFT + INNER - x;
  const under = pen.text(m.review_finished(), x, y + 6, { size: 15, width: room });
  pen.text(
    done.length > shown.length
      ? m.review_and_more({ count: done.length - shown.length })
      : m.review_finished_sub(),
    x,
    under + 2,
    { size: 12, weight: 500, body: true, width: room, lines: 3 },
  );
  return y + width * COVER;
}

const PARTS = [
  [6, 12],
  [12, 17],
  [17, 20],
  [20, 30],
] as const;

export function whenWeListen(pen: Pen, scene: Scene): void {
  const { hours } = scene.report,
    names = [m.review_morning(), m.review_afternoon(), m.review_evening(), m.review_night()];
  pen.fill(NIGHT);
  const sums = PARTS.map(([from, to]) =>
    hours.reduce(
      (sum, ms, hour) => sum + ((hour >= from && hour < to) || hour + 24 < to ? ms : 0),
      0,
    ),
  );
  const best = sums.indexOf(Math.max(...sums)),
    [from, to] = PARTS[best] ?? PARTS[0],
    clock = (hour: number) => clockTime(`${hour % 24}:00`);
  const title = heading(pen, m.review_when(), names[best] ?? "", brand(pen, scene), 1);
  const y =
    sub(
      pen,
      m.review_between({ time: timeText(sums[best] ?? 0), from: clock(from), to: clock(to) }),
      title,
      1,
    ) + 14;
  const bottom = pen.bottom - (pen.tight ? 64 : 88),
    most = Math.max(1, ...hours),
    gap = 3,
    width = (INNER - gap * 23) / 24;
  hours.forEach((ms, hour) => {
    const height = Math.max(2, ((bottom - y) * ms) / most),
      inside = (hour >= from && hour < to) || hour + 24 < to;
    pen.box(LEFT + hour * (width + gap), bottom - height, width, height, {
      radius: 3,
      fill: css(inside ? pen.theme.accentLarge : pen.theme.mark),
    });
  });
  for (const hour of [0, 6, 12, 18, 24]) {
    pen.text(String(hour), LEFT + (INNER * hour) / 24, bottom + 4, {
      size: 10.5,
      weight: 600,
      body: true,
      align: hour === 0 ? "left" : hour === 24 ? "right" : "center",
    });
  }
  names.forEach((name, i) => {
    const x = LEFT + (i * INNER) / 4,
      top = bottom + (pen.tight ? 24 : 34),
      room = INNER / 4 - 6;
    pen.text(name, x, top, { size: 11, weight: 500, body: true, width: room });
    pen.text(timeText(sums[i] ?? 0), x, top + 16, {
      size: 13.5,
      weight: 700,
      width: room,
      ink: i === best ? "accent" : "words",
    });
  });
}

export function onRepeat(pen: Pen, scene: Scene): void {
  const [first, ...others] = scene.report.repeats;
  pen.fill(SEA);
  if (!first) return;
  const look = lookOf(scene, first.card_id);
  // A chapter's name says as much as its card's: it stays out when the card's title does.
  const name = (title: string, card: string) =>
    lookOf(scene, card).withheld ? lookOf(scene, card).title : title || lookOf(scene, card).title;
  const y =
    sub(
      pen,
      look.withheld || !first.title ? "" : m.review_from_card({ card: look.title }),
      heading(pen, m.review_on_repeat(), name(first.title, first.card_id), brand(pen, scene), 2),
      1,
    ) + 14;
  const rows = others.slice(0, 2),
    rest = rows.length * 54,
    width = Math.min(120, (pen.bottom - y - rest - 16) / COVER),
    height = width * COVER;
  pen.cover(look, scene.icon, { x: LEFT, y, width, shadow: true });
  const x = LEFT + width + 24,
    room = LEFT + INNER - x;
  pen.text(`${first.plays}×`, x, y + height / 2 - 42, {
    size: pen.tight ? 46 : 62,
    leading: 1,
    width: room,
    ink: "accentLarge",
  });
  pen.text(
    scene.kind === "week"
      ? m.review_played_week()
      : scene.kind === "month"
        ? m.review_played_month()
        : m.review_played_year(),
    x,
    y + height / 2 + 24,
    { size: 13.5, weight: 500, body: true, width: room, lines: 2 },
  );
  rankedRows(
    pen,
    scene,
    y + height + 16,
    rows.map((row) => ({
      id: row.card_id,
      title: name(row.title, row.card_id),
      right: times(row.plays),
    })),
    2,
  );
}

const BEFORE: Record<ListeningKind, [() => string, () => string, () => string]> = {
  week: [m.review_versus_week, m.review_this_week, m.review_week_before],
  month: [m.review_versus_month, m.review_this_month, m.review_month_before],
  year: [m.review_versus_year, m.review_this_year, m.review_year_before],
};

/** Keeps the dot on the line of the word before it. */
const DOT = "\u00a0· ";

function change(now: number, before: number): string {
  const by = Math.abs(now - before);
  return now === before
    ? m.review_same()
    : now > before
      ? m.review_more({ count: by })
      : m.review_fewer({ count: by });
}

export function versus(pen: Pen, scene: Scene): void {
  const { report, kind } = scene,
    before = report.previous;
  pen.fill(TEAL);
  if (!before) return;
  const [above, now, then] = BEFORE[kind],
    difference = report.milliseconds - before.milliseconds,
    time = timeText(Math.abs(difference));
  const title =
    Math.abs(difference) < 60000
      ? m.review_same_time()
      : difference > 0
        ? m.review_time_more({ time })
        : m.review_time_less({ time });
  let y = heading(pen, above(), title, brand(pen, scene), 1);
  if (report.running) y = sub(pen, m.review_same_part(), y, 1);
  y += 16;
  const most = Math.max(1, report.milliseconds, before.milliseconds),
    step = pen.tight ? 44 : 56;
  const rows: [string, number, boolean][] = [
    [now(), report.milliseconds, true],
    [then(), before.milliseconds, false],
  ];
  rows.forEach(([name, ms, first], i) =>
    playerBar(pen, y + i * step, [name, timeText(ms)], ms / most, first),
  );
  figureBoxes(
    pen,
    [
      [
        report.sessions,
        `${plural(report.sessions, m.review_sessions_one, m.review_sessions)}${DOT}${change(report.sessions, before.sessions)}`,
      ],
      [
        report.cards,
        `${plural(report.cards, m.review_different_cards_one, m.review_different_cards)}${DOT}${change(report.cards, before.cards)}`,
      ],
      [report.finished, `${m.review_finished()}${DOT}${change(report.finished, before.finished)}`],
    ],
    y + step * 2 + 6,
  );
}

function playerBar(
  pen: Pen,
  y: number,
  [name, time]: [string, string],
  part: number,
  first: boolean,
): void {
  const right = pen.measure(time, { size: 13, weight: 600, body: true });
  pen.text(name, LEFT, y, { size: 15.5, weight: 700, width: INNER - right - 12 });
  pen.text(time, LEFT + INNER, y + 2, { size: 13, weight: 600, body: true, align: "right" });
  bar(pen, { x: LEFT, y: y + 23, width: INNER, height: 10 }, part, first, true);
}

export function firstPlays(pen: Pen, scene: Scene): void {
  const named = namedCards(scene.report),
    fresh = named.filter((card) => card.first_play);
  pen.fill(TEAL);
  const loyal = named
    .filter((card) => card.weeks_running > 1 && !card.first_play)
    .sort((a, b) => b.weeks_running - a.weeks_running)[0];
  const title = fresh.length
    ? plural(fresh.length, m.review_new_one, () => m.review_new({ count: fresh.length }))
    : m.review_still_going();
  const y = heading(pen, m.review_first_plays(), title, brand(pen, scene), 1) + 16,
    end = loyal ? pen.bottom - 84 : pen.bottom;
  const columns = Math.min(fresh.length, 4),
    gap = 14,
    width = Math.min(130, (INNER - gap * 3) / Math.max(columns, 2.4), (end - y - 46) / COVER);
  fresh.slice(0, 4).forEach((card, i) => {
    const x = LEFT + i * (width + gap),
      look = lookOf(scene, card.card_id);
    pen.cover(look, scene.icon, { x, y, width });
    const under = pen.text(look.title, x, y + width * COVER + 6, {
      size: 12.5,
      weight: 700,
      width,
      lines: 2,
      leading: 1.1,
    });
    pen.text(timeText(card.milliseconds), x, under + 1, {
      size: 11,
      weight: 500,
      body: true,
      width,
    });
  });
  if (!loyal) return;
  pen.line(end + 4);
  kicker(pen, m.review_still_going(), end + 12, 9.5);
  const look = lookOf(scene, loyal.card_id);
  pen.cover(look, scene.icon, { x: LEFT, y: end + 28, width: 30 });
  const under = pen.text(look.title, LEFT + 42, end + 32, {
    size: 15,
    weight: 700,
    width: INNER - 42,
  });
  pen.text(m.review_weeks_running({ weeks: loyal.weeks_running }), LEFT + 42, under + 1, {
    size: 12,
    weight: 500,
    body: true,
    width: INNER - 42,
  });
}

export function byPlayer(pen: Pen, scene: Scene): void {
  const players = scene.report.players.slice(0, pen.shape === "story" ? 7 : pen.tight ? 4 : 5),
    most = players[0]?.milliseconds || 1;
  pen.fill(NIGHT);
  const y =
    heading(
      pen,
      m.review_by_player(),
      m.review_player_led({ player: players[0]?.name ?? "" }),
      brand(pen, scene),
      2,
    ) + 14;
  const step = Math.min(76, (pen.bottom - y) / Math.max(1, players.length));
  players.forEach((player, i) => {
    playerBar(
      pen,
      y + i * step,
      [player.name, timeText(player.milliseconds)],
      player.milliseconds / most,
      i === 0,
    );
    if (player.card_id && scene.choices.titles && step >= 52) {
      pen.text(
        m.review_mostly({ card: lookOf(scene, player.card_id).title }),
        LEFT,
        y + i * step + 37,
        { size: 11.5, weight: 500, body: true, width: INNER },
      );
    }
  });
}
