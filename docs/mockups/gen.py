#!/usr/bin/env python3
# Writes the Ether Times mockup artboards from one set of tokens, so the
# light and dark windows share every measure.
import json, pathlib

OUT = pathlib.Path(__file__).parent / "project"

# Monochrome ink on paper, colour only where something is good, late or wrong.
LIGHT = dict(bg="#F7F7F5", surface="#FFFFFF", side="#EFEFEC", sel="#EBEBE7", line="#E3E3DF",
             ink="#111214", ink2="#46474C", ink3="#66676D", onink="#FFFFFF",
             good="#087040", warn="#9A5200", bad="#C42318", btn="#FFFFFF", btnline="#D5D5D0")
DARK = dict(bg="#0E0F11", surface="#17181B", side="#0A0B0C", sel="#24252A", line="#26272B",
            ink="#F3F3F1", ink2="#B6B7BC", ink3="#90929A", onink="#0E0F11",
            good="#3DD68C", warn="#FFB224", bad="#FF5A4F", btn="#1E1F23", btnline="#34353A")

FONTS = ('<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600'
         '&amp;family=Playfair+Display:wght@500;600;700&amp;family=Source+Serif+4:opsz,wght@8..60,400;8..60,600'
         '&amp;family=Libre+Caslon+Text:wght@400;700&amp;family=EB+Garamond:wght@400;500;600&amp;display=swap">')
SANS = "Inter, -apple-system, system-ui, sans-serif"
PLAYFAIR = "'Playfair Display', Georgia, serif"
SOURCE = "'Source Serif 4', Georgia, serif"
HEAD = "'Libre Caslon Text', Georgia, serif"
TEXT = SANS

MOTION = """
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes glide{0%{transform:translateX(-100%)}100%{transform:translateX(400%)}}
@keyframes draw{0%,20%{stroke-dashoffset:24}60%,100%{stroke-dashoffset:0}}
@keyframes fill{0%{width:8%}100%{width:92%}}
@media (prefers-reduced-motion: reduce){*{animation:none!important}}
"""

ICONS = {
    "today": '<rect x="4" y="5" width="16" height="15" rx="2"></rect><path d="M4 10h16M9 3v4M15 3v4"></path>',
    "briefs": '<path d="M5 4h14v16H5zM8 8h8M8 12h8M8 16h5"></path>',
    "sources": '<path d="M4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16"></path><circle cx="5" cy="19" r="1.5"></circle>',
    "settings": '<circle cx="12" cy="12" r="3"></circle><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1 7 17M17 7l2.1-2.1"></path>',
    "bugs": '<rect x="8" y="6" width="8" height="14" rx="4"></rect><path d="M12 10v10M4 13h4M16 13h4M10 6l-1-2M14 6l1-2"></path>',
    "updates": '<circle cx="12" cy="12" r="9"></circle><path d="M12 7v9M8 12l4 4 4-4"></path>',
}


def icon(name, size=18):
    return (f'<svg width="{size}" height="{size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" '
            f'stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{ICONS[name]}</svg>')


def rail(t, active):
    def item(name, label, href="#"):
        on = name == active
        return (f'<a href="{href}" aria-label="{label}" style="width: 32px; height: 32px; border-radius: 7px; display: flex; '
                f'align-items: center; justify-content: center; background: {t["sel"] if on else "transparent"}; '
                f'color: {t["ink"] if on else t["ink3"]}">{icon(name)}</a>')
    top = item("today", "Today", "Main.dc.html") + item("briefs", "Briefs") + item("sources", "Sources", "Sources.dc.html")
    foot = item("settings", "Settings") + item("bugs", "Bugs") + item("updates", "Updates")
    return (f'<nav aria-label="Pages" style="width: 44px; flex: 0 0 44px; background: {t["side"]}; border-right: 1px solid {t["line"]}; '
            f'display: flex; flex-direction: column; align-items: center; gap: 4px; padding: 10px 0; box-sizing: border-box">'
            f'{top}<div style="flex: 1"></div>{foot}</nav>')


