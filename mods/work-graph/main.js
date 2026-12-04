// Work Graph: the plan of the Claude Code session in the focused terminal, its steps, and every
// action of the session, its subagents and other sessions on the same plan (worktrees too).
// Data: the `work-graph` helper (helper/ in this repo). Panel: step bar, filters, Fold chips, route log,
// and a sheet for one action, one file or the Changes list. Wide tab: lanes above the log and an
// inspector in place of the sheet, or the Code view.

import { View, div, svg, PathBuilder } from "gpui-kit";
import { h_flex, v_flex, v_virtual_list, VirtualListScrollHandle, Scrollbar, TextView, Popover, InputState, Input } from "gpui-base";
import { checking, exec, focused, home, layout, nextCommand, panes, props, readTextFile, run, setShared, settings, shared, spaces, terminals, theme, watchFolder, window as hwin } from "herdr";
import { model, routeRows, shown, label, dur, diffRows, kindOf, planMarks, KINDS, DROW, VERB, RED, RUN, OK, FAIL_TEXT, ATTN, LINE_BG, MUTED, DIM, TEXT_ON_COLOR, TYPE, ink, setTone } from "./model.js";
import { lanesView, codeView } from "./full.js";

const MOD = "work-graph";
const TAB = "Work Graph";
const MONO = "Geist Mono";
const BIN = "work-graph";
// Icons in this mod's icons/ folder; svg() paths start at Herdr's folder.
const ICON = (name) => `mods/${MOD}/icons/${name}.svg`;
const CLEAR = "#00000000";

// The helper: on PATH first, then the usual install folders; the .exe names are for Windows.
let helperPath = null;
async function helper(args, timeout) {
  const tries = helperPath ? [helperPath] : [BIN, `${home()}/.local/bin/${BIN}`, `${home()}/go/bin/${BIN}`, `/opt/homebrew/bin/${BIN}`, `/usr/local/bin/${BIN}`,
    `${BIN}.exe`, `${home()}/.local/bin/${BIN}.exe`, `${home()}/go/bin/${BIN}.exe`];
  let last = null;
  for (const p of tries) {
    try {
      const r = await exec(p, args, { timeout });
      if (r.code === 127) { last = new Error(`${p} not found`); continue; }
      helperPath = p;
      if (r.code !== 0) throw new Error(r.stderr.trim().split("\n").pop() || `${BIN} exited ${r.code}`);
      return JSON.parse(r.stdout);
    } catch (e) {
      if (helperPath === p) throw e;
      last = e;
    }
  }
  throw new Error(`The ${BIN} helper is not installed (${last?.message ?? "not found"}). Run the installer from the work-graph repo: scripts/install.sh, or scripts/install.ps1 on Windows.`);
}

function pathTo(node, want, above = []) {
  if (!node) return null;
  const here = [...above, node];
  if (want(node)) return here;
  for (const child of node.children ?? []) {
    const found = pathTo(child, want, here);
    if (found) return found;
  }
  return null;
}

const hasTab = (node) => node?.content?.tab !== undefined || (node?.children ?? []).some(hasTab);

// The side panel that holds this mod in the layout: its own block, or the ancestor of it that sits
// directly in a row. Null when the mod is a pane in a tab, hidden, or that block also holds terminals.
function sidePanel() {
  const path = pathTo(layout(), (n) => n.content?.mod === MOD);
  if (!path) return null;
  for (let i = 1; i < path.length; i++) {
    const n = path[i], up = path[i - 1];
    if (n.hidden || (up.type === "stack" && up.active && up.active !== n.id)) return null;
  }
  const block = path[path.length - 1];
  let at = path.length - 1;
  while (at > 1 && path[at - 1].type !== "row") at--;
  const panel = path[at];
  if (!panel?.id || at < 1 || hasTab(panel)) return null;
  const stack = path.length > 1 && path[path.length - 2].type === "stack" ? path[path.length - 2] : null;
  return { panel: panel.id, stack: stack?.id ?? null, child: stack ? block.id : null };
}
const WIDE = 760;
const RT = 96;
const SWITCH = Symbol("switch");

// The graph of each terminal this view has shown, so a switch back shows it at once.
class Feed {
  constructor() {
    this.address = null;
    this.asked = null;
    this.byAddr = new Map();
    this.pending = new Map();
  }

  entry(a = this.address) {
    let e = this.byAddr.get(a);
    if (!e) this.byAddr.set(a, (e = { data: null, key: "", error: null }));
    return e;
  }

  get data() { return this.byAddr.get(this.address)?.data ?? null; }
  get error() { return this.byAddr.get(this.address)?.error ?? null; }
  get key() { return this.byAddr.get(this.address)?.key ?? ""; }
  set key(v) { this.entry().key = v; }

  drop(live) {
    for (const a of [...this.byAddr.keys()]) if (!live.has(a)) this.byAddr.delete(a);
  }

  target() {
    const f = focused();
    let t = f?.terminal;
    // No terminal has focus (this view's own tab, or a mod pane): until one does, use a terminal
    // of the tab this view was opened from, else of the focused tab.
    if (!t && !this.address) {
      const all = panes();
      t = all.find((p) => p.tab === this.fromTab && p.terminal)?.terminal ?? all.find((p) => p.tab === f?.tab && p.terminal)?.terminal;
    }
    if (t && !t.includes("/")) this.address = t;
    return this.address;
  }

  moved() {
    return this.target() !== this.asked;
  }

  // The shown agent's graph again; a call with the same arguments that is still running is
  // awaited, not started twice. True when the shown agent's graph changed.
  async tick() {
    const address = this.target();
    if (!address) return false;
    this.asked = address;
    let args = ["graph", address];
    // Test hook: ~/.cache/work-graph/test.json {"transcript", "cwd"} shows that transcript in place of the focused terminal.
    try { const x = JSON.parse(await readTextFile(`${home()}/.cache/work-graph/test.json`)); if (x?.transcript) args = ["graph-file", x.transcript, x.cwd ?? home()]; } catch {}
    for (const [root, ref] of Object.entries(this.bases?.() ?? {})) args.push("--base", `${root}=${ref}`);
    const id = JSON.stringify(args);
    let call = this.pending.get(id);
    if (!call) {
      call = this.ask(address, args).finally(() => this.pending.delete(id));
      this.pending.set(id, call);
    }
    return (await call) && address === this.address;
  }

  // One helper call; its result goes into the entry of its own agent, also when another agent is shown by then.
  async ask(address, args) {
    const e = this.entry(address);
    try {
      const data = await helper(args, 10000);
      const key = JSON.stringify({ ...data, now: 0 });
      if (key === e.key && !e.error) return false;
      e.key = key;
      e.data = data;
      e.error = null;
      return true;
    } catch (err) {
      const was = e.error;
      e.error = String(err?.message ?? err);
      return was !== e.error;
    }
  }
}

// The view state each agent keeps while another agent is shown.
const VIEW = ["m", "route", "built", "f", "step", "sheet", "diff", "diffScroll", "scroll", "stick", "only", "kinds", "subX", "chkX", "hot", "menu", "baseMenu", "pan", "followLanes"];
const freshView = () => ({
  m: null, route: null, built: null, f: null, step: null, sheet: null, diff: null,
  diffScroll: VirtualListScrollHandle.new(), scroll: VirtualListScrollHandle.new(), stick: true,
  only: "all", kinds: new Set(), subX: new Set(), chkX: new Set(), hot: null, menu: false, baseMenu: false, pan: 0, followLanes: undefined,
});

