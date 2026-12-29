import "./lib/pass";
import { mount } from "svelte";
import "./fonts.css";
import "./app.css";
import "./listing.css";
import App from "./App.svelte";
import ReportWindow from "./screens/ReportWindow.svelte";
import { listen } from "./lib/said";
import { caretLeaves, escapeLetsGo } from "./lib/keys";
import { dropStays } from "./lib/drop";
import { wear } from "./lib/theme";

// The theme before anything is drawn, see lib/theme.ts.
wear();
listen();
window.addEventListener("keydown", escapeLetsGo);
caretLeaves();
window.addEventListener("dragover", dropStays);
window.addEventListener("drop", dropStays);

// The report window is the same page with ?window=report, see bugs.go.
const report = new URLSearchParams(location.search).get("window") === "report";
mount(report ? ReportWindow : App, { target: document.getElementById("app")! });