def button(t, label, kind="secondary", width=88, extra=""):
    styles = {
        "primary": f"background: {t['ink']}; color: {t['onink']}; border: 1px solid {t['ink']}",
        "secondary": f"background: {t['btn']}; color: {t['ink']}; border: 1px solid {t['btnline']}",
        "on": f"background: {t['sel']}; color: {t['ink']}; border: 1px solid {t['ink3']}",
        "hover": f"background: {t['sel']}; color: {t['ink']}; border: 1px solid {t['btnline']}",
        "hoverprimary": f"background: {t['ink2']}; color: {t['onink']}; border: 1px solid {t['ink2']}",
        "focus": f"background: {t['btn']}; color: {t['ink']}; border: 1px solid {t['btnline']}; box-shadow: 0 0 0 2px {t['bg']}, 0 0 0 4px {t['ink']}",
        "disabled": f"background: {t['btn']}; color: {t['ink3']}; border: 1px dashed {t['btnline']}",
        "pressed": f"background: {t['sel']}; color: {t['ink']}; border: 1px solid {t['btnline']}; transform: scale(.97)",
    }
    return (f'<button type="button" style="height: 28px; width: {width}px; border-radius: 6px; font: 500 13px {SANS}; '
            f'{styles[kind]}; display: inline-flex; align-items: center; justify-content: center; gap: 7px; flex: 0 0 auto">{extra}{label}</button>')


def ring(t, color=None, size=12, spin=True, frac=None):
    c = color or t["ink"]
    if frac is not None:
        circ = 2 * 3.1416 * 9
        off = circ * (1 - frac)
        return (f'<svg width="{size}" height="{size}" viewBox="0 0 24 24" aria-hidden="true" style="transform: rotate(-90deg)">'
                f'<circle cx="12" cy="12" r="9" fill="none" stroke="{t["line"]}" stroke-width="3"></circle>'
                f'<circle cx="12" cy="12" r="9" fill="none" stroke="{c}" stroke-width="3" stroke-dasharray="{circ:.1f}" stroke-dashoffset="{off:.1f}" stroke-linecap="round"></circle></svg>')
    anim = "animation: spin .9s linear infinite" if spin else ""
    return (f'<svg width="{size}" height="{size}" viewBox="0 0 24 24" aria-hidden="true" style="{anim}">'
            f'<circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-opacity=".25" stroke-width="3"></circle>'
            f'<path d="M12 3a9 9 0 0 1 9 9" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round"></path></svg>')


def titlebar(t, title):
    lights = "".join(f'<span style="width: 12px; height: 12px; border-radius: 50%; background: {c}"></span>'
                     for c in ("#FF5F57", "#FEBC2E", "#28C840"))
    return (f'<header style="height: 28px; flex: 0 0 28px; position: relative; display: flex; align-items: center; padding: 0 9px; '
            f'background: {t["side"]}; border-bottom: 1px solid {t["line"]}; box-sizing: border-box">'
            f'<span aria-hidden="true" style="display: flex; gap: 8px">{lights}</span>'
            f'<h1 style="position: absolute; left: 0; right: 0; margin: 0; text-align: center; font: 600 13px {SANS}; color: {t["ink2"]}">{title}</h1></header>')


