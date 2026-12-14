// Places nodes in columns that follow the hexagonal layers from left to
// right, so a request visibly travels inward and back out.

const COLUMNS = [
  { key: 'outside', label: 'Tác nhân', test: (n) => !n.layer },
  { key: 'in', label: 'Adapter vào', test: (n) => n.layer === 'adapter-in' },
  { key: 'usecase', label: 'Use case', test: (n, main) => n.layer === 'application' && n.kind !== 'port' && (!n.context || n.context === main) },
  { key: 'port', label: 'Port', test: (n) => n.layer === 'application' && n.kind === 'port' },
  { key: 'domain', label: 'Domain', test: (n) => n.layer === 'domain' },
  { key: 'out', label: 'Adapter ra', test: (n) => n.layer === 'adapter-out' && n.kind !== 'db-table' },
  { key: 'other', label: 'App của context khác', test: (n) => n.layer === 'application' },
  { key: 'table', label: 'Bảng DB', test: (n) => n.layer === 'adapter-out' },
];

export const NODE_W = 184;
export const NODE_H = 46;
const COL_GAP = 84;
const ROW_GAP = 16;
const TOP = 64;

/** The first step that touches each node, to order nodes like the story. */
function firstSteps(edges) {
  const first = new Map();
  for (const e of edges) {
    const rank = e.order + (e.path === 'happy' ? 0 : 0.5);
    for (const id of [e.from, e.to]) first.set(id, Math.min(first.get(id) ?? Infinity, rank));
  }
  return first;
}

/**
 * Returns {columns: [{label, x}], boxes: Map(id → {x, y, w, h, col})} for
 * the given nodes, and ordered: the nodes column by column.
 */
export function columnLayout(nodes, edges, mainContext) {
  const first = firstSteps(edges);
  const byCol = COLUMNS.map(() => []);
  for (const n of nodes) byCol[COLUMNS.findIndex((c) => c.test(n, mainContext))].push(n);
  const columns = [];
  const boxes = new Map();
  const ordered = [];
  byCol.forEach((list, ci) => {
    if (!list.length) return;
    list.sort((a, b) => (first.get(a.id) ?? Infinity) - (first.get(b.id) ?? Infinity) || a.id.localeCompare(b.id));
    const x = 40 + columns.length * (NODE_W + COL_GAP);
    columns.push({ label: COLUMNS[ci].label, x });
    list.forEach((n, ri) => {
      boxes.set(n.id, { x, y: TOP + ri * (NODE_H + ROW_GAP), w: NODE_W, h: NODE_H, col: columns.length - 1 });
      ordered.push(n);
    });
  });
  return { columns, boxes, ordered };
}

/** A point on a cubic Bézier curve. */
export function bezier(p, t) {
  const u = 1 - t;
  const f = (i) => u * u * u * p[0][i] + 3 * u * u * t * p[1][i] + 3 * u * t * t * p[2][i] + t * t * t * p[3][i];
  return [f(0), f(1)];
}

/**
 * The curve of an edge between two boxes. bend separates edges that join
 * the same two nodes.
 */
export function edgeCurve(a, b, bend) {
  const ay = a.y + a.h / 2 + bend, by = b.y + b.h / 2 + bend;
  if (b.col > a.col) {
    const x1 = a.x + a.w, x2 = b.x, dx = Math.max(40, (x2 - x1) / 2);
    return [[x1, ay], [x1 + dx, ay], [x2 - dx, by], [x2, by]];
  }
  if (b.col < a.col) {
    const x1 = a.x, x2 = b.x + b.w, dx = Math.max(40, (x1 - x2) / 2);
    return [[x1, ay], [x1 - dx, ay - 30], [x2 + dx, by - 30], [x2, by]];
  }
  const x = a.x + a.w;
  const out = 50 + Math.abs(a.y - b.y) / 6;
  return [[x, ay], [x + out, ay], [x + out, by], [x, by]];
}
