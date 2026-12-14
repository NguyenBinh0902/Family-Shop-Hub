// State view: the states of each entity in a row, transitions as arcs
// labelled "trigger [guard]".

import { svg, clip, markers } from '../dom.js';

export function renderStates(ctx) {
  const { model, state } = ctx;
  const root = svg('svg', { class: 'canvas' }, markers());
  const vp = svg('g', { class: 'viewport' });
  root.append(vp);
  if (!model.states.length) {
    vp.append(svg('text', { x: 40, y: 60, class: 'empty', text: 'Luồng này không có máy trạng thái.' }));
    return { root, viewport: vp, locate: () => null, fit: { k: 1 } };
  }
  const byEntity = new Map();
  for (const [i, t] of model.states.entries()) {
    if (!byEntity.has(t.entity)) byEntity.set(t.entity, []);
    byEntity.get(t.entity).push({ ...t, index: i });
  }
  let top = 40;
  for (const [entity, transitions] of byEntity) {
    const names = [];
    for (const t of transitions) for (const s of [t.from, t.to]) if (!names.includes(s)) names.push(s);
    const x = (s) => 120 + names.indexOf(s) * 260;
    const cy = top + 130;
    vp.append(svg('text', { x: 40, y: top, class: 'state-entity', text: entity }));
    transitions.forEach((t, k) => {
      const x1 = x(t.from), x2 = x(t.to);
      const forward = x2 >= x1;
      const lift = (forward ? -1 : 1) * (60 + (k % 3) * 22);
      const d = x1 === x2
        ? `M${x1 - 20},${cy - 28} C${x1 - 70},${cy - 120} ${x1 + 70},${cy - 120} ${x1 + 20},${cy - 28}`
        : `M${x1},${cy + (forward ? -26 : 26)} Q${(x1 + x2) / 2},${cy + lift * 2} ${x2},${cy + (forward ? -26 : 26)}`;
      const sel = state.selected?.type === 'state' && state.selected.id === t.index;
      vp.append(svg('path', { d, class: `transition${sel ? ' current' : ''}`, 'marker-end': `url(#arrow-${sel ? 'active' : 'happy'})` }));
      const lx = (x1 + x2) / 2, ly = cy + lift + (forward ? -4 : 14);
      const text = clip(`${t.trigger}${t.guard ? ' [' + t.guard + ']' : ''}`, 40);
      vp.append(svg('g', { class: 'state-label', 'data-hit': true, onclick: () => ctx.select({ type: 'state', id: t.index }) },
        svg('rect', { x: lx - text.length * 3.3 - 8, y: ly - 14, width: text.length * 6.6 + 16, height: 22, rx: 6 }),
        svg('text', { x: lx, y: ly + 1, 'text-anchor': 'middle', text })));
    });
    for (const s of names) {
      vp.append(svg('g', { class: 'state' },
        svg('ellipse', { cx: x(s), cy, rx: 80, ry: 26 }),
        svg('text', { x: x(s), y: cy + 5, 'text-anchor': 'middle', text: clip(s, 20) })));
    }
    top += 300;
  }
  return { root, viewport: vp, locate: () => null, fit: 'fit' };
}
