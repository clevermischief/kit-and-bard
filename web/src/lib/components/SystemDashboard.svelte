<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { Boot } from "../boot";
  import { getSystemStatus } from "../api";
  import type { PlayerList, Report, SystemStatus } from "../api/types.gen";
  import type { ConnectionMonitor } from "../connection-monitor.svelte";
  import { thisDevice } from "../device";
  import { checkDiagnostics, getDiagnostics } from "../diagnostics";
  import { getPlayers } from "../players";
  import { phoneLines, serverLines } from "../status-tracks";
  import HomeAddress from "./HomeAddress.svelte";
  import Icon from "./Icon.svelte";
  import PageHeader from "./PageHeader.svelte";
  import StatusDetails from "./StatusDetails.svelte";
  import StatusTrack from "./StatusTrack.svelte";
  import StatusVerdict from "./StatusVerdict.svelte";

  // The Status page as two tracks: the banner's verdict on top, then this phone
  // and the server in plain words, with the technical rows folded away underneath.
  let { boot, onback, monitor }: { boot: Boot; onback: () => void; monitor: ConnectionMonitor } =
    $props();

  let report = $state<Report | null>(null);
  let players = $state<PlayerList | null>(null);
  let instance = $state<SystemStatus | null>(null);
  let failed = $state(false);
  let checking = $state(false);
  let now = $state(Date.now());
  let active = true;
  let loading = false;

  const computer = thisDevice() === "computer";
  const reached = $derived(monitor.phone.reach === "ok");
  const phone = $derived(phoneLines(monitor.phone, monitor.outside, now));
  const server = $derived(
    serverLines(
      { verdict: monitor.server?.verdict ?? null, report, players, status: instance },
      now,
    ),
  );

  async function refresh() {
    void monitor.refresh();
    if (loading) return;
    loading = true;
    try {
      const [next, fleet, local] = await Promise.all([
        getDiagnostics(),
        getPlayers(),
        getSystemStatus(),
      ]);
      if (active) {
        report = next;
        players = fleet;
        instance = local;
        failed = false;
      }
    } catch {
      if (active) failed = true;
    } finally {
      loading = false;
    }
  }

  async function serverCheck() {
    if (!report || report.running || Date.now() < report.manual_after) return;
    try {
      report = await checkDiagnostics();
    } catch {
      failed = true;
    }
  }

  // Check now runs this phone's outside check and a server round together. While this phone
  // cannot reach Kit & Bard it is the banner's Try again instead.
  async function check() {
    if (checking) return;
    checking = true;
    try {
      if (!reached) {
        await monitor.retry();
        return;
      }
      await Promise.all([monitor.probeOutside(), serverCheck()]);
      await monitor.refresh();
    } finally {
      checking = false;
    }
  }

  onMount(() => {
    active = true;
    void refresh();
    if (monitor.phone.reach === "ok") void monitor.probeOutside();
    const timer = window.setInterval(() => {
      now = Date.now();
      void refresh();
    }, 5000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  });
</script>

{#snippet address()}<HomeAddress
    address={report?.address ?? ""}
    changedAt={report?.address_changed_at ?? 0}
    {now}
  />{/snippet}

<button class="back" onclick={onback}>
  <Icon name="chevron" /><span>{m.settings_back()}</span>
</button>
<PageHeader id="status-heading" title={m.diag_heading()} />
<div class="grid gap-4">
  <StatusVerdict
    {monitor}
    {now}
    checking={checking || (reached && (report?.running ?? false))}
    waitUntil={report?.manual_after ?? 0}
    oncheck={() => void check()}
  />
  {#if failed && reached}<p role="alert">{m.diag_load_failed()}</p>{/if}
  <div class="tracks">
    <StatusTrack
      id="track-phone"
      title={computer ? m.track_computer() : m.track_phone()}
      icon={computer ? "computer" : "phone"}
      lines={phone}
    />
    <StatusTrack
      id="track-server"
      title={m.track_server()}
      icon="server"
      lines={server}
      note={reached ? "" : computer ? m.track_server_unknown_computer() : m.track_server_unknown()}
      footer={reached && report ? address : undefined}
    />
  </div>
  <StatusDetails {boot} {report} {players} onsaved={() => void refresh()} />
</div>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    margin-bottom: 0.5rem;
    padding-inline: 0.25rem 0.75rem;
    color: var(--text-primary);
    font-weight: 600;
  }
  /* The accent is too light for text on the page background (4.4:1); the chevron keeps it. */
  .back :global(svg) {
    transform: rotate(90deg);
    color: var(--accent-kit);
  }
  .tracks {
    display: grid;
    gap: 1rem;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
    align-items: start;
  }
</style>
