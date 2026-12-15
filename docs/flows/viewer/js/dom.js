// Small helpers to build DOM and SVG without innerHTML: every text from a
// flow goes through textContent, so a flow file cannot inject markup.

const SVG_NS = 'http://www.w3.org/2000/svg';

function build(el, attrs, children) {
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'text') el.textContent = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'title') {
      if (el instanceof SVGElement) el.append(svg('title', { text: v }));
      else el.title = v;
    } else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

/** html('div', {class: 'x', onclick: fn}, child, ...) */
export function html(tag, attrs, ...children) {
  return build(document.createElement(tag), attrs, children);
}

/** svg('rect', {x: 0, ...}, child, ...) */
export function svg(tag, attrs, ...children) {
  return build(document.createElementNS(SVG_NS, tag), attrs, children);
}

/** Shortens text to about max characters, for labels inside fixed boxes. */
export function clip(text, max) {
  return text.length > max ? text.slice(0, max - 1) + '…' : text;
}

/** Arrow markers, one per edge style, shared by the graph views. */
export function markers() {
  const defs = svg('defs');
  for (const [id, color] of [['happy', '#475569'], ['alt', '#ea580c'], ['error', '#dc2626'], ['active', '#0ea5e9'], ['muted', '#cbd5e1']]) {
    defs.append(svg('marker', { id: 'arrow-' + id, viewBox: '0 0 10 10', refX: 9, refY: 5, markerWidth: 7, markerHeight: 7, orient: 'auto-start-reverse' },
      svg('path', { d: 'M0,0 L10,5 L0,10 z', fill: color })));
  }
  return defs;
}

/**
 * Makes an SVG zoomable with the wheel and pannable by dragging the
 * background. view {x, y, k} is updated in place, so it survives re-renders.
 */
export function zoomable(root, viewport, view) {
  const apply = () => viewport.setAttribute('transform', `translate(${view.x},${view.y}) scale(${view.k})`);
  apply();
  root.addEventListener('wheel', (ev) => {
    ev.preventDefault();
    const r = root.getBoundingClientRect();
    const px = ev.clientX - r.left, py = ev.clientY - r.top;
    const k = Math.min(3, Math.max(0.15, view.k * (ev.deltaY < 0 ? 1.12 : 1 / 1.12)));
    view.x = px - ((px - view.x) * k) / view.k;
    view.y = py - ((py - view.y) * k) / view.k;
    view.k = k;
    apply();
  }, { passive: false });
  let drag = null;
  root.addEventListener('pointerdown', (ev) => {
    if (ev.target.closest('[data-hit]')) return;
    drag = { x: ev.clientX - view.x, y: ev.clientY - view.y };
    root.setPointerCapture(ev.pointerId);
    root.classList.add('dragging');
  });
  root.addEventListener('pointermove', (ev) => {
    if (!drag) return;
    view.x = ev.clientX - drag.x;
    view.y = ev.clientY - drag.y;
    apply();
  });
  const stop = () => { drag = null; root.classList.remove('dragging'); };
  root.addEventListener('pointerup', stop);
  root.addEventListener('pointercancel', stop);
  return apply;
}

/**
 * Scales the content of viewport to fit root, but never below minScale so
 * labels stay readable; content that is still too wide starts at the top
 * left and is reached by dragging.
 */
export function fit(root, viewport, view, minScale = 0.62, maxScale = 1.1) {
  const box = viewport.getBBox();
  const w = root.clientWidth, h = root.clientHeight;
  if (!box.width || !w) return;
  view.k = Math.max(minScale, Math.min(maxScale, (w - 40) / box.width, (h - 40) / box.height));
  const cw = box.width * view.k, ch = box.height * view.k;
  view.x = (cw < w ? (w - cw) / 2 : 16) - box.x * view.k;
  view.y = (ch < h ? (h - ch) / 2 : 12) - box.y * view.k;
}

/** Moves the view so that point (x, y) of the content is in the middle. */
export function centre(root, view, x, y) {
  view.x = root.clientWidth / 2 - x * view.k;
  view.y = root.clientHeight / 2 - y * view.k;
}
