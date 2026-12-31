<script lang="ts">
  // A big picture with a short line under it, so a child who cannot read still sees what is
  // happening (resting, asleep, link not working). `banner` is the slim form above the cards.
  import Icon, { type IconName } from "./Icon.svelte";
  let {
    icon,
    text,
    banner = false,
    quiet = false,
  }: { icon: IconName; text: string; banner?: boolean; quiet?: boolean } = $props();
</script>

<div class="message" class:banner class:quiet role={banner ? undefined : "status"}>
  <span class="picture"><Icon name={icon} size={banner ? "2.25rem" : "5rem"} /></span>
  <p>{text}</p>
</div>

<style>
  .message {
    display: grid;
    justify-items: center;
    gap: 1rem;
    padding: 3rem 1rem;
    text-align: center;
    color: var(--text-primary);
  }
  .message p {
    margin: 0;
    max-width: 32rem;
    font-size: 1.25rem;
    font-family: var(--font-heading);
    font-weight: 600;
  }
  .picture {
    display: grid;
    place-items: center;
    width: 8rem;
    height: 8rem;
    border-radius: 50%;
    background: var(--bg-surface-raised);
    color: var(--accent-kit);
  }
  .quiet .picture {
    opacity: 0.6;
  }
  .banner {
    grid-template-columns: auto 1fr;
    justify-items: start;
    align-items: center;
    gap: 0.75rem;
    padding: 0.6rem 1rem;
    text-align: start;
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    box-shadow: 0 4px 16px var(--shell-shadow);
  }
  .banner p {
    font-size: 1.05rem;
  }
  .banner .picture {
    width: 3.25rem;
    height: 3.25rem;
  }
</style>
