<script lang="ts" module>
  // Every glyph in the app is a Lucide icon, the open set much of the web
  // and many desktop apps draw with, so none of them is one we made up
  // and they all share one hand. The app knows them by what they are for,
  // here, and nowhere else names a Lucide icon.
  import PanelLeftOpen from "@lucide/svelte/icons/panel-left-open";
  import PanelLeftClose from "@lucide/svelte/icons/panel-left-close";
  import Folder from "@lucide/svelte/icons/folder";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import Info from "@lucide/svelte/icons/info";
  import X from "@lucide/svelte/icons/x";
  import CircleX from "@lucide/svelte/icons/circle-x";
  import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronUp from "@lucide/svelte/icons/chevron-up";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Check from "@lucide/svelte/icons/check";
  import Copy from "@lucide/svelte/icons/copy";
  import CircleArrowDown from "@lucide/svelte/icons/circle-arrow-down";
  import Download from "@lucide/svelte/icons/download";
  import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
  import Mic from "@lucide/svelte/icons/mic";
  import Bug from "@lucide/svelte/icons/bug";
  import Gauge from "@lucide/svelte/icons/gauge";
  import Microscope from "@lucide/svelte/icons/microscope";
  import Paperclip from "@lucide/svelte/icons/paperclip";
  import Search from "@lucide/svelte/icons/search";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import Send from "@lucide/svelte/icons/send";
  import ShieldCheck from "@lucide/svelte/icons/shield-check";
  import Sparkles from "@lucide/svelte/icons/sparkles";
  import Globe from "@lucide/svelte/icons/globe";
  import Plus from "@lucide/svelte/icons/plus";
  import Ban from "@lucide/svelte/icons/ban";
  import CornerDownLeft from "@lucide/svelte/icons/corner-down-left";
  import Pause from "@lucide/svelte/icons/pause";
  import Square from "@lucide/svelte/icons/square";
  import Play from "@lucide/svelte/icons/play";
  import StepBack from "@lucide/svelte/icons/step-back";
  import StepForward from "@lucide/svelte/icons/step-forward";
  import Clock from "@lucide/svelte/icons/clock";
  import Eject from "@lucide/svelte/icons/eject";
  import Pencil from "@lucide/svelte/icons/pencil";
  import FlaskConical from "@lucide/svelte/icons/flask-conical";
  import Link from "@lucide/svelte/icons/link";
  import Unlink from "@lucide/svelte/icons/unlink";
  import Merge from "@lucide/svelte/icons/merge";
  import ArrowDownToLine from "@lucide/svelte/icons/arrow-down-to-line";
  import LaptopMinimal from "@lucide/svelte/icons/laptop-minimal";
  import AtSign from "@lucide/svelte/icons/at-sign";
  import Waypoints from "@lucide/svelte/icons/waypoints";
  import Quote from "@lucide/svelte/icons/quote";
  import ChartNoAxesColumn from "@lucide/svelte/icons/chart-no-axes-column";
  import Bookmark from "@lucide/svelte/icons/bookmark";
  import ArrowUpRight from "@lucide/svelte/icons/arrow-up-right";
  import type { Component } from "svelte";

  const glyphs: Record<string, Component<any>> = {
    // What the sidebar button does: keep the sidebar open, with the
    // arrow out, or close it, with the arrow in. A sidebar hover opened
    // looks the same as one kept open, so one icon could not say which.
    "sidebar-keep": PanelLeftOpen,
    "sidebar-close": PanelLeftClose,
    // The pages at the top of the sidebar, Tim's pick of 11 December
    // 2026: the paper plane of sending an email for Today, where the
    // brief is made and sent, and the globe for Sources, the world the
    // news is read from.
    today: Send,
    sources: Globe,
    // Searches, the magnifier, as Speaker Trail's sidebar has it.
    searches: Search,
    // Tags, the @ every handle on X and Farcaster starts with.
    tags: AtSign,
    // Memory, points and the lines between them, which is what it is made of.
    memory: Waypoints,
    // A page that opens in the browser, out of the app, the arrow up and
    // out that Safari and the App Store put on a link that leaves them.
    out: ArrowUpRight,
    // The brief before and after, beside the date in the head of Today, the
    // chevrons of Calendar's own toolbar on the Mac.
    "back-day": ChevronLeft,
    "next-day": ChevronRight,
    folder: Folder,
    trash: Trash2,
    // A wire, a source whose links are followed, the link of the web.
    wire: Link,
    // A wire made a source again: the link broken.
    unwire: Unlink,
    plus: Plus,
    leave: Ban,
    return: CornerDownLeft,
    info: Info,
    close: X,
    back: Undo2,
    pick: ChevronsUpDown,
    chevron: ChevronRight,
    // Back from the parts of a step to every step, on Performance, and
    // from an earlier brief to the story left, on Today.
    "back-list": ChevronLeft,
    // What a button that does one of two things does now, on its icon
    // half, see Split.svelte, Tim's picks of 22 December 2026: a shield
    // with a check for Send a test, since the email is made sure of first,
    // the paper plane for Publish, a pencil for Write and sparkles for
    // Polish.
    test: ShieldCheck,
    publish: Send,
    draft: Pencil,
    polish: Sparkles,
    // How a newer build comes, on the icon beside Check on Updates, Tim's
    // pick of 17 December 2026: the arrow down onto a line of a download,
    // macOS's way of bringing an update in, for GitHub's build, and the
    // laptop for a build made on this Mac.
    "update-github": ArrowDownToLine,
    "update-here": LaptopMinimal,
    // Which way a sorted column runs, beside its head, as in Finder's
    // list view: up from A or the least, down from the most.
    ascending: ChevronUp,
    descending: ChevronDown,
    warn: TriangleAlert,
    check: Check,
    copy: Copy,
    // macOS brings updates in with an arrow pointing down.
    update: CircleArrowDown,
    // A model still to fetch, in a list of models: the arrow into a tray
    // that Safari and most apps put on a download.
    download: Download,
    sliders: SlidersHorizontal,
    // Dictate.
    mic: Mic,
    // Ends work at work, the square an app coming from the App Store is
    // stopped with, as the mark of a story shows it, see Mark.svelte.
    stop: Square,
    // Bugs in the sidebar, the mark issue trackers draw for a bug report,
    // and the paperclip that attaches pictures to it, as in Mail.
    report: Bug,
    // How the app is doing, the dial of a gauge, as speed has it everywhere.
    performance: Gauge,
    // The tests a build brings, the microscope of a laboratory, since its
    // flask is Research's.
    laboratory: Microscope,
    attach: Paperclip,
    // The field over a list long enough to search, the magnifier of
    // Spotlight and of every search field on the Mac.
    search: Search,
    // What clears a search, the filled circle with a cross of every
    // search field on the Mac, filled where it is used, see
    // SearchField.svelte.
    clear: CircleX,
    // Pause and Resume on a source or a search, the marks of every
    // player, filled as Frame Fairy drew them.
    pause: Pause,
    play: Play,
    // One step back and one on, as players and video editors draw them.
    "step-back": StepBack,
    "step-on": StepForward,
    // The acts on a story, alone in a pane too narrow for their words,
    // as Tim asked on 15 December 2026: a clock for Queue, which keeps
    // the story for later, as Mail's Remind Me draws it, eject for
    // Reject, and the flask of a lab for Research.
    queue: Clock,
    reject: Eject,
    // The pencil on the main source fixes its link, as a pencil edits
    // in every app on the Mac, as Tim chose on 16 December 2026.
    edit: Pencil,
    research: FlaskConical,
    // A story dragged onto the pane of another, two paths joining into
    // one, as Tim chose on 16 December 2026.
    merge: Merge,
    // Where a story came from, at the end of its row, see Kind.svelte,
    // Tim's picks of 22 December 2026: the quotes of what somebody said
    // for news, three bars for a dashboard's numbers, and the bookmark of
    // X itself for a post he bookmarked there.
    news: Quote,
    data: ChartNoAxesColumn,
    bookmark: Bookmark,
  };

  // The marks drawn filled, as Frame Fairy drew play and pause, and those
  // of a story's kind, small and to be told apart at a glance.
  const solid = new Set<string>(["pause", "play", "step-back", "step-on", "news", "bookmark"]);
</script>
<script lang="ts">
  // They take the colour of the text around them, and a line one and a
  // half pixels wide at every size, the weight the workspace's text has.
  // An icon drawn large to be shown smaller, by a scale, takes a line as
  // much thicker, so it is that weight where it rests.
  let { name, size = 16, line = 1.5 }: { name: string; size?: number; line?: number } = $props();

  const Glyph = $derived(glyphs[name]);
  const fill = $derived(solid.has(name) ? "currentColor" : "none");
</script>

{#if Glyph}
  <Glyph {size} {fill} strokeWidth={line} absoluteStrokeWidth aria-hidden="true" />
{/if}

<style>
  :global(svg.lucide-icon) {
    flex: none;
    display: block;
  }
</style>
