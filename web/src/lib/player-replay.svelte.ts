import type { PlayerView, Point } from "./api/types.gen";
import { bookmarkObserved, getBookmark, launchBookmark, type BookmarkAttempt } from "./bookmarks";
import { getCardDetail, playCard } from "./card-detail";
import { playerReplayCard } from "./player-replay";

export class PlayerReplay {
  status = $state<"" | "sending" | "waiting" | "observed" | "changed" | "failed">("");
  bookmarkUnavailable = $state(false);
  #bookmark = $state<{ card: string; point: Point | null } | null>(null);
  #sending = $state(false);
  #attempt = $state<{ playerID: string; receipt: BookmarkAttempt } | null>(null);
  #player: () => PlayerView;
  #request: AbortController | undefined;
  #timer: ReturnType<typeof setTimeout> | undefined;

  readonly card = $derived.by(() => playerReplayCard(this.#player()));
  readonly point = $derived(this.#bookmark?.card === this.card ? this.#bookmark.point : null);
  readonly loading = $derived(!!this.card && this.#bookmark?.card !== this.card);
  readonly pending = $derived(this.#sending || this.#attempt !== null);

  constructor(player: () => PlayerView, readOnly: () => boolean) {
    this.#player = player;
    $effect(() => {
      const card = readOnly() ? "" : this.card;
      this.#bookmark = null;
      this.bookmarkUnavailable = false;
      if (!card) return;
      const request = new AbortController();
      const timeout = setTimeout(() => request.abort(), 5000);
      let current = true;
      void getBookmark(card, request.signal)
        .then((view) => {
          if (current)
            this.#bookmark = { card, point: view.enabled ? (view.points[0] ?? null) : null };
        })
        .catch(() => {
          if (current) {
            this.#bookmark = { card, point: null };
            this.bookmarkUnavailable = true;
          }
        })
        .finally(() => clearTimeout(timeout));
      return () => {
        current = false;
        clearTimeout(timeout);
        request.abort();
      };
    });
    $effect(() => {
      const attempt = this.#attempt;
      if (!attempt) return;
      const player = this.#player();
      if (player.id !== attempt.playerID || player.connection !== "online") this.#finish("changed");
      else if (bookmarkObserved(player, attempt.receipt)) this.#finish("observed");
    });
    $effect(() => () => {
      this.#request?.abort();
      clearTimeout(this.#timer);
    });
  }

  async play(): Promise<void> {
    const player = this.#player();
    const card = this.card;
    if (!card || this.pending || this.loading) return;
    const point = this.point;
    const request = new AbortController();
    this.#request = request;
    this.#sending = true;
    this.status = "sending";
    clearTimeout(this.#timer);
    let timeout = setTimeout(() => request.abort(), 55000);
    const onsending = () => {
      clearTimeout(timeout);
      timeout = setTimeout(() => request.abort(), 6000);
    };
    try {
      const receipt = point
        ? await launchBookmark({
            cardID: card,
            point,
            startOver: false,
            shortcut: false,
            player,
            current: () => this.#current(player, card),
            signal: request.signal,
            onsending,
          })
        : await this.#playAgain(player, card, request.signal, onsending);
      this.#attempt = { playerID: player.id, receipt };
      this.status = "waiting";
      this.#timer = setTimeout(() => this.#finish("failed"), 5000);
    } catch (error) {
      this.#finish(
        error instanceof Error && error.message === "player_changed" ? "changed" : "failed",
      );
    } finally {
      clearTimeout(timeout);
      this.#request = undefined;
      this.#sending = false;
    }
  }

  #current(player: PlayerView, card: string): PlayerView | undefined {
    const current = this.#player();
    if (
      current.id === player.id &&
      current.control_revision === player.control_revision &&
      this.card === card
    )
      return current;
    return undefined;
  }

  async #playAgain(
    player: PlayerView,
    card: string,
    signal: AbortSignal,
    onsending: () => void,
  ): Promise<BookmarkAttempt> {
    const detail = await getCardDetail(card, signal);
    signal.throwIfAborted();
    if (!this.#current(player, card)) throw new Error("player_changed");
    onsending();
    const keys = { chapter: "", track: "" };
    await playCard(detail, player, keys, signal);
    return { card, revision: player.control_revision, ...keys };
  }

  #finish(status: "observed" | "changed" | "failed") {
    clearTimeout(this.#timer);
    this.#attempt = null;
    this.status = status;
    if (status === "observed") this.#timer = setTimeout(() => (this.status = ""), 2500);
  }
}
