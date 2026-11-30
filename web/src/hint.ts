import {t, locale} from './i18n';

export interface HintRow {
  kind: 'raspasy' | 'set' | 'exit';
  level: number;
  n: number;
  /** Whole whists per raspasy price; null where the scenario is not offered under that price. */
  values: (number | null)[];
}

export interface HintData {
  players: number;
  prices: number[];
  rows: HintRow[];
}

const escape = (value: string) =>
  value.replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]!));

/** The column of the raspasy price to sort by (the exact price, else the nearest one). */
export function hintColumn(prices: number[], wanted: number): number {
  const exact = prices.indexOf(wanted);
  if (exact >= 0) return exact;
  if (!wanted) return 0;
  let best = 0;
  prices.forEach((price, i) => {
    if (Math.abs(price - wanted) < Math.abs(prices[best] - wanted)) best = i;
  });
  return best;
}

/** Rows from the best result to the worst under the column; rows without a value there come last. */
export function sortedHintRows(rows: HintRow[], column: number): HintRow[] {
  return rows
    .map((row, index) => ({row, index}))
    .sort((a, b) => {
      const x = a.row.values[column];
      const y = b.row.values[column];
      if (x === null && y === null) return a.index - b.index;
      if (x === null) return 1;
      if (y === null) return -1;
      return y - x || a.index - b.index;
    })
    .map(item => item.row);
}

function rowLabel(row: HintRow): string {
  if (row.kind === 'set') return t(row.level === 6 ? 'web.hint.set6' : 'web.hint.set', {p0: row.n});
  if (row.kind === 'exit') return t(row.level === 6 ? 'web.hint.exit6' : 'web.hint.exit');
  return t('web.hint.raspasy', {p0: row.n});
}

/** The table and its legend, sorted by the raspasy price chosen in the combo box. */
export function hintTableHTML(data: HintData, sortPrice: number): string {
  const column = hintColumn(data.prices, sortPrice);
  const number = new Intl.NumberFormat(locale, {signDisplay: 'exceptZero'});
  const head = data.prices
    .map((price, i) => `<th scope="col"${i === column ? ' class="hint-current"' : ''}>${escape(t('web.hint.price', {p0: price}))}</th>`)
    .join('');
  const body = sortedHintRows(data.rows, column)
    .map(row => {
      const cells = row.values
        .map((value, i) => {
          const current = i === column ? 'hint-current ' : '';
          if (value === null) return `<td class="${current}hint-empty"></td>`;
          return `<td class="${current}${value < 0 ? 'hint-neg' : 'hint-pos'}">${number.format(value).replace('-', '−')}</td>`;
        })
        .join('');
      const kind = row.kind === 'raspasy' ? '' : ` class="hint-set hint-${row.kind}"`;
      return `<tr${kind} data-kind="${row.kind}" data-level="${row.level}" data-n="${row.n}"><th scope="row">${escape(rowLabel(row))}</th>${cells}</tr>`;
    })
    .join('');
  return `<table class="hint-table" data-players="${data.players}" data-column="${column}"><thead><tr><th scope="col">${escape(t('web.hint.scenario'))}</th>${head}</tr></thead><tbody>${body}</tbody></table>`
    + `<p class="muted">${escape(t('web.hint.legend', {p0: data.prices[column]}))}</p>`;
}

/** The whole window: intro, the combo box choosing the price to sort by, and the table. */
export function hintHTML(data: HintData, sortPrice: number): string {
  const column = hintColumn(data.prices, sortPrice);
  const options = data.prices
    .map((price, i) => `<option value="${price}"${i === column ? ' selected' : ''}>${escape(t('web.hint.price', {p0: price}))}</option>`)
    .join('');
  return `<section class="hint-panel"><p class="muted">${escape(t('web.hint.intro', {p0: data.players}))}</p>`
    + `<label class="hint-sort">${escape(t('web.hint.sort_by'))} <select id="hint-sort">${options}</select></label>`
    + `<div id="hint-table-box">${hintTableHTML(data, sortPrice)}</div></section>`;
}
