<script lang="ts">
  // Front views: the Mini's speaker and display sit below its two face-mounted dials.
  // The full-size speaker is on the side, outside this view.
  import {
    MINI_MM as mm,
    MINI_FACE as face,
    MINI_ART as art,
    MINI_SPEAKER_HOLES,
    FULLSIZE_MM as full,
    FULLSIZE_ART as big,
    FULLSIZE_KNOB as knob,
    miniScreenWindow,
  } from "../player-illustration-geometry";
  let { mini, jacket }: { mini: boolean; jacket: boolean } = $props();
  const id = $props.id();
  let screen = $derived(miniScreenWindow(jacket));
  const knobMounts = [
    { x: knob.mountX, angle: -knob.angle },
    { x: full.width - knob.mountX, angle: knob.angle },
  ];

  // The full-size outline moved in (or out, when negative) by `by` mm, as one closed path.
  function inset(by: number): string {
    const size = full.width - 2 * by;
    const r = full.cornerRadius - by;
    const h = size - 2 * r;
    return `M${by + r} ${by}h${h}a${r} ${r} 0 0 1 ${r} ${r}v${h}a${r} ${r} 0 0 1 ${-r} ${r}h${-h}a${r} ${r} 0 0 1 ${-r} ${-r}v${-h}a${r} ${r} 0 0 1 ${r} ${-r}Z`;
  }
</script>