def page(title, t, body, w=1280, h=800, frame=True):
    props = json.dumps({"$preview": {"width": w, "height": h}})
    look = (f"border-radius: 12px; border: 1px solid {t['line']}; box-sizing: border-box; " if frame else "")
    return f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{title}</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
{FONTS}
<style>
body{{margin:0}}
a{{color:{t["ink"]}}}a:hover{{color:{t["ink2"]}}}
{MOTION}
</style>
</helmet>
<div style="width: {w}px; height: {h}px; display: flex; flex-direction: column; overflow: hidden; {look}background: {t["bg"]}; color: {t["ink"]}; font: 400 13px {SANS}">
{body}
</div>
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{props}'>
class Component extends DCLogic {{
  renderVals() {{ return {{}}; }}
}}
</script>
</body>
</html>
'''


BRIEF = [
    ("Execution clients ship fork-ready releases", "Protocol", 4,
     "All major execution clients now have releases for the fork. Node operators should upgrade before the mainnet date."),
    ("Lending market pauses after an oracle misprices collateral", "Security", 3,
     "A price feed briefly valued one collateral far below market. The team paused the market and says no funds were lost."),
    ("Research post weighs shorter slots against validator load", "Protocol", 2,
     "A new post models what 6-second slots would cost home validators in bandwidth and missed attestations."),
    ("Two rollups cut fees after the blob change", "Layer 2", 3,
     "Both rollups lowered their fees within a day of the blob target change. Swaps now cost a few cents."),
    ("DAO votes to hold part of its treasury in stablecoins", "Governance", 2,
     "The vote passed with a clear majority. The treasury will keep a fixed share in stablecoins from next month."),
    ("Devnet for the next fork goes live", "Protocol", 2,
     "Client teams launched the first devnet for the next fork. Testing of the new features starts this week."),
]
WPM = 230


def secs(h, b):
    return round((len(h.split()) + len(b.split())) / WPM * 60)


TOTAL = sum(secs(h, b) for h, _, _, b in BRIEF)


def segmented(t, items, on=0, width=340):
    out = []
    for i, (label, n) in enumerate(items):
        sel = i == on
        out.append(f'<button type="button" style="flex: 1; height: 26px; border: 0; border-radius: 5px; font: {"600" if sel else "500"} 12px {SANS}; '
                   f'background: {t["surface"] if sel else "transparent"}; color: {t["ink"] if sel else t["ink2"]}; '
                   f'box-shadow: {"0 0 0 1px " + t["line"] if sel else "none"}">{label} <span style="color: {t["ink3"]}; font-weight: 500">{n}</span></button>')
    return (f'<div role="group" aria-label="Show" style="display: flex; gap: 2px; padding: 3px; border-radius: 8px; background: {t["side"]}; width: {width}px">'
            + "".join(out) + '</div>')


def meter(t):
    pct = round(TOTAL / 90 * 100)
    return (f'<span title="Reading time of the brief. The cap is in Settings" style="display: flex; align-items: center; gap: 8px; font: 500 12px {SANS}; color: {t["ink2"]}; font-variant-numeric: tabular-nums">'
            f'{TOTAL} s of 90 s<span aria-hidden="true" style="width: 56px; height: 2px; background: {t["line"]}; display: flex">'
            f'<span style="width: {pct}%; background: {t["ink"]}"></span></span></span>')


PANE = 618  # the story pane at 50 % of the window beside the rail, the widest step

UNDECIDED = [
    ("Client teams propose an earlier date for the next fork devnet", "Protocol", 4),
    ("Rollup turns on permissionless fault proofs on testnet", "Layer 2", 2),
]


def group_head(t, name, n):
    return (f'<div style="padding: 14px 24px 6px; font: 600 11px {SANS}; letter-spacing: .06em; text-transform: uppercase; color: {t["ink3"]}">'
            f'{name} <span style="font-weight: 500">{n}</span></div>')


def row(t, num, h, meta, right, sel):
    return (f'<a href="#" style="display: flex; gap: 14px; padding: 11px 24px; text-decoration: none; color: {t["ink"]}; background: {t["sel"] if sel else "transparent"}; border-top: 1px solid {t["line"]}">'
            f'<span style="width: 16px; flex: 0 0 16px; font: 500 13px {SANS}; color: {t["ink3"]}; padding-top: 3px; font-variant-numeric: tabular-nums">{num}</span>'
            f'<span style="display: flex; flex-direction: column; gap: 3px; min-width: 0; flex: 1">'
            f'<span style="font: 700 16px/1.3 {HEAD}">{h}</span>'
            f'<span style="font: 400 12px {SANS}; color: {t["ink3"]}">{meta}</span></span>'
            f'<span style="font: 500 12px {SANS}; color: {t["ink3"]}; padding-top: 4px; font-variant-numeric: tabular-nums">{right}</span></a>')


def story_rows(t, selected=0):
    out = [group_head(t, "In the brief", len(BRIEF))]
    for i, (h, sec, n, b) in enumerate(BRIEF):
        out.append(row(t, i + 1, h, f"{sec} · {n} sources", f"{secs(h, b)} s", i == selected))
    out.append(group_head(t, "Undecided", len(UNDECIDED)))
    for h, sec, n in UNDECIDED:
        out.append(row(t, "", h, f"{sec} · {n} sources", "", False))
    out.append(f'<a href="#" style="display: flex; justify-content: space-between; padding: 12px 24px; border-top: 1px solid {t["line"]}; border-bottom: 1px solid {t["line"]}; text-decoration: none; font: 600 11px {SANS}; letter-spacing: .06em; text-transform: uppercase; color: {t["ink3"]}">'
               f'<span>Left out <span style="font-weight: 500">112</span></span><span aria-hidden="true">›</span></a>')
    return "".join(out)


def pane_head(t, left, right=""):
    return (f'<div style="height: 44px; flex: 0 0 44px; display: flex; align-items: center; gap: 8px; padding: 0 12px 0 24px; border-bottom: 1px solid {t["line"]}; box-sizing: border-box">'
            f'<span style="font: 400 12px {SANS}; color: {t["ink2"]}; flex: 1; min-width: 0">{left}</span>{right}'
            f'<button type="button" aria-label="Close" style="width: 28px; height: 28px; border: 0; border-radius: 6px; background: transparent; color: {t["ink2"]}; font: 400 18px {SANS}">×</button></div>')


def edge(t, share=None):
    bubble = (f'<span style="position: absolute; top: 12px; left: 10px; padding: 2px 6px; border-radius: 5px; background: {t["ink"]}; color: {t["onink"]}; font: 500 11px {SANS}; font-variant-numeric: tabular-nums; white-space: nowrap">{share} %</span>'
              if share else "")
    return (f'<div aria-hidden="true" style="position: absolute; left: -3px; top: 0; bottom: 0; width: 6px; cursor: col-resize; z-index: 2">'
            f'<span style="position: absolute; left: 1px; top: 50%; width: 4px; height: 36px; margin-top: -18px; border-radius: 2px; background: {t["ink3"]}"></span>{bubble}</div>')


def _norm(w):
    return "".join(c for c in w.lower() if c.isalnum() or c == "-")


def marked(t, text, base):
    seen = {_norm(w) for w in base.split()}
    return " ".join(w if _norm(w) in seen else f'<span style="background: {t["sel"]}; box-shadow: 0 0 0 2px {t["sel"]}; border-radius: 2px">{w}</span>'
                    for w in text.split())


DRAFTS = [
    ("Execution clients ship fork-ready releases",
     "All major execution clients now have releases for the fork. Node operators should upgrade before the mainnet date."),
    ("Fork-ready releases are out for every execution client",
     "Each major execution client has shipped its fork release. Upgrade before the mainnet date."),
    ("Node operators: upgrade your execution client",
     "Fork-ready releases are out for all major execution clients. Upgrade before the mainnet date."),
    ("Every execution client is ready for the fork",
     "Releases for the fork are out across all major execution clients. Operators should upgrade soon."),
]


def draft_card(t, n, h, b, chosen, base):
    border = f"1.5px solid {t['ink']}" if chosen else f"1px solid {t['line']}"
    dot = (f'<span style="width: 14px; height: 14px; border-radius: 50%; border: 1.5px solid {t["ink"] if chosen else t["btnline"]}; display: flex; align-items: center; justify-content: center; box-sizing: border-box">'
           + (f'<span style="width: 6px; height: 6px; border-radius: 50%; background: {t["ink"]}"></span>' if chosen else "") + '</span>')
    hh, bb = h, b
    return (f'<label style="display: flex; flex-direction: column; gap: 6px; padding: 12px 14px; border-radius: 10px; border: {border}; background: {t["surface"]}; cursor: pointer; min-width: 0">'
            f'<span style="display: flex; align-items: center; justify-content: space-between; font: 500 11px {SANS}; color: {t["ink3"]}">'
            f'<span style="display: flex; align-items: center; gap: 8px">{dot}Draft {n}</span><span style="font-variant-numeric: tabular-nums">{secs(h, b)} s</span></span>'
            f'<span style="font: 700 16px/1.3 {HEAD}">{hh}</span>'
            f'<span style="font: 400 13px/1.5 {TEXT}; color: {t["ink"]}">{bb}</span></label>')


MIC = ('<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">'
       '<rect x="9" y="3" width="6" height="11" rx="3"></rect><path d="M5 11a7 7 0 0 0 14 0M12 18v3"></path></svg>')


def story_pane(t):
    sources = (f'<button type="button" aria-haspopup="true" title="The posts and pages this story was built from" style="height: 28px; padding: 0 10px; border: 0; border-radius: 6px; background: transparent; color: {t["ink2"]}; font: 500 12px {SANS}">'
               f'Sources 3 ▾</button>')
    cards = "".join(draft_card(t, i + 1, h, b, i == 0, DRAFTS[0]) for i, (h, b) in enumerate(DRAFTS))
    note = (f'<div style="position: relative">'
            f'<label for="note" style="position: absolute; left: -9999px">Note</label>'
            f'<textarea id="note" rows="3" placeholder="Note. Say or type what to change, Redraft uses it." style="width: 100%; box-sizing: border-box; resize: none; border: 1px solid {t["btnline"]}; border-radius: 8px; background: {t["surface"]}; color: {t["ink"]}; padding: 10px 44px 10px 12px; font: 400 13px/1.45 {SANS}"></textarea>'
            f'<button type="button" aria-label="Dictate" style="position: absolute; right: 8px; top: 8px; width: 28px; height: 28px; border-radius: 6px; border: 0; background: {t["sel"]}; color: {t["ink"]}; display: flex; align-items: center; justify-content: center">{MIC}</button></div>')
    return (f'<section aria-label="Story" style="position: relative; width: {PANE}px; flex: 0 0 {PANE}px; background: {t["bg"]}; border-left: 1px solid {t["line"]}; display: flex; flex-direction: column">'
            f'{edge(t)}'
            f'{pane_head(t, "Protocol · Picked by 8 of 8 editors", sources + button(t, "Remove") + button(t, "Redraft"))}'
            f'<div style="padding: 20px 24px; display: flex; flex-direction: column; gap: 14px; overflow: hidden">'
            f'<div role="radiogroup" aria-label="Drafts" style="display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px">{cards}</div>'
            f'{note}'
            f'</div></section>')


def preview_pane(t):
    items = "".join(
        f'<article style="display: flex; flex-direction: column; gap: 4px; padding: 14px 0; border-top: 1px solid {t["line"]}">'
        f'<h3 style="margin: 0; font: 700 17px/1.3 {HEAD}">{h}</h3>'
        f'<p style="margin: 0; font: 400 14px/1.55 {TEXT}; color: {t["ink"]}">{b}</p>'
        f'<span style="font: 400 12px {SANS}; color: {t["ink3"]}"><a href="#">Source</a> · <a href="#">More</a></span></article>'
        for h, _, _, b in BRIEF)
    return (f'<section aria-label="Preview" style="position: relative; width: {PANE}px; flex: 0 0 {PANE}px; background: {t["surface"]}; border-left: 1px solid {t["line"]}; display: flex; flex-direction: column; overflow: hidden">'
            f'{edge(t)}{pane_head(t, "Preview of the email")}'
            f'<div style="padding: 22px 32px; overflow-y: auto">'
            f'<div style="font: 700 32px/1.1 {HEAD}">The Ether Times</div>'
            f'<div style="font: 400 12px {SANS}; color: {t["ink3"]}; margin: 8px 0 10px">No. 12 · 8 December 2026 · {TOTAL} seconds to read</div>'
            f'{items}</div></section>')


def today(t, preview=False):
    bar = (f'<div style="height: 44px; flex: 0 0 44px; display: flex; align-items: center; gap: 12px; padding: 0 16px 0 24px; border-bottom: 1px solid {t["line"]}; box-sizing: border-box">'
           f'{meter(t)}<div style="flex: 1"></div>'
           f'{button(t, "Preview", "on" if preview else "secondary")}{button(t, "Publish", "primary")}</div>')
    lst = (f'<section aria-label="Stories" style="flex: 1; min-width: 0; display: flex; flex-direction: column; overflow: hidden; background: {t["surface"]}">'
           f'{bar}<div style="overflow: hidden">{story_rows(t, selected=None if preview else 0)}</div></section>')
    pane = preview_pane(t) if preview else story_pane(t)
    return (titlebar(t, "8 December 2026")
            + f'<div style="flex: 1; display: flex; min-height: 0">{rail(t, "today")}{lst}{pane}</div>')


SOURCES = [
    ("@example_client", "X", ("good", "OK"), "06:30", 126, 9, "$0.63"),
    ("ethresear.ch", "Forum", ("good", "OK"), "06:30", 58, 3, "—"),
    ("ethereum/pm", "GitHub", ("good", "OK"), "06:30", 31, 4, "—"),
    ("Exa news scout", "Search", ("good", "OK"), "06:30", 140, 3, "$2.20"),
    ("@example_l2", "X", ("good", "OK"), "06:30", 204, 4, "$1.02"),
    ("Ethereum Magicians", "Forum", ("good", "OK"), "06:30", 92, 2, "—"),
    ("EF blog", "Feed", ("good", "OK"), "06:30", 4, 2, "—"),
    ("forum.example-gov.org", "Forum", ("bad", "Failed 3 of last 10"), "04:30", 0, 0, "—"),
    ("Farcaster ethereum channel", "Farcaster", ("good", "OK"), "06:30", 480, 1, "—"),
    ("@example_defi", "X", ("good", "OK"), "06:30", 345, 0, "$1.73"),
    ("example-client.dev/blog", "Feed", ("warn", "Empty for 14 days"), "06:30", 0, 0, "—"),
]


def sources(t):
    head = ["Source", "Kind", "Health", "Last collected", "Items, 30 days", "In briefs, 30 days", "Cost a month"]
    align = ["left", "left", "left", "left", "right", "right", "right"]
    th = "".join(f'<th style="text-align: {a}; padding: 10px 16px; font: 500 12px {SANS}; color: {t["ink3"]}">{h}</th>' for h, a in zip(head, align))
    rows = []
    for name, kind, (state, text), last, items, used, cost in SOURCES:
        dot = {"good": t["good"], "warn": t["warn"], "bad": t["bad"]}[state]
        tcol = t["ink"] if state == "good" else dot
        cells = [
            f'<td style="padding: 11px 16px; font-weight: 500">{name}</td>',
            f'<td style="padding: 11px 16px; color: {t["ink2"]}">{kind}</td>',
            f'<td style="padding: 11px 16px; color: {tcol}"><span style="display: inline-block; width: 7px; height: 7px; border-radius: 50%; background: {dot}; margin-right: 8px; vertical-align: 1px"></span>{text}</td>',
            f'<td style="padding: 11px 16px; color: {t["ink2"]}; font-variant-numeric: tabular-nums">{last}</td>',
            f'<td style="padding: 11px 16px; text-align: right; font-variant-numeric: tabular-nums">{items}</td>',
            f'<td style="padding: 11px 16px; text-align: right; font-variant-numeric: tabular-nums">{used}</td>',
            f'<td style="padding: 11px 16px; text-align: right; font-variant-numeric: tabular-nums; color: {t["ink"] if cost != "—" else t["ink3"]}">{cost}</td>',
        ]
        rows.append(f'<tr style="border-top: 1px solid {t["line"]}">' + "".join(cells) + "</tr>")

    def stat(label, value, sub):
        return (f'<div style="flex: 1; padding: 14px 18px; border-radius: 10px; background: {t["surface"]}; border: 1px solid {t["line"]}">'
                f'<div style="font: 500 12px {SANS}; color: {t["ink3"]}">{label}</div>'
                f'<div style="font: 600 22px/1.3 {SANS}; font-variant-numeric: tabular-nums">{value}</div>'
                f'<div style="font: 400 12px {SANS}; color: {t["ink3"]}">{sub}</div></div>')
    stats = (stat("Cost this month", "$13.40", "of $50 · on course for $46")
             + stat("Healthy", "136 of 138", "1 failing · 1 empty")
             + stat("Suggested", "3", "to accept or dismiss"))
    search = (f'<input aria-label="Search sources" placeholder="Search or paste a link to add" style="height: 28px; width: 280px; box-sizing: border-box; '
              f'border: 1px solid {t["btnline"]}; border-radius: 6px; background: {t["surface"]}; color: {t["ink"]}; padding: 0 10px; font: 400 13px {SANS}">')
    body = f'''<section aria-label="Sources" style="flex: 1; min-width: 0; display: flex; flex-direction: column; overflow: hidden">
