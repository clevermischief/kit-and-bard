<script lang="ts">
  import { dateTime } from "../time-format";
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { request, getSessions } from "../api";
  import type { SessionView } from "../api/types.gen";

  let { ondone }: { ondone: () => Promise<void> } = $props();
  let busy = $state(false);
  let failed = $state(false);
  let sessions = $state<SessionView[]>([]);
  const date = dateTime({ dateStyle: "medium", timeStyle: "short" });

  async function loadSessions() {
    try {
      sessions = (await getSessions()).sessions;
    } catch {
      failed = true;
    }
  }

  async function revoke(id: string) {
    if (busy) return;
    busy = true;
    failed = false;
    try {
      await request(`/api/v1/auth/sessions/${encodeURIComponent(id)}`, {}, "DELETE");
      await ondone();
      await loadSessions();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void loadSessions();
  });
</script>

<details class="rounded border border-border p-3">
  <summary class="cursor-pointer font-semibold">{m.sessions_heading()}</summary>
  <p class="mt-3">{m.sessions_scope()}</p>
  <ul class="mt-3 grid gap-3">
    {#each sessions as session (session.id)}
      <li class="flex flex-wrap items-center justify-between gap-2">
        <span>
          {session.current ? m.sessions_current() : m.sessions_started()}
          {date.format(new Date(session.created_at * 1000))}
        </span>
        <button
          class="rounded border border-border px-4 py-2"
          disabled={busy}
          onclick={() => revoke(session.id)}
        >
          {session.current ? m.local_logout() : m.sessions_revoke()}
        </button>
      </li>
    {/each}
  </ul>
</details>
{#if failed}<p role="alert">{m.setup_error()}</p>{/if}