<svg class="hardware" viewBox="0 0 176 208" aria-hidden="true" focusable="false">
  <defs>
    <linearGradient id={`${id}-plastic`} x1="0" y1="0" x2="1" y2="1">
      <stop stop-color="var(--player-plastic-highlight)" />
      <stop offset="0.6" stop-color="var(--player-plastic)" />
      <stop offset="1" stop-color="var(--player-plastic-shade)" />
    </linearGradient>
    <linearGradient id={`${id}-dial`} x1="0" y1="0" x2="1" y2="1">
      <stop stop-color="var(--player-dial-highlight)" />
      <stop offset="0.55" stop-color="var(--player-dial)" />
      <stop offset="1" stop-color="var(--player-dial-shade)" />
    </linearGradient>
    <linearGradient id={`${id}-jacket`} x1="0" y1="0" x2="1" y2="1">
      <stop
        stop-color="color-mix(in srgb, var(--player-shell) 80%, var(--player-plastic-highlight))"
      />
      <stop offset="0.35" stop-color="var(--player-shell)" />
      <stop
        offset="1"
        stop-color="color-mix(in srgb, var(--player-shell) 85%, var(--player-speaker))"
      />
    </linearGradient>
    <linearGradient id={`${id}-glass`} x1="0" y1="0" x2="1" y2="1">
      <stop stop-color="var(--player-screen)" />
      <stop offset="1" stop-color="var(--player-screen-highlight)" />
    </linearGradient>
    <clipPath id={`${id}-speaker`}>
      <circle cx={face.speaker.cx} cy={face.speaker.cy} r={mm.jacketSpeakerOpening / 2} />
    </clipPath>
  </defs>

  {#if mini}
    <!-- Local SVG coordinates are millimetres; scale only at the body boundary. -->
    <g class="body" transform={`translate(${art.x} ${art.y}) scale(${art.scale})`}>
      <rect class="foot" x="6" y={mm.height - 2} width="9" height="2.7" rx="1.3" />
      <rect class="foot" x={mm.width - 15} y={mm.height - 2} width="9" height="2.7" rx="1.3" />
      <rect
        class="shell"
        width={mm.width}
        height={mm.height}
        rx="11"
        fill={`url(#${id}-plastic)`}
      />
      {#if jacket}
        <rect
          class="jacket"
          x={-mm.jacketThickness}
          y={-mm.jacketThickness}
          width={mm.width + 2 * mm.jacketThickness}
          height={mm.height + 2 * mm.jacketThickness}
          rx={11 + mm.jacketThickness}
          fill={`url(#${id}-jacket)`}
        />
        <rect
          class="jacket-seam"
          x={1 - mm.jacketThickness}
          y={1 - mm.jacketThickness}
          width={mm.width + 2 * (mm.jacketThickness - 1)}
          height={mm.height + 2 * (mm.jacketThickness - 1)}
          rx={10 + mm.jacketThickness}
        />
      {/if}
      <g clip-path={jacket ? `url(#${id}-speaker)` : undefined}>
        {#if jacket}
          <circle
            cx={face.speaker.cx}
            cy={face.speaker.cy}
            r={mm.jacketSpeakerOpening / 2}
            fill={`url(#${id}-plastic)`}
          />
        {/if}
        <g class="speaker">
          {#each MINI_SPEAKER_HOLES as hole, index (index)}
            <circle cx={hole.x} cy={hole.y} r={mm.speakerHoleDiameter / 2} />
          {/each}
        </g>
      </g>
      {#if jacket}<circle
          class="opening"
          cx={face.speaker.cx}
          cy={face.speaker.cy}
          r={mm.jacketSpeakerOpening / 2}
        />{/if}
      <rect
        class="screen-glass"
        x={screen.x}
        y={screen.y}
        width={screen.size}
        height={screen.size}
        rx={screen.radius}
        fill={`url(#${id}-glass)`}
      />
      <g class="knobs">
        {#each face.knobCentres as x (x)}
          <circle class="dial-socket" cx={x} cy={face.knobY} r={mm.knobDiameter / 2 + 0.6} />
          <circle
            class="dial"
            cx={x}
            cy={face.knobY}
            r={mm.knobDiameter / 2}
            fill={`url(#${id}-dial)`}
          />
          <g transform={`translate(${x} ${face.knobY})`}>
            <rect
              class="dial-grip"
              x={-mm.thumbGripWidth / 2}
              y={-mm.knobDiameter * 0.47}
              width={mm.thumbGripWidth}
              height={mm.knobDiameter * 0.94}
              rx="2.6"
              fill={`url(#${id}-dial)`}
            />
            <path
              class="dial-glint"
              d={`M${-mm.thumbGripWidth / 2 + 1} ${-mm.knobDiameter * 0.35}v${mm.knobDiameter * 0.7}`}
            />
          </g>
        {/each}
      </g>
    </g>
  {:else}
    <!-- Millimetre coordinates again. The knob cutouts are hidden from the front, so the
         jacket's outline stays continuous; its lip covers both rims and the panel's edge. -->
    <g class="body" transform={`translate(${big.x} ${big.y}) scale(${big.scale})`}>
      <g class="knobs">
        {#each knobMounts as mount (mount.x)}
          <g transform={`translate(${mount.x} ${knob.mountY}) rotate(${mount.angle})`}>
            <rect
              class="dial"
              x={-full.knobDiameter / 2}
              y={-knob.length}
              width={full.knobDiameter}
              height={knob.length + 5}
              rx="2.3"
              fill={`url(#${id}-dial)`}
            />
            <path class="dial-glint" d={`M-7.5 ${1.5 - knob.length}v${knob.length - 2}`} />
            <path class="dial-top" d={`M-7.5 ${0.8 - knob.length}h15`} />
          </g>
        {/each}
      </g>
      <rect class="foot" x="15.3" y="107.7" width="14.5" height="3.8" rx="1.5" />
      <rect class="foot" x={full.width - 29.8} y="107.7" width="14.5" height="3.8" rx="1.5" />
      <rect
        class="shell"
        width={full.width}
        height={full.height}
        rx={full.cornerRadius}
        fill={`url(#${id}-plastic)`}
      />
      <path class="bezel" d={inset(full.outerRim)} />
      <path class="display-panel" d={inset(full.outerRim + full.innerRim)} />
      <path class="panel-glint" d="M6.9 39V22.2q0-15.3 15.3-15.3h65" />
      {#if jacket}
        <path
          class="jacket"
          d={`${inset(-full.jacketThickness)}${inset(full.jacketFrontCover)}`}
          fill-rule="evenodd"
          fill={`url(#${id}-jacket)`}
        />
        <path class="jacket-seam" d={inset(0.8 - full.jacketThickness)} />
      {/if}
    </g>
  {/if}
</svg>

<style>
  .hardware {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
    filter: drop-shadow(0 5px 5px var(--illustration-shadow));
  }
  .shell,
  .jacket {
    stroke: var(--shell-outline);
    stroke-width: 0.8;
  }
  .body :is(rect, circle, path) {
    vector-effect: non-scaling-stroke;
  }
  .foot {
    fill: var(--player-plastic-shade);
  }
  .jacket-seam {
    fill: none;
    stroke: var(--shell-highlight);
    stroke-width: 0.7;
  }
  .speaker {
    fill: var(--player-speaker);
    stroke: var(--shell-outline);
    stroke-width: 0.6;
  }
  .opening {
    fill: none;
    stroke: var(--shell-shadow);
    stroke-width: 1.5;
  }
  .screen-glass {
    stroke: var(--player-plastic-shade);
    stroke-width: 0.8;
  }
  .dial-socket {
    fill: var(--player-bezel);
  }
  .dial {
    stroke: var(--player-dial-shade);
    stroke-width: 0.8;
  }
  .dial-grip {
    stroke: var(--player-dial-shade);
    stroke-width: 0.5;
  }
  .dial-glint,
  .dial-top {
    fill: none;
    stroke: var(--player-dial-highlight);
    stroke-linecap: round;
    opacity: 0.7;
  }
  .dial-top {
    stroke-width: 2;
  }
  .bezel {
    fill: var(--player-bezel);
  }
  .display-panel {
    fill: var(--player-display);
    stroke: var(--player-plastic-highlight);
    stroke-width: 0.6;
  }
  .panel-glint {
    fill: none;
    stroke: var(--shell-highlight);
    stroke-width: 1;
  }
</style>
