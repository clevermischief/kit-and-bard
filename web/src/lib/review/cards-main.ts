// The usual review pictures: the period on one card, top card and five, days, records,
// calendar and finished cards.
import type { ListeningDay, ListeningSpan } from "../api/types.gen";
import { formatDay, formatRange, plural, timeText } from "../listening-period";
import { m } from "../paraglide/messages.js";
import { bigTime, brand, coverGround, heading, kicker, note, sub } from "./frame";
import { AMBER, css, NIGHT, SEA, TEAL } from "./contrast";
import { COVER, INNER, LEFT, WIDTH, type Pen } from "./pen";
import { lookOf, namedCards, type Figure, type Scene } from "./scene";

const dayName = (day: string) => formatDay(day, { weekday: "long", day: "numeric", month: "long" });

export function summary(pen: Pen, scene: Scene): void {
  const { report, choices } = scene,
    shown = (figure: Figure) => !choices.hidden.includes(figure);
  coverGround(pen, scene);
  let y = brand(pen, scene, choices.label) + (pen.tight ? 0 : 8);
  if (shown("time")) {
    y = bigTime(
      pen,
      report.milliseconds,
      { x: LEFT, y, size: pen.tight ? 52 : 62 },
      scene.kind === "year",
    );
    y = sub(pen, m.review_summary_sub(), y, 1);
  }
  const boxes: [Figure, number, string][] = [
    [
      "finished",
      report.finished,
      plural(report.finished, m.review_cards_finished_one, m.review_cards_finished),
    ],
    [
      "sessions",
      report.sessions,
      plural(report.sessions, m.review_sessions_one, m.review_sessions),
    ],
    [
      "cards",
      report.cards,
      plural(report.cards, m.review_different_cards_one, m.review_different_cards),
    ],
  ];
  y = figureBoxes(
    pen,
    boxes.filter(([figure]) => shown(figure)).map(([, value, text]) => [value, text]),
    y + (pen.tight ? 10 : 16),
  );
  y = summaryTops(pen, scene, y + (pen.tight ? 11 : 16));
  if (!pen.tight) note(pen, scene, y);
}

export function figureBoxes(pen: Pen, boxes: [number, string][], y: number): number {
  if (!boxes.length) return y;
  const gap = 8,
    width = (INNER - gap * (boxes.length - 1)) / boxes.length,
    height = pen.tight ? 56 : 68;
  boxes.forEach(([value, text], i) => {
    const x = LEFT + i * (width + gap);
    pen.box(x, y, width, height, { radius: 12, fill: pen.theme.box, stroke: pen.theme.rule });
    pen.text(value.toLocaleString(), x + 10, y + (pen.tight ? 7 : 10), {
      size: pen.tight ? 22 : 26,
      leading: 1,
      width: width - 20,
    });
    pen.text(text, x + 10, y + (pen.tight ? 31 : 39), {
      size: 10.5,
      weight: 500,
      body: true,
      width: width - 16,
      lines: 2,
      leading: 1.15,
    });
  });
  return y + height;
}

function summaryTops(pen: Pen, scene: Scene, y: number): number {
  const { report, choices } = scene,
    top =
      choices.titles && !choices.hidden.includes("top_card") ? namedCards(report)[0] : undefined;
  const when = choices.hidden.includes("top_when") ? null : topWhen(scene),
    both = top && when,
    width = both ? (INNER - 14) / 2 : INNER;
  let bottom = y;
  const block = (x: number, room: number, lines: [string, string, string]) => {
    const under = kicker(pen, lines[0], y, 9.5, { x, width: room });
    const title = pen.text(lines[1], x, under + 3, {
      size: pen.tight ? 13.5 : 16,
      width: room,
      lines: 2,
      leading: 1.12,
    });
    bottom = Math.max(
      bottom,
      pen.text(lines[2], x, title + 2, {
        size: 11.5,
        weight: 500,
        body: true,
        width: room,
        lines: 1,
      }),
    );
  };
  if (top) {
    const cover = pen.tight ? 28 : 34,
      look = lookOf(scene, top.card_id);
    pen.cover(look, scene.icon, { x: LEFT, y, width: cover });
    block(LEFT + cover + 9, width - cover - 9, [
      m.review_top_card(),
      look.title,
      timeText(top.milliseconds),
    ]);
    bottom = Math.max(bottom, y + cover * COVER);
  }
  if (when) block(both ? LEFT + width + 14 : LEFT, width, when);
  return bottom;
}

function topWhen({ kind, report }: Scene): [string, string, string] | null {
  if (kind === "year" && report.top_month)
    return [
      m.review_top_month(),
      monthName(report.top_month),
      timeText(report.top_month.milliseconds),
    ];
  if (!report.top_day) return null;
  return [
    m.review_top_day(),
    formatDay(report.top_day.day, { weekday: "long" }),
    `${formatDay(report.top_day.day, { day: "numeric", month: "short" })} · ${timeText(report.top_day.milliseconds)}`,
  ];
}

