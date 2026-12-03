// Work Graph wide tab: Lanes (one lane per plan step, actions left to right in time order) above
// the log, and Code (the files the plan touched, by folder). The inspector sits beside both.

import { div, PathBuilder } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { shown, label, KIND, RED, RUN, OK, TEXT_ON_COLOR, TYPE, ink } from "./model.js";

const CLEAR = "#00000000";

const MONO = "Geist Mono";
const COLW = 26;

const base = (p) => String(p ?? "").split("/").pop();

function seg(x1, y1, x2, y2, color, width, dash) {
  let b = PathBuilder.stroke(width);
  if (dash) b = b.dash_array([4, 3]);
  b = b.move_to(x1, y1);
  if (y1 === y2) b = b.line_to(x2, y2);
  else { const m = (x1 + x2) / 2; b = b.cubic_bezier_to(x2, y2, m, y1, m, y2); }
  return { path: b.build(), color };
}

const LANE_LEFT = 290;

function laneHead(v, t, s, h, git) {
  const m = v.m, sel = v.step === s.id, live = v.stepLive(s.id, git);
  const own = m.actions.filter((a) => a.s === s.id && a.k !== "A");
  const ch = own.filter((a) => a.k === "E" || a.k === "W");
  const add = ch.reduce((n, a) => n + a.add, 0), del = ch.reduce((n, a) => n + a.del, 0);
  const key = `lane:${s.id}`, hot = live && v.hot === key;
  return h_flex().id(`lane-${s.id}`).w(LANE_LEFT).h(h).pl(sel ? 7 : 10).pr(10).gap(8).items_center().flex_none().cursor_pointer()
    .when(sel, (el) => el.bg(s.color + "24").border_l(3).border_color(s.color)).hover((x) => x.bg(t.hover)).on_hover(v.hover(key))
    .tooltip(s.id === "0" ? "No step" : `Step ${s.id} · ${s.title}`)
    .when(!live, (el) => el.opacity(0.3).cursor_default())
    .when(live, (el) => el.on_click((_e, cx) => { v.setStep(s.id); cx.notify(); }))
    .child(v.badge(s, Math.min(18, h - 6)))
    .child(div().flex_1().min_w(0).truncate().text_size(TYPE.body).text_color(s.state === "current" ? ink(s.color) : s.id === "0" ? t.muted : t.foreground).child(s.id === "0" ? "No step" : s.title))
    .when(hot, (el) => el.child(h_flex().w(84).flex_none().justify_end().child(v.hint(t, sel ? "show all" : "only this step", "filter"))))
    .when(!hot, (el) => el.child(h_flex().w(84).flex_none().justify_end().gap(4).font_family(MONO).text_size(TYPE.id).text_color(t.muted)
      .when(own.length > 0, (e2) => e2.child(div().child(String(own.length))))
      .when(add > 0 || del > 0, (e2) => e2.child(div().text_color(OK).child(`+${add}`)).when(del > 0, (e3) => e3.child(div().text_color(RED).child(`−${del}`))))));
}