const tint = (c, a) => (/^#[0-9a-fA-F]{6}$/.test(c ?? "") ? c + a : c);

const meta = (a) => {
  if (a.st === "fail") return ["failed", RED];
  if (a.st === "gate") return ["stopped by gate", RUN];
  if (a.st === "deny") return ["refused", MUTED];
  if (a.st === "run") return ["running", RUN];
  if (a.add || a.del) return [`+${a.add}${a.del ? ` −${a.del}` : ""}`, OK];
  return null;
};

export default class WorkGraph extends View {
  init(_props, cx) {
    const p = props() ?? {};
    this.expanded = Boolean(p.expanded);
    this.from = p.from ?? null;
    this.feed = new Feed();
    if (typeof p.terminal === "string") this.feed.address = p.terminal;
    this.feed.fromTab = p.from ?? null;
    // A branch picked in the picker lasts for this view; "Make default" saves it for the repo. "" means the current branch's base.
    this.viewBases = {};
    this.feed.bases = () => {
      const out = { ...(shared(`${MOD}.bases`) ?? {}), ...this.viewBases };
      for (const k of Object.keys(out)) if (!out[k]) delete out[k];
      return out;
    };
    Object.assign(this, freshView());
    this.views = new Map();
    this.shownAt = this.feed.address;
    this.size = null;
    this.branchQuery = InputState.new({ placeholder: "Find a branch…" });
    this.branchQuery.on("change", (_e, cx) => cx.notify());
    this.branchQuery.on("submit", (_e, cx) => { const first = this.branchMatches()[0]; if (first && this.baseRoot) this.pickBase(this.baseRoot, first, cx); });
    try { this.full = localStorage.getItem(`${MOD}.full`) || "lanes"; } catch { this.full = "lanes"; }
    try { this.scope = localStorage.getItem(`${MOD}.scope`) || "all"; } catch { this.scope = "all"; }
    this.fold = { reads: true, subs: true, tests: true };
    try { Object.assign(this.fold, JSON.parse(localStorage.getItem(`${MOD}.fold`) || "{}")); } catch {}
    cx.spawn(async (cx) => {
      if (checking()) return;
      // A host call that a mod reload leaves with no reply never settles: the loop waits at most `ms` for one.
      const limit = (p, ms) => Promise.race([p, cx.sleep(ms).then(() => false)]);
      // Waits for a wake from render (a focus change, or the window shown again) or `ms`, whichever is first.
      const nap = (ms, ...more) => Promise.race([
        cx.sleep(ms).then(() => "timer"),
        new Promise((wake) => { this.wake = () => wake("focus"); }),
        ...more,
      ]);
      let last = 0, why = "start";
      for (;;) {
        try {
          // A hidden window does no work until it is drawn again.
          if (hwin()?.visible === false) {
            this.paused = true;
            why = await nap(3600000);
            this.paused = false;
            continue;
          }
          // A focus change: show the new agent's kept view at once.
          if (this.syncAgent()) cx.notify();
          // File changes come in bursts while an agent works: at most one helper call each 2 s for them.
          const gap = Date.now() - last;
          if (why === "change" && gap < 2000 && await nap(2000 - gap) === "focus" && this.syncAgent()) cx.notify();
          last = Date.now();
          // A switch to another agent does not wait for this call: it goes on, and its result is kept for its agent.
          const asked = limit(this.feed.tick(), 15000);
          let changed, again = false;
          for (;;) {
            changed = await Promise.race([asked, new Promise((wake) => { this.wake = () => wake(SWITCH); })]);
            if (changed !== SWITCH || this.feed.target() !== this.shownAt) break;
            again = true;
          }
          if (changed === SWITCH) { why = "focus"; continue; }
          if (await limit(this.loadPlan(), 5000) || changed) {
            this.rebuild();
            cx.notify();
          }
          // Wait for a change in the shown agent's transcripts or plan, a focus change, or 30 s for git.
          why = again ? "again" : await nap(30000, ...this.watch().map((w) => w.then(() => "change")));
        } catch (e) {
          this.feed.entry().error = String(e?.message ?? e);
          cx.notify();
          why = await nap(5000);
        }
      }
    });
    // Herdr does not always draw this view again when the focus moves to another terminal, so a
    // check in memory (no helper call) wakes the loop within 250 ms of a switch.
    cx.spawn(async (cx) => {
      if (checking()) return;
      for (;;) {
        await cx.sleep(250);
        if (hwin()?.visible !== false && this.feed.target() !== this.shownAt) this.wake?.();
      }
    });
    cx.spawn(async (cx) => {
      for (;;) {
        const c = await nextCommand();
        if (c === "expand" && !this.isWide()) this.toggleSize();
        else if (c === "collapse" && this.expanded) this.toggleSize();
        else if (c === "all") this.f = null;
        else if (c === "follow") this.stick = true;
        else if (c === "close" || c === "back") this.closeSheet();
        else if (c === "git" || c === "allfiles") this.setScope(c === "git" ? "git" : "all");
        else if (c === "lastfile" || c === "lastdiff" || c === "lastcmd" || c === "lastsub") {
          const kinds = { lastfile: "EW", lastdiff: "EW", lastcmd: "$", lastsub: "A" }[c];
          const a = this.m?.actions.filter((x) => kinds.includes(x.k)).pop();
          if (a && c === "lastfile") this.fileSheet(a.path, cx);
          else if (a) this.sheetFor(a, cx);
        }
        else if (c === "code" || c === "lanes") this.setFull(c);
        else if (c === "menu") this.menu = !this.menu;
        else if (c === "fold-reads" || c === "fold-subs" || c === "fold-tests") this.setFold(c.slice(5));
        else if (c.startsWith("step-")) this.setStep(c.slice(5) || null);
        else if (c.startsWith("who-")) this.setFilter(c.slice(4) || null);
        else if (c === "changes") this.openChanges();
        else if (c === "plan") this.openPlan(cx);
        else if (c === "plan-tasks" || c === "plan-proposal" || c === "plan-design") { if (this.sheet?.kind === "plan") this.sheet.tab = c.slice(5); }
        else if (c === "firstfile") {
          const git = this.scope === "git", plan = this.planOutput();
          const p = git ? this.gitFiles()[0]?.path : plan.find((x) => this.gitFile(x)) ?? plan[0];
          if (p) this.fileSheet(p, cx, git ? "git" : "edits");
        }
        else if (c.startsWith("base-")) { const r = this.m?.d.git?.[0]?.root; if (r) this.pickBase(r, c.slice(5), cx); }
        else if (c === "basemenu") { const r = this.m?.d.git?.[0]?.root; if (r) this.setBaseMenu(!this.baseMenu, r, cx); }
        else if (c === "src-edits" || c === "src-git" || c === "src-edit") { if (this.sheet?.kind === "file") { this.sheet.src = c.slice(4); this.loadSheet(cx); } }
        else if (c === "only-files" || c === "only-all") this.only = c.slice(5);
        else if (c.startsWith("kind-")) this.setKind(c.slice(5) || null);
        else continue;
        this.rebuild();
        cx.notify();
      }
    });
  }

  // Folders whose changes can change the shown graph: every agent's transcript folder and the plan's folder.
  watchDirs() {
    const d = this.feed.data, dirs = new Set();
    const up = (p) => p.replace(/[\\/][^\\/]*$/, "");
    if (d?.transcript) dirs.add(up(d.transcript));
    for (const g of Object.values(d?.agents ?? {})) if (g.file) dirs.add(up(g.file));
    if (d?.plan?.path) dirs.add(up(d.plan.path));
    return [...dirs].filter((x) => x && ![...dirs].some((y) => y !== x && x.startsWith(y + "/")));
  }

  // One watch per folder, kept across waits; a watch that fired is started again on the next wait.
  watch() {
    this.watches ??= new Map();
    this.noWatch ??= new Set();
    const want = new Set(this.watchDirs().filter((dir) => !this.noWatch.has(dir)));
    for (const [dir, w] of this.watches) if (!want.has(dir)) { w.cancel(); this.watches.delete(dir); }
    for (const dir of want) {
      if (this.watches.has(dir)) continue;
      const w = watchFolder(dir);
      this.watches.set(dir, w);
      const done = () => { if (this.watches.get(dir) === w) this.watches.delete(dir); };
      w.then(done, () => { done(); this.noWatch.add(dir); });
    }
    return [...this.watches.values()].map((w) => w.catch(() => new Promise(() => {})));
  }

  // A focus change: keep the old agent's view and show the new agent's view as it was.
  syncAgent() {
    const a = this.feed.target();
    if (a === this.shownAt) return false;
    if (this.shownAt) this.views.set(this.shownAt, Object.fromEntries(VIEW.map((k) => [k, this[k]])));
    Object.assign(this, this.views.get(a) ?? freshView());
    this.views.delete(a);
    this.shownAt = a;
    const live = new Set(terminals().map((x) => x.address));
    live.add(a);
    for (const k of [...this.views.keys()]) if (!live.has(k)) this.views.delete(k);
    this.feed.drop(live);
    if (this.built !== this.feed.key) this.rebuild();
    return true;
  }

  rebuild() {
    this.built = this.feed.key;
    const d = this.feed.data;
    this.m = d?.state === "ok" ? model(d, theme().foreground) : null;
    if (this.m && this.f && !this.m.agents[this.f]) this.f = null;
    if (this.diff?.a) this.diff.a = this.m?.bySeq.get(this.diff.a.seq) ?? this.diff.a;
    if (this.m && this.step && !this.m.steps.some((s) => s.id === this.step)) this.step = null;
    this.route = this.m ? routeRows(this.m, this.logOpts()) : null;
    if (this.stick) this.scroll.scroll_to_bottom();
  }

  isWide() {
    return (this.size?.width ?? 0) >= WIDE;
  }

  toggleSize() {
    const f = focused();
    if (this.expanded) {
      // Close only a Work Graph tab whose panes are all this mod, never whatever tab has focus now.
      const mine = (id) => spaces().some((s) => s.tabs.some((t) => t.id === id && t.name === TAB)) && panes().every((p) => p.tab !== id || p.mod === MOD) && panes().some((p) => p.tab === id && p.mod === MOD);
      const tab = mine(f?.tab) ? f.tab : spaces().flatMap((s) => s.tabs.map((t) => t.id)).find(mine);
      if (this.from && spaces().some((s) => s.tabs.some((t) => t.id === this.from))) run("tab.select", { id: this.from });
      this.restorePanel();
      return tab ? run("tab.close", { id: tab }) : null;
    }
    // The side panel takes width from the tab area, so hide it while the wide tab is open.
    const side = sidePanel();
    if (side) {
      run("layout.hide", { id: side.panel });
      setShared(`${MOD}.hidPanel`, side);
    }
    const tabs = spaces().find((s) => s.id === f?.space)?.tabs ?? [];
    const open = tabs.find((t) => t.name === TAB && panes().some((p) => p.tab === t.id && p.mod === MOD));
    if (open) return run("tab.select", { id: open.id });
    // The new tab has no terminal of its own, so it starts on the terminal this copy follows.
    return run("tab.new", { name: TAB, mod: MOD, props: { expanded: true, from: f?.tab ?? null, terminal: this.feed.address } });
  }

  // localStorage is per props, so the panel copy and the wide tab copy share the flag through shared().
  restorePanel() {
    const side = shared(`${MOD}.hidPanel`);
    if (!side?.panel) return;
    setShared(`${MOD}.hidPanel`, null);
    if (side.stack && side.child) run("layout.select", { stack: side.stack, child: side.child });
    run("layout.show", { id: side.panel });
  }

  // The wide tab can also go with its × or tab.close: show the side panel again then too.
  async close(_cx) {
    if (this.expanded) this.restorePanel();
  }

  setFilter(a) {
    this.f = a && this.f !== a ? a : null;
    this.rebuild();
  }

  logOpts() {
    return { step: this.step, who: this.f, reads: !this.fold.reads, subFold: this.fold.subs, subX: this.subX, chkFold: this.fold.tests, chkX: this.chkX, files: this.isWide() && this.only === "files", kinds: this.kinds, git: this.gitSet() };
  }

  gitSet() {
    return new Set(this.gitFiles().map((g) => g.path));
  }

  // Does action `a` pass the agent and kind filters (not the step)?
  passes(a, git) {
    return shown(this.m, a, this.f) && (!this.kinds.size || this.kinds.has(kindOf(a, git ?? this.gitSet())));
  }

  setKind(id) {
    if (!id) this.kinds.clear();
    else if (this.kinds.has(id)) this.kinds.delete(id);
    else this.kinds.add(id);
    this.rebuild();
  }

  // With an agent or kind filter, the steps that have no matching action are greyed out and cannot be clicked.
  stepLive(id, git) {
    if (!this.f && !this.kinds.size) return true;
    return this.m.actions.some((a) => a.s === id && this.passes(a, git));
  }

  setStep(id) {
    this.step = id && this.step !== id ? id : null;
    this.menu = false;
    this.rebuild();
  }

  setFold(k) {
    this.fold[k] = !this.fold[k];
    if (k === "subs") this.subX.clear();
    if (k === "tests") this.chkX.clear();
    try { localStorage.setItem(`${MOD}.fold`, JSON.stringify(this.fold)); } catch {}
    this.rebuild();
  }

  agentName(k) {
    const g = this.m.agents[k];
    if (!g) return k;
    if (g.kind === "sub") return g.desc || g.type || "subagent";
    return k === "M" ? "main" : g.branch || "worktree";
  }

  // ---- panel top: title bar, step bar, filters and folds

  titleBar(t) {
    const m = this.m, live = Object.values(m.agents).some((g) => g.live);
    const n = this.planOutput().length, wide = this.isWide();
    const file = m.plan.kind === "openspec" ? `${m.plan.name}/tasks.md` : `${m.plan.name}.md`;
    return h_flex().h(34).px(10).gap(8).items_center().border_b(1).border_color(t.border).flex_none()
      .child(this.button(t, "plan-name", "Plan", { icon: "plan", sub: `(${file})`, chev: "›", shrink: true, on: this.sheet?.kind === "plan",
        tip: m.plan.path ?? "Show the plan", click: (_e, cx) => { this.openPlan(cx); cx.notify(); } }))
      .child(div().flex_1())
      .when(wide, (el) => el.child(this.seg(t, "full", [{ id: "lanes", label: "Lanes" }, { id: "code", label: "Code" }], this.full === "code" ? "code" : "lanes", (v) => this.setFull(v))))
      .child(this.button(t, "changes", null, { icon: "diff", count: n, on: this.sheet?.kind === "changes", tip: `Files this plan changed: ${n}`,
        click: (_e, cx) => { this.openChanges(); cx.notify(); } }))
      .when(live, (el) => el.child(div().w(7).h(7).flex_none().rounded(7).bg(OK).loop("opacity", { from: 0.35, to: 1, period: 1600 })))
      .child(this.expanded
        ? (shared(`${MOD}.hidPanel`)?.panel || sidePanel()
          ? this.button(t, "size", "⤡ Back to panel", { tip: "Back to the side panel", click: (_e, cx) => { this.toggleSize(); cx.notify(); } })
          : this.button(t, "size", "Close", { tip: "Close the wide tab: no layout here has a Work Graph panel", click: (_e, cx) => { this.toggleSize(); cx.notify(); } }))
        : this.ghost(t, "size", ["⤢"], "Open wide", (_e, cx) => { this.toggleSize(); cx.notify(); }));
  }

  // Wide enough for a number in each segment, else thin bars (hover shows the step), wrapping past ~60 steps.
  stepBar(t) {
    const steps = this.m.steps.slice(1), n = steps.length;
    const avail = (this.size?.width ?? 420) - 20 - (this.isWide() ? 200 : 0);
    const w = (avail - 3 * (n - 1)) / Math.max(1, n);
    const compact = w < 22, wrap = w < 6;
    const git = this.gitSet();
    const seg = (s) => {
      const sel = this.step === s.id, live = this.stepLive(s.id, git);
      const fill = s.state === "done" ? s.color : s.state === "paused" ? tint(s.color, "55") : null;
      return div().id(`seg-${s.id}`).when(wrap, (el) => el.w(6).flex_none()).when(!wrap, (el) => el.flex_1().min_w(0))
        .h(compact ? 10 : 18).rounded(compact ? 3 : 4).flex().items_center().justify_center().cursor_pointer()
        .bg(fill ?? t.hover).border(sel || s.state === "current" ? 1.5 : 0).border_color(sel ? t.foreground : s.color)
        .when(s.state === "current", (el) => el.loop("opacity", { from: 0.55, to: 1, period: 1600 }))
        .text_size(TYPE.id).font_family(MONO).font_weight(700).text_color(s.state === "done" ? TEXT_ON_COLOR : s.state === "todo" ? t.dim : ink(s.color))
        .tooltip(live ? `Show only step ${s.id} · ${s.title}` : `Step ${s.id} · ${s.title} · nothing from ${this.f ? this.agentName(this.f) : "the filter"} here`)
        .when(live && !sel, (el) => el.hover((x) => x.border(1.5).border_color(t.foreground)))
        .when(!live, (el) => el.opacity(0.25).cursor_default())
        .when(live, (el) => el.on_click((_e, cx) => { this.setStep(s.id); cx.notify(); }))
        .when(!compact, (el) => el.child(s.id));
    };
    const bar = h_flex().px(10).pt(7).pb(compact ? 2 : 3).gap(3).flex_none().when(wrap, (el) => el.flex_wrap()).children(steps.map(seg));
    if (!compact) return bar;
    const cur = this.m.step(this.step ?? this.m.agents.M?.step ?? "0");
    const done = steps.filter((s) => s.state === "done").length;
    return v_flex().flex_none().child(bar)
      .child(h_flex().px(10).pb(3).gap(8).items_center().text_size(TYPE.label)
        .child(div().flex_1().min_w(0).truncate().text_color(cur.id === "0" ? t.dim : ink(cur.color)).child(cur.id === "0" ? `No step · ${n} steps` : `Step ${cur.id} of ${n} · ${cur.title}`))
        .child(div().flex_none().text_color(t.muted).child(`${done} done`)));
  }

  token(t, id, lead, text, clear) {
    return h_flex().id(id).h(24).pl(7).pr(3).gap(5).items_center().rounded(6).bg(t.selected ?? t.hover).text_size(TYPE.body).text_color(t.foreground).flex_none()
      .child(lead).child(div().max_w(120).truncate().child(text))
      .child(div().id(`${id}-x`).w(16).text_center().cursor_pointer().text_color(t.muted).hover((x) => x.text_color(t.foreground))
        .on_click((_e, cx) => { cx.stop_propagation(); clear(); cx.notify(); }).child("×"));
  }

  filterBar(t, wide) {
    const m = this.m;
    const fold = (k, label, tip) => this.toggle(t, `fold:${k}`, label, this.fold[k], () => this.setFold(k), tip);
    const files = wide && this.only === "files";
    return h_flex().id("filters").min_h(36).px(10).py(5).gap(5).items_center().flex_wrap().border_b(1).border_color(t.border).flex_none()
      .when(wide, (el) => el.child(this.seg(t, "only", [{ id: "all", label: "All" }, { id: "files", label: "Files", tip: "Only the actions that changed a file" }],
        files ? "files" : "all", (v) => { this.only = v; this.rebuild(); })))
      .when(Boolean(this.step), (el) => el.child(this.token(t, "tok-step", this.badge(m.step(this.step), 14), `Step ${this.step}`, () => this.setStep(null))))
      .when(Boolean(this.f), (el) => el.child(this.token(t, "tok-who", this.letter(t, this.f), this.agentName(this.f), () => this.setFilter(null))))
      .when(this.kinds.size > 0, (el) => el.child(this.token(t, "tok-kind", div().text_size(TYPE.micro).text_color(t.muted).child("Action"), KINDS.filter((k) => this.kinds.has(k.id)).map((k) => k.label).join(", "), () => this.setKind(null))))
      .child(this.button(t, "filter-menu", "Filter", { icon: "filter", chev: "▾", on: this.menu, tip: "Show only some agents or kinds of action", click: (_e, cx) => { this.menu = !this.menu; cx.notify(); } }))
      .child(div().flex_1())
      .when(files, (el) => el.child(div().text_size(TYPE.label).text_color(t.muted).child("File edits only, in time order")))
      .when(!files, (el) => el.child(div().text_size(TYPE.label).text_color(t.muted).child("Fold"))
        .child(fold("reads", "Reads", "Fold reads into one row"))
        .child(fold("subs", "Subagents", "Fold each subagent run into one row"))
        .child(fold("tests", "Tests", "Fold the commands of each step into one row")));
  }

  filterMenu(t) {
    const m = this.m;
    const row = (id, lead, text, on, click, tip) => h_flex().id(id).h(26).px(8).gap(8).items_center().rounded(5).cursor_pointer().hover((x) => x.bg(t.hover))
      .when(Boolean(tip), (el) => el.tooltip(tip))
      .on_click((_e, cx) => { click(); cx.notify(); })
      .child(lead).child(div().flex_1().min_w(0).truncate().text_size(TYPE.body).text_color(t.foreground).child(text))
      .when(on, (el) => el.child(div().text_size(TYPE.body).text_color(t.foreground).child("✓")));
    const agents = m.d.order.filter((k) => m.agents[k]);
    const git = this.gitSet();
    const count = {};
    for (const a of m.actions) if (shown(m, a, this.f) && (!this.step || a.s === this.step)) { const k = kindOf(a, git); count[k] = (count[k] ?? 0) + 1; }
    const tips = { git: "Edits to files git lists as changed", nongit: "Edits to files git ignores, or outside the repo", read: "Reads and searches", cmd: "Commands that are not tests", test: "Commands that run tests (go test, npm test, pytest, …)", sub: "Subagent runs" };
    const box = (on) => div().w(14).h(14).flex_none().rounded(3).border(1.5).border_color(on ? t.foreground : t.border).bg(on ? t.foreground : CLEAR).flex().items_center().justify_center()
      .text_size(TYPE.micro).font_weight(700).text_color(t.background).child(on ? "✓" : "");
    return h_flex().id("filter-pop").px(8).py(6).gap(6).items_start().border_b(1).border_color(t.border).bg(t.surface ?? t.background).flex_none()
      .child(v_flex().flex_1().min_w(0)
        .child(div().px(8).py(3).text_size(TYPE.micro).text_color(t.muted).child("Agent"))
        .child(row("fm-a-all", div().w(14).flex_none().text_size(TYPE.label).text_color(t.muted).child("∗"), "All agents", !this.f, () => { this.setFilter(null); this.menu = false; }))
        .children(agents.map((k) => row(`fm-a-${k}`, this.letter(t, k, 12), this.agentName(k), this.f === k, () => { this.setFilter(k); this.menu = false; }))))
      .child(v_flex().flex_1().min_w(0)
        .child(h_flex().px(8).py(3).gap(6).items_center().child(div().flex_1().text_size(TYPE.micro).text_color(t.muted).child("Action"))
          .when(this.kinds.size > 0, (el) => el.child(div().id("fm-k-all").text_size(TYPE.micro).text_color(t.muted).cursor_pointer().hover((x) => x.text_color(t.foreground))
            .on_click((_e, cx) => { this.setKind(null); cx.notify(); }).child("All"))))
        .children(KINDS.map((k) => row(`fm-k-${k.id}`, box(this.kinds.has(k.id)), k.label, false, () => this.setKind(k.id), tips[k.id])
          .child(div().flex_none().font_family(MONO).text_size(TYPE.id).text_color(t.muted).child(String(count[k.id] ?? 0))))));
  }

  panelTop(t, wide) {
    return v_flex().flex_none().child(this.titleBar(t)).when(!wide, (el) => el.child(this.stepBar(t)).child(this.filterBar(t, false)).when(this.menu, (e2) => e2.child(this.filterMenu(t))));
  }

  openSheet(a, cx) {
    if (this.sheet?.seq === a.seq) { this.closeSheet(); return; }
    this.sheetFor(a, cx);
  }

  openPlan(cx) {
    if (this.sheet?.kind === "plan") { this.closeSheet(); return; }
    this.sheet = { kind: "plan", tab: "tasks", docs: null };
    this.diff = null;
    this.baseMenu = false;
    cx.spawn(async (cx) => { if (await this.loadPlan()) cx.notify(); });
  }

  // The plan file; for an OpenSpec change also its proposal and design, when they exist.
  planFiles() {
    const p = this.m?.plan;
    if (!p?.path) return [];
    if (p.kind !== "openspec") return [{ id: "tasks", label: "Plan", path: p.path }];
    const dir = p.path.slice(0, p.path.lastIndexOf("/"));
    return [["tasks", "Tasks", p.path], ["proposal", "Proposal", `${dir}/proposal.md`], ["design", "Design", `${dir}/design.md`]].map(([id, label, path]) => ({ id, label, path }));
  }

  // Reads the plan files again while the Plan sheet is open; true when a text changed.
  async loadPlan() {
    const sh = this.sheet;
    if (sh?.kind !== "plan") return false;
    const docs = {};
    for (const f of this.planFiles()) { try { docs[f.id] = await readTextFile(f.path); } catch {} }
    if (this.sheet !== sh || JSON.stringify(docs) === JSON.stringify(sh.docs)) return false;
    sh.docs = docs;
    return true;
  }

  planView(t, box) {
    const m = this.m, sh = this.sheet, docs = sh.docs;
    const files = this.planFiles().filter((f) => !docs || docs[f.id] != null);
    const tab = files.find((f) => f.id === sh.tab) ?? files[0];
    const steps = m.steps.filter((s) => s.id !== "0");
    const nowId = m.agents.M?.step, cur = steps.find((s) => s.id === nowId && !s.checked);
    const done = steps.filter((s) => s.checked).length;
    const head = v_flex().px(10).pt(8).pb(6).gap(6).border_b(1).border_color(t.border).flex_none()
      .child(h_flex().gap(8).items_center()
        .child(div().flex_none().text_size(TYPE.title).font_weight(600).text_color(t.foreground).child(m.plan.kind === "openspec" ? m.plan.name : m.plan.title || m.plan.name))
        .child(div().flex_1().min_w(0).truncate().text_size(TYPE.label).text_color(t.muted)
          .child(`${done} of ${steps.length} done${cur ? ` · now step ${cur.id}` : ""}`))
        .child(this.closeBtn(t)))
      .child(h_flex().gap(6).items_center()
        .when(files.length > 1, (el) => el.child(this.seg(t, "plan-tabs", files.map((f) => ({ id: f.id, label: f.label })), tab?.id, (v) => { sh.tab = v; })))
        .child(div().id("plan-path").flex_1().min_w(0).truncate().font_family(MONO).text_size(TYPE.id).text_color(t.muted).tooltip(tab?.path ?? "").child(tab ? this.rel(tab.path) : "")));
    if (!docs) return box.child(head).child(div().p(16).text_size(TYPE.body).text_color(t.muted).child("Reading the plan…"));
    if (!tab) return box.child(head).child(div().p(16).text_size(TYPE.body).text_color(t.muted).child("Could not read the plan file."));
    const text = docs[tab.id];
    let md = TextView.markdown(`plan-md-${tab.id}`, text).selectable(true).text_size(TYPE.prose);
    if (tab.id === "tasks") {
      for (const r of planMarks(text, steps)) {
        if (r.id === cur?.id) md = md.highlight_range(r.start, r.end, tint(r.color, "40"));
        else if (r.state === "done") md = md.highlight_range(r.start, r.end, tint(r.color, "18"));
      }
    }
    return box.child(head).child(div().id("plan-body").flex_1().min_h(0).overflow_y_scrollbar().px(14).py(10).child(md));
  }

  openChanges() {
    this.sheet = this.sheet?.kind === "changes" ? null : { kind: "changes" };
    this.diff = null;
    this.baseMenu = false;
  }

  // ---- small parts

  letter(t, a, size = 11.5) {
    const g = this.m.agents[a];
    return div().flex_none().font_family(MONO).font_weight(700).text_size(size).text_color(ink(g?.color) ?? t.muted).child(a);
  }

  badge(s, size = 18) {
    const ring = s.state === "current" || s.state === "paused";
    const todo = s.state === "todo";
    // A one or two character number fits a circle; a longer one (1.1, 12.3) gets a pill.
    const long = String(s.id).length > 2;
    return div().flex_none().w(long ? Math.round(size * 0.55 + String(s.id).length * size * 0.36) : size).h(size).rounded(size).flex().items_center().justify_center()
      .bg(todo || ring ? CLEAR : s.color).border(todo || ring ? 1.5 : 0).border_color(todo ? DIM : s.color)
      .when(s.state === "current", (el) => el.loop("opacity", { from: 0.55, to: 1, period: 1600 }))
      .text_size(size * (long ? 0.5 : String(s.id).length > 1 ? 0.45 : 0.55)).font_family(MONO).font_weight(700).text_color(todo ? MUTED : ring ? ink(s.color) : TEXT_ON_COLOR).child(s.id);
  }

  // ---- controls: every control is a button, a switch (seg) or a toggle, each with one look
  // (the "Work Graph Controls" artifact). Icon-only actions (⤢, ⤡, ✕) use ghost().

  // A bordered button: icon, label, a dim mono part (sub), a count badge, then › or ▾. No fill
  // until it is on (its sheet or menu is open); hover adds a light fill.
  // shrink: the button may get narrower than its content, and sub is cut with "…".
  button(t, id, label, o = {}) {
    return h_flex().id(id).h(24).px(8).gap(6).items_center().rounded(6).cursor_pointer()
      .when(o.shrink, (el) => el.min_w(0).flex_shrink_1()).when(!o.shrink, (el) => el.flex_none())
      .border(1).border_color(o.on ? t.dim : t.input ?? t.border).bg(o.on ? t.selected ?? t.raised : CLEAR)
      .text_size(TYPE.control).font_weight(500).text_color(t.foreground)
      .hover((x) => (o.on ? x.border_color(t.dim) : x.border_color(t.dim).bg(t.hover)))
      .when(Boolean(o.tip), (el) => el.tooltip(o.tip))
      .when(Boolean(o.click), (el) => el.on_click(o.click))
      .when(Boolean(o.icon), (el) => el.child(svg(ICON(o.icon)).size(13).flex_none().text_color(t.muted)))
      .when(label != null, (el) => el.child(div().flex_none().child(label)))
      .when(Boolean(o.sub), (el) => el.child(div().min_w(0).truncate().font_family(MONO).font_weight(400).text_size(TYPE.mono).text_color(t.muted).child(o.sub)))
      .when(o.count != null, (el) => el.child(this.count(t, o.count)))
      .when(Boolean(o.chev), (el) => el.child(div().flex_none().text_color(t.muted).child(o.chev)));
  }

  // A plain icon action (⤢, ✕) with a hover background.
  ghost(t, id, kids, tip, click) {
    return h_flex().id(id).h(24).min_w(24).flex_none().items_center().justify_center().rounded(6).cursor_pointer()
      .text_size(TYPE.glyph).text_color(t.muted)
      .hover((x) => x.bg(t.hover).text_color(t.foreground))
      .tooltip(tip).on_click(click).children(kids);
  }

  // Hover hints: the row, header or lane under the pointer (this.hot) shows what a click does.
  // GPUI has no group hover, so each one reports its own hover and the view redraws.
  hover(key) {
    return (on, cx) => {
      if (on && this.hot !== key) { this.hot = key; cx.notify(); }
      else if (!on && this.hot === key) { this.hot = null; cx.notify(); }
    };
  }

  hint(t, text, icon) {
    return h_flex().flex_none().gap(4).items_center().text_size(TYPE.label).text_color(t.muted)
      .when(Boolean(icon), (el) => el.child(svg(ICON(icon)).size(11).flex_none()))
      .child(text);
  }

  count(t, n) {
    return div().h(16).min_w(18).px(5).flex_none().flex().items_center().justify_center().rounded(8)
      .bg(t.selected ?? t.hover).font_family(MONO).font_weight(600).text_size(TYPE.id).text_color(t.muted).child(String(n));
  }

  // One view out of a few: a sunken track with the picked option raised. options: [{ id, label,
  // tip?, off? }]; off is the tooltip of an option that cannot be picked (struck through, no click).
  seg(t, id, options, picked, pick) {
    return h_flex().id(id).h(24).p(2).gap(2).flex_none().items_center().rounded(7)
      .border(1).border_color(t.input ?? t.border).bg(t.canvas ?? t.background)
      .children(options.map((o) => {
        const on = o.id === picked;
        return div().id(`${id}:${o.id}`).h(18).px(8).flex().flex_none().items_center().rounded(5).text_size(TYPE.control).font_weight(500)
          .border(1).border_color(on ? t.input ?? t.border : CLEAR).bg(on ? t.selected ?? t.raised : CLEAR)
          .text_color(on ? t.foreground : t.muted)
          .when(Boolean(o.off), (el) => el.text_color(t.dim).opacity(0.55).line_through().tooltip(o.off))
          .when(!o.off && Boolean(o.tip), (el) => el.tooltip(o.tip))
          .when(!on && !o.off, (el) => el.cursor_pointer().hover((x) => x.bg(t.hover).text_color(t.foreground))
            .on_click((_e, cx) => { pick(o.id, cx); cx.notify(); }))
          .child(o.label);
      }));
  }

  // On or off: a pill with a checkbox; on is filled with a tick, off is an outline with an empty
  // box and secondary (not dim) text, so it does not read as disabled.
  toggle(t, id, label, on, flip, tip) {
    const box = div().w(12).h(12).flex_none().rounded(3).border(1).border_color(on ? t.foreground : t.muted).bg(on ? t.foreground : CLEAR)
      .flex().items_center().justify_center()
      .when(on, (el) => el.child(svg(ICON("check")).size(10).text_color(t.background)));
    return h_flex().id(id).h(24).pl(7).pr(9).gap(5).flex_none().items_center().rounded(12).cursor_pointer()
      .border(1).border_color(on ? t.dim : t.input ?? t.border).bg(on ? t.selected ?? t.hover : CLEAR)
      .text_size(TYPE.control).font_weight(500).text_color(on ? t.foreground : t.muted)
      .hover((x) => x.border_color(t.muted).text_color(t.foreground))
      .when(Boolean(tip), (el) => el.tooltip(tip))
      .on_click((_e, cx) => { flip(); cx.notify(); })
      .child(box).child(label);
  }








  setFull(v) {
    this.full = v;
    try { localStorage.setItem(`${MOD}.full`, v); } catch {}
  }

  // ---- route log

  pieceEl(p, h, gw) {
    let b = PathBuilder.stroke(p.width);
    if (p.dash) b = b.dash_array([3, 3]);
    b = b.move_to(p.x1, p.y1);
    b = p.curve ? b.cubic_bezier_to(p.x2, p.y2, p.x1, p.y2 * 0.75, p.x2, p.y2 * 0.25) : b.line_to(p.x2, p.y2);
    return window.paint_path(b.build(), p.color).absolute().left(0).top(0).w(gw).h(h);
  }

  pill(t, st) {
    const [text, c] = { ok: ["PASS", OK], fail: ["FAIL", RED], run: ["running", RUN], gate: ["gate", RUN], deny: ["refused", MUTED] }[st] ?? [st, t.muted];
    return div().flex_none().px(5).h(16).rounded(4).flex().items_center().bg(tint(c, "22")).font_family(MONO).font_weight(600).text_size(TYPE.id).text_color(c).child(text);
  }

  nums(t, add, del) {
    return h_flex().flex_none().gap(4).font_family(MONO).text_size(TYPE.id)
      .when(add > 0 || !del, (el) => el.child(div().text_color(OK).child(`+${add}`)))
      .when(del > 0, (el) => el.child(div().text_color(RED).child(`−${del}`)));
  }

  // The right column has one fixed width, so every name ends in "…" at the same place.
  rightCol(child) {
    return h_flex().w(RT).flex_none().justify_end().items_center().gap(4).overflow_hidden().child(child);
  }

  rowRight(t, a) {
    const m = this.m;
    if (a.k === "A" && a.sub) {
      const g = m.agents[a.sub], kids = m.actions.filter((x) => x.a === a.sub), fails = kids.filter((x) => x.st === "fail").length;
      return h_flex().gap(4).items_center().child(div().font_family(MONO).text_size(TYPE.id).text_color(t.muted).child(`${kids.length}${g?.end && g?.start ? ` · ${dur(g.end - g.start)}` : ""}`))
        .when(g?.status === "run", (el) => el.child(this.pill(t, "run"))).when(fails > 0, (el) => el.child(this.pill(t, "fail")));
    }
    if (a.st === "run" || a.st === "gate" || a.st === "deny") return this.pill(t, a.st);
    if (a.k === "E" || a.k === "W") return this.nums(t, a.add, a.del);
    if (a.k === "$") return this.pill(t, a.st === "fail" ? "fail" : "ok");
    return div();
  }

  rowName(t, a, key) {
    const m = this.m;
    if (a.k === "A" && a.sub) {
      const open = !this.fold.subs || this.subX.has(a.sub) || this.f === a.sub;
      return h_flex().id(`nm-${key}`).flex_1().min_w(0).gap(5).items_center().tooltip(m.agents[a.sub]?.desc ?? a.t)
        .child(this.letter(t, a.sub, 11.5)).child(div().flex_1().min_w(0).truncate().child(m.agents[a.sub]?.desc ?? a.t))
        .when(this.fold.subs, (el) => el.child(div().flex_none().text_size(TYPE.micro).text_color(t.dim).child(open ? "▾" : "▸")));
    }
    const full = a.path ? this.rel(a.path) : a.t;
    return div().id(`nm-${key}`).flex_1().min_w(0).truncate().tooltip(full).when(a.k === "$", (el) => el.font_family(MONO).text_size(TYPE.mono)).child(a.k === "$" ? a.t : label(a));
  }

  marker(t, r) {
    const m = this.m, a = r.a, g = m.agents[a.a], sub = g?.kind === "sub", fail = a.st === "fail";
    const cy = r.h / 2;
    if (r.type === "reads") return div().absolute().left(r.x - 3).top(cy - 3).w(6).h(6).rounded(sub || a.a !== "M" ? 1.5 : 6).bg(t.dim);
    if (sub) return div().absolute().left(r.x - 4).top(cy - 4).w(8).h(8).rounded(2).bg(fail ? t.background : a.step.color).border(1.5).border_color(fail ? RED : g.color);
    if (a.a !== "M") return div().absolute().left(r.x - 4.5).top(cy - 4.5).w(9).h(9).rounded(2).bg(fail ? t.background : tint(a.step.color, "88")).border(1.5).border_color(fail ? RED : g.color);
    return div().absolute().left(r.x - 4.5).top(cy - 4.5).w(9).h(9).rounded(9).bg(fail ? t.background : a.step.color).border(fail ? 2 : 1).border_color(fail ? RED : t.background);
  }

  routeRow(t, r, gw, now) {
    const m = this.m;
    const lines = r.pieces.map((p) => this.pieceEl(p, r.h, gw));
    const row = div().relative().w_full().h(r.h).children(lines);
    if (r.type === "head") {
      const s = r.step, tip = this.step === s.id ? "Click to show all steps" : `Click to show only step ${s.id}`;
      return row.bg(tint(r.back ? RED : s.color, r.back ? "1f" : "1c")).hover((x) => x.bg(tint(r.back ? RED : s.color, "33")))
        .child(h_flex().absolute().left(gw).right(0).top(0).h(r.h).pl(6).pr(14).gap(7).items_center().text_color(CLEAR).hover((x) => x.text_color(t.muted))
          .child(this.badge(s, 16))
          .child(div().id(`hd-${r.y}`).flex_1().min_w(0).truncate().text_size(TYPE.body).font_weight(600).text_color(r.back ? FAIL_TEXT : s.id === "0" ? t.muted : ink(s.color)).tooltip(`${r.text}\n${tip}`).child(r.text))
          .child(svg(ICON("filter")).size(11).flex_none())
          .child(this.rightCol(this.letter(t, r.session, 11.5))));
    }
    const bg = tint((r.step ?? r.a?.step)?.color ?? t.dim, "0f");
    if (r.type === "join") {
      return row.bg(bg).child(div().absolute().left(r.x - 3.5).top(r.h / 2 - 3.5).w(7).h(7).rounded(7).bg(t.background).border(1.5).border_color(t.muted))
        .child(h_flex().absolute().left(gw + 6).right(4).top(0).h(r.h).gap(4).items_center().text_size(TYPE.label).text_color(t.muted)
          .child("↩").children(r.subs.flatMap((l, i) => [i ? div().child("and") : null, this.letter(t, l, 11)].filter(Boolean))).child(div().child("returned")));
    }
    const a = r.a, g = m.agents[a.a], sub = g?.kind === "sub";
    const isLast = r.type === "ev" && m.last[a.a] === a && (g?.live || a.st === "run");
    const ring = isLast ? div().absolute().left(r.x - 8).top(r.h / 2 - 8).w(16).h(16).rounded(16).border(2).border_color(a.st === "run" ? RUN : sub ? g.color : a.step.color).loop("opacity", { from: 0.3, to: 1, period: 1300 }) : null;
    const line = h_flex().absolute().left(gw + (sub ? 8 : 0)).right(0).top(0).h(r.h).pl(6).pr(14).gap(6).items_center().text_size(TYPE.body)
      .child(div().w(34).flex_none().font_family(MONO).font_weight(600).text_size(TYPE.id).text_color(ink(g?.color) ?? t.muted).when(r.type === "reads", (el) => el.opacity(0.6)).child(a.lid));
    if (r.type === "reads") {
      return row.bg(bg).child(this.marker(t, r)).child(line
        .child(div().id(`nm-r${a.seq}`).flex_1().min_w(0).truncate().text_size(TYPE.body).text_color(t.muted).tooltip(r.list.map((x) => this.rel(x.path || x.t)).join("\n"))
          .child(`read ${r.list.length} file${r.list.length > 1 ? "s" : ""}`))
        .child(this.rightCol(div())));
    }
    if (r.type === "checks") {
      const fails = r.list.filter((x) => x.st === "fail").length, open = this.chkX.has(a.seq), running = r.list.some((x) => x.st === "run");
      return row.bg(bg).hover((x) => x.bg(tint(a.step?.color ?? t.dim, "24"))).child(this.marker(t, r)).child(line
        .child(div().w(38).flex_none().text_size(TYPE.label).text_color(t.muted).child("ran"))
        .child(h_flex().id(`nm-c${a.seq}`).flex_1().min_w(0).gap(5).items_center().tooltip(r.list.map((x) => `${x.lid}  ${x.t}`).join("\n"))
          .child(div().truncate().child(`${r.list.length} checks`)).child(div().text_size(TYPE.micro).text_color(t.dim).child(open ? "▾" : "▸")))
        .child(this.rightCol(running ? this.pill(t, "run") : fails ? h_flex().gap(4).items_center().child(div().font_family(MONO).text_size(TYPE.id).text_color(t.muted).child(`${r.list.length - fails} ok`)).child(this.pill(t, "fail")) : this.pill(t, "ok")))
      );
    }
    const sel = this.sheet?.seq === a.seq;
    return row.bg(sel ? t.selected ?? t.hover : bg).when(!sel, (el) => el.hover((x) => x.bg(tint(a.step.color, "24")))).when(Boolean(ring), (el) => el.child(ring)).child(this.marker(t, r))
      .child(line.text_color(CLEAR).hover((x) => x.text_color(t.muted))
      .child(div().w(38).flex_none().text_size(TYPE.label).text_color(t.muted).child(VERB[a.k] ?? a.k))
      .child(div().flex_1().min_w(0).flex().text_color(a.step.id === "0" ? t.muted : t.foreground).child(this.rowName(t, a, a.seq)))
      .child(this.rightCol(this.rowRight(t, a)))
      .child(div().w(10).flex_none().text_size(TYPE.body).child(sel ? "" : "›")));
  }

  routeLog(t, now) {
    const { rows, width } = this.route;
    const gw = Math.max(40, width);
    if (!rows.length) return v_flex().flex_1().p(16).text_size(TYPE.body).text_color(t.muted).child(this.f ? `Nothing from ${this.f} yet.` : "No actions yet.");
    const list = v_virtual_list("route", rows.length, rows.map((r) => r.h), (i) => rows[i].type === "ev" || rows[i].type === "checks" ? `${rows[i].type === "ev" ? "a" : "checks"}:${rows[i].a.seq}` : `${rows[i].type}:${i}:${rows[i].step?.id ?? ""}`,
      (range) => rows.slice(range.start, range.end).map((r) => this.routeRow(t, r, gw, now)))
      .track_scroll(this.scroll).size_full()
      .on_item_click((key, cx) => {
        const [kind, x, y] = key.split(":");
        if (kind === "head") this.setStep(y);
        else if (kind === "reads") this.setFold("reads");
        else if (kind === "checks") { const n = Number(x); if (this.chkX.has(n)) this.chkX.delete(n); else this.chkX.add(n); this.rebuild(); }
        else if (kind === "a") {
          const a = this.m.bySeq.get(Number(x));
          if (a?.k === "A" && a.sub && this.fold.subs && this.f !== a.sub) { if (this.subX.has(a.sub)) this.subX.delete(a.sub); else this.subX.add(a.sub); this.rebuild(); }
          else if (a) this.openSheet(a, cx);
        }
        cx.notify();
      });
    return div().id("route-box").relative().w_full().flex_1().min_h(0).overflow_hidden()
      .on_scroll_wheel((_e, cx) => {
        const o = this.scroll.offset(), v = this.scroll.viewport_size(), c = this.scroll.content_size();
        this.stick = o.y + v.height >= c.height - 30;
      })
      .child(list).child(Scrollbar.vertical("route").absolute().inset_0());
  }

  // ---- full diff of one action or one file

  rel(path) {
    const r = this.repoOf(path)?.root ?? this.m?.d.cwd;
    return r && path?.startsWith(`${r}/`) ? path.slice(r.length + 1) : path ?? "";
  }

  repoOf(path) {
    return (this.m?.d.git ?? []).find((r) => path?.startsWith(`${r.root}/`)) ?? null;
  }

  gitFile(path) {
    return this.repoOf(path)?.files.find((f) => f.path === path) ?? null;
  }

  // Every file an agent of this plan wrote: edits and writes by each session on the plan and their subagents.
  planOutput() {
    return [...new Set((this.m?.actions ?? []).filter((a) => (a.k === "E" || a.k === "W") && a.path).map((a) => a.path))];
  }

  gitFiles(repos) {
    const g = this.m?.d.git ?? [];
    return repos ? g.length > 0 : g.flatMap((r) => r.files);
  }

  setScope(v) {
    this.scope = v;
    try { localStorage.setItem(`${MOD}.scope`, v); } catch {}
  }

  scopeBar(t) {
    const n = this.gitFiles().length;
    return this.seg(t, "scope", [{ id: "all", label: `This plan · ${this.planOutput().length}` }, { id: "git", label: this.gitFiles(true) ? `Git · ${n}` : "Git" }],
      this.scope === "git" ? "git" : "all", (v) => this.setScope(v));
  }



  loadDiff(cx) {
    const want = this.diff;
    want.loading = true;
    want.view = null;
    this.diffScroll = VirtualListScrollHandle.new();
    const call = (args) => helper(args, 15000);
    const one = async (a) => {
      const g = this.m.agents[a.a];
      if (!g?.file || !a.tid) return { empty: "This action has no transcript record." };
      const d = await call(["diff", g.file, a.tid]);
      if (d.state !== "ok") return { empty: "The transcript has no record of this action." };
      const empty = a.st === "run" ? "The action is still running." : a.k === "$" ? "No output." : "No changes.";
      return { hunks: d.hunks, out: d.out, more: d.more, add: d.add, del: d.del, empty };
    };
    cx.spawn(async (cx) => {
      let groups = [], add = 0, del = 0, error = null;
      try {
        if (want.kind === "action" || want.src === "edit") {
          const g = await one(want.a);
          groups = [g];
          add = g.add ?? 0; del = g.del ?? 0;
        } else if (want.src === "git") {
          const repo = this.repoOf(want.path);
          const root = repo?.root ?? this.m.d.cwd, base = this.baseFor(root);
          const d = await call(["filediff", root, want.path, ...(base ? ["--base", base] : [])]);
          want.git = d.git ?? (d.state === "no-git" || d.state === "outside" ? d.state : null);
          want.baseRef = d.baseRef ?? repo?.baseRef ?? null;
          const why = { "no-git": "This file is not in a git repo.", outside: "This file is outside the repo of the session.", missing: "The file is not on disk." }[d.state];
          groups = [{ hunks: d.hunks, empty: why ?? (d.git === "ignored" ? "Git does not track this file." : `No change in this file since ${want.baseRef || "the last commit"}.`) }];
          add = d.add ?? 0; del = d.del ?? 0;
        } else {
          const acts = this.m.actions.filter((a) => a.path === want.path && (a.k === "E" || a.k === "W") && shown(this.m, a, this.f));
          const res = await Promise.all(acts.map(one));
          groups = acts.map((a, i) => ({ ...res[i], title: a.lid, color: this.m.agents[a.a]?.color, verb: VERB[a.k], step: a.step, sub: `${a.s === "0" ? "No step" : `Step ${a.s} · ${a.step.title}`}${a.st === "run" ? " · running" : ""}`, st: a.st }));
          for (const g of res) { add += g.add ?? 0; del += g.del ?? 0; }
          if (!groups.length) groups = [{ empty: "No agent changed this file." }];
        }
      } catch (e) {
        error = String(e?.message ?? e);
      }
      if (this.diff !== want) return;
      // A file git cannot show (ignored, in no repo, outside the session's repo): Git is off and the
      // sheet shows the agent edits. One rule for the panel and the wide tab.
      if (["ignored", "no-git", "outside"].includes(want.git) && want.src === "git" && this.sheet?.kind === "file") {
        this.sheet.ignored = want.git;
        this.sheet.src = this.sheet.seq != null ? "edit" : "edits";
        this.loadSheet(cx);
        return;
      }
      want.loading = false;
      want.error = error;
      want.view = diffRows(groups);
      want.add = add;
      want.del = del;
      cx.notify();
    });
  }

  diffRow(t, r, nw) {
    if (r.type === "title") {
      const s = r.step;
      return h_flex().w_full().h(DROW.title).px(10).gap(7).items_center().border_b(1).border_color(t.border).when(Boolean(s), (el) => el.bg(tint(s.color, "1c")))
        .when(Boolean(s), (el) => el.child(this.badge(s, 16)))
        .child(div().flex_none().font_family(MONO).font_weight(600).text_size(TYPE.body).text_color(r.st === "fail" ? RED : ink(r.color) ?? t.foreground).child(r.text))
        .when(Boolean(r.verb), (el) => el.child(div().flex_none().text_size(TYPE.label).font_weight(600).text_color(t.foreground).child(r.verb)))
        .child(div().flex_1().min_w(0).truncate().text_size(TYPE.label).font_weight(s ? 600 : 400).text_color(s && s.id !== "0" ? ink(s.color) : t.muted).child(r.sub));
    }
    if (r.type === "hunk") return div().w_full().h(DROW.hunk).px(10).flex().items_center().bg(tint(t.hover, "66")).font_family(MONO).text_size(TYPE.id).text_color(t.muted).child(r.text);
    if (r.type === "empty") return div().h(DROW.empty).px(10).flex().items_center().text_size(TYPE.body).text_color(t.muted).child(r.text);
    const c = r.s === "+" ? OK : r.s === "-" ? RED : null;
    return h_flex().h(DROW.line).w_full().font_family("JetBrains Mono NL").text_size(TYPE.diff).when(Boolean(c), (el) => el.bg(c + LINE_BG))
      .child(div().w(nw).flex_none().text_right().pr(6).text_color(t.dim).text_size(TYPE.micro).child(r.o))
      .child(div().w(nw).flex_none().text_right().pr(6).text_color(t.dim).text_size(TYPE.micro).child(r.n))
      .child(div().w(14).flex_none().text_color(c ?? t.dim).child(r.s === "+" ? "+" : r.s === "-" ? "−" : ""))
      .child(div().flex_1().whitespace_nowrap().pr(8).text_color(r.note ? t.dim : r.out && /FAIL|error/i.test(r.text) ? FAIL_TEXT : t.foreground).child(r.text || " "));
  }

  // ---- sheets: action, file (Git, This edit, All agent edits) and Changes

  // The base branch for each repo root is in shared(), so the panel copy and the wide tab copy agree
  // (localStorage is separate for each set of props).
  baseFor(root) {
    if (root in this.viewBases) return this.viewBases[root] || null;
    return this.defaultBase(root);
  }

  defaultBase(root) {
    return (shared(`${MOD}.bases`) ?? {})[root] ?? null;
  }

  setBase(root, ref) {
    if (ref === (this.defaultBase(root) ?? "")) delete this.viewBases[root];
    else this.viewBases[root] = ref;
    this.reloadBase();
  }

  saveDefault(root, ref) {
    const all = { ...(shared(`${MOD}.bases`) ?? {}) };
    if (ref) all[root] = ref;
    else delete all[root];
    setShared(`${MOD}.bases`, all);
    delete this.viewBases[root];
    this.reloadBase();
  }

  reloadBase() {
    this.feed.key = "";
    this.wake?.();
  }

  closeSheet() {
    this.sheet = null;
    this.diff = null;
    this.baseMenu = false;
  }

  sheetFor(a, cx) {
    if (a.k === "E" || a.k === "W") this.sheet = { kind: "file", path: a.path, seq: a.seq, src: "git" };
    else this.sheet = { kind: "action", seq: a.seq };
    this.baseMenu = false;
    this.loadSheet(cx);
  }

  fileSheet(path, cx, src = "git") {
    this.sheet = { kind: "file", path, seq: null, src, from: "changes" };
    this.baseMenu = false;
    this.loadSheet(cx);
  }

  loadSheet(cx) {
    const sh = this.sheet;
    if (!sh || sh.kind === "changes" || sh.kind === "plan") { this.diff = null; return; }
    const a = sh.seq != null ? this.m.bySeq.get(sh.seq) : null;
    if (sh.kind === "action") {
      if (a && (a.k === "$" || a.k === "O")) { this.diff = { kind: "action", a, path: a.path, src: "action" }; this.loadDiff(cx); }
      else this.diff = null;
      return;
    }
    this.diff = { kind: "file", a, path: sh.path, src: sh.src };
    this.loadDiff(cx);
  }

  loadBranches(root, cx) {
    this.branches ??= {};
    if (this.branches[root]) return;
    this.branches[root] = { loading: true, local: [], origin: [] };
    cx.spawn(async (cx) => {
      try {
        this.branches[root] = await helper(["branches", root], 10000);
      } catch (e) {
        this.branches[root] = { error: String(e?.message ?? e), local: [], origin: [] };
      }
      cx.notify();
    });
  }

  baseRefOf(root) {
    const repo = (this.m.d.git ?? []).find((r) => r.root === root);
    return this.baseFor(root) ?? (this.isAuto(root) ? repo?.default : repo?.baseRef) ?? repo?.baseRef ?? "HEAD";
  }

  isAuto(root) {
    return !this.baseFor(root);
  }

  setBaseMenu(open, root, cx) {
    this.baseMenu = open;
    if (open) {
      this.baseRoot = root;
      this.baseRemote = this.baseRefOf(root).startsWith("origin/") ? "origin" : "local";
      this.loadBranches(root, cx);
      // The search field takes the keyboard once it is drawn: focusing it before that closed the picker.
      cx.timer.after(30, () => { if (this.baseMenu) this.branchQuery.focus(); });
    } else this.branchQuery.set_value("");
    cx.notify();
  }

  branchMatches() {
    const b = this.branches?.[this.baseRoot];
    const repo = (this.m?.d.git ?? []).find((r) => r.root === this.baseRoot);
    // The "Current branch" row stands for these two, so the list leaves them out.
    const skip = new Set([repo?.default, repo?.branch].filter(Boolean));
    const list = (b ? ((this.baseRemote ?? "local") === "origin" ? b.origin : b.local) : []).filter((r) => !skip.has(r));
    const q = this.branchQuery.value().trim().toLowerCase();
    return q ? list.filter((r) => r.toLowerCase().includes(q)) : list;
  }

  pickBase(root, ref, cx) {
    this.setBase(root, ref);
    this.setBaseMenu(false, root, cx);
    if (this.sheet?.kind === "file") { this.sheet.src = this.sheet.ignored ? this.sheet.src : "git"; this.loadSheet(cx); }
  }

  // The "since main ▾" button and its branch picker: a popover anchored to the button, as GitHub has.
  baseChip(t, root) {
    const ref = this.baseRefOf(root);
    const label = h_flex().gap(6).items_center().child(div().font_family(MONO).font_weight(400).text_size(TYPE.mono).child(ref))
      .when(this.isAuto(root), (el) => el.child(div().px(4).rounded(4).border(1).border_color(t.input ?? t.border).text_size(TYPE.micro).text_color(t.muted).child("current")));
    const trigger = this.button(t, `base-${root}`, label,
      { icon: "branch", chev: "▾", on: this.baseMenu, tip: "Branch to compare with" });
    return Popover.new(`base-pop-${root}`).trigger(trigger).open(this.baseMenu)
      .on_open_change((open, cx) => this.setBaseMenu(open, root, cx))
      .when(this.baseMenu, (el) => el.content(this.baseMenuView(t, root)));
  }

  baseMenuView(t, root) {
    const b = this.branches?.[root];
    const origin = (this.baseRemote ?? "local") === "origin";
    const cur = this.baseRefOf(root);
    const all = b ? (origin ? b.origin : b.local) : [];
    const list = this.branchMatches();
    const auto = this.isAuto(root);
    const saved = this.defaultBase(root);
    const repoName = root.split("/").pop();
    const current = (this.m.d.git ?? []).find((r) => r.root === root)?.default;
    const tag = (text, strong) => div().flex_none().px(6).rounded(5).text_size(TYPE.micro).text_color(strong ? t.foreground : t.muted).when(strong, (el) => el.bg(t.selected)).child(text);
    const row = (ref) => h_flex().id(`bl-${ref}`).h(26).flex_none().px(8).gap(8).items_center().rounded(5).cursor_pointer()
      .when(ref === cur && !auto, (el) => el.bg(t.selected))
      .hover((x) => x.bg(t.hover)).on_click((_e, cx) => this.pickBase(root, ref, cx))
      .child(div().w(12).flex_none().text_size(TYPE.label).text_color(t.foreground).child(ref === cur && !auto ? "✓" : ""))
      .child(div().flex_1().min_w(0).truncate().font_family(MONO).text_size(TYPE.mono).text_color(t.foreground).child(ref))
      .when(ref === saved, (el) => el.child(tag(`default for ${repoName}`, true)))
      .when(ref === cur && !auto && ref !== saved, (el) => el.child(div().id(`mk-${ref}`).flex_none().px(6).rounded(5).border(1).border_color(t.input ?? t.border)
        .text_size(TYPE.micro).text_color(t.muted).cursor_pointer().hover((x) => x.text_color(t.foreground).border_color(t.dim))
        .tooltip(`Save ${ref} as the base for ${repoName}`).on_click((_e, cx) => { this.saveDefault(root, ref); cx.notify(); }).child("Make default")));
    const autoRow = h_flex().id("bl-auto").h(26).flex_none().px(8).gap(8).items_center().rounded(5).cursor_pointer()
      .when(auto, (el) => el.bg(t.selected)).hover((x) => x.bg(t.hover)).on_click((_e, cx) => this.pickBase(root, "", cx))
      .child(div().w(12).flex_none().text_size(TYPE.label).text_color(t.foreground).child(auto ? "✓" : ""))
      .child(div().flex_none().text_size(TYPE.body).font_weight(500).text_color(t.foreground).child("Current branch"))
      .child(div().flex_1().min_w(0).truncate().font_family(MONO).text_size(TYPE.mono).text_color(t.muted).child(current ?? ""))
      .tooltip("The upstream of the branch you are on (or the branch itself when it has none): Git shows uncommitted work and commits not pushed yet.");
    const empty = !b || b.loading ? "Reading branches…" : b.error ? null : !all.length ? (origin ? "No origin branches." : "No local branches.") : !list.length ? (this.branchQuery.value().trim() ? "No branches match." : "No other branches.") : null;
    return v_flex().w(360).p(8).gap(6).rounded(8).border(1).border_color(t.border).bg(t.popover ?? t.surface ?? t.background).shadow_lg()
      .child(h_flex().gap(6).items_center()
        .child(div().flex_1().min_w(0).truncate().text_size(TYPE.label).text_color(t.muted).child(`Compare ${root.split("/").pop()} with`))
        .child(this.seg(t, "base", [{ id: "local", label: "Local" }, { id: "origin", label: "Origin" }], origin ? "origin" : "local", (v) => { this.baseRemote = v; })))
      .child(Input.new(this.branchQuery).h(28).px(8).rounded(6).border(1).border_color(t.input ?? t.border).bg(t.canvas ?? t.background).text_size(TYPE.body))
      .when(Boolean(b?.error), (el) => el.child(div().p(6).text_size(TYPE.body).text_color(RED).child(b.error)))
      .child(autoRow)
      .child(v_flex().id("base-list").h(208).flex_none().overflow_y_scrollbar()
        .when(Boolean(empty), (el) => el.child(div().p(8).text_size(TYPE.body).text_color(t.muted).child(empty)))
        .children(list.map(row)))
      .child(v_flex().gap(4).pt(6).border_t(1).border_color(t.border).px(2)
        .when(Boolean(saved), (el) => el.child(h_flex().gap(6).items_center().text_size(TYPE.micro).text_color(t.muted)
          .child(div().flex_1().min_w(0).truncate().child(`Default for ${repoName}: ${saved}`))
          .child(div().id("bl-clear").flex_none().cursor_pointer().text_color(t.muted).hover((x) => x.text_color(t.foreground))
            .on_click((_e, cx) => { this.saveDefault(root, null); cx.notify(); }).child("Clear default"))))
        .child(div().text_size(TYPE.micro).text_color(t.muted).child("A pick lasts for this view. Make default saves it for the repo.")));
  }

  sheetMeta(t, a) {
    return h_flex().gap(6).items_center()
      .child(this.letter(t, a.a, 11.5))
      .child(div().flex_1().min_w(0).truncate().text_size(TYPE.label).text_color(t.muted).child(`${VERB[a.k] ?? a.k} · ${a.s === "0" ? "no step" : `step ${a.s}`} · ${a.st === "run" ? "running" : a.st === "fail" ? "failed" : "done"}`))
      .when(a.s !== "0", (el) => el.child(this.button(t, `only-${a.s}`, `Only step ${a.s}`, { icon: "filter", tip: "Show only this step in the log",
        click: (_e, cx) => { this.closeSheet(); this.step = a.s; this.rebuild(); cx.notify(); } })));
  }

  closeBtn(t) {
    return this.ghost(t, "sheet-close", ["✕"], "Close", (_e, cx) => { this.closeSheet(); cx.notify(); });
  }

  diffBody(t) {
    const d = this.diff;
    if (!d || d.loading || !d.view) return div().p(16).text_size(TYPE.body).text_color(t.muted).child("Reading the diff…");
    if (d.error) return v_flex().p(16).gap(6).child(div().text_size(TYPE.title).font_weight(600).child("Could not read the diff")).child(div().text_size(TYPE.body).text_color(t.muted).child(d.error));
    const { rows, digits } = d.view;
    const nw = 12 + digits * 7.5;
    const longest = rows.reduce((n, r) => Math.max(n, r.type === "line" ? r.text.length : 0), 0);
    const list = v_virtual_list("diff-rows", rows.length, rows.map((r) => DROW[r.type]), (i) => `r${i}`,
      (range) => rows.slice(range.start, range.end).map((r) => this.diffRow(t, r, nw)))
      .track_scroll(this.diffScroll).size_full();
    return div().relative().w_full().flex_1().min_h(0)
      .child(div().id("diff-x").size_full().overflow_x_scrollbar()
        .child(div().w_full().min_w(Math.max(300, 2 * nw + 30 + longest * 7)).h_full().child(list)))
      .child(Scrollbar.vertical("diff-rows").viewport_from_layout().absolute().inset_0());
  }

  sheetView(t) {
    const sh = this.sheet, m = this.m;
    const box = v_flex().id("sheet").size_full().min_h(0).bg(t.surface ?? t.background);
    if (sh.kind === "changes") return this.changesView(t, box);
    if (sh.kind === "plan") return this.planView(t, box);
    const a = sh.seq != null ? m.bySeq.get(sh.seq) : null;
    if (sh.kind === "file") {
      const p = sh.path, repo = this.repoOf(p), gf = this.gitFile(p), d = this.diff;
      const root = repo?.root ?? m.d.cwd;
      const untracked = Boolean(sh.ignored) || gf?.st === "?" || (sh.src === "git" && d?.git === "untracked");
      const srcs = [["git", "Git"], ...(a ? [["edit", "This edit"]] : []), ["edits", "All agent edits"]];
      const seg = this.seg(t, "src", srcs.map(([k, l]) => ({ id: k, label: l, off: k === "git" && sh.ignored ? "Git does not track this file" : null })), sh.src,
        (v, cx) => { sh.src = v; this.baseMenu = false; this.loadSheet(cx); });
      const rel = this.rel(p), dir = rel.includes("/") ? rel.slice(0, rel.lastIndexOf("/")) : "";
      const head = v_flex().px(10).pt(8).pb(6).gap(6).border_b(1).border_color(t.border).flex_none()
        .child(h_flex().gap(8).items_center()
          .child(a ? div().flex_none().font_family(MONO).font_weight(600).text_size(TYPE.mono).text_color(ink(m.agents[a.a]?.color) ?? t.muted).child(a.lid)
            : this.button(t, "sheet-back", "‹ Changes", { tip: "Back to the changed files", click: (_e, cx) => { this.sheet = { kind: "changes" }; this.diff = null; this.baseMenu = false; cx.notify(); } }))
          .child(h_flex().id("sheet-path").flex_1().min_w(0).gap(6).items_center().tooltip(rel)
            .when(Boolean(gf), (el) => el.child(div().flex_none().font_family(MONO).font_weight(700).text_size(TYPE.label).text_color(t.muted).child(gf.st)))
            .child(div().flex_none().font_family(MONO).font_weight(600).text_size(TYPE.monoStrong).text_color(t.foreground).child(rel.split("/").pop()))
            .child(div().flex_1().min_w(0).truncate().font_family(MONO).text_size(TYPE.label).text_color(t.muted).child(dir)))
          .when(Boolean(d?.view) && (d.add || d.del), (el) => el.child(this.nums(t, d.add, d.del)))
          .child(this.closeBtn(t)))
        .when(Boolean(a), (el) => el.child(this.sheetMeta(t, a)))
        .child(h_flex().gap(6).items_center().flex_wrap().child(seg)
          .when(sh.src === "git", (el) => el.child(div().text_size(TYPE.label).text_color(t.muted).child("since")).child(this.baseChip(t, root)))
          .when(untracked, (el) => el.child(div().text_size(TYPE.label).text_color(ATTN).child("This file is not tracked by git"))));
      return box.child(head)
        .child(this.diffBody(t));
    }
    if (!a) return box.child(div().p(16).text_size(TYPE.body).text_color(t.muted).child("This action is gone."));
    const what = a.k === "A" && a.sub ? m.agents[a.sub]?.desc ?? a.t : a.path ? this.rel(a.path) : a.t;
    const head = v_flex().px(10).pt(8).pb(6).gap(6).border_b(1).border_color(t.border).flex_none()
      .child(h_flex().gap(8).items_center()
        .child(div().flex_none().font_family(MONO).font_weight(600).text_size(TYPE.mono).text_color(ink(m.agents[a.a]?.color) ?? t.muted).child(a.lid))
        .child(div().id("sheet-what").flex_1().min_w(0).truncate().text_size(TYPE.title).text_color(t.foreground).when(a.k === "$", (el) => el.font_family(MONO).text_size(TYPE.mono)).tooltip(what).child(what))
        .when(a.k === "$", (el) => el.child(this.pill(t, a.st === "fail" ? "fail" : a.st === "run" ? "run" : "ok")))
        .child(this.closeBtn(t)))
      .child(this.sheetMeta(t, a));
    if (a.k === "A" && a.sub) {
      const kids = m.actions.filter((x) => x.a === a.sub);
      return box.child(head).child(v_flex().id("sheet-kids").flex_1().min_h(0).overflow_y_scrollbar().py(4).children(kids.map((x) =>
        h_flex().id(`kid-${x.seq}`).h(26).px(10).gap(6).items_center().cursor_pointer().hover((el) => el.bg(t.hover))
          .on_click((_e, cx) => { this.sheetFor(x, cx); cx.notify(); })
          .child(div().w(34).flex_none().font_family(MONO).font_weight(600).text_size(TYPE.id).text_color(ink(m.agents[x.a]?.color) ?? t.muted).child(x.lid))
          .child(div().w(38).flex_none().text_size(TYPE.label).text_color(t.muted).child(VERB[x.k] ?? x.k))
          .child(div().flex_1().min_w(0).truncate().text_size(TYPE.body).when(x.k === "$", (el) => el.font_family(MONO).text_size(TYPE.mono)).child(x.k === "$" ? x.t : label(x)))
          .child(this.rightCol(this.rowRight(t, x))))));
    }
    if (a.k === "$" || a.k === "O") return box.child(head).child(this.diffBody(t));
    return box.child(head).child(div().p(16).text_size(TYPE.body).text_color(t.muted).child(a.k === "R" || a.k === "?" ? "A read changes nothing." : "No details for this action."));
  }

  changesView(t, box) {
    const m = this.m, git = this.scope === "git";
    const touched = new Map();
    for (const a of m.actions) if ((a.k === "E" || a.k === "W") && a.path && (!this.step || a.s === this.step) && shown(m, a, this.f)) {
      const f = touched.get(a.path) ?? { path: a.path, add: 0, del: 0, acts: [] };
      f.add += a.add; f.del += a.del; f.acts.push(a);
      touched.set(a.path, f);
    }
    const gitList = this.gitFiles();
    const paths = git ? gitList.map((g) => g.path) : [...touched.keys()];
    const repos = m.d.git ?? [];
    const row = (p) => {
      const gf = this.gitFile(p), f = touched.get(p) ?? { add: 0, del: 0, acts: m.actions.filter((a) => a.path === p && (a.k === "E" || a.k === "W")) };
      const add = git && gf ? gf.add : f.add, del = git && gf ? gf.del : f.del;
      const who = [...new Set(f.acts.map((a) => a.a))];
      const rel = this.rel(p), repo = repos.length > 1 ? this.repoOf(p)?.root.split("/").pop() : null;
      return h_flex().id(`cf-${p}`).h(38).px(10).gap(8).items_center().cursor_pointer().border_b(1).border_color(t.border).hover((x) => x.bg(t.hover))
        .on_click((_e, cx) => { this.fileSheet(p, cx, git ? "git" : "edits"); cx.notify(); })
        .child(div().w(12).flex_none().font_family(MONO).font_weight(700).text_size(TYPE.label).text_color(t.muted).child(gf?.st ?? ""))
        .child(v_flex().id(`cfn-${p}`).flex_1().min_w(0).tooltip(repo ? `${repo}: ${rel}` : rel)
          .child(div().truncate().font_family(MONO).text_size(TYPE.body).text_color(t.foreground).child(rel.split("/").pop()))
          .child(div().truncate().font_family(MONO).text_size(TYPE.id).text_color(t.muted).child(`${repo ? `${repo}: ` : ""}${rel.includes("/") ? rel.slice(0, rel.lastIndexOf("/")) : "."}`)))
        .when(f.acts.some((a) => a.st === "run"), (el) => el.child(this.pill(t, "run")))
        .child(h_flex().flex_none().gap(4).when(!who.length, (el) => el.child(div().text_size(TYPE.micro).text_color(t.muted).child("no agent"))).children(who.map((k) => this.letter(t, k, 11))))
        .child(this.nums(t, add, del))
        .child(div().flex_none().text_size(TYPE.body).text_color(t.muted).child("›"));
    };
    const root = repos[0]?.root;
    const head = v_flex().px(10).pt(8).pb(6).gap(6).border_b(1).border_color(t.border).flex_none()
      .child(h_flex().gap(8).items_center().child(div().flex_1().text_size(TYPE.title).font_weight(600).text_color(t.foreground).child("Changes")).child(this.closeBtn(t)))
      .child(h_flex().gap(6).items_center().flex_wrap()
        .child(this.seg(t, "scope", [{ id: "all", label: `This plan ${this.planOutput().length}` }, { id: "git", label: `Git ${gitList.length}` }], git ? "git" : "all",
          (v) => { this.setScope(v); this.baseMenu = false; }))
        .when(git && Boolean(root), (el) => el.child(div().text_size(TYPE.label).text_color(t.muted).child("since")).child(this.baseChip(t, root)))
        .when(!git, (el) => el.child(div().text_size(TYPE.label).text_color(t.muted).child(this.step || this.f ? "what the filter's agents wrote" : "what this plan's agents wrote"))));
    const empty = !git ? "No agent of this plan has written a file yet." : !repos.length ? "The session folder is not a git repo." : "Git reports no changes.";
    return box.child(head)
      .child(v_flex().id("changes-list").flex_1().min_h(0).overflow_y_scrollbar()
        .when(!paths.length, (el) => el.child(div().p(16).text_size(TYPE.body).text_color(t.muted).child(empty)))
        .children(paths.slice(0, 300).map(row)));
  }


  // ---- states without a graph

  notice(t) {
    const d = this.feed.data;
    let title = "Reading the session…", body = null;
    if (this.feed.error && !d) [title, body] = ["Could not read the session", this.feed.error];
    else if (!this.feed.address) [title, body] = ["No terminal yet", "Click a terminal that runs Claude Code. This view follows it."];
    else if (d?.state === "no-claude" || d?.state === "no-terminal") [title, body] = ["No Claude Code session here", "The focused terminal does not run Claude Code."];
    else if (d?.state === "no-transcript") [title, body] = ["No transcript yet", "The session has not written its transcript."];
    else if (d?.state === "no-plan") [title, body] = ["No plan in this session", "Work with more than 2 steps needs a plan: /plan in Claude Code, or /opsx:propose in a repo with openspec. Edits wait for a step line when the gate hook is on."];
    return v_flex().id("notice").p(16).gap(6)
      .child(div().text_size(TYPE.title).font_weight(600).text_color(t.foreground).child(title))
      .when(Boolean(body), (el) => el.child(div().text_size(TYPE.body).text_color(t.muted).child(body)));
  }

  render() {
    const t = theme();
    setTone(t);
    if (this.feed.target() !== this.shownAt || this.feed.moved() || (this.paused && hwin()?.visible !== false)) this.wake?.();
    const wide = this.isWide();
    const now = Date.now();
    const root = v_flex().id("root").size_full().min_h(0).bg(t.background).text_color(t.foreground)
      .on_size_change((size, cx) => {
        // Sizes come in window px; the layout uses px at zoom 1.
        const z = settings()?.zoom || 1, w = size.width / z, h = size.height / z;
        if (w === this.size?.width && h === this.size?.height) return;
        this.size = { width: w, height: h };
        cx.notify();
      });
    if (!this.m) return root.child(this.notice(t));
    if (wide) {
      root.child(this.titleBar(t));
      const ins = this.sheet ? this.sheetView(t)
        : v_flex().size_full().p(24).gap(10).bg(t.surface ?? t.background).text_size(TYPE.body).text_color(t.muted)
          .child(div().child("Click an action in the log or on a lane to see its diff or its output here."))
          .child(div().child("The Changes button (the file icon with a count) lists the changed files."))
          .child(div().child("\"Plan\" in the title bar opens the plan."));
      if (this.full === "code") {
        // An open file or action shows as a right column, so no card is hidden under it.
        const cw = Math.max(420, (this.size?.width ?? 1200) * 0.45);
        return root.child(h_flex().flex_1().min_h(0).w_full()
          .child(div().flex_1().min_w(0).h_full().child(codeView(this, t, now)))
          .when(Boolean(this.sheet), (el) => el.child(div().w(cw).flex_none().h_full().border_l(1).border_color(t.border).child(ins))));
      }
      const H = Math.max(140, Math.min(300, ((this.size?.height ?? 800) - 34) * 0.4));
      return root.child(lanesView(this, t, now, H))
        .child(h_flex().flex_1().min_h(0)
          .child(v_flex().w(470).flex_none().h_full().border_r(1).border_color(t.border)
            .child(this.filterBar(t, true)).when(this.menu, (el) => el.child(this.filterMenu(t))).child(this.routeLog(t, now)))
          .child(div().flex_1().min_w(0).h_full().child(ins)));
    }
    root.child(this.panelTop(t, false));
    if (!this.sheet) return root.child(this.routeLog(t, now));
    const h = Math.max(260, ((this.size?.height ?? 700) - 120) * 0.64);
    return root.child(this.routeLog(t, now))
      .child(div().h(h).flex_none().border_t(1).border_color(t.border).rounded_t(12).overflow_hidden()
        .child(v_flex().size_full().child(div().h(10).flex_none().flex().items_center().justify_center().child(div().w(36).h(4).rounded(4).bg(t.border)))
          .child(div().flex_1().min_h(0).child(this.sheetView(t)))));
  }
}
