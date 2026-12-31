#!/usr/bin/env python3
# The Controls and motion artboard: plain controls, and the small places
# where the app is allowed some life. Run after gen.py.
import json, pathlib
import gen
from gen import LIGHT as t, SANS, HEAD, FONTS, button

OUT = pathlib.Path(__file__).parent / "project"

KEYFRAMES = """
@keyframes turn{to{transform:rotate(360deg)}}
@keyframes arc{0%{stroke-dasharray:1 57;stroke-dashoffset:0}50%{stroke-dasharray:38 57;stroke-dashoffset:-10}100%{stroke-dasharray:1 57;stroke-dashoffset:-56}}
@media (prefers-reduced-motion: reduce){*{animation:none!important;transition:none!important}}
"""


def ring_waiting(size=12):
    # The arc grows and shrinks on one clock and the whole ring turns on
    # another, 1.9 s against 1.37 s, so the shape never repeats the same
    # way twice in a row.
    return (f'<svg width="{size}" height="{size}" viewBox="0 0 24 24" aria-hidden="true" style="animation: turn 1.37s linear infinite">'
            f'<circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-opacity=".18" stroke-width="2.6"></circle>'
            f'<circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" '
            f'style="animation: arc 1.9s cubic-bezier(.45,0,.2,1) infinite"></circle></svg>')


def block(title, demo, note):
    return (f'<div style="display: flex; flex-direction: column; gap: 12px; padding: 18px; border-radius: 10px; border: 1px solid {t["line"]}; background: {t["bg"]}">'
            f'<div style="font: 600 13px {SANS}">{title}</div>{demo}'
            f'<div style="font: 400 12px/1.45 {SANS}; color: {t["ink3"]}">{note}</div></div>')


def card(label, right, bar):
    return (f'<div style="background: {t["surface"]}; border: 1px solid {t["line"]}; border-radius: 8px; overflow: hidden">'
            f'<div style="padding: 12px 14px; display: flex; justify-content: space-between; align-items: center; gap: 8px; font: 500 13px {SANS}">'
            f'<span>{label}</span><span style="color: {t["ink3"]}; font-variant-numeric: tabular-nums; display: flex; align-items: center; gap: 6px">{right}</span></div>'
            f'{bar}</div>')


INK = t["ink"]
waiting_bar = (
    f'<div style="position: relative; height: 2px; background: {t["line"]}; overflow: hidden">'
    + "".join(f'<span style="{{{{s{i}}}}}"></span>' for i in range(5)) + '</div>')

# The same two strokes run inside what is done, so waiting and working
# look like one family. Nothing runs ahead of the edge.
working_bar = (
    f'<div style="position: relative; height: 2px; background: {t["line"]}; overflow: hidden">'
    f'<span style="{{{{fill}}}}">' + "".join(f'<span style="{{{{s{i}}}}}"></span>' for i in range(5, 10)) + '</span></div>')

digits = (f'<span aria-hidden="true" style="display: inline-flex; height: 1.25em; overflow: hidden; line-height: 1.25em">'
          f'<sc-for list="{{{{digits}}}}" as="d" hint-placeholder-count="3">'
          f'<span style="display: inline-flex; flex-direction: column; {{{{d.roll}}}}">'
          + "".join(f'<span>{n}</span>' for n in range(10)) +
          f'</span></sc-for></span>')

count_line = (f'<div style="font: 500 13px {SANS}; color: {INK}; font-variant-numeric: tabular-nums; display: flex; align-items: baseline; gap: 4px">'
              f'<sc-if value="{{{{running}}}}" hint-placeholder-val="{{{{ true }}}}">Collecting {digits} of 138'
              f'<span style="color: {t["ink3"]}">· {{{{left}}}}</span></sc-if>'
              f'<sc-if value="{{{{done}}}}" hint-placeholder-val="{{{{ false }}}}"><span>All 138 collected</span></sc-if></div>')