// Lanes: one lane per step, time from left to right. Every action always shows; a filter dims the others.
function lanes(v, t, now, H) {
  const m = v.m;
  const W = Math.max(300, (v.size?.width ?? 900) - LANE_LEFT - 2);
  const n = m.steps.length;
  const TOP = 22;
  const LH = Math.max(18, Math.min(30, Math.floor((H - TOP - 4) / n)));
  const acts = m.actions;
  const git = v.gitSet();
  const on = (a) => (!v.step || a.s === v.step) && v.passes(a, git);
  const col = new Map(acts.map((a, i) => [a.seq, i]));
  const total = acts.length * COLW + 60;
  const maxPan = Math.max(0, total - W);
  if (v.pan === null || v.pan > maxPan || v.followLanes) v.pan = maxPan;
  const pan = v.pan;
  const X = (a) => 24 + col.get(a.seq) * COLW - pan;
  const laneY = (s) => TOP + s.idx * LH + LH / 2;
  const subs = Object.values(m.agents).filter((g) => g.kind === "sub");
  const slotOf = {};
  subs.forEach((g, i) => { slotOf[g.letter] = i % 2 ? 1 : -1; });
  const Y = (a) => {
    const g = m.agents[a.a];
    return g?.kind === "sub" ? laneY(a.step) + slotOf[a.a] * Math.min(8, LH / 3.4) : laneY(a.step);
  };
  const inView = (x) => x > -40 && x < W + 40;
  const paths = [];
  const els = [];
  const CH = TOP + n * LH + 4;
  for (const s of m.steps) els.push(div().absolute().left(0).top(TOP + s.idx * LH).w(W).h(LH).bg(v.step === s.id ? s.color + "24" : s.idx % 2 ? t.hover : CLEAR));
  for (const a of acts) {
    if (a.a !== "M" || !(a.lid === "#1" || Number(a.lid.slice(1)) % 5 === 0)) continue;
    const x = X(a);
    if (!inView(x)) continue;
    els.push(div().absolute().left(x - 20).top(4).w(40).text_center().text_size(TYPE.micro).font_family(MONO).text_color(t.dim).child(a.lid));
  }
  const backAt = new Map(m.backs.map((b) => [b.at, b]));
  const retAt = new Set(m.backs.filter((b) => b.ret).map((b) => b.ret));
  for (const k of m.d.order) {
    const g = m.agents[k];
    if (!g || g.kind !== "session") continue;
    const mine = acts.filter((a) => a.a === k);
    for (let i = 1; i < mine.length; i++) {
      const A = mine[i - 1], B = mine[i];
      const x1 = X(A), x2 = X(B);
      if (!inView(x1) && !inView(x2) && !(x1 < 0 && x2 > W)) continue;
      const back = backAt.get(B.seq), ret = retAt.has(B.seq);
      paths.push(seg(x1, Y(A), x2, Y(B), back ? RED : k === "M" ? t.muted : g.color, back ? 2.5 : 1.6, ret));
    }
  }
  for (const g of subs) {
    const mine = acts.filter((a) => a.a === g.letter);
    if (!mine.length) continue;
    const par = acts.find((a) => a.seq === g.parentSeq);
    const chain = par ? [par, ...mine] : mine;
    for (let i = 1; i < chain.length; i++) {
      const x1 = X(chain[i - 1]), x2 = X(chain[i]);
      if (!inView(x1) && !inView(x2)) continue;
      paths.push(seg(x1, Y(chain[i - 1]), x2, Y(chain[i]), g.color, 1.4, false));
    }
    const back = g.end ? acts.find((a) => a.a === g.owner && a.at >= g.end) : null;
    if (back) {
      const l = mine[mine.length - 1], x1 = X(l), x2 = X(back);
      if (inView(x1) || inView(x2)) paths.push(seg(x1, Y(l), x2, Y(back), g.color, 1.4, true));
    }
  }
  for (const a of acts) {
    const x = X(a);
    if (!inView(x)) continue;
    const y = Y(a), g = m.agents[a.a], sub = g?.kind === "sub", read = a.k === "R" || a.k === "?";
    const c = a.st === "fail" ? RED : a.step.color;
    const r = read ? 5 : sub ? 7 : Math.min(10, LH / 2 - 2);
    const isLast = m.last[a.a] === a && (g?.live || a.st === "run");
    const sel = v.sheet?.seq === a.seq;
    const txt = a.a === "M" ? a.lid.slice(1) : a.lid;
    const dim = !on(a);
    if (sel) els.push(div().absolute().left(x - r - 4).top(y - r - 4).w(2 * r + 8).h(2 * r + 8).rounded(sub || a.a !== "M" ? 5 : 2 * r + 8).border(1.5).border_color(t.foreground));
    if (isLast) els.push(div().absolute().left(x - r - 4).top(y - r - 4).w(2 * r + 8).h(2 * r + 8).rounded(sub || a.a !== "M" ? 5 : 2 * r + 8).border(2).border_color(a.st === "run" ? RUN : c).loop("opacity", { from: 0.3, to: 1, period: 1300 }));
    els.push(div().id(`chip-${a.seq}`).absolute().left(x - r).top(y - r).w(2 * r).h(2 * r).rounded(sub || a.a !== "M" ? 3 : 2 * r)
      .bg(sub ? t.background : a.st === "fail" ? t.background : c + (read ? "40" : "66")).border(1.5).border_color(sub ? (a.st === "fail" ? RED : g.color) : a.a === "M" ? c : g?.color ?? c)
      .opacity(dim ? 0.22 : 1)
      .flex().items_center().justify_center().cursor_pointer().hover((x) => x.border_color(t.foreground))
      .tooltip(`${a.lid} · ${KIND[a.k] ?? a.k} · ${a.k === "A" && a.sub ? m.agents[a.sub]?.desc ?? a.t : a.t} · click to open`)
      .on_click((_e, cx) => { v.openSheet(a, cx); cx.notify(); })
      .when(!read && r >= 7, (el) => el.child(div().text_size(sub || txt.length > 2 ? 7.5 : 9).font_family(MONO).font_weight(600).text_color(sub ? ink(g.color) : t.foreground).child(txt))));
  }
  const lastA = acts[acts.length - 1];
  if (lastA) {
    const nx = X(lastA) + 18;
    if (inView(nx)) {
      paths.push({ path: PathBuilder.stroke(1.5).dash_array([3, 3]).move_to(nx, TOP - 4).line_to(nx, CH).build(), color: RUN });
      els.push(div().absolute().left(Math.min(nx + 4, W - 30)).top(TOP - 4).text_size(TYPE.micro).text_color(RUN).child("now"));
    }
  }
  const layer = (p) => window.paint_path(p.path, p.color).absolute().left(0).top(0).w(W).h(CH);
  const canvas = div().id("lanes-canvas").relative().w(W).h(CH).overflow_hidden()
    .on_scroll_wheel((e, cx) => {
      if (Math.abs(e.delta.y) > Math.abs(e.delta.x) && CH > H) return;
      const d = Math.abs(e.delta.x) > Math.abs(e.delta.y) ? e.delta.x : e.delta.y;
      v.pan = Math.max(0, Math.min(maxPan, v.pan - d));
      v.followLanes = v.pan >= maxPan - 1;
      cx.notify();
    })
    .children(els.slice(0, n)).children(paths.map(layer)).children(els.slice(n));
  const heads = v_flex().flex_none().pt(TOP).border_r(1).border_color(t.border).children(m.steps.map((s) => laneHead(v, t, s, LH, git)));
  return div().id("lanes").w_full().h(Math.min(H, CH)).flex_none().border_b(1).border_color(t.border).overflow_y_scrollbar()
    .child(h_flex().w_full().items_start().child(heads).child(canvas));
}