<div style="height: 44px; flex: 0 0 44px; display: flex; align-items: center; gap: 12px; padding: 0 16px 0 24px; border-bottom: 1px solid {t["line"]}; box-sizing: border-box">
{segmented(t, [("All", 138), ("Suggested", 3), ("Failing", 2)])}
<div style="flex: 1"></div>{search}{button(t, "Sync", width=88)}
</div>
<div style="padding: 20px 24px; display: flex; flex-direction: column; gap: 16px">
<div style="display: flex; gap: 12px">{stats}</div>
<div style="background: {t["surface"]}; border: 1px solid {t["line"]}; border-radius: 10px; overflow: hidden">
<table style="width: 100%; border-collapse: collapse; font: 400 13px {SANS}; color: {t["ink"]}"><thead><tr>{th}</tr></thead><tbody>{"".join(rows)}</tbody></table>
</div>
</div>
</section>'''
    return titlebar(t, "Sources") + f'<div style="flex: 1; display: flex; min-height: 0">{rail(t, "sources")}{body}</div>'


def label(t, text):
    return f'<div style="font: 600 11px {SANS}; letter-spacing: .06em; text-transform: uppercase; color: {t["ink3"]}">{text}</div>'


def caption(t, text):
    return f'<div style="font: 400 12px/1.45 {SANS}; color: {t["ink3"]}; max-width: 260px">{text}</div>'


def motion(t):
    states = [("Rest", "secondary", "primary"), ("Hover", "hover", "hoverprimary"), ("Pressed", "pressed", "pressed"),
              ("Focus", "focus", "focus"), ("Disabled", "disabled", "disabled")]
    cols = "".join(
        f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
        f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">{n}</div>{button(t, "Publish", p)}{button(t, "Redraft", s)}</div>'
        for n, s, p in states)
    working = (f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
               f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">Working</div>'
               f'{button(t, "Publish", "primary", extra=ring(t))}{button(t, "Redraft", extra=ring(t))}</div>')
    done = (f'<div style="display: flex; flex-direction: column; gap: 10px; align-items: flex-start">'
            f'<div style="font: 500 12px {SANS}; color: {t["ink2"]}">Done</div>'
            + button(t, "Sent", "secondary", extra=f'<svg width="12" height="12" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12.5l5 5L20 6.5" fill="none" stroke="{t["good"]}" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" stroke-dasharray="24" style="animation: draw 1.6s ease-out infinite"></path></svg>')
            + button(t, "Saved", "secondary", extra=f'<svg width="12" height="12" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12.5l5 5L20 6.5" fill="none" stroke="{t["good"]}" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"></path></svg>')
            + '</div>')

    rule_row = (f'<div style="width: 100%; box-sizing: border-box; background: {t["surface"]}; border: 1px solid {t["line"]}; border-radius: 8px; overflow: hidden">'
                f'<div style="padding: 12px 14px; display: flex; justify-content: space-between; font: 500 13px {SANS}"><span>ethresear.ch</span>'
                f'<span style="color: {t["ink3"]}; font-variant-numeric: tabular-nums">Collecting</span></div>'
                f'<div style="height: 2px; background: {t["line"]}; overflow: hidden"><div style="width: 25%; height: 2px; background: {t["ink"]}; animation: glide 1.4s cubic-bezier(.4,0,.2,1) infinite"></div></div></div>')
    rule_known = (f'<div style="width: 100%; box-sizing: border-box; background: {t["surface"]}; border: 1px solid {t["line"]}; border-radius: 8px; overflow: hidden">'
                  f'<div style="padding: 12px 14px; display: flex; justify-content: space-between; font: 500 13px {SANS}"><span>Simulations</span>'
                  f'<span style="color: {t["ink3"]}; font-variant-numeric: tabular-nums">5 of 8 · 1 min left</span></div>'
                  f'<div style="height: 2px; background: {t["line"]}"><div style="width: 62%; height: 2px; background: {t["ink"]}"></div></div></div>')
    rings = (f'<div style="display: flex; gap: 20px; align-items: center; color: {t["ink"]}">'
             f'<span style="display: flex; align-items: center; gap: 8px">{ring(t, size=18)}<span style="font: 400 12px {SANS}; color: {t["ink2"]}">unknown length</span></span>'
             f'<span style="display: flex; align-items: center; gap: 8px">{ring(t, size=18, frac=.62)}<span style="font: 400 12px {SANS}; color: {t["ink2"]}">62 %</span></span></div>')
    count = (f'<div style="font: 500 13px {SANS}; color: {t["ink"]}; font-variant-numeric: tabular-nums">Collecting 34 of 138 sources'
             f'<span style="color: {t["ink3"]}"> · 40 s left</span></div>')

    def block(title, demo, note):
        return (f'<div style="display: flex; flex-direction: column; gap: 10px; padding: 18px; border-radius: 10px; border: 1px solid {t["line"]}; background: {t["bg"]}">'
                f'<div style="font: 600 13px {SANS}">{title}</div>{demo}{caption(t, note)}</div>')

    progress = (f'<div style="display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px">'
                + block("Rule, unknown length", rule_row, "A 2 px rule under the row or pane it works on. A short segment glides along it.")
                + block("Rule, known length", rule_known, "The rule fills as work is done. Time left comes from earlier runs.")
                + block("Ring", rings, "Inside a button, at 12 px. It turns while the length is unknown and fills once it is known.")
                + block("Count", count, "Words and tabular numbers carry the detail. Nothing pulses or shimmers.")
                + '</div>')
    rules = (f'<div style="display: flex; gap: 28px; font: 400 12px {SANS}; color: {t["ink2"]}">'
             '<span><b>Press</b> 80 ms, scale to 97 %</span><span><b>Hover</b> 120 ms colour only</span>'
             '<span><b>Panes</b> 180 ms slide, no bounce</span><span><b>Easing</b> cubic-bezier(.2, 0, 0, 1)</span>'
             '<span><b>Reduce Motion</b> turns all of it off</span></div>')
    return (f'<div style="padding: 32px; display: flex; flex-direction: column; gap: 22px">'
            f'<div style="font: 700 28px/1.1 {HEAD}">Controls and motion</div>'
            f'{label(t, "Buttons, one word each")}<div style="display: flex; gap: 32px">{cols}{working}{done}</div>'
            f'{label(t, "Progress")}{progress}{label(t, "Timing")}{rules}</div>')


def palette():
    names = [("bg", "Paper"), ("surface", "Surface"), ("side", "Rail"), ("sel", "Selected"), ("line", "Line"),
             ("ink", "Ink"), ("ink2", "Ink 2"), ("ink3", "Ink 3"), ("good", "Good"), ("warn", "Warn"), ("bad", "Bad")]

    def half(t, title):
        sw = "".join(
            f'<div style="display: flex; flex-direction: column; gap: 6px">'
            f'<div style="height: 48px; border-radius: 8px; background: {t[k]}; border: 1px solid {t["line"]}"></div>'
            f'<div style="font: 500 12px {SANS}; color: {t["ink"]}">{n}</div>'
            f'<div style="font: 400 11px {SANS}; color: {t["ink3"]}">{t[k]}</div></div>'
            for k, n in names)
        status = "".join(
            f'<span style="display: flex; align-items: center; gap: 7px; font: 500 13px {SANS}; color: {t[k] if k != "good" else t["ink"]}">'
            f'<span style="width: 7px; height: 7px; border-radius: 50%; background: {t[k]}"></span>{txt}</span>'
            for k, txt in (("good", "OK"), ("warn", "Empty for 14 days"), ("bad", "Failed 3 of last 10")))
        return (f'<div style="flex: 1; padding: 32px; background: {t["bg"]}; color: {t["ink"]}; display: flex; flex-direction: column; gap: 18px">'
                f'{label(t, title)}'
                f'<div style="font: 700 40px/1.05 {HEAD}">The Ether Times</div>'
                f'<div style="display: flex; gap: 8px; align-items: center">{button(t, "Publish", "primary")}{button(t, "Preview")}{button(t, "Preview", "on")}</div>'
                f'<div style="display: flex; gap: 20px">{status}</div>'
                f'<div style="display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 12px">{sw}</div></div>')
    return half(LIGHT, "Light") + half(DARK, "Dark")


def typepage(t):
    pairs = [
        ("A", "Playfair Display and Source Serif 4", PLAYFAIR, 700, SOURCE,
         "Classic newspaper. High contrast headlines, a calm reading face underneath."),
        ("B · Chosen", "Libre Caslon Text and Inter", HEAD, 700, SANS,
         "Old-style serif for headlines, a clean sans for the short blurbs. Most modern of the three."),
        ("C", "EB Garamond throughout", "'EB Garamond', Georgia, serif", 600, "'EB Garamond', Georgia, serif",
         "Bookish and warm. Elegant, but softer on screen at small sizes."),
    ]
    h, _, _, b = BRIEF[0]
    cards = "".join(
        f'<div style="display: flex; flex-direction: column; gap: 12px; padding: 24px; border-radius: 12px; border: {"1.5px solid " + t["ink"] if i == 1 else "1px solid " + t["line"]}; background: {t["surface"]}">'
        f'{label(t, tag)}<div style="font: 500 13px {SANS}; color: {t["ink2"]}">{name}</div>'
        f'<div style="font: {w} 34px/1.1 {hf}">The Ether Times</div>'
        f'<div style="font: 400 12px {SANS}; color: {t["ink3"]}">No. 12 · 8 December 2026</div>'
        f'<div style="font: {w} 19px/1.3 {hf}; padding-top: 10px; border-top: 1px solid {t["line"]}">{h}</div>'
        f'<div style="font: 400 15px/1.5 {bf}">{b}</div>'
        f'{caption(t, note)}</div>'
        for i, (tag, name, hf, w, bf, note) in enumerate(pairs))
    return (f'<div style="padding: 32px; display: flex; flex-direction: column; gap: 20px">'
            f'<div style="font: 700 28px/1.1 {HEAD}">Type</div>'
            f'<div style="display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px">{cards}</div>'
            f'{caption(t, "Inter for everything you click in all three.")}</div>')


(OUT / "Main.dc.html").write_text(page("Today, light", LIGHT, today(LIGHT)))
(OUT / "Preview.dc.html").write_text(page("Today with the preview, dark", DARK, today(DARK, preview=True)))
(OUT / "Sources.dc.html").write_text(page("Sources", LIGHT, sources(LIGHT)))
(OUT / "Motion.dc.html").write_text(page("Controls and motion", LIGHT, motion(LIGHT), 1280, 620))
(OUT / "Palette.dc.html").write_text(page("Palette", LIGHT, f'<div style="display: flex; flex: 1; min-height: 0">{palette()}</div>', 1280, 520))
(OUT / "Type.dc.html").write_text(page("Type", LIGHT, typepage(LIGHT), 1280, 560))

canvas = json.loads((OUT / "canvas.json").read_text())
canvas["boards"] = {
    "Main.dc.html": {"x": 0, "y": 0, "w": 1280, "h": 800, "title": "Today, light"},
    "Preview.dc.html": {"x": 1360, "y": 0, "w": 1280, "h": 800, "title": "Today with the preview, dark"},
    "Sources.dc.html": {"x": 0, "y": 920, "w": 1280, "h": 800, "title": "Sources"},
    "Motion.dc.html": {"x": 1360, "y": 920, "w": 1280, "h": 620, "title": "Controls and motion", "is_interactive": True},
    "Palette.dc.html": {"x": 0, "y": 1840, "w": 1280, "h": 520, "title": "Palette"},
    "Type.dc.html": {"x": 1360, "y": 1840, "w": 1280, "h": 560, "title": "Type"},
}
canvas["order"] = list(canvas["boards"])
canvas["notes"] = {"examplecontent": {"x": 0, "y": 2480, "w": 360,
                   "text": "Headlines, handles and numbers are invented examples, not real news.", "fill": "orange"}}
(OUT / "canvas.json").write_text(json.dumps(canvas))
print("ok", TOTAL)