ring_known = (f'<span style="position: relative; width: 18px; height: 18px; display: inline-block">'
              f'<svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true" style="{{{{ringBox}}}}">'
              f'<circle cx="12" cy="12" r="9" fill="none" stroke="{t["line"]}" stroke-width="2.6"></circle>'
              f'<circle cx="12" cy="12" r="9" fill="none" stroke="{INK}" stroke-width="2.6" stroke-linecap="round" stroke-dasharray="56.5" style="{{{{ringArc}}}}"></circle></svg>'
              f'<svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true" style="position: absolute; inset: 0">'
              f'<path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="{t["good"]}" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" stroke-dasharray="24" style="{{{{check}}}}"></path></svg></span>')

rings = (f'<div style="display: flex; gap: 22px; align-items: center; color: {INK}; height: 28px">'
         f'<span style="display: flex; align-items: center; gap: 8px">{ring_waiting(18)}<span style="font: 400 12px {SANS}; color: {t["ink2"]}">waiting</span></span>'
         f'<span style="display: flex; align-items: center; gap: 8px">{ring_known}<span style="font: 400 12px {SANS}; color: {t["ink2"]}; font-variant-numeric: tabular-nums">{{{{pct}}}}</span></span></div>')

progress = (
    f'<div style="display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px">'
    + block("Rule, waiting", card("ethresear.ch", "Waiting", waiting_bar),
            "A window onto a longer loop with five strokes. Two or three show at a time. They are drawn together, ride merged, then one shoots out and the other falls back.")
    + block("Rule, working", card("Simulations", "{{steps}}", working_bar),
            "The line grows when work lands, in uneven steps. The same strokes swing inside the part that is done. Full, the strokes still on their way run off to the right and the line fades.")
    + block("Ring", rings,
            "The arc grows and shrinks while the ring turns on another clock. Once the length is known it fills, then closes into a check.")
    + block("Count", count_line,
            "Digits roll to the next number instead of jumping. The words carry the detail.")
    + '</div>')

states = [("Rest", "secondary", "primary"), ("Hover", "hover", "hoverprimary"), ("Pressed", "pressed", "pressed"),
          ("Focus", "focus", "focus"), ("Disabled", "disabled", "disabled")]
cols = "".join(
    f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
    f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">{n}</div>{button(t, "Publish", p)}{button(t, "Redraft", s)}</div>'
    for n, s, p in states)
working = (f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
           f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">Working</div>'
           f'<span style="color: {t["onink"]}">{button(t, "Publish", "primary", extra=ring_waiting())}</span>'
           f'<span style="color: {INK}">{button(t, "Redraft", extra=ring_waiting())}</span></div>')
done = (f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
        f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">Done</div>'
        + button(t, "Sent", extra=f'<svg width="12" height="12" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="{t["good"]}" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"></path></svg>')
        + '</div>')

label = lambda s: f'<div style="font: 600 11px {SANS}; letter-spacing: .06em; text-transform: uppercase; color: {t["ink3"]}">{s}</div>'
rules = (f'<div style="display: flex; gap: 28px; font: 400 12px {SANS}; color: {t["ink2"]}">'
         '<span><b>Everywhere else</b> plain: hover by colour, press 80 ms, panes 180 ms, no bounce</span>'
         '<span><b>Clocks</b> never multiples of each other, so loops do not line up</span>'
         '<span><b>Reduce Motion</b> stills all of it and shows the numbers only</span></div>')

body = (f'<div style="padding: 32px; display: flex; flex-direction: column; gap: 22px">'
        f'<div style="font: 700 28px/1.1 {HEAD}">Controls and motion</div>'
        f'{label("Buttons, one word each")}<div style="display: flex; gap: 32px">{cols}{working}{done}</div>'
        f'{label("Progress, where the life is")}{progress}{label("Rules")}{rules}</div>')

