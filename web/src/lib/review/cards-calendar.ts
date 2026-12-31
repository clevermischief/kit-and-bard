// Calendar and finished-card review pictures, split from cards-main.ts.
import { addDays, formatDay, plural, shader, weekColumns, weekday } from "../listening-period";
import { m } from "../paraglide/messages.js";
import { AMBER, CREAM, css, NIGHT, over, type Colour } from "./contrast";
import { brand, coverGround, heading, sub } from "./frame";
import { COVER, INNER, LEFT, type Pen } from "./pen";
import { lookOf, type Scene } from "./scene";

const SHADES: readonly Colour[] = [
  over(CREAM, 0.13, NIGHT),
  [45, 118, 111],
  [95, 184, 174],
  [201, 180, 106],
  AMBER,
];

export function calendar(pen: Pen, scene: Scene): void {
  const { report, kind } = scene;
  pen.fill(NIGHT);
  const title = plural(report.days_listened, m.review_calendar_days_one, () =>
    m.review_calendar_days({ days: report.days_listened }),
  );
  const y =
    heading(
      pen,
      kind === "year" ? m.review_every_day_year() : m.review_every_day_month(),
      title,
      brand(pen, scene),
      1,
    ) + 14;
  const bottom = kind === "year" ? yearStrips(pen, scene, y) : monthGrid(pen, scene, y);
  const run = plural(report.days_in_a_row, m.review_run_one, () =>
    m.review_run({ days: report.days_in_a_row }),
  );
  const from =
    report.tracked_from > report.first
      ? ` ${m.review_recorded_from({ date: formatDay(report.tracked_from, { day: "numeric", month: "long" }) })}`
      : "";
  sub(pen, `${report.days_in_a_row ? run : ""}${from}`.trim(), bottom + 4);
}

function yearStrips(pen: Pen, { report }: Scene, y: number): number {
  const weeks = weekColumns(report),
    half = Math.ceil(weeks.length / 2),
    shade = shader(report.days.map((day) => day.milliseconds));
  const played = new Map(report.days.map((day) => [day.day, day.milliseconds])),
    step = INNER / half,
    cell = step - 1.6;
  for (const part of [weeks.slice(0, half), weeks.slice(half)]) {
    part.forEach((week, i) => {
      const first = week.find((day) => day.endsWith("-01") || (i === 0 && day === report.first));
      if (first)
        pen.text(formatDay(first, { month: "short" }), LEFT + i * step, y, {
          size: 9.5,
          weight: 600,
          body: true,
          width: step * 4,
        });
    });
    part.forEach((week, i) =>
      week.forEach((day, row) => {
        if (day)
          square(
            pen,
            { x: LEFT + i * step, y: y + 15 + row * step, size: cell },
            shadeOf(report, played, day, shade),
          );
      }),
    );
    y += 15 + 7 * step + (pen.tight ? 4 : 10);
  }
  return y;
}

function shadeOf(
  report: Scene["report"],
  played: ReadonlyMap<string, number>,
  day: string,
  shade: (ms: number) => number,
): Colour | null {
  return day < report.tracked_from || day > report.today
    ? null
    : (SHADES[shade(played.get(day) ?? 0)] ?? NIGHT);
}

function square(pen: Pen, at: { x: number; y: number; size: number }, colour: Colour | null): void {
  pen.box(at.x, at.y, at.size, at.size, {
    radius: at.size * 0.2,
    fill: colour ? css(colour) : "",
    stroke: colour ? "" : pen.theme.rule,
  });
}

function monthGrid(pen: Pen, { report }: Scene, y: number): number {
  const weeks = Math.ceil((weekday(report.first) + Number(report.last.slice(8))) / 7),
    room = pen.bottom - 44 - y - 16;
  const height = Math.min(44, room / weeks - 5),
    width = (INNER - 30) / 7,
    shade = shader(report.days.map((day) => day.milliseconds));
  const played = new Map(report.days.map((day) => [day.day, day.milliseconds])),
    monday = addDays(report.first, -weekday(report.first));
  for (let i = 0; i < 7; i++)
    pen.text(
      formatDay(addDays(monday, i), { weekday: "narrow" }),
      LEFT + i * (width + 5) + width / 2,
      y,
      { size: 10.5, weight: 600, body: true, align: "center" },
    );
  for (let day = report.first; day <= report.last; day = addDays(day, 1)) {
    const place = weekday(report.first) + Number(day.slice(8)) - 1,
      x = LEFT + (place % 7) * (width + 5),
      top = y + 16 + Math.floor(place / 7) * (height + 5);
    const colour = shadeOf(report, played, day, shade);
    pen.box(x, top, width, height, {
      radius: 6,
      fill: colour ? css(colour) : "",
      stroke: colour ? "" : pen.theme.rule,
    });
    pen.text(String(Number(day.slice(8))), x + width / 2, top + height / 2 - 8, {
      size: 12,
      weight: 700,
      body: true,
      align: "center",
      on: colour ?? NIGHT,
      leading: 1.3,
    });
  }
  return y + 16 + weeks * (height + 5);
}

export function finished(pen: Pen, scene: Scene): void {
  const { report } = scene,
    cards = report.played.filter((card) => card.finishes > 0 && !card.hidden);
  coverGround(pen, scene, cards.length > 6);
  const title = plural(report.finished, m.review_finished_title_one, () =>
    m.review_finished_title({ count: report.finished }),
  );
  let y =
    sub(
      pen,
      m.review_finished_sub(),
      heading(pen, m.review_start_to_finish(), title, brand(pen, scene), 1),
      1,
    ) + (pen.tight ? 12 : 18);
  const room = pen.bottom - y,
    shelf = fitCovers(cards.length, room),
    shown = cards.slice(0, shelf.count);
  if (shown.length < cards.length) y -= 2;
  shown.forEach((card, i) => {
    const x = LEFT + (i % shelf.columns) * (shelf.width + shelf.gap),
      top = y + Math.floor(i / shelf.columns) * (shelf.width * COVER + shelf.gap);
    pen.cover(lookOf(scene, card.card_id), scene.icon, { x, y: top, width: shelf.width });
    const size = Math.max(15, Math.min(24, shelf.width * 0.3));
    if (card.finishes > 1)
      pen.badge(`×${card.finishes}`, x + shelf.width - 3, top + 3, size * 1.15);
    else if (cards.length <= 6) pen.badge("✓", x + shelf.width - 3, top + 3, size);
  });
}

/** The biggest covers, three to eight across, that show every card; else as many as fit. */
export function fitCovers(
  count: number,
  room: number,
): { columns: number; width: number; gap: number; count: number } {
  for (let columns = 3; ; columns++) {
    const gap = columns < 5 ? 14 : 7,
      width = (INNER - gap * (columns - 1)) / columns,
      rows = Math.max(1, Math.floor((room + gap) / (width * COVER + gap)));
    if (columns === 8 || (rows * columns >= count && width * COVER <= room))
      return { columns, width, gap, count: Math.min(count, rows * columns) };
  }
}
