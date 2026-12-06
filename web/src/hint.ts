import {t, locale} from './i18n';

export interface HintRow {
  kind: 'raspasy' | 'set' | 'exit';
  level: number;
  n: number;
  /** Whole whists per raspasy price; null where the scenario is not offered under that price.
   *  For raspasy this is the result when none of the other players stays clean. */
  values: (number | null)[];
  /** Raspasy only: the result when one of the other players stays clean (null where impossible). */
  withClean: (number | null)[] | null;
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

/** The price to sort by when the hint opens: the price of the next all-pass deal (2 before any raspasy, then 4, then 8 and onwards). */
export function hintInitialPrice(prices: number[], streak: number): number {
  if (!prices.length) return 0;
  return prices[Math.min(Math.max(streak, 0), prices.length - 1)];
}

/** The result a row is sorted by under a column: "nobody clean", else "one clean"; null when not offered. */
export function hintKey(row: HintRow, column: number): number | null {
  const plain = row.values[column];
  if (plain !== null && plain !== undefined) return plain;
  return row.withClean?.[column] ?? null;
}

/** Rows from the best result to the worst under the column; rows without a value there come last. */
export function sortedHintRows(rows: HintRow[], column: number): HintRow[] {
  return rows
    .map((row, index) => ({row, index}))
    .sort((a, b) => {
      const x = hintKey(a.row, column);
      const y = hintKey(b.row, column);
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

/** The table and its legend, sorted by the raspasy price of the column that was clicked. */
export function hintTableHTML(data: HintData, sortPrice: number): string {
  const column = hintColumn(data.prices, sortPrice);
  const number = new Intl.NumberFormat(locale, {signDisplay: 'exceptZero'});
  const format = (value: number | null) => (value === null || value === undefined ? '–' : number.format(value).replace('-', '−'));
  // A click or tap on a price header sorts the table by that column.
  const head = data.prices
    .map((price, i) => {
      const label = t('web.hint.price', {p0: price});
      const current = i === column;
      return `<th scope="col" class="hint-sortable${current ? ' hint-current' : ''}" data-hint-price="${price}" role="button" tabindex="0" aria-sort="${current ? 'descending' : 'none'}" title="${escape(`${t('web.hint.sort_by')} ${label}`)}">${escape(label)}${current ? '<span class="hint-arrow" aria-hidden="true"> ▼</span>' : ''}<small>${escape(t('web.hint.clean_header'))}</small></th>`;
    })
    .join('');
  const body = sortedHintRows(data.rows, column)
    .map(row => {
      const cells = row.values
        .map((plain, i) => {
          const current = i === column ? 'hint-current ' : '';
          const clean = row.withClean ? row.withClean[i] : null;
          const key = plain ?? clean;
          if (key === null || key === undefined) return `<td class="${current}hint-empty"></td>`;
          const text = row.kind === 'raspasy' ? `${format(plain)} / ${format(clean)}` : format(plain);
          return `<td class="${current}${key < 0 ? 'hint-neg' : 'hint-pos'}">${text}</td>`;
        })
        .join('');
      const kind = row.kind === 'raspasy' ? '' : ` class="hint-set hint-${row.kind}"`;
      return `<tr${kind} data-kind="${row.kind}" data-level="${row.level}" data-n="${row.n}"><th scope="row">${escape(rowLabel(row))}</th>${cells}</tr>`;
    })
    .join('');
  return `<table class="hint-table" data-players="${data.players}" data-column="${column}"><thead><tr><th scope="col">${escape(t('web.hint.scenario'))}</th>${head}</tr></thead><tbody>${body}</tbody></table>`
    + `<p class="muted">${escape(t('web.hint.legend', {p0: data.prices[column]}))}</p>`;
}

/** The whole window: intro and the table (its price headers choose the sort column). */
export function hintHTML(data: HintData, sortPrice: number): string {
  return `<section class="hint-panel"><p class="muted">${escape(t('web.hint.intro', {p0: data.players}))}</p>`
    + `<div id="hint-table-box">${hintTableHTML(data, sortPrice)}</div></section>`;
}
