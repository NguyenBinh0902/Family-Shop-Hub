// Sequence view: one lifeline per participant, left to right in layer
// order, and one message per step from top to bottom.

import { svg, clip, markers } from '../dom.js';
import { layerColor, PATH_LABEL } from '../data.js';
import { columnLayout } from '../layout.js';

const LANE = 150;
const HEAD_W = 136;
const TOP = 90;
const ROW = 40;

export function renderSequence(ctx) {
  const { model, nodes, edges, steps, state } = ctx;
  const { ordered } = columnLayout(nodes, edges, model.flow.meta.contexts[0]);
  const lane = new Map(ordered.map((n, i) => [n.id, 80 + i * LANE]));
  const root = svg('svg', { class: 'canvas' }, markers());
  const vp = svg('g', { class: 'viewport' });
  root.append(vp);

  const rowY = steps.map((_, i) => TOP + 40 + i * ROW);
  const bottom = (rowY.at(-1) ?? TOP) + 50;

  // Transaction frames: each run of consecutive steps in one group.
  for (let i = 0; i < steps.length; ) {
    const g = steps[i].group;
    let j = i;
    while (j + 1 < steps.length && steps[j + 1].group === g) j++;
    if (g) {
      const xs = steps.slice(i, j + 1).flatMap((e) => [lane.get(e.from), lane.get(e.to)]);
      const x1 = Math.min(...xs) - 40, x2 = Math.max(...xs) + 40;
      const y1 = rowY[i] - 30, y2 = rowY[j] + 16;
      const label = model.groups.get(g)?.label || g;
      vp.append(svg('rect', { x: x1, y: y1, width: x2 - x1, height: y2 - y1, class: 'frame' }));
      vp.append(svg('rect', { x: x1, y: y1, width: label.length * 6.4 + 18, height: 18, class: 'frame-tab' }));
      vp.append(svg('text', { x: x1 + 8, y: y1 + 13, class: 'frame-label', text: label }));
    }
    i = j + 1;
  }

  for (const n of ordered) {
    const x = lane.get(n.id);
    const classes = ['participant', n.status];
    if (state.selected?.type === 'node' && state.selected.id === n.id) classes.push('selected');
    if (state.search && !ctx.matchesNode(n)) classes.push('faded');
    vp.append(svg('line', { x1: x, y1: 64, x2: x, y2: bottom, class: 'lifeline' }));
    vp.append(svg('g', { class: classes.join(' '), 'data-hit': true, onclick: () => ctx.select({ type: 'node', id: n.id }), title: `${n.label}\n${n.symbol || ''}` },
      svg('rect', { x: x - HEAD_W / 2, y: 20, width: HEAD_W, height: 44, rx: 8, class: 'box', style: `--layer:${layerColor(n)}` }),
      svg('rect', { x: x - HEAD_W / 2, y: 20, width: HEAD_W, height: 5, class: 'stripe', style: `fill:${layerColor(n)}` }),
      svg('text', { x, y: 48, 'text-anchor': 'middle', class: 'node-label', text: clip(n.label, 19) })));
  }

  steps.forEach((e, i) => {
    const x1 = lane.get(e.from), x2 = lane.get(e.to), y = rowY[i];
    const classes = ['message', e.path];
    let marker = e.path;
    const isCurrent = state.step === i || (state.selected?.type === 'edge' && state.selected.id === e.index);
    if (isCurrent) { classes.push('current'); marker = 'active'; }
    else if (state.step >= 0 && i > state.step) { classes.push('future'); marker = 'muted'; }
    else if (state.selected?.type === 'node' && e.from !== state.selected.id && e.to !== state.selected.id) classes.push('faded');
    const select = () => ctx.select({ type: 'edge', id: e.index });
    const g = svg('g', { class: classes.join(' '), 'data-hit': true, onclick: select, title: `${e.order}. ${e.label}${e.condition ? '\n' + e.condition : ''}` });
    if (x1 === x2) {
      g.append(svg('path', { d: `M${x1},${y - 8} h40 v16 h-38`, 'marker-end': `url(#arrow-${marker})` }));
    } else {
      g.append(svg('line', { x1, y1: y, x2: x2 + (x2 > x1 ? -3 : 3), y2: y, 'marker-end': `url(#arrow-${marker})` }));
    }
    const left = Math.min(x1, x2);
    g.append(svg('rect', { x: left, y: y - 22, width: Math.max(Math.abs(x2 - x1), 60), height: 30, class: 'hit' }));
    const text = `${e.order}. ${clip(e.label, Math.max(30, Math.abs(x2 - x1) / 5.6))}`;
    g.append(svg('text', { x: left + 6, y: y - 6, class: 'message-label', text }));
    if (e.path !== 'happy') {
      g.append(svg('text', { x: left + 6, y: y + 14, class: 'message-cond', text: `${PATH_LABEL[e.path]} [${clip(e.condition || '', 60)}]` }));
    }
    vp.append(g);
  });

  const locate = (id) => lane.has(id) && [lane.get(id), 200];
  return { root, viewport: vp, locate, fit: { k: 0.85 } };
}
