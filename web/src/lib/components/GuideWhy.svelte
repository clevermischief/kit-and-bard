<script lang="ts">
  // Setup guide: the page before each sign-in. Why this app signs in, what Yoto will ask
  // the parent to allow and why, and the unverified warning they will see. The permissions use
  // Yoto's own words (yoto.dev scopes) and follow ScopesPlayers and ScopesStudio in
  // internal/yoto/auth.go: change them together.
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import Sheet from "./Sheet.svelte";

  let { app }: { app: "players" | "studio" } = $props();
  let privacyOpen = $state(false);
  const players = [
    { what: m.guide_perm_library, why: m.guide_perm_library_why },
    { what: m.guide_perm_devices_view, why: m.guide_perm_devices_view_why },
    { what: m.guide_perm_devices_manage, why: m.guide_perm_devices_manage_why },
    { what: m.guide_perm_devices_control, why: m.guide_perm_devices_control_why },
    { what: m.guide_perm_offline_players, why: m.guide_perm_offline_players_why },
  ];
  const studio = [
    { what: m.guide_perm_content_manage, why: m.guide_perm_content_manage_why },
    { what: m.guide_perm_content_view, why: m.guide_perm_content_view_why },
    { what: m.guide_perm_icons, why: m.guide_perm_icons_why },
    { what: m.guide_perm_offline_studio, why: m.guide_perm_offline_studio_why },
  ];
  let permissions = $derived(app === "studio" ? studio : players);
</script>

<h3>{app === "studio" ? m.guide_why_title_studio() : m.guide_why_title_players()}</h3>
<p>{app === "studio" ? m.guide_why_studio() : m.guide_why_players()}</p>
<h4>{m.guide_perms_heading()}</h4>
<ul class="permissions">
  {#each permissions as permission (permission.what)}
    <li>
      <Icon name="check" size="1.2rem" />
      <div><strong>{permission.what()}</strong><span>{permission.why()}</span></div>
    </li>
  {/each}
</ul>
<div class="warning">
  <Icon name="info" size="1.3rem" />
  <div>
    <h4>{m.guide_warning_heading()}</h4>
    <p>{app === "studio" ? m.guide_warning_studio() : m.guide_warning_players()}</p>
  </div>
</div>
<div class="privacy-row">
  <Button
    variant="quiet"
    icon="info"
    label={m.privacy_open_link()}
    onclick={() => (privacyOpen = true)}
  />
</div>

{#if privacyOpen}
  <Sheet title={m.settings_row_privacy()} size="wide" onclose={() => (privacyOpen = false)}>
    {#await import("./PrivacyPage.svelte") then { default: PrivacyPage }}
      <PrivacyPage players={app === "players"} studio={app === "studio"} embedded />
    {/await}
  </Sheet>
{/if}

<style>
  h4 {
    font-weight: 650;
  }
  .permissions {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .permissions li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0.6rem;
    align-items: start;
  }
  .permissions li > :global(svg) {
    margin-top: 0.15rem;
    color: var(--status-ok);
  }
  .permissions div {
    display: grid;
    gap: 0.1rem;
  }
  .permissions strong {
    font-weight: 600;
  }
  .permissions span {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .warning {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0.6rem;
    padding: 0.85rem 1rem;
    border: 1px solid color-mix(in srgb, var(--accent-bard) 40%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--accent-bard) 9%, var(--bg-surface));
  }
  .warning > :global(svg) {
    margin-top: 0.1rem;
    color: var(--brand-bard);
  }
  .warning div {
    display: grid;
    gap: 0.3rem;
  }
  .warning p {
    font-size: 0.95rem;
  }
</style>
