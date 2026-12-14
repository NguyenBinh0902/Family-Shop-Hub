// The right-hand panel: details of what is selected, or an overview of the
// flow when nothing is.

import { html } from './dom.js';
import { KIND_LABEL, PATH_LABEL, STATUS_LABEL, LAYERS, layerOf, vscodeLink, entitiesOf, stepOrder } from './data.js';

function section(title, ...content) {
  const items = content.flat().filter(Boolean);
  return items.length ? html('section', {}, html('h3', { text: title }), ...items) : null;
}

function badge(text, cls = '') {
  return html('span', { class: `chip ${cls}`, text });
}

/** symbol, file:line with a link that opens VS Code, and a copy button. */
function codeRef(ctx, ref) {
  if (!ref.symbol && !ref.file) return null;
  const where = ref.file ? `${ref.file}${ref.line ? ':' + ref.line : ''}` : '';
  const link = vscodeLink(ctx.settings, ref.file, ref.line);
  return html('div', { class: 'coderef' },
    ref.symbol ? html('code', { class: 'symbol', text: ref.symbol }) : null,
    where ? html('div', { class: 'where' },
      link ? html('a', { href: link, text: where, title: 'Mở trong VS Code' }) : html('span', { text: where }),
      html('button', { class: 'icon', title: 'Chép đường dẫn', text: '⧉', onclick: () => navigator.clipboard?.writeText(where) }),
      link ? null : html('button', { class: 'link', text: 'cấu hình link VS Code', onclick: ctx.openSettings })) : null);
}

function ruleItem(ctx, id) {
  const r = ctx.model.rules.get(id);
  return html('li', {}, badge(id, 'rule'), ' ', r ? r.text : '');
}

function errorItem(ctx, e) {
  return html('li', { class: 'error-item' },
    html('div', {}, badge(String(e.status), 'status'), ' ', html('b', { text: e.code }), ' — ', e.title),
    html('div', { class: 'muted', text: `Khi: ${e.condition}` }),
    codeRef(ctx, e));
}

function stepItem(ctx, e) {
  const from = ctx.model.nodes.get(e.from), to = ctx.model.nodes.get(e.to);
  return html('li', { class: `step ${e.path}` },
    html('button', { class: 'link', onclick: () => ctx.goToEdge(e), text: `${e.order}. ${e.label}` }),
    html('div', { class: 'muted', text: `${from.label} → ${to.label}${e.condition ? ' · ' + e.condition : ''}` }));
}

function nodePanel(ctx, n) {
  const edges = ctx.model.edges;
  const incoming = edges.filter((e) => e.to === n.id).sort(stepOrder);
  const outgoing = edges.filter((e) => e.from === n.id).sort(stepOrder);
  return [
    html('h2', { text: n.label }),
    html('div', { class: 'chips' },
      badge(KIND_LABEL[n.kind]), badge(LAYERS.find((l) => l.key === layerOf(n)).label, 'layer'),
      n.context ? badge(n.context) : null, badge(STATUS_LABEL[n.status], n.status)),
    html('p', { text: n.description }),
    section('Mã nguồn', codeRef(ctx, n), n.signature ? html('pre', { class: 'signature', text: n.signature }) : null),
    section('Quy tắc', n.rules?.length ? html('ul', {}, n.rules.map((r) => ruleItem(ctx, r))) : null),
    section('Lỗi có thể phát sinh', ((errs) => errs.length ? html('ul', {}, errs.map((e) => errorItem(ctx, e))) : null)(ctx.model.errors.filter((e) => e.node === n.id))),
    section('Entity liên quan', entitiesOf(ctx.model, n).map((e) =>
      html('button', { class: 'chip link', text: e.name, onclick: () => ctx.select({ type: 'entity', id: e.name }, 'entities') }))),
    section('Được gọi bởi', incoming.length ? html('ul', { class: 'steps' }, incoming.map((e) => stepItem(ctx, e))) : null),
    section('Gọi tới', outgoing.length ? html('ul', { class: 'steps' }, outgoing.map((e) => stepItem(ctx, e))) : null),
  ];
}