const monthName = (span: ListeningSpan) => formatDay(span.first, { month: "long" });

export function topCard(pen: Pen, scene: Scene): void {
  const card = namedCards(scene.report)[0];
  pen.fill(TEAL);
  if (!card) return;
  const under = pen.top + 46,
    words = pen.tight ? 92 : 112,
    room = pen.bottom - words - under - 18;
  const width = Math.min(pen.shape === "story" ? 190 : 150, room / COVER),
    height = width * COVER,
    c = pen.ctx,
    middle = under + 8 + room / 2;
  c.fillStyle = css(AMBER);
  c.beginPath();
  c.arc(WIDTH / 2, middle, Math.min(room / 2 + 4, 150), 0, Math.PI * 2);
  c.fill();
  c.save();
  c.translate(WIDTH / 2, middle);
  c.rotate((-4 * Math.PI) / 180);
  const look = lookOf(scene, card.card_id);
  pen.cover(look, scene.icon, { x: -width / 2, y: -height / 2, width, shadow: true });
  c.restore();
  brand(pen, scene);
  const y = pen.bottom - words,
    title = pen.text(look.title, LEFT, kicker(pen, m.review_top_card(), y) + 5, {
      size: pen.tight ? 23 : 26,
      spacing: -0.025,
      leading: 1.06,
      lines: 2,
    });
  sub(
    pen,
    `${timeText(card.milliseconds)} · ${m.review_played_on({ days: card.days, total: scene.report.days_counted })}`,
    title,
    1,
  );
}

export function topFive(pen: Pen, scene: Scene): void {
  pen.fill(NIGHT);
  const cards = namedCards(scene.report).slice(0, 5),
    most = cards[0]?.milliseconds ?? 1;
  const y =
    heading(
      pen,
      m.review_most_played(),
      cards.length === 5 ? m.review_top_five() : m.review_top_cards(),
      brand(pen, scene),
      1,
    ) + 12;
  rankedRows(
    pen,
    scene,
    y,
    cards.map((card) => ({
      id: card.card_id,
      title: "",
      right: timeText(card.milliseconds),
      part: card.milliseconds / most,
    })),
  );
}

export interface RankedRow {
  id: string;
  title: string;
  right: string;
  part?: number;
  plain?: boolean;
}

/** Rows of cover, title, bar and figure that share the height left. */
export function rankedRows(pen: Pen, scene: Scene, y: number, rows: RankedRow[], from = 1): number {
  const step = Math.min(
      pen.shape === "story" ? 78 : 60,
      (pen.bottom - y) / Math.max(1, rows.length),
    ),
    cover = Math.min(44, (step - 6) / COVER);
  rows.forEach((row, i) => {
    const top = y + i * step,
      middle = top + (step - 6) / 2,
      look = lookOf(scene, row.id),
      x = LEFT + (row.plain ? 0 : 26) + cover + 10;
    if (!row.plain)
      pen.text(String(i + from), LEFT + 8, middle - 10, {
        size: 17,
        ink: "accent",
        align: "center",
        width: 24,
      });
    pen.cover(look, scene.icon, { x: x - cover - 10, y: top, width: cover });
    const right = pen.measure(row.right, { size: 12, weight: 600, body: true }),
      width = LEFT + INNER - x - right - 10;
    pen.text(row.title || look.title, x, middle - (row.part === undefined ? 9 : 14), {
      size: 14.5,
      weight: 700,
      width,
      lines: 1,
    });
    pen.text(row.right, LEFT + INNER, middle - 8, {
      size: 12,
      weight: 600,
      body: true,
      align: "right",
    });
    if (row.part !== undefined)
      bar(pen, { x, y: middle + 6, width, height: 5 }, row.part, i + from === 1);
  });
  return y + rows.length * step;
}

export function bar(
  pen: Pen,
  at: { x: number; y: number; width: number; height: number },
  part: number,
  first: boolean,
  track = false,
): void {
  if (track)
    pen.box(at.x, at.y, at.width, at.height, { radius: at.height / 2, fill: pen.theme.rule });
  pen.box(at.x, at.y, Math.max(at.height, at.width * Math.min(1, part)), at.height, {
    radius: at.height / 2,
    fill: css(first ? pen.theme.accentLarge : pen.theme.mark),
  });
}

export function topDay(pen: Pen, scene: Scene): void {
  const { report } = scene,
    best = report.top_day;
  pen.fill(TEAL);
  if (!best) return;
  const title = heading(pen, m.review_top_day(), dayName(best.day), brand(pen, scene), 2);
  const y =
    bigTime(pen, best.milliseconds, { x: LEFT, y: title + 8, size: pen.tight ? 38 : 46 }) + 16;
  columns(pen, report.days, { y, bottom: pen.bottom - 18, best: best.day });
}

