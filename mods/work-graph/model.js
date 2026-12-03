// Work Graph view model: plain data in, plain data out, no Herdr imports, so node can test it.

// Green, red and amber mean +/-, pass/fail and running (OK, RED, RUN). Step, session and
// subagent colors stay in hues 185 to 315 (cyan to magenta), so a step never looks like a result.
export const STEP_COLORS = ["#7b8190", "#45c4e6", "#5b8def", "#8b7cf6", "#bd78f0", "#e06fd2", "#7fa6cc", "#a9a3f7", "#3f9fc4"];
const SESSION_COLORS = { W: "#8fc8ff", V: "#c9b8ff", U: "#9ad8f5", T: "#e0b8f5", S: "#b0c4ff" };
const SUB_COLORS = ["#f2a6e6", "#b9adff", "#7fdcf0", "#d0a8ff", "#9fb8ff", "#e8b0f0", "#a0e0f5", "#c8c0ff"];
export const KIND = { R: "read", E: "edit", W: "write", $: "command", "?": "search", A: "subagent", O: "tool" };
export const VERB = { R: "read", E: "edit", W: "write", $: "ran", "?": "searched", A: "agent", O: "used" };
export let RED = "#e5484d";
export let RUN = "#e5b440";
export let OK = "#3fae6a";
export let FAIL_TEXT = "#f0787c";
export let ATTN = "#f5d36b";
export let ATTN_BG = "#e5b44022";
export let LINE_BG = "1c";
export let MUTED = "#98999b";
export let DIM = "#696a6d";
export const TEXT_ON_COLOR = "#0f1013";

// Dark values are for dark themes; a light theme gets darker text colors and stronger diff fills.
const TONES = {
  dark: { RED: "#e5484d", RUN: "#e5b440", OK: "#3fae6a", FAIL_TEXT: "#f0787c", ATTN: "#f5d36b", ATTN_BG: "#e5b44022", LINE_BG: "1c" },
  light: { RED: "#c4282e", RUN: "#9a6700", OK: "#1a7f43", FAIL_TEXT: "#b0262c", ATTN: "#8a5a00", ATTN_BG: "#e5b4402e", LINE_BG: "2e" },
};

export function isLight(hex) {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})/i.exec(hex ?? "");
  if (!m) return false;
  const [r, g, b] = m.slice(1).map((x) => parseInt(x, 16));
  return 0.299 * r + 0.587 * g + 0.114 * b > 140;
}

/** Sets the status colors and greys for theme `t`. Call once per render, before any view reads them. */
export function setTone(t) {
  ({ RED, RUN, OK, FAIL_TEXT, ATTN, ATTN_BG, LINE_BG } = TONES[isLight(t?.background) ? "light" : "dark"]);
  MUTED = t?.muted ?? MUTED;
  DIM = t?.dim ?? DIM;
  BG = /^#[0-9a-f]{6}/i.test(t?.background ?? "") ? t.background.slice(0, 7) : BG;
  LIGHT = isLight(BG);
}