SCRIPT = r"""
class Component extends DCLogic {
  constructor(props) {
    super(props);
    this.state = { p: 0, done: false, reset: false, count: 0 };
  }
  // The rule is a window onto a loop 230 % as long. Five strokes travel
  // round it, always forward, so two or three show at a time. Each has a
  // speed it drifts towards, swelling and ebbing on slow waves of its own.
  // A stroke closing in on the one ahead is drawn to it, and the two ride
  // merged for a moment. Then the front one shoots out and the back one
  // falls behind, and that pair lets go and only slowly feels the pull
  // again. Every change is a force, never a jump, so nothing shakes.
  componentDidMount() {
    this.timers = [];
    this.next(600);
    const system = (seed) => Array.from({ length: 5 }, (_, i) => ({
      x: (seed + i * 46) % 230, v: 40, len: 6, base: 40 + ((i * 37 + seed) % 5) * 6,
      w: [0.5 + 0.17 * i, 1.3 + 0.23 * i], ph: [i * 1.7 + seed, i * 0.9], crawl: 2.6 + 0.45 * i, kick: 0,
    }));
    this.bodies = [...system(0), ...system(17)];
    this.bond = {};
    this.t0 = performance.now();
    this.last = this.t0;
    const frame = (now) => {
      const dt = Math.min(0.05, (now - this.last) / 1000);
      // Small steps keep the forces smooth even on a slow frame.
      for (let n = 0; n < 4; n++) this.move(dt / 4, (now - this.t0) / 1000);
      this.last = now;
      this.forceUpdate();
      this.raf = requestAnimationFrame(frame);
    };
    this.raf = requestAnimationFrame(frame);
  }
  componentWillUnmount() { clearTimeout(this.timer); this.timers.forEach(clearTimeout); cancelAnimationFrame(this.raf); }
  later(fn, ms) { this.timers.push(setTimeout(fn, ms)); }
  rnd(a, b) { return a + Math.random() * (b - a); }
  move(dt, t) {
    const L = 230;
    for (const k in this.bond) this.bond[k] = Math.min(1, this.bond[k] + dt / 5);
    for (let g = 0; g < 10; g += 5) {
      const group = this.bodies.slice(g, g + 5);
      for (const me of group) {
        // The nearest stroke ahead, and how far.
        let ahead = null, gap = L;
        for (const o of group) {
          if (o === me) continue;
          const d = ((o.x - me.x) % L + L) % L;
          if (d < gap) { gap = d; ahead = o; }
        }
        const key = this.bodies.indexOf(me) + ':' + this.bodies.indexOf(ahead);
        const bond = this.bond[key] ?? 1;                // 0 right after a split, back to 1 over 5 s
        const wave = 1 + 0.6 * Math.sin(me.w[0] * t + me.ph[0]) + 0.3 * Math.sin(me.w[1] * t + me.ph[1]);
        const target = 26 + 0.85 * Math.log(1 + Math.exp(me.base * wave - 26));
        let acc = (target - me.v) * 1.4;
        // Drawn to the one ahead, more strongly the closer it is.
        if (gap < 50) acc += 70 * (1 - gap / 50) * bond * bond;
        // Riding merged: the pair holds together, then splits.
        if (gap < 2.5 && bond > 0.9) {
          me.ride = (me.ride || 0) + dt;
          if (me.ride > (me.hold || (me.hold = this.rnd(0.5, 1.4)))) {
            ahead.kick = this.rnd(70, 120);              // shoots out
            me.kick = -this.rnd(25, 45);                 // falls behind
            this.bond[key] = 0;
            me.ride = 0; me.hold = 0;
          } else {
            acc += (ahead.v - me.v) * 6;                 // match speed while merged
          }
        } else {
          me.ride = 0;
        }
        acc += me.kick * 3;
        me.kick *= Math.exp(-dt / 0.45);
        me.a = acc;
      }
      for (const me of group) {
        me.v = Math.max(18, me.v + me.a * dt);
        me.x = (me.x + me.v * dt) % L;
        // Length follows speed, with a slow crawl of its own. It may only
        // grow as fast as the head runs ahead of the tail, so the tail
        // never moves backwards.
        const want = Math.max(3, Math.min(28, 2 + me.v * 0.16 + 3 * Math.sin(me.crawl * t + me.ph[0])));
        const grow = Math.min((want - me.len) * 3, me.v * 0.7);
        me.len = Math.max(2.5, me.len + grow * dt);
      }
    }
  }
  next(ms) { this.timer = setTimeout(() => this.step(), ms); }
  step() {
    const s = this.state;
    if (s.done) {
      this.setState({ p: 0, done: false, reset: true, count: 0 });
      this.timer = setTimeout(() => { this.setState({ reset: false }); this.next(500); }, 60);
      return;
    }
    // Work lands unevenly: mostly small steps, sometimes a pause, now and
    // then a big jump.
    const r = Math.random();
    const gain = r < 0.15 ? 0 : r < 0.85 ? 0.02 + Math.random() * 0.07 : 0.12 + Math.random() * 0.1;
    const p = Math.min(1, s.p + gain);
    const done = p >= 1;
    this.setState({ p, done, count: Math.round(p * 138) });
    this.next(done ? 2200 : r < 0.15 ? 900 + Math.random() * 700 : 220 + Math.random() * 520);
  }
  renderVals() {
    const { p, done, reset, count } = this.state;
    const ink = '__INK__';
    const t = reset ? 'none' : 'width 560ms cubic-bezier(.2,0,0,1), transform 700ms cubic-bezier(.6,0,.4,1), opacity 700ms ease';
    const fill = 'position: absolute; left: 0; top: 0; height: 2px; overflow: hidden; background: ' + (done ? ink : '__DONE__') +
      '; width: ' + (p * 100) + '%; transition: ' + t + ', background-color 300ms ease; transform: translateX(' + (done ? '100%' : '0') + ');';
    const st = (i) => {
      const k = this.bodies && this.bodies[i];
      if (!k) return 'display: none;';
      return 'position: absolute; top: 0; height: 2px; border-radius: 1px; background: ' + ink + '; left: ' + (k.x - 60 - k.len).toFixed(2) +
        '%; width: ' + k.len.toFixed(2) + '%;' + (i > 4 && done ? ' opacity: 0;' : '');
    };
    const n = String(count).padStart(3, '0').split('');
    const digits = n.map((d, i) => ({
      roll: 'transform: translateY(-' + (Number(d) * 1.25) + 'em); transition: ' + (reset ? 'none' : 'transform 420ms cubic-bezier(.2,0,0,1) ' + (2 - i) * 40 + 'ms') + ';' + (i === 0 && d === '0' ? ' width: 0; overflow: hidden;' : '')
    }));
    const steps = done ? 'Done' : Math.round(p * 8) + ' of 8';
    const left = Math.max(1, Math.round((1 - p) * 40)) + ' s left';
    const ringArc = 'stroke-dashoffset: ' + (56.5 * (1 - p)) + '; transition: ' + (reset ? 'none' : 'stroke-dashoffset 560ms cubic-bezier(.2,0,0,1)') + ';';
    const ringBox = 'transform: rotate(-90deg); transition: opacity 240ms ease, transform 400ms ease; opacity: ' + (done ? 0 : 1) + ';';
    const check = 'stroke-dashoffset: ' + (done ? 0 : 24) + '; transition: ' + (reset ? 'none' : 'stroke-dashoffset 420ms cubic-bezier(.2,0,0,1) 180ms') + ';';
    const strokes = {};
    for (let i = 0; i < 10; i++) strokes['s' + i] = st(i);
    return { ...strokes, fill, digits, steps, left, ringArc, ringBox, check,
      pct: done ? 'Done' : Math.round(p * 100) + ' %', running: !done, done };
  }
}
""".replace("__INK__", INK).replace("__DONE__", "rgba(17,18,20,.22)")

props = json.dumps({"$preview": {"width": 1280, "height": 640}})
html = f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Controls and motion</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
{FONTS}
<style>
body{{margin:0}}
{KEYFRAMES}
</style>
</helmet>
<div style="width: 1280px; height: 640px; display: flex; flex-direction: column; overflow: hidden; border-radius: 12px; border: 1px solid {t["line"]}; box-sizing: border-box; background: {t["surface"]}; color: {t["ink"]}; font: 400 13px {SANS}">
{body}
</div>
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{props}'>
{SCRIPT}
</script>
</body>
</html>
'''
(OUT / "Motion.dc.html").write_text(html)
c = json.loads((OUT / "canvas.json").read_text())
c["boards"]["Motion.dc.html"]["h"] = 640
(OUT / "canvas.json").write_text(json.dumps(c))
print("ok", html.count("{{"), html.count("}}"))
