// Flow view: the participants in layer columns and every step as a curve
// with its number. Replay lights the steps one by one.

import { svg, clip, markers } from '../dom.js';
import { layerColor, KIND_LABEL } from '../data.js';
import { columnLayout, edgeCurve, bezier, NODE_W, NODE_H } from '../layout.js';

export function renderFlow(ctx) {
  const { model, nodes, edges, steps, state } = ctx;
  const { columns, boxes } = columnLayout(nodes, edges, model.flow.meta.contexts[0]);
  const root = svg('svg', { class: 'canvas' }, markers());
  const vp = svg('g', { class: 'viewport' });
  root.append(vp);

  const height = Math.max(...[...boxes.values()].map((b) => b.y + b.h), 0) + 30;
  for (const c of columns) {
    vp.append(svg('rect', { x: c.x - 14, y: 10, width: NODE_W + 28, height, rx: 10, class: 'column' }));
    vp.append(svg('text', { x: c.x + NODE_W / 2, y: 34, class: 'column-label', 'text-anchor': 'middle', text: c.label }));
  }

  const current = state.step >= 0 ? steps[state.step] : null;
  const stepIndex = new Map(steps.map((e, i) => [e.index, i]));
  const selected = state.selected;
  const pairCount = new Map();
  const labels = svg('g');
  const lines = svg('g');

  for (const e of steps) {
    const a = boxes.get(e.from), b = boxes.get(e.to);
    const key = [e.from, e.to].sort().join('|');
    const k = pairCount.get(key) || 0;
    pairCount.set(key, k + 1);
    const bend = (k % 2 ? 1 : -1) * Math.ceil(k / 2) * 7;
    const p = edgeCurve(a, b, bend);
    const i = stepIndex.get(e.index);
    const classes = ['edge', e.path];
    let marker = e.path;
    if (current) {
      if (e === current) { classes.push('current'); marker = 'active'; }
      else if (i > state.step) { classes.push('future'); marker = 'muted'; }
    } else if (selected?.type === 'node') {
      if (e.from === selected.id || e.to === selected.id) classes.push('related');
      else { classes.push('faded'); marker = 'muted'; }
    } else if (selected?.type === 'edge' && selected.id === e.index) {
      classes.push('current'); marker = 'active';
    }
    const d = `M${p[0]} C${p[1]} ${p[2]} ${p[3]}`;
    const select = () => ctx.select({ type: 'edge', id: e.index });
    lines.append(svg('path', { d, class: classes.join(' '), 'marker-end': `url(#arrow-${marker})` }));
    lines.append(svg('path', { d, class: 'edge-hit', 'data-hit': true, onclick: select, title: `${e.order}. ${e.label}` }));
    const [mx, my] = bezier(p, 0.5 + (k % 3) * 0.08);
    const badge = svg('g', { class: `badge ${classes.slice(1).join(' ')}`, 'data-hit': true, onclick: select, title: `${e.order}. ${e.label}${e.condition ? ' — ' + e.condition : ''}` },
      svg('circle', { cx: mx, cy: my, r: 10 }),
      svg('text', { x: mx, y: my + 4, 'text-anchor': 'middle', text: e.order }));
    labels.append(badge);
    if (e === current || (selected?.type === 'edge' && selected.id === e.index)) {
      const text = clip(e.label, 60);
      const w = text.length * 6.6 + 16;
      labels.append(svg('g', { class: 'edge-label' },
        svg('rect', { x: mx + 14, y: my - 12, width: w, height: 24, rx: 6 }),
        svg('text', { x: mx + 22, y: my + 4, text })));
    }
  }
  vp.append(lines);

  const touched = current ? new Set([current.from, current.to]) : null;
  for (const n of nodes) {
    const b = boxes.get(n.id);
    const classes = ['node', n.status];
    if (touched?.has(n.id)) classes.push('current');
    if (selected?.type === 'node' && selected.id === n.id) classes.push('selected');
    if (state.search && !ctx.matchesNode(n)) classes.push('faded');
    vp.append(svg('g', { class: classes.join(' '), 'data-hit': true, onclick: () => ctx.select({ type: 'node', id: n.id }), title: `${n.label}\n${n.symbol || ''}` },
      svg('rect', { x: b.x, y: b.y, width: b.w, height: b.h, rx: 8, class: 'box', style: `--layer:${layerColor(n)}` }),
      svg('rect', { x: b.x, y: b.y, width: 5, height: b.h, rx: 2, class: 'stripe', style: `fill:${layerColor(n)}` }),
      svg('text', { x: b.x + 14, y: b.y + 19, class: 'node-label', text: clip(n.label, 24) }),
      svg('text', { x: b.x + 14, y: b.y + 35, class: 'node-kind', text: `${KIND_LABEL[n.kind]}${n.context ? ' · ' + n.context : ''}` })));
  }
  vp.append(labels);

  const locate = (id) => {
    const b = boxes.get(id);
    return b && [b.x + NODE_W / 2, b.y + NODE_H / 2];
  };
  return { root, viewport: vp, locate, fit: 'fit' };
}