function columns(
  pen: Pen,
  days: ListeningDay[],
  at: { y: number; bottom: number; best: string },
): void {
  const most = Math.max(1, ...days.map((day) => day.milliseconds)),
    gap = 9,
    width = (INNER - gap * (days.length - 1)) / days.length;
  days.forEach((day, i) => {
    const x = LEFT + i * (width + gap),
      height = Math.max(2, ((at.bottom - at.y) * day.milliseconds) / most),
      first = day.day === at.best;
    pen.box(x, at.bottom - height, width, height, {
      radius: 5,
      fill: css(first ? pen.theme.accentLarge : pen.theme.mark),
    });
    pen.text(formatDay(day.day, { weekday: "short" }), x + width / 2, at.bottom + 5, {
      size: 10.5,
      weight: 600,
      body: true,
      align: "center",
      width: width + gap,
      ink: first ? "accent" : "words",
    });
  });
  pen.line(at.bottom);
}

export function daysCard(pen: Pen, scene: Scene): void {
  const { report } = scene;
  pen.fill(SEA);
  let y = heading(
    pen,
    m.review_day_by_day(),
    m.review_days_of({ days: report.days_listened, total: report.days_counted }),
    brand(pen, scene),
    1,
  );
  if (scene.choices.titles) y = sub(pen, m.review_day_covers(), y, 1);
  y += pen.tight ? 8 : 14;
  const gap = 6,
    width = (INNER - gap * 6) / 7,
    height = width * COVER;
  report.days.slice(0, 7).forEach((day, i) => {
    const x = LEFT + i * (width + gap),
      middle = x + width / 2,
      small = { weight: 600, body: true, align: "center", width: width + 4 } as const;
    pen.text(formatDay(day.day, { weekday: "short" }), middle, y, { ...small, size: 10.5 });
    if (scene.choices.titles && day.card_id)
      pen.cover(lookOf(scene, day.card_id), scene.icon, { x, y: y + 17, width });
    else
      pen.box(x, y + 17, width, height, {
        radius: 4,
        fill: day.milliseconds ? css(pen.theme.mark) : "",
        stroke: pen.theme.rule,
      });
    pen.text(day.milliseconds ? timeText(day.milliseconds) : "–", middle, y + 21 + height, {
      ...small,
      size: 9.5,
    });
  });
  y += height + (pen.tight ? 42 : 56);
  const half = INNER / 2,
    words = { size: 12.5, weight: 500, body: true, lines: 2, width: half - 14, leading: 1.25 };
  pen.text(String(report.days_in_a_row), LEFT, y, { size: pen.tight ? 30 : 38, leading: 1 });
  bigTime(pen, report.average_ms, { x: LEFT + half, y, size: pen.tight ? 30 : 38, width: half });
  const under = y + (pen.tight ? 34 : 44);
  pen.text(report.row_running ? m.review_row_running() : m.review_row(), LEFT, under, words);
  pen.text(m.review_average(), LEFT + half, under, words);
}

export function records(pen: Pen, scene: Scene): void {
  const { report, kind } = scene,
    rows: [string, string, number][] = [];
  pen.fill(TEAL);
  if (kind === "year" && report.top_month)
    rows.push([m.review_top_month(), monthName(report.top_month), report.top_month.milliseconds]);
  if (report.top_week)
    rows.push([
      m.review_top_week(),
      formatRange(report.top_week, { day: "numeric", month: "long" }),
      report.top_week.milliseconds,
    ]);
  if (report.top_day)
    rows.push([m.review_top_day(), dayName(report.top_day.day), report.top_day.milliseconds]);
  const top =
    heading(
      pen,
      m.review_biggest(),
      kind === "year" ? m.review_records_year() : m.review_records_month(),
      brand(pen, scene),
      1,
    ) + 12;
  const step = Math.min(pen.shape === "story" ? 92 : 76, (pen.bottom - top) / rows.length);
  rows.forEach(([name, when, ms], i) => {
    const y = top + i * step,
      right = pen.measure(timeText(ms), { size: 14, weight: 700 });
    if (i) pen.line(y);
    const under = kicker(pen, name, y + 9, 9.5);
    pen.text(when, LEFT, under + 4, {
      size: 22,
      spacing: -0.02,
      width: INNER - right - 12,
      leading: 1.05,
    });
    pen.text(timeText(ms), LEFT + INNER, under + 10, {
      size: 14,
      weight: 700,
      ink: "accent",
      align: "right",
    });
  });
  note(pen, scene, top + rows.length * step + 4);
}

export { calendar, finished, fitCovers } from "./cards-calendar";
