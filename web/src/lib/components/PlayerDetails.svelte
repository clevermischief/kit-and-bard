<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  // What kind of player it is, when it last reported and the state of Kit & Bard's own link to
  // it (the System status rows for this one player), on the player's page.
  let { player }: { player: PlayerView } = $props();
  const date = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
  let link = $derived(
    player.mqtt_session === "connected"
      ? m.diag_connected()
      : player.mqtt_session === "disconnected"
        ? m.diag_disconnected()
        : m.player_unknown(),
  );
  let model = $derived(
    player.model === "minie" || player.model === "mini"
      ? m.player_model_mini()
      : player.model === "v3"
        ? m.player_model_big()
        : m.player_model_unknown(),
  );
</script>

<section class="details" aria-labelledby="player-details-heading">
  <h3 id="player-details-heading">{m.player_details()}</h3>
  <dl>
    <div>
      <dt>{m.player_model()}</dt>
      <dd>{model}</dd>
    </div>
    <div>
      <dt>{m.player_power()}</dt>
      <dd>
        {player.charging === null
          ? m.player_unknown()
          : player.charging
            ? m.player_charging()
            : m.player_not_charging()}
      </dd>
    </div>
    <div>
      <dt>{m.player_page_session()}</dt>
      <dd>{link}</dd>
    </div>
    <div>
      <dt>{m.player_page_heard()}</dt>
      <dd>
        {#if player.last_message_at}<time datetime={new Date(player.last_message_at).toISOString()}>
            {date.format(player.last_message_at)}
          </time>{:else}{m.player_never_reported()}{/if}
      </dd>
    </div>
    <div>
      <dt>{m.player_reported()}</dt>
      <dd>
        {#if player.observed_at > 0}<time datetime={new Date(player.observed_at).toISOString()}>
            {date.format(player.observed_at)}
          </time>{:else}{m.player_never_reported()}{/if}
      </dd>
    </div>
  </dl>
  {#if player.card_inserted}<p class="hint">{m.player_slot_hint()}</p>{/if}
</section>

<style>
  h3 {
    font-weight: 650;
    margin-bottom: 0.5rem;
  }
  dl > div {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding-block: 0.4rem;
    font-size: 0.9rem;
  }
  dt {
    color: var(--text-secondary);
  }
  dd {
    text-align: end;
  }
  .hint {
    margin-top: 0.4rem;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
</style>
