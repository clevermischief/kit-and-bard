<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { request, getSetup, getIdentity, getAccount } from "../api";
  import type { SetupStatus, Principal } from "../api/types.gen";
  import ChangePassword from "./ChangePassword.svelte";
  import LocalLogin from "./LocalLogin.svelte";
  import AccountConnect from "./AccountConnect.svelte";
  import SessionPanel from "./SessionPanel.svelte";
  import InstanceStatus from "./InstanceStatus.svelte";
  import ArtworkProgress from "./ArtworkProgress.svelte";
  import Button from "./Button.svelte";
  import Sheet from "./Sheet.svelte";
  import type { SetupSession } from "../app-session";
  import { forgetCovers } from "../card-scan/print-store";

  let {
    onstate,
    showingAccount,
    players = true,
    recheck = 0,
  }: {
    showingAccount: boolean;
    players?: boolean;
    onstate: (session: SetupSession) => void;
    recheck?: number;
  } = $props();

  let setup = $state<SetupStatus | null>(null);
  let role = $state("");
  let changed = $state(false);
  let status = $state("");
  let studioStatus = $state("");
  let failed = $state(false);
  let blocked = $state(false);
  let loading = $state(true);
  let callbackFailed = $state(false);
  let loadGeneration = 0;
  const recovering = $derived(status === "needs_sign_in" || studioStatus === "needs_sign_in");
  let local = $derived(setup?.auth_mode === "admin");
  // Server details also shows how far the server has got copying card pictures.
  let techOpen = $state(false);
  let privacyOpen = $state(false);
  $effect(() =>
    onstate({
      accessible: role === "admin",
      account: status,
      studio: studioStatus,
      loading,
      setup,
      showingAccount,
    }),
  );

  async function load() {
    const generation = ++loadGeneration;
    failed = false;
    blocked = false;
    try {
      const nextSetup = await getSetup();
      if (generation !== loadGeneration) return;
      setup = nextSetup;
      let me: Principal;
      try {
        me = await getIdentity();
      } catch {
        if (generation === loadGeneration) {
          role = "";
          status = "";
          studioStatus = "";
        }
        return;
      }
      if (generation !== loadGeneration) return;
      changed = false;
      role = me.role;
      const account = await getAccount();
      if (generation !== loadGeneration) return;
      status = account.status;
      studioStatus = account.studio;
    } catch (error) {
      if (generation === loadGeneration) {
        blocked = error instanceof Error && error.message === "api_key_required";
        failed = true;
      }
    } finally {
      if (generation === loadGeneration) loading = false;
    }
  }

  function passwordChanged() {
    ++loadGeneration;
    changed = true;
    loading = false;
    role = "";
    status = "";
    studioStatus = "";
    void forgetCovers();
  }

  async function logout() {
    ++loadGeneration;
    try {
      await request("/api/v1/auth/logout", {});
      await forgetCovers(); // cover fingerprints kept for Scan cards belong to the signed-in household
      role = "";
      status = "";
      studioStatus = "";
    } catch {
      failed = true;
    }
  }

  // A change of recheck (the setup guide closed) reads the account again.
  $effect(() => {
    if (recheck > 0)
      untrack(() => {
        void load();
      });
  });

  onMount(() => {
    const url = new URL(window.location.href);
    callbackFailed = url.searchParams.get("account") === "failed";
    if (url.searchParams.has("account")) {
      url.searchParams.delete("account");
      window.history.replaceState(null, "", url);
    }
    void load();
    // The sign-in opens in another tab so paste-back stays available here.
    const refresh = () => {
      void load();
    };
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  });
</script>

