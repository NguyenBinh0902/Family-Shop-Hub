// Entity view: one card per entity with its fields and invariants, and the
// relations between them.

import { svg, clip } from '../dom.js';

const W = 330;
const GAP_X = 120;
const GAP_Y = 60;
const PER_ROW = 3;

function cardHeight(e) {
  return 56 + (e.fields || []).length * 20 + ((e.invariants || []).length ? 26 + e.invariants.length * 18 : 0) + 10;
}

export function renderEntities(ctx) {
  const { model, state } = ctx;
  const root = svg('svg', { class: 'canvas' });
  const vp = svg('g', { class: 'viewport' });
  root.append(vp);
  if (!model.entities.length) {
    vp.append(svg('text', { x: 40, y: 60, class: 'empty', text: 'Luồng này chưa mô tả entity nào.' }));
    return { root, viewport: vp, locate: () => null, fit: { k: 1 } };
  }

  const boxes = new Map();
  let y = 30;
  for (let r = 0; r * PER_ROW < model.entities.length; r++) {
    const row = model.entities.slice(r * PER_ROW, r * PER_ROW + PER_ROW);
    const h = Math.max(...row.map(cardHeight));
    row.forEach((e, i) => boxes.set(e.name, { x: 30 + i * (W + GAP_X), y, w: W, h: cardHeight(e) }));
    y += h + GAP_Y;
  }

  for (const e of model.entities) {
    for (const rel of e.relations || []) {
      const a = boxes.get(e.name), b = boxes.get(rel.to);
      if (!a || !b) continue;
      const [x1, y1, x2, y2] = [a.x + a.w / 2, a.y + 22, b.x + b.w / 2, b.y + 22];
      const mx = (x1 + x2) / 2, my = (y1 + y2) / 2 - (y1 === y2 ? 40 : 0);
      vp.append(svg('path', { d: `M${x1},${y1} Q${mx},${my - (y1 === y2 ? 40 : 0)} ${x2},${y2}`, class: 'relation' }));
      const text = `${rel.kind}${rel.label ? ' · ' + clip(rel.label, 34) : ''}`;
      vp.append(svg('g', { class: 'relation-label', title: rel.label || '' },
        svg('rect', { x: mx - text.length * 3.2 - 6, y: my - 10, width: text.length * 6.4 + 12, height: 20, rx: 6 }),
        svg('text', { x: mx, y: my + 4, 'text-anchor': 'middle', text })));
    }
  }

  for (const e of model.entities) {
    const b = boxes.get(e.name);
    const classes = ['entity-card'];
    if (state.selected?.type === 'entity' && state.selected.id === e.name) classes.push('selected');
    if (state.search && !ctx.matchesEntity(e)) classes.push('faded');
    const g = svg('g', { class: classes.join(' '), 'data-hit': true, onclick: () => ctx.select({ type: 'entity', id: e.name }) },
      svg('rect', { x: b.x, y: b.y, width: b.w, height: b.h, rx: 10 }),
      svg('rect', { x: b.x, y: b.y, width: b.w, height: 40, rx: 10, class: 'entity-head' }),
      svg('text', { x: b.x + 14, y: b.y + 26, class: 'entity-name', text: e.name }),
      svg('text', { x: b.x + b.w - 12, y: b.y + 26, 'text-anchor': 'end', class: 'entity-symbol', text: clip((e.symbol || '').split('/').pop(), 30) }));
    let fy = b.y + 60;
    for (const f of e.fields || []) {
      g.append(svg('text', { x: b.x + 14, y: fy, class: 'field-name', title: f.meaning, text: clip(f.name, 18) }));
      g.append(svg('text', { x: b.x + 150, y: fy, class: 'field-type', title: f.meaning, text: clip(f.type || '', 24) }));
      fy += 20;
    }
    if ((e.invariants || []).length) {
      fy += 6;
      g.append(svg('text', { x: b.x + 14, y: fy, class: 'inv-head', text: 'Bất biến' }));
      for (const inv of e.invariants) {
        fy += 18;
        g.append(svg('text', { x: b.x + 14, y: fy, class: 'inv', title: inv.text, text: `${inv.rule ? '[' + inv.rule + '] ' : '• '}${clip(inv.text, 44)}` }));
      }
    }
    vp.append(g);
  }
  const locate = (name) => {
    const b = boxes.get(name);
    return b && [b.x + b.w / 2, b.y + b.h / 2];
  };
  return { root, viewport: vp, locate, fit: 'fit' };
}