function edgePanel(ctx, e) {
  const from = ctx.model.nodes.get(e.from), to = ctx.model.nodes.get(e.to);
  const group = e.group && ctx.model.groups.get(e.group);
  return [
    html('h2', { text: `Bước ${e.order}: ${e.label}` }),
    html('div', { class: 'chips' }, badge(PATH_LABEL[e.path], e.path), group ? badge(group.label) : null),
    e.condition ? html('p', {}, html('b', { text: 'Điều kiện: ' }), e.condition) : null,
    section('Từ', html('button', { class: 'link', text: from.label, onclick: () => ctx.select({ type: 'node', id: from.id }) })),
    section('Tới', html('button', { class: 'link', text: to.label, onclick: () => ctx.select({ type: 'node', id: to.id }) })),
  ];
}

function entityPanel(ctx, e) {
  return [
    html('h2', { text: e.name }),
    e.description ? html('p', { text: e.description }) : null,
    section('Mã nguồn', codeRef(ctx, e)),
    section('Trường', e.fields?.length ? html('table', { class: 'fields' },
      html('tr', {}, html('th', { text: 'Tên' }), html('th', { text: 'Kiểu' }), html('th', { text: 'Ý nghĩa' })),
      e.fields.map((f) => html('tr', {}, html('td', {}, html('code', { text: f.name })), html('td', {}, html('code', { text: f.type || '' })), html('td', { text: f.meaning })))) : null),
    section('Bất biến', e.invariants?.length ? html('ul', {}, e.invariants.map((i) => html('li', {}, i.rule ? badge(i.rule, 'rule') : null, ' ', i.text))) : null),
    section('Quan hệ', e.relations?.length ? html('ul', {}, e.relations.map((r) => html('li', {},
      html('button', { class: 'link', text: r.to, onclick: () => ctx.select({ type: 'entity', id: r.to }) }), ` (${r.kind})${r.label ? ' — ' + r.label : ''}`))) : null),
  ];
}

function statePanel(ctx, t) {
  return [
    html('h2', { text: `${t.from} → ${t.to}` }),
    html('p', {}, html('b', { text: 'Kích hoạt: ' }), t.trigger),
    t.guard ? html('p', {}, html('b', { text: 'Điều kiện: ' }), t.guard) : null,
    section('Mã nguồn', codeRef(ctx, t)),
  ];
}

function overview(ctx) {
  const m = ctx.model.flow.meta;
  return [
    html('h2', { text: m.name }),
    html('div', { class: 'chips' }, m.useCases.map((u) => badge(u, 'rule')), badge(STATUS_LABEL[m.status], m.status)),
    html('p', { text: m.summary }),
    section('Điểm vào', html('code', { text: `${m.entrypoint.method} ${m.entrypoint.path}` }), html('div', { class: 'muted', text: `operationId: ${m.entrypoint.operationId}` })),
    section('Màu theo layer', html('ul', { class: 'legend' }, LAYERS.map((l) =>
      html('li', {}, html('span', { class: 'swatch', style: `background:${l.color}` }), l.label)))),
    section('Quy tắc then chốt', [...ctx.model.rules.values()].map((r) => html('div', { class: 'rule-block' }, html('div', {}, badge(r.id, 'rule'), ' ', r.text), codeRef(ctx, r)))),
    section('Lỗi', html('ul', {}, ctx.model.errors.map((e) => errorItem(ctx, e)))),
    html('p', { class: 'muted', text: `Cập nhật ${m.updatedAt}${m.commit ? ' · commit ' + m.commit : ''} · context: ${m.contexts.join(', ')}` }),
  ];
}

export function renderPanel(ctx) {
  const sel = ctx.state.selected;
  let body;
  if (!sel) body = overview(ctx);
  else if (sel.type === 'node') body = nodePanel(ctx, ctx.model.nodes.get(sel.id));
  else if (sel.type === 'edge') body = edgePanel(ctx, ctx.model.edges[sel.id]);
  else if (sel.type === 'entity') body = entityPanel(ctx, ctx.model.entities.find((e) => e.name === sel.id));
  else body = statePanel(ctx, ctx.model.states[sel.id]);
  return html('div', { class: 'panel-body' },
    sel ? html('button', { class: 'link back', text: '← Tổng quan luồng', onclick: () => ctx.select(null) }) : null,
    body.flat().filter(Boolean));
}

