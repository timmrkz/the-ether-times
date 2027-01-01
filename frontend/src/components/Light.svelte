<script lang="ts">
  // Light going through one space of the memory, drawn: every word a dot, the
  // brighter the more light lies on it, and light on its way from the words
  // told to the words told next. Words that belong together lie in bubbles, which
  // light up with what is in them. It is always dark, in the light theme too,
  // since light shows on nothing else. The story's own words are gold.
  // Where the light is comes from outside, step and gone, so both spaces
  // move as one, see Lights.svelte. Sizes are only read, to give the canvas
  // its pixels.
  import { onMount } from "svelte";
  import type { LightPicture } from "../lib/api";
  import { bright, ease, paths, skin } from "../lib/light";

  let { picture, step, gone, label }: { picture: LightPicture; step: number; gone: number; label: string } = $props();

  let canvas = $state<HTMLCanvasElement>();
  let size = $state({ w: 0, h: 0 });
  const ways = $derived(paths(picture, step));

  onMount(() => {
    const watch = new ResizeObserver(([e]) => (size = { w: Math.round(e.contentRect.width), h: Math.round(e.contentRect.height) }));
    watch.observe(canvas!);
    return () => watch.disconnect();
  });

  $effect(() => {
    const c = canvas?.getContext("2d");
    const { w, h } = size;
    if (!canvas || !c || !w || !h) return;
    const dense = devicePixelRatio || 1;
    if (canvas.width !== Math.round(w * dense) || canvas.height !== Math.round(h * dense)) {
      canvas.width = Math.round(w * dense);
      canvas.height = Math.round(h * dense);
    }
    c.setTransform(dense, 0, 0, dense, 0, 0);
    draw(c, w, h);
  });

  function draw(c: CanvasRenderingContext2D, w: number, h: number) {
    const x = (i: number) => w / 2 + picture.words[i].x * (w / 2 - 44);
    const y = (i: number) => h / 2 + picture.words[i].y * (h / 2 - 24);
    c.clearRect(0, 0, w, h);
    const light = picture.words.map((_, i) => bright(picture, step, gone, i));
    c.lineWidth = 1;
    for (const held of picture.bubbles) {
      const lit = held.reduce((sum, i) => sum + light[i], 0) / held.length;
      bubble(c, skin(held.map((i) => [x(i), y(i)]), 10 + 2 * Math.sqrt(held.length)), lit);
    }
    for (const t of picture.ties) {
      c.strokeStyle = `rgba(140, 150, 180, ${0.05 + 0.1 * t.strong + 0.25 * Math.min(light[t.a], light[t.b])})`;
      line(c, x(t.a), y(t.a), x(t.b), y(t.b));
    }
    if (gone > 0) {
      const run = ease(Math.min(1, gone / 0.75));
      for (const [from, to] of ways) {
        c.strokeStyle = `rgba(210, 214, 228, ${0.3 * Math.sin(Math.PI * gone)})`;
        line(c, x(from), y(from), x(to), y(to));
        if (run < 1) dot(c, x(from) + (x(to) - x(from)) * run, y(from) + (y(to) - y(from)) * run, 2.4, "rgba(255, 244, 214, 0.95)");
      }
    }
    const order = light.map((_, i) => i).sort((a, b) => light[a] - light[b]);
    for (const i of order) {
      const v = light[i];
      const hue = picture.words[i].own ? "255, 200, 97" : "111, 157, 255";
      const r = 1.6 + 4.5 * v;
      if (v > 0.12) {
        const glow = c.createRadialGradient(x(i), y(i), 0, x(i), y(i), r * 4.5);
        glow.addColorStop(0, `rgba(${hue}, ${0.5 * v})`);
        glow.addColorStop(1, `rgba(${hue}, 0)`);
        c.fillStyle = glow;
        c.beginPath();
        c.arc(x(i), y(i), r * 4.5, 0, 7);
        c.fill();
      }
      dot(c, x(i), y(i), r, `rgba(${hue}, ${0.25 + 0.75 * Math.min(1, v * 1.5)})`);
    }
    words(c, w, order.reverse(), light, x, y);
  }

  // The names of the brightest, each where no brighter one stands.
  function words(c: CanvasRenderingContext2D, w: number, order: number[], light: number[], x: (i: number) => number, y: (i: number) => number) {
    const taken: number[][] = [];
    c.textAlign = "center";
    for (const i of order.slice(0, 40)) {
      const v = light[i];
      const high = 11 + 2 * v;
      c.font = `${v > 0.6 ? 600 : 500} ${high}px "Inter Variable", system-ui, sans-serif`;
      const said = picture.words[i].word;
      const name = said.length > 22 ? `${said.slice(0, 21)}…` : said;
      const half = c.measureText(name).width / 2;
      const at = Math.max(half + 2, Math.min(w - half - 2, x(i)));
      const foot = y(i) - 5 - 4 * v;
      const box = [at - half - 3, foot - high, at + half + 3, foot + 3];
      if (box[1] < 0 || taken.some((b) => b[0] < box[2] && b[2] > box[0] && b[1] < box[3] && b[3] > box[1])) continue;
      taken.push(box);
      c.lineWidth = 3;
      c.strokeStyle = "rgba(11, 12, 14, 0.8)";
      c.strokeText(name, at, foot);
      c.fillStyle = `rgba(243, 243, 241, ${0.35 + 0.65 * v})`;
      c.fillText(name, at, foot);
    }
  }

  // Its corners are rounded off, since a bubble has none.
  function bubble(c: CanvasRenderingContext2D, skin: [number, number][], lit: number) {
    const between = (a: number[], b: number[]): [number, number] => [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2];
    c.beginPath();
    c.moveTo(...between(skin[skin.length - 1], skin[0]));
    skin.forEach((p, i) => c.quadraticCurveTo(...p, ...between(p, skin[(i + 1) % skin.length])));
    c.closePath();
    c.fillStyle = `rgba(130, 170, 255, ${0.035 + 0.12 * lit})`;
    c.fill();
    c.strokeStyle = `rgba(160, 190, 255, ${0.14 + 0.5 * lit})`;
    c.stroke();
  }

  function line(c: CanvasRenderingContext2D, x0: number, y0: number, x1: number, y1: number) {
    c.beginPath();
    c.moveTo(x0, y0);
    c.lineTo(x1, y1);
    c.stroke();
  }

  function dot(c: CanvasRenderingContext2D, x: number, y: number, r: number, colour: string) {
    c.fillStyle = colour;
    c.beginPath();
    c.arc(x, y, r, 0, 7);
    c.fill();
  }
</script>

<figure data-private>
  <canvas bind:this={canvas}></canvas>
  <figcaption>{label}</figcaption>
</figure>

<style>
  figure {
    position: relative;
    min-width: 0;
    height: 100%;
    margin: 0;
    overflow: hidden;
    border-radius: 10px;
    background: #0b0c0e;
  }

  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }

  figcaption {
    position: absolute;
    top: 10px;
    left: 14px;
    color: #b4b6bd;
    font-size: var(--size-s);
    font-weight: 600;
  }
</style>