let BG = "#17191d";
let LIGHT = false;
const INKS = new Map();
const lum = (rgb) => {
  const [r, g, b] = rgb.map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const rgbOf = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
export const contrast = (a, b) => { const [x, y] = [lum(rgbOf(a)), lum(rgbOf(b))].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };

/** A step, session or subagent color for text: as is on a dark theme, darkened to 4.5:1 on a light one. Fills keep the color. */
export function ink(c) {
  if (!LIGHT || !/^#[0-9a-f]{6}$/i.test(c ?? "")) return c;
  const key = BG + c;
  if (INKS.has(key)) return INKS.get(key);
  let rgb = rgbOf(c);
  const hex = (v) => "#" + v.map((x) => Math.round(x).toString(16).padStart(2, "0")).join("");
  for (let i = 0; i < 40 && contrast(hex(rgb), BG) < 4.5; i++) rgb = rgb.map((x) => x * 0.94);
  INKS.set(key, hex(rgb));
  return hex(rgb);
}

// Type scale from the design system. Mono sizes go with MONO or a diff font; glyphs inside shapes size from the shape.
export const TYPE = { title: 13, prose: 12.5, body: 12, control: 12, label: 11, micro: 10.5, monoStrong: 12.5, mono: 11.5, id: 10.5, diff: 12, glyph: 13 };

export const ROW = { ev: 24, head: 28, join: 22, reads: 24, checks: 24 };
const COL = 9;
const SLOT = 10;

const base = (p) => String(p ?? "").split("/").pop();

/** Everything the views need, from one `work-graph graph` reply. */
export function model(d, fg) {
  const steps = [{ id: "0", title: "No step", checked: false, idx: 0, color: STEP_COLORS[0] }];
  // Steps in number order (1, 1.1, 2), wherever a sub-step sits in the file; a sub-step takes its
  // parent's color, as the parent is the same piece of work.
  const parts = (id) => String(id).split(".").map((x) => Number(x) || 0);
  const byNumber = (a, b) => {
    const x = parts(a.id), y = parts(b.id);
    for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? -1) !== (y[i] ?? -1)) return (x[i] ?? -1) - (y[i] ?? -1);
    return 0;
  };
  const colorOf = {};
  for (const s of [...d.plan.steps].sort(byNumber)) {
    const top = String(s.id).split(".")[0];
    colorOf[top] ??= STEP_COLORS[1 + (Object.keys(colorOf).length % (STEP_COLORS.length - 1))];
    steps.push({ ...s, idx: steps.length, color: colorOf[top] });
  }
  const stepOf = new Map(steps.map((s) => [s.id, s]));
  const step = (id) => stepOf.get(id) ?? steps[0];
  const agents = {};
  let subN = 0;
  for (const k of d.order) {
    const g = d.agents[k];
    const color = g.kind === "session" ? (k === "M" ? fg : SESSION_COLORS[k] ?? "#8fc8ff") : SUB_COLORS[subN++ % SUB_COLORS.length];
    agents[k] = { ...g, color };
  }
  const bySeq = new Map(d.actions.map((a) => [a.seq, a]));
  for (const g of Object.values(agents)) {
    if (g.kind !== "sub") continue;
    g.owner = bySeq.get(g.parentSeq)?.a ?? "M";
    const mine = d.actions.filter((a) => a.a === g.letter);
    g.first = mine[0]?.lid ?? null;
    g.last = mine[mine.length - 1]?.lid ?? null;
    g.count = mine.length;
  }
  const actions = d.actions.map((a) => ({ ...a, step: step(a.s) }));
  const last = {};
  for (const a of actions) last[a.a] = a;
  const live = Object.values(agents).filter((g) => g.kind === "session" && g.live);
  const nowSteps = new Set(live.map((g) => g.step));
  for (const s of steps) {
    const has = actions.some((a) => a.s === s.id);
    s.count = actions.filter((a) => a.s === s.id).length;
    s.state = s.id === "0" ? (has ? "done" : "todo") : s.checked ? "done" : nowSteps.has(s.id) ? "current" : has ? "paused" : "todo";
    s.reopened = (d.backs ?? []).some((b) => b.to === s.id);
  }
  const checks = {};
  for (const c of d.checks ?? []) (checks[c.step] ||= []).push(c);
  return { d, steps, step, agents, actions, last, bySeq, checks, backs: d.backs ?? [], plan: d.plan, count: d.count };
}

/** Is this action shown under the filter `f` (an agent letter, or null for all)? */
export function shown(m, a, f) {
  if (!f) return true;
  if (a.a === f) return true;
  const g = m.agents[f], ag = m.agents[a.a];
  if (!g || !ag) return false;
  if (g.kind === "session") return ag.kind === "sub" && ag.owner === f;
  return a.seq === g.parentSeq;
}

export const isChange = (a) => a.k === "E" || a.k === "W";
const isRead = (a) => a.k === "R" || a.k === "?";