<!-- Account sign-in only: server settings have their own Settings page. What a parent
     needs comes first; how the server is set up folds into "Server details". -->
{#if document.getElementById("hosted-banner")}
  <p>{players ? m.hosted_banner_demo_label() : m.hosted_files_help()}</p>
{:else}
  <section aria-labelledby="setup-heading" class="setup-panel">
    <h3 id="setup-heading">
      {recovering || status === "ok" || status === "not_required"
        ? m.setup_heading_linked()
        : m.setup_heading()}
    </h3>
    {#if loading}<p role="status">{m.setup_loading()}</p>{/if}
    {#if failed}
      <p role="alert">{blocked ? m.setup_browser_blocked() : m.setup_error()}</p>
    {/if}
    {#if callbackFailed}<p role="alert">{m.account_callback_failed()}</p>{/if}
    {#if setup}
      {#if players && !setup.https && !recovering}<p class="muted">
          {m.https_parent_notice()}
        </p>{/if}
      {#if local && !role}
        {#if changed}<p role="status">{m.local_change_done()}</p>{/if}
        <LocalLogin claim={setup.needs_claim} ondone={load} />
      {:else}
        {#if !players}<p>{m.studio_ready()}</p>
        {:else if role === "admin"}
          <AccountConnect
            {recovering}
            app="players"
            configured={setup.yoto_configured}
            paste={setup.paste_callback}
            relay={setup.using_relay}
            {status}
            ondone={load}
          />
        {:else}
          <p>{status === "ok" ? m.yoto_connected() : m.yoto_disconnected()}</p>
        {/if}
        {#if role === "admin" && setup.modules.includes("studio")}
          <AccountConnect
            {recovering}
            app="studio"
            configured={setup.studio_configured}
            paste={setup.studio_paste_callback}
            relay={setup.studio_using_relay}
            status={studioStatus}
            ondone={load}
          />
        {/if}
        {#if role === "admin"}
          {#await import("./YotoAppSettings.svelte") then { default: YotoAppSettings }}
            <YotoAppSettings {players} studio={setup.modules.includes("studio")} ondone={load} />
          {/await}
        {/if}
        {#if role === "admin" && !players}<InstanceStatus provider={players} />{/if}
        {#if local}
          <SessionPanel ondone={load} />
          <ChangePassword ondone={passwordChanged} />
          <div><Button label={m.local_logout()} onclick={() => void logout()} /></div>
        {/if}
      {/if}
      <div class="privacy-link">
        <Button
          variant="quiet"
          icon="info"
          label={m.privacy_open_link()}
          onclick={() => (privacyOpen = true)}
        />
      </div>
      <details class="tech" bind:open={techOpen}>
        <summary>{m.setup_server_details()}</summary>
        <div class="tech-body">
          <p>{m.access_mode_label()} {local ? m.access_admin_label() : m.access_none_label()}</p>
          {#if status !== "ok"}<p>{m.access_mode_help()}</p>{/if}
          {#if players && !setup.https}<p>{m.https_setup_notice()}</p>{/if}
          {#if techOpen && setup.modules.includes("studio") && role === "admin"}<ArtworkProgress
              always
            />{/if}
        </div>
      </details>
    {/if}
  </section>
{/if}

{#if privacyOpen && setup}
  <Sheet title={m.settings_row_privacy()} size="wide" onclose={() => (privacyOpen = false)}>
    {#await import("./PrivacyPage.svelte") then { default: PrivacyPage }}
      <PrivacyPage {players} studio={setup.modules.includes("studio")} embedded />
    {/await}
  </Sheet>
{/if}

<style>
  .setup-panel {
    display: grid;
    gap: 1rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.125rem;
    font-weight: 600;
  }
  .muted {
    color: var(--text-secondary);
  }
  .tech {
    border-top: 1px solid var(--border-subtle);
    padding-top: 0.5rem;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .tech > summary {
    min-height: var(--hit-target);
    display: list-item;
    padding-block: 0.6rem;
    cursor: pointer;
    font-weight: 600;
  }
  .tech-body {
    display: grid;
    gap: 0.5rem;
    padding-bottom: 0.5rem;
  }
</style>