function folderOf(p, root) {
  const rel = root && p.startsWith(root + "/") ? p.slice(root.length + 1) : p;
  const parts = rel.split("/");
  return parts.length > 1 ? parts.slice(0, -1).join("/") : ".";
}

function code(v, t, now) {
  const m = v.m;
  const root = m.d.cwd;
  const files = new Map();
  for (const a of m.actions) {
    if (!a.path) continue;
    const f = files.get(a.path) ?? { path: a.path, acts: [] };
    f.acts.push(a);
    files.set(a.path, f);
  }
  const git = v.scope === "git";
  const list = git
    ? v.gitFiles().map((g) => files.get(g.path) ?? { path: g.path, acts: [] }).slice(0, 80)
    : [...files.values()].filter((f) => f.acts.some((a) => a.k === "E" || a.k === "W")).slice(-40);
  const many = (m.d.git ?? []).length > 1;
  const groups = new Map();
  for (const f of list) {
    const repo = v.repoOf(f.path);
    const d = (many && repo ? `${base(repo.root)}: ` : "") + folderOf(f.path, repo?.root ?? root);
    if (!groups.has(d)) groups.set(d, []);
    groups.get(d).push(f);
  }
  const lit = (f) => (!v.f && !v.kinds.size || f.acts.some((a) => v.passes(a))) && (!v.step || f.acts.some((a) => a.s === v.step));
  const card = (f) => {
    const on = lit(f);
    const steps = [...new Set(f.acts.map((a) => a.s))].map((id) => m.step(id));
    const who = [...new Set(f.acts.map((a) => a.a))];
    const changed = f.acts.some((a) => a.k === "E" || a.k === "W");
    const recent = f.acts.filter((a) => !v.f || shown(m, a, v.f)).slice(-3);
    const isNow = m.actions[m.actions.length - 1]?.path === f.path;
    const gf = v.gitFile(f.path);
    return v_flex().id(`card-${f.path}`).w(196).p(9).gap(6).rounded(8).bg(t.surface ?? t.background).opacity(on ? 1 : 0.32)
      .border(isNow || on ? 1.5 : 1).border_color(v.sheet?.path === f.path ? t.foreground : isNow ? RUN : on && v.step ? m.step(v.step).color : on && v.f ? m.agents[v.f]?.color ?? t.border : t.border)
      .when(!changed, (el) => el.border_dashed()).tooltip(`${f.path} · click to open its diff`).cursor_pointer().hover((x) => x.bg(t.hover).border_color(t.foreground))
      .on_click((_e, cx) => { v.fileSheet(f.path, cx); cx.notify(); })
      .child(h_flex().gap(6).items_center()
        .when(Boolean(gf), (el) => el.child(div().flex_none().font_family(MONO).font_weight(700).text_size(TYPE.label).text_color(RUN).child(gf.st)))
        .child(div().flex_1().min_w(0).truncate().text_size(TYPE.body).font_weight(600).text_color(f.acts.length ? t.foreground : t.muted).child(base(f.path)))
        .child(h_flex().gap(3).children(who.map((k) => v.letter(t, k, 10.5)))))
      .child(h_flex().gap(4).items_center()
        .when(!f.acts.length, (el) => el.child(div().text_size(TYPE.micro).text_color(t.muted).child("no agent")))
        .children(steps.map((s) => div().w(15).h(15).rounded(15).bg(s.color).flex().items_center().justify_center().text_size(TYPE.id).font_family(MONO).font_weight(700).text_color(TEXT_ON_COLOR).child(s.id)))
        .child(div().flex_1())
        .children(recent.map((a) => div().text_size(TYPE.id).font_family(MONO).text_color(ink(m.agents[a.a]?.color) ?? t.muted).child(a.lid))))
      .when(Boolean(gf) && (gf.add > 0 || gf.del > 0), (el) => el.child(h_flex().gap(6).text_size(TYPE.id).font_family(MONO)
        .child(div().text_color(OK).child(`+${gf.add}`)).child(div().text_color(RED).child(`−${gf.del}`)).child(div().text_color(t.muted).child(gf.dirty ? "uncommitted" : "committed"))));
  };
  const gitPaths = v.gitSet();
  const steps = v_flex().id("code-steps").w(240).flex_none().h_full().border_r(1).border_color(t.border).py(6)
    .children(m.steps.map((s) => h_flex().id(`cs-${s.id}`).h(30).px(10).gap(8).items_center().cursor_pointer()
      .when(v.step === s.id, (el) => el.bg(s.color + "24")).hover((x) => x.bg(t.hover)).on_hover(v.hover(`cs:${s.id}`))
      .when(!v.stepLive(s.id, gitPaths), (el) => el.opacity(0.3).cursor_default())
      .when(v.stepLive(s.id, gitPaths), (el) => el.on_click((_e, cx) => { v.setStep(s.id); cx.notify(); }))
      .child(v.badge(s, 18))
      .child(div().flex_1().min_w(0).truncate().text_size(TYPE.body).text_color(s.state === "todo" ? t.muted : t.foreground).child(s.id === "0" ? "No step" : s.title))
      .child(v.hot === `cs:${s.id}` && v.stepLive(s.id, gitPaths) ? v.hint(t, v.step === s.id ? "show all" : "only this step", "filter")
        : div().text_size(TYPE.label).text_color(t.muted).child(String(m.actions.filter((a) => a.s === s.id && v.passes(a, gitPaths)).length || "")))));
  const empty = git ? (v.gitFiles(true) ? "Git reports no changes." : "The session folder is not a git repo.") : "No agent of this plan has written a file yet.";
  const cols = h_flex().id("code-cols").flex_1().min_h(0).w_full().p(14).gap(18).flex_wrap().items_start().overflow_y_scrollbar()
    .children([...groups.entries()].map(([d, fs]) => v_flex().gap(10).flex_none()
      .child(div().text_size(TYPE.label).font_family(MONO).text_color(t.muted).child(d))
      .children(fs.map(card))));
  const main = v_flex().flex_1().min_w(0).h_full()
    .child(h_flex().px(14).pt(10).child(v.scopeBar(t)))
    .child(list.length ? cols : div().p(16).text_size(TYPE.body).text_color(t.muted).child(empty));
  return h_flex().size_full().child(steps).child(main);
}

export function lanesView(v, t, now, h) {
  if (v.pan === undefined) v.pan = null;
  if (v.followLanes === undefined) v.followLanes = true;
  return lanes(v, t, now, h);
}

export function codeView(v, t, now) {
  return code(v, t, now);
}
