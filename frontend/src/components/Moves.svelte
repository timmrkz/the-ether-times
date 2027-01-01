<script lang="ts">
  // The behavior space: the few kinds of steps light goes through the information
  // by, each a dot, tied the thicker the more often one follows the other in what
  // the user sent. The kind of the step taken lights up, and the one before it
  // fades. See internal/lens/moves.go. It is drawn to one size and scales as a
  // picture does.
  import type { LightBeat, LightTold } from "../lib/api";

  let { moves, beats, step, gone }: { moves: LightTold["moves"]; beats: LightBeat[]; step: number; gone: number } = $props();

  const at = $derived(moves.kinds.map((_, i) => {
    const turn = (i / moves.kinds.length) * 2 * Math.PI - Math.PI / 2;
    return { x: 150 + 82 * Math.cos(turn), y: 150 + 92 * Math.sin(turn) };
  }));
  const was = $derived(beats[step - 1]?.move ?? -1);
  const now = $derived(gone > 0 ? (beats[step]?.move ?? -1) : was);
  const before = $derived(gone > 0 ? was : (beats[step - 2]?.move ?? -1));
  const light = (i: number) => (i === now ? (gone || 1) : i === before ? 0.3 : 0);
  // Bent a little, so the way there and the way back are two.
  const bent = (a: number, b: number) => {
    const [p, q] = [at[a], at[b]];
    return `M${p.x} ${p.y}Q${(p.x + q.x) / 2 + (q.y - p.y) * 0.13} ${(p.y + q.y) / 2 - (q.x - p.x) * 0.13} ${q.x} ${q.y}`;
  };
  // A name in two lines at the most, above the dots of the upper half and under the others.
  const lines = (name: string) => {
    const words = name.split(" ");
    const half = name.length > 13 ? Math.ceil(words.length / 2) : words.length;
    return [words.slice(0, half).join(" "), words.slice(half).join(" ")].filter(Boolean);
  };
</script>

<svg viewBox="0 0 300 300" role="img" aria-label="Kinds of steps, the one taken lit">
  {#each moves.follows as row, a (a)}
    {#each row as often, b (b)}
      {#if a !== b && often >= 8}
        <path class={{ taken: a === before && b === now }} d={bent(a, b)} stroke-width={0.5 + often / 14} opacity={a === before && b === now ? 1 : 0.1 + often / 110} />
      {/if}
    {/each}
  {/each}
  {#each moves.kinds as name, i (i)}
    {const up = $derived(at[i].y < 150)}
    <circle class="glow" cx={at[i].x} cy={at[i].y} r={9 + 15 * light(i)} opacity={0.35 * light(i)} />
    <circle class={{ lit: light(i) > 0.5 }} cx={at[i].x} cy={at[i].y} r={6 + 4 * light(i)} />
    {#each lines(name) as text, k (k)}
      <text class={{ lit: i === now }} x={at[i].x} y={up ? at[i].y - 17 - 13 * (lines(name).length - 1 - k) : at[i].y + 27 + 13 * k}>{text}</text>
    {/each}
  {/each}
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
  }

  path {
    fill: none;
    stroke: #6f9dff;
  }

  path.taken {
    stroke: #ffecbe;
  }

  circle {
    fill: #6f9dff;
  }

  circle.lit,
  .glow {
    fill: #ffc861;
  }

  text {
    fill: #a9afbf;
    font-size: 11px;
    text-anchor: middle;
    paint-order: stroke;
    stroke: #0b0c0e;
    stroke-width: 3px;
  }

  text.lit {
    fill: #fff;
    font-weight: 600;
  }
</style>
