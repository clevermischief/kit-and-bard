<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon, { type IconName } from "./Icon.svelte";

  type Tone = "info" | "ok" | "warn" | "error";
  let { tone = "info", children }: { tone?: Tone; children: Snippet } = $props();
  const icons: Record<Tone, IconName> = {
    info: "info",
    ok: "check",
    warn: "alert",
    error: "alert",
  };
</script>

<!-- Colour, icon and text together: tone is never shown by colour alone. -->
<div class="notice {tone}" role={tone === "error" ? "alert" : "status"}>
  <Icon name={icons[tone]} />
  <div class="body">{@render children()}</div>
</div>

<style>
  .notice {
    --tone: var(--accent-kit);
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
    padding: 0.7rem 0.85rem;
    border: 1px solid color-mix(in srgb, var(--tone) 35%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--tone) 9%, var(--bg-surface));
    font-size: 0.9rem;
  }
  .notice > :global(svg) {
    color: var(--tone);
    margin-top: 0.1rem;
  }
  .ok {
    --tone: var(--status-ok);
  }
  .warn {
    --tone: var(--status-warn);
  }
  .error {
    --tone: var(--status-error);
  }
  .body {
    min-width: 0;
    flex: 1;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    overflow-wrap: anywhere;
  }
</style>
