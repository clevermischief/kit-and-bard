// One open In review: its period and scope, the parent's choices, and the scene they give.
import type { LibraryCard, ListeningReport } from "../api/types.gen";
import { getLibrary } from "../library";
import {
  getListeningReport,
  getListeningSettings,
  saveReviewCards,
  type ListeningKind,
} from "../listening";
import {
  addDays,
  periodOf,
  periodTitle,
  stepPeriod,
  type Period,
  type Span,
} from "../listening-period";
import { isListener, scopeQuery } from "../listening-scope";
import { m } from "../paraglide/messages.js";
import { ArtShelf, cardsByID, gatherLooks, loadFonts, wantedCards } from "./art";
import type { Picture } from "./pen";
import {
  chosenCards,
  picturesFor,
  startingChoices,
  type Choices,
  type ReviewCard,
  type Scene,
} from "./scene";

const SPANS: Record<ListeningKind, Span> = { week: "days7", month: "month", year: "year" };
const TITLES = {
  week: m.review_period_week,
  month: m.review_period_month,
  year: m.review_period_year,
};

export class ReviewSession {
  kind = $state<ListeningKind>("week");
  period = $state<Period>({ first: "", last: "" });
  status = $state<"loading" | "ready" | "failed">("loading");
  scene = $state.raw<Scene | null>(null);
  choices = $state.raw<Choices>(startingChoices(m.review_label_start()));
  cards = $state.raw<ReviewCard[]>([]);
  library = $state.raw<ReadonlyMap<string, LibraryCard>>(cardsByID({ cards: [], quarantined: [] }));
  private saved: Record<ListeningKind, string[]> = { week: [], month: [], year: [] };
  private report: ListeningReport | null = null;
  private icon: Picture | null = null;
  private readonly shelf = new ArtShelf();
  private prepared: Promise<void> | null = null;
  private controller: AbortController | null = null;
  private turn = 0;

  scope = $state("");
  constructor(
    readonly today: string,
    scope: string,
  ) {
    this.scope = scope;
  }

  setScope(scope: string): Promise<void> {
    this.scope = scope;
    this.choices = startingChoices(m.review_label_start());
    if (this.kind === "year" && isListener(scope)) {
      this.kind = "month";
      return this.show(
        periodOf("month", this.period.last > this.today ? this.today : this.period.last),
      );
    }
    return this.show(this.period);
  }

  get pictures(): ReviewCard[] {
    return this.scene ? picturesFor(this.cards, this.scene.report, this.scene.choices) : [];
  }
  get title(): string {
    return this.period.first ? periodTitle(SPANS[this.kind], this.period) : "";
  }
  get hasNext(): boolean {
    return (
      this.period.first !== "" && stepPeriod(SPANS[this.kind], this.period, 1).first <= this.today
    );
  }

  /** Yesterday decides the period: the last seven full days, and on the 1st the month just over. */
  open(kind: ListeningKind, period?: Period): Promise<void> {
    this.kind = kind;
    return this.show(period ?? periodOf(SPANS[kind], addDays(this.today, -1)));
  }
  step(move: -1 | 1): Promise<void> {
    return this.show(stepPeriod(SPANS[this.kind], this.period, move));
  }
  startOn(day: string): Promise<void> {
    return this.show({ first: day, last: addDays(day, 6) });
  }

  private async show(period: Period): Promise<void> {
    this.controller?.abort();
    const current = new AbortController();
    this.controller = current;
    this.turn++;
    this.scene = null;
    this.report = null;
    this.period = period;
    this.status = "loading";
    try {
      this.prepared ??= this.prepare();
      const query = { ...period, kind: this.kind, ...scopeQuery(this.scope) };
      const [report] = await Promise.all([
        getListeningReport(query, AbortSignal.any([current.signal, AbortSignal.timeout(30000)])),
        this.prepared,
      ]);
      if (this.controller !== current) return;
      this.report = report;
      this.cards = chosenCards(this.kind, this.saved[this.kind]);
      this.choices = { ...this.choices, covers: null, note: "" }; // chosen for the period before
      await this.compose();
      if (this.controller === current) this.status = "ready";
    } catch {
      if (this.controller !== current) return;
      this.prepared = null;
      this.status = "failed";
    }
  }

  private async prepare(): Promise<void> {
    const [library, settings, icon] = await Promise.all([
      getLibrary(),
      getListeningSettings(),
      this.shelf.get("/icon-192.png"),
    ]);
    this.library = cardsByID(library);
    this.saved = settings.settings;
    this.icon = icon;
  }

  async change(next: Partial<Choices>): Promise<void> {
    this.choices = { ...this.choices, ...next };
    await this.compose();
  }

  async choose(cards: ReviewCard[]): Promise<void> {
    const view = await saveReviewCards(this.kind, cards);
    this.saved = view.settings;
    this.cards = chosenCards(this.kind, this.saved[this.kind]);
  }

  private async compose(): Promise<void> {
    const report = this.report,
      choices = this.choices,
      kind = this.kind,
      turn = ++this.turn;
    if (!report) return;
    const looks = await gatherLooks(
      this.shelf,
      wantedCards(report, choices.covers ?? []),
      this.library,
    );
    const title = TITLES[kind]({ period: periodTitle(SPANS[kind], report) }),
      period = report.running ? `${title} · ${m.review_so_far()}` : title;
    await loadFonts(
      [...looks.values()].map((look) => look.title).join("") +
        period +
        choices.label +
        choices.note,
    );
    if (turn === this.turn)
      this.scene = {
        report,
        kind,
        period,
        choices,
        looks,
        unknown: m.review_unknown_card(),
        icon: this.icon,
      };
  }

  close(): void {
    this.controller?.abort();
    this.controller = null;
    this.turn++;
  }
}
