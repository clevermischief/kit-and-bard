<script lang="ts">
  import type { Boot } from "../boot";
  import { m } from "../paraglide/messages.js";
  import type { PlayerList, Report } from "../api/types.gen";
  import AboutCard from "./AboutCard.svelte";
  import InstanceStatus from "./InstanceStatus.svelte";
  import DiagnosticsSettings from "./DiagnosticsSettings.svelte";
  import SupportSummary from "./SupportSummary.svelte";

  // Technical details, folded away under the two tracks: each check's host, outcome
  // and timing, the dashboard's own player sessions, local readiness and the diagnostics settings.
  let {
    boot,
    report,
    players,
    onsaved,
  }: { boot: Boot; report: Report | null; players: PlayerList | null; onsaved: () => void } =
    $props();

  function at(value: number | undefined) {
    return value ? new Date(value).toLocaleString() : m.diag_unknown();
  }
  function outcome(value: string) {
    switch (value) {
      case "reachable":
        return m.diag_reachable();
      case "dns_failed":
        return m.diag_dns_failed();
      case "tcp_failed":
        return m.diag_tcp_failed();
      case "tls_failed":
        return m.diag_tls_failed();
      case "http_failed":
        return m.diag_http_failed();
      case "resolver_failed":
        return m.diag_resolver_failed();
      case "blocked":
        return m.diag_blocked();
      default:
        return m.diag_deferred();
    }
  }
  function kind(value: string) {
    switch (value) {
      case "broker":
        return m.diag_broker();
      case "api":
        return m.diag_api();
      case "authentication":
        return m.diag_auth();
      case "artwork":
        return m.diag_artwork();
      case "icons":
        return m.diag_icons();
      case "web":
        return m.diag_web();
      default:
        return m.diag_resolver();
    }
  }
  function notice(value: string) {
    if (value === "recovered") return m.diag_recovered();
    if (value === "resolver_unreachable") return m.diag_resolver_notice();
    return m.diag_dependency_notice();
  }
  function session(value: string | undefined) {
    return value === "connected"
      ? m.diag_connected()
      : value === "disconnected"
        ? m.diag_disconnected()
        : m.diag_unknown();
  }
</script>

<details class="rounded-xl border border-border bg-surface px-4">
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">{m.status_details()}</summary>
  <div class="grid gap-4 pb-3">
    {#if report}
      <section
        class="rounded border border-border p-3 grid gap-3"
        aria-labelledby="network-heading"
      >
        <h3 id="network-heading" class="font-heading font-semibold">{m.diag_network()}</h3>
        <p class="text-sm text-muted">{m.diag_scope()}</p>
        <p class="text-sm">{m.diag_next({ time: at(report.next_check_at) })}</p>
        {#if report.notice}<p>{notice(report.notice)} {at(report.notice_at)}</p>{/if}
        {#if report.results.length === 0}<p>{m.diag_not_checked()}</p>{/if}
        <ul class="results grid gap-3">
          {#each report.results as result (`${result.kind}:${result.host}`)}
            <li class="rounded border border-border p-3 grid gap-1">
              <h4 class="font-semibold">{kind(result.kind)}</h4>
              <p class="host text-sm">{result.host}</p>
              <p>
                {outcome(result.status)}{#if result.status === "reachable"}
                  · {m.diag_latency({ ms: result.latency_ms })}{/if}
              </p>
              <p class="text-sm text-muted">{m.diag_checked({ time: at(result.checked_at) })}</p>
              <p class="text-sm text-muted">
                {m.diag_success({ time: at(result.last_success_at) })}
              </p>
            </li>
          {/each}
        </ul>
        <p class="text-sm text-muted">{m.diag_download_pending()}</p>
      </section>
    {/if}
    <section class="rounded border border-border p-3 grid gap-3" aria-labelledby="mqtt-heading">
      <h3 id="mqtt-heading" class="font-heading font-semibold">{m.diag_mqtt()}</h3>
      <p class="text-sm text-muted">{m.diag_mqtt_help()}</p>
      {#if !players || players.status !== "ready"}<p>{m.diag_players_unavailable()}</p>
      {:else if players.players.length === 0}<p>{m.diag_no_players()}</p>
      {:else}
        <ul class="grid gap-3">
          {#each players.players as player (player.id)}
            <li class="rounded border border-border p-3">
              <h4 class="font-semibold">{player.name}</h4>
              <p>{m.diag_session()} {session(player.mqtt_session)}</p>
              <p>{m.diag_receipt({ time: at(player.last_message_at) })}</p>
              <p>{m.diag_update({ time: at(player.last_update_at) })}</p>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
    <InstanceStatus />
    <SupportSummary />
    <AboutCard {boot} />
    {#if report}<DiagnosticsSettings config={report.config} busy={report.running} {onsaved} />{/if}
  </div>
</details>

<style>
  .host {
    overflow-wrap: anywhere;
  }
  .results {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr));
  }
</style>