const TEST_CMD = /(^|[\s;&|(])(go test|(npm|pnpm|yarn|bun)( run)? test|pytest|py\.test|jest|vitest|mocha|playwright test|cargo (test|nextest)|make (test|check)|rspec|phpunit|mvn( \S+)* test|gradle( \S+)* test|\.\/gradlew( \S+)* test|tox|deno test|dotnet test|swift test|mix test)(\s|$)/;
export const isTest = (cmd) => TEST_CMD.test(String(cmd ?? ""));

/** The kinds the Filter menu offers. */
export const KINDS = [
  { id: "git", label: "Git file edits" },
  { id: "nongit", label: "Non-git file edits" },
  { id: "read", label: "Reads" },
  { id: "cmd", label: "Commands" },
  { id: "test", label: "Tests" },
  { id: "sub", label: "Subagents" },
];

/** The kind of an action. `git` is the set of paths git lists as changed. */
export function kindOf(a, git) {
  if (isChange(a)) return git?.has(a.path) ? "git" : "nongit";
  if (isRead(a)) return "read";
  if (a.k === "$") return isTest(a.t) ? "test" : "cmd";
  if (a.k === "A") return "sub";
  return "cmd";
}

/** Log options. `f` alone (an agent letter or null) means no folds, as before. */
export function logOpts(o) {
  const x = o && typeof o === "object" ? o : { who: o ?? null, reads: true, subFold: false, chkFold: false };
  return { step: x.step ?? null, who: x.who ?? null, reads: x.reads !== false, subFold: Boolean(x.subFold), subX: x.subX ?? new Set(), chkFold: Boolean(x.chkFold), chkX: x.chkX ?? new Set(), files: Boolean(x.files), kinds: x.kinds?.size ? x.kinds : null, git: x.git ?? new Set() };
}

/** Is the run of subagent `l` open in the log? */
export const subOpen = (o, l) => o.files || Boolean(o.kinds) || !o.subFold || o.subX.has(l) || o.who === l;

/**
 * The route log: rows and the track pieces each row draws. Row types: head (a step section of
 * a session), ev (one action), join (subagents returned), reads (folded reads of one agent),
 * checks (folded commands of one section; a lone command stays an ev row).
 */
export function routeRows(m, opts) {
  const o = logOpts(opts);
  const want = (a) => shown(m, a, o.who) && (!o.step || a.s === o.step) && (!o.files || isChange(a)) && (!o.kinds || o.kinds.has(kindOf(a, o.git)));
  const open = (l) => subOpen(o, l);
  const subs = Object.values(m.agents).filter((g) => g.kind === "sub" && open(g.letter) && m.actions.some((a) => a.a === g.letter && want(a)));
  const rows = [];
  const lastStep = {};
  let lastSess = null;
  const joined = new Set();
  const backAt = new Map(m.backs.map((b) => [b.at, b]));
  const retAt = new Map(m.backs.filter((b) => b.ret).map((b) => [b.ret, b]));
  let reads = null;
  const sec = {}, chk = {};
  const flush = () => { if (reads) { rows.push(reads); reads = null; } };
  const joinBefore = (a) => {
    if (o.files) return;
    const ready = subs.filter((g) => !joined.has(g.letter) && g.end && g.end <= a.at && g.owner === a.a && g.count);
    if (!ready.length) return;
    flush();
    ready.forEach((g) => joined.add(g.letter));
    rows.push({ type: "join", subs: ready.map((g) => g.letter), session: a.a, step: m.step(ready[0].step) });
  };
  for (const a of m.actions) {
    if (!want(a)) continue;
    const g = m.agents[a.a];
    const sub = g?.kind === "sub";
    if (sub && !open(a.a)) continue;
    // A filter can hide the call that started a subagent; its rows still get their step header.
    const owner = sub ? g.owner : a.a;
    // Another session's rows came in between: this session's block starts again under its own header.
    if (lastSess !== null && lastSess !== owner && lastStep[owner] === a.s) {
      flush();
      rows.push({ type: "head", step: a.step, session: owner, text: a.s === "0" ? "No step" : `Step ${a.s} · ${a.step.title}`, color: a.step.color, back: false });
      sec[owner] = (sec[owner] ?? 0) + 1;
    }
    lastSess = owner;
    if (sub && lastStep[g.owner] !== a.s) {
      flush();
      rows.push({ type: "head", step: a.step, session: g.owner, text: a.s === "0" ? "No step" : `Step ${a.s} · ${a.step.title}`, color: a.step.color, back: false });
      lastStep[g.owner] = a.s;
      sec[g.owner] = (sec[g.owner] ?? 0) + 1;
    }
    if (!sub) {
      joinBefore(a);
      if (lastStep[a.a] !== a.s) {
        flush();
        const b = backAt.get(a.seq), r = retAt.get(a.seq);
        let text = a.s === "0" ? "No step" : `Step ${a.s} · ${a.step.title}`, color = a.step.color, back = false;
        if (b) { text = `Back to step ${b.to}${b.cause ? ` · ${b.cause} failed` : ""}`; color = RED; back = true; }
        else if (r) text = `Step ${a.s} again · ${a.step.title}`;
        rows.push({ type: "head", step: a.step, session: a.a, text, color, back });
        lastStep[a.a] = a.s;
        sec[a.a] = (sec[a.a] ?? 0) + 1;
      }
    }
    if (isRead(a) && !o.reads) {
      if (reads && reads.a.a !== a.a) flush();
      if (!reads) reads = { type: "reads", a, list: [] };
      reads.list.push(a);
      continue;
    }
    flush();
    if (a.k === "$" && !sub && o.chkFold) {
      const key = `${a.a}:${sec[a.a]}`;
      let c = chk[key];
      if (!c) { c = chk[key] = { type: "checks", a, session: a.a, list: [] }; rows.push(c); }
      c.list.push(a);
      if (o.chkX.has(c.a.seq)) rows.push({ type: "ev", a });
      continue;
    }
    rows.push({ type: "ev", a });
  }
  flush();
  for (let i = 0; i < rows.length; i++) if (rows[i].type === "checks" && rows[i].list.length === 1 && !o.chkX.has(rows[i].a.seq)) rows[i] = { type: "ev", a: rows[i].a };
  const tail = o.files ? [] : subs.filter((g) => !joined.has(g.letter) && g.end && g.count);
  if (tail.length) rows.push({ type: "join", subs: tail.map((g) => g.letter), session: tail[0].owner, step: m.step(tail[0].step) });
  return layoutTracks(m, rows, subs);
}

function layoutTracks(m, rows, subs) {
  const nSteps = m.steps.length;
  const stepX = (idx) => 8 + idx * COL;
  const stepsW = stepX(nSteps - 1) + 8;
  const slot = {};
  const busy = [];
  for (const g of subs.slice().sort((a, b) => (a.start ?? 0) - (b.start ?? 0))) {
    let k = 0;
    while (busy[k] && busy[k] > (g.start ?? 0)) k++;
    busy[k] = g.end || Infinity;
    slot[g.letter] = k;
  }
  const slots = Math.max(0, ...Object.values(slot).map((k) => k + 1));
  const width = stepsW + (slots ? 6 + slots * SLOT : 0) + 4;
  const subX = (l) => stepsW + 6 + slot[l] * SLOT;
  let y = 0;
  for (const r of rows) {
    r.h = ROW[r.type];
    r.y = y;
    y += r.h;
    r.pieces = [];
    if (r.type === "ev" || r.type === "reads" || r.type === "checks") {
      const g = m.agents[r.a.a];
      r.x = g?.kind === "sub" ? subX(r.a.a) : stepX(r.a.step.idx);
    } else if (r.type === "join") r.x = stepX(r.step.idx);
  }
  const backAt = new Set(m.backs.map((b) => b.at));
  const retAt = new Set(m.backs.filter((b) => b.ret).map((b) => b.ret));
  const link = (i, j, x1, x2, color, width, dash) => {
    const A = rows[i], B = rows[j];
    A.pieces.push({ x1, y1: A.h / 2, x2: x1, y2: A.h, color, width, dash });
    for (let k = i + 1; k < j; k++) rows[k].pieces.push({ x1, y1: 0, x2: x1, y2: rows[k].h, color, width, dash });
    B.pieces.push({ x1, y1: 0, x2, y2: B.h / 2, color, width, dash, curve: x1 !== x2 });
  };
  for (const k of Object.keys(m.agents)) {
    const g = m.agents[k];
    if (g.kind !== "session") continue;
    const nodes = [];
    rows.forEach((r, i) => { if ((r.a && r.type !== "head" && r.a.a === k) || (r.type === "join" && r.session === k)) nodes.push(i); });
    for (let n = 1; n < nodes.length; n++) {
      const B = rows[nodes[n]], A = rows[nodes[n - 1]];
      const back = B.a && backAt.has(B.a.seq), ret = B.a && retAt.has(B.a.seq);
      const color = back ? RED : k === "M" ? (B.a ? B.a.step.color : B.step.color) : g.color;
      link(nodes[n - 1], nodes[n], A.x, B.x, color, back ? 2.5 : 2, ret || B.type === "join");
    }
  }
  for (const g of subs) {
    const nodes = [];
    rows.forEach((r, i) => {
      if ((r.type === "ev" || r.type === "reads") && (r.a.a === g.letter || r.a.seq === g.parentSeq)) nodes.push(i);
      if (r.type === "join" && r.subs.includes(g.letter)) nodes.push(i);
    });
    for (let n = 1; n < nodes.length; n++) {
      const A = rows[nodes[n - 1]], B = rows[nodes[n]];
      link(nodes[n - 1], nodes[n], A.x, B.x, g.color, 1.5, B.type === "join");
    }
  }
  return { rows, width, height: y };
}

export function label(a) {
  return a.k === "R" || a.k === "E" || a.k === "W" ? base(a.t) : a.t;
}

export const dur = (ms) => {
  if (ms == null || ms < 0) return "";
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s}s`;
  const mm = Math.floor(s / 60);
  return mm < 60 ? `${mm}m ${s % 60}s` : `${Math.floor(mm / 60)}h ${mm % 60}m`;
};

export const DROW = { title: 28, hunk: 22, line: 18, empty: 30 };

/** Rows for the diff view, from groups of {title, sub, st, hunks, out, empty}. */
export function diffRows(groups) {
  const rows = [];
  let wide = 1;
  const tab = (s) => s.replace(/\t/g, "    ");
  for (const g of groups) {
    if (g.title) rows.push({ type: "title", text: g.title, sub: g.sub ?? "", st: g.st, step: g.step, color: g.color, verb: g.verb });
    for (const h of g.hunks ?? []) {
      const o0 = h.oldStart > 0, n0 = h.newStart > 0;
      rows.push({ type: "hunk", text: o0 || n0 ? `@@ −${h.oldStart},${h.oldLines} +${h.newStart},${h.newLines} @@` : `−${h.oldLines} +${h.newLines} lines (line numbers not known)` });
      let o = h.oldStart, n = h.newStart;
      for (const l of h.lines ?? []) {
        const s = l[0];
        if (s === "\\") { rows.push({ type: "line", s: " ", o: "", n: "", text: l, note: true }); continue; }
        const r = { type: "line", s, o: "", n: "", text: tab(l.slice(1)) };
        if (s !== "+" && o0) r.o = String(o++);
        if (s !== "-" && n0) r.n = String(n++);
        wide = Math.max(wide, r.o.length, r.n.length);
        rows.push(r);
      }
    }
    if (g.out?.length) {
      rows.push({ type: "hunk", text: g.more ? `output · first ${g.out.length} lines, ${g.more} more not shown` : "output" });
      for (const l of g.out) rows.push({ type: "line", s: " ", o: "", n: "", text: tab(l), out: true });
    }
    if (!g.hunks?.length && !g.out?.length) rows.push({ type: "empty", text: g.empty ?? "No changes." });
  }
  return { rows, digits: wide };
}

const STEP_LINE = /^[ \t]*[-*][ \t]+\[([ xX])\][ \t]+\**(\d+(?:\.\d+)*)\.?\**[ \t]/;

/**
 * The step lines of a plan's Markdown, as ranges (UTF-16 offsets, which are JS string indices)
 * for TextView highlights: [{start, end, id, color, state}] for each line whose step is in `steps`.
 */
export function planMarks(text, steps) {
  const byId = new Map(steps.map((s) => [String(s.id), s]));
  const out = [];
  let at = 0;
  for (const line of String(text ?? "").split("\n")) {
    const m = STEP_LINE.exec(line);
    const s = m && byId.get(m[2]);
    if (s) out.push({ start: at, end: at + line.length, id: s.id, color: s.color, state: s.state });
    at += line.length + 1;
  }
  return out;
}
