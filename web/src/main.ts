import {AIBotsUI} from "./ai-bots";
import {AIReviewUI,type AIReview} from "./ai-review";
import {DebugBotUI, installDebugBotMenu} from './debug-bot';
import {t, locale, language, normalizeLanguage, localizeMessage, localizeResponse} from './i18n';
import {interfaceConfig} from './interface-config';
import {networkConfig} from './network-config';
import {
  type Appearance,
  appearance,
  applyAppearance,
  prepareCards,
  decks,
  backs,
} from "./appearance";
import "./style.css";
import './table-layout.css';
import './table-layout-horizontal-hand.css';
import './misere-tracker.css';
import './start-layout.css';
import './voice.css';
import './hint.css';
import './review.css';
import {hintHTML, hintInitialPrice, hintTableHTML, type HintData} from './hint';
import { fitCardFans } from './card-fan-layout';
const appVersion = typeof __APP_VERSION__ === 'undefined' ? 'dev' : __APP_VERSION__;
const releaseNotes = typeof __RELEASE_NOTES__ === 'undefined' ? '' : __RELEASE_NOTES__;
window.addEventListener('resize', () => requestAnimationFrame(fitCardFans));
import { wholeWhists } from "./settlement";
import {historyTotals, type HistoryEntry} from './history';
import {defaultRules, rulesForm, readRules, rulesSummary, type TableRules} from './rules';
import { cardDrag } from "./card-drag";
import { ordered, face, poolDrawing, remainingMinutes, toothPath } from "./table-art";
import { VoiceChat, voiceIcon, botVoiceIcons, allBotsVoiceIcons, soloMicIcon, type VoicePath } from './voice';
import {confirmDialog, selectDialog} from './confirm-dialog';
import {RoomUI,roomVoice,type RoomStatus} from './rooms';
import './rooms.css';
import './exit-app';
import {buttonPressActive} from './button-feedback';

interface Contract {
  noTalon?: boolean;
  level: number;
  suit: number;
  misere: boolean;
}
interface Player {
  botModel?: string;
  name: string;
  bot: boolean;
  ready: boolean;
  count: number;
  cards?: number[];
}
interface Ledger {
  amnestyTricks?: number;
  amnesty?: number;
  round: number;
  label: string;
  pool: number[];
  mountain: number[];
  whists: number[][];
}
interface View {
  aiReviewSeat?: number;
  aiVoiceBots?: boolean;
  debugBotSeat?: number;
  debugWaitingSeat?: number;
  botThinking?: {seat:number; startedAt:number};
  misereCards?: number[];
  miserePlayed?: number[];
  startedAt?: number;
  finishedAt?: number;
  manualPaused?: boolean;
  pausedBy?: number;
  pausedAt?: number;
  pauseSeconds?: number;
  pauseUntil?: number;
	debugBots?: string;
  talonShown?: boolean;
  canRevise?: boolean;
  reviseThree?: boolean;
  discard?: number[];
  claim?: number;
  rules?: TableRules;
  deadline?: number;
  id: string;
  version: string;
  revision: number;
  seat: number;
  players: Player[];
  stage: string;
  target: number;
  round: number;
  dealer: number;
  turn: number;
  actor: number;
  hand: number[];
  talon?: number[];
  trick: { seat: number; card: number }[];
  lastTrick?: { seat: number; card: number }[];
  trickNo: number;
  taken: number[];
  winner: number;
  bid: Contract | null;
  contract: Contract | null;
  declarer: number;
  defence: number[];
  halfSeat?: number;
  dealerLook?: number;
  dealerWhist?: boolean;
  passed: boolean[];
  open: boolean;
  allPass: boolean;
  passPrice: number;
  passStreak: number;
  actions: string[];
  contracts: Contract[];
  legal: number[];
  playHand: number[];
  pool: number[];
  mountain: number[];
  whists: number[][];
  teeth?: number[][];
  results: number[];
  history: Ledger[];
}
interface Status extends RoomStatus {
  update?: UpdateInfo;
  aiReview?: AIReview;
  aiEnabled?: boolean;
  aiVoice?: boolean;
  aiControl?: boolean;
  dealTokenSet?: boolean;
  logPath?: string;
  logSize?: number;
  logPathOverride?: boolean;
  freeSeats: number;
  current: boolean;
  appearance: Appearance;
  view: View | null;
  connected: boolean[];
  paused: boolean;
  error: string;
  host: boolean;
  links: Record<string, string>;
  connectionReasons?: Record<string,string>;
  logs?: string[];
}
interface SaveInfo {
  id: string;
  round: number;
  stage: string;
  host: boolean;
  names: string[];
}
interface DealInfo {
  id: string;
  table?: string;
  tableName?: string;
  round: number;
  names: string[];
  createdAt?: number;
  finishedAt?: number;
  complete: boolean;
  events: number;
  code?: string;
  remote?: boolean;
}
interface DealSearch {
  samples?: number;
  nodes?: number;
  elapsedMs?: number;
}
interface DealEvent {
  id: string;
  round?: number;
  seat: number;
  action: string;
  cards?: number[];
  contract?: Contract;
  tricks?: number;
  aim?: number;
  source?: string;
  model?: string;
  why?: string;
  search?: DealSearch;
  talonShown?: boolean;
}
interface DealReviewStep {
  index: number;
  eventIndex?: number;
  final?: boolean;
  trick?: boolean;
  event?: DealEvent;
  view: View;
}
interface DealReviewPlayer {
  seat: number;
  name: string;
  bot?: boolean;
}
interface DealReview {
  deal: DealInfo;
  seat: number;
  matched: boolean;
  players: DealReviewPlayer[];
  steps: DealReviewStep[];
  ledger?: Ledger;
  finalStage?: string;
}
interface DealHint {
  step: number;
  event: DealEvent;
  command: {action: string; cards?: number[]; contract?: Contract | null; tricks?: number; aim?: number};
  source: string;
  model?: string;
  why?: string;
  search?: DealSearch;
  matches: boolean;
}
interface UpdateInfo {
  state: string;
  version: string;
  progress: number;
  error?: string;
  canInstall: boolean;
  apkUrl?: string;
  apkSha256?: string;
  notes?: string;
}
const $ = <T extends HTMLElement = HTMLElement>(s: string) =>
  document.querySelector<T>(s)!;
const esc = (v: unknown) =>
  String(v ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ]!,
  );
const token =
  location.hash.slice(1) || sessionStorage.getItem("preferans-token") || "";
sessionStorage.setItem("preferans-token", token);
history.replaceState(null, "", location.pathname);
let status: Status = {
  freeSeats: 0,
  appearance,
  view: null,
  connected: [],
  paused: false,
  error: "",
  host: false,
  current: false,
  links: {},
};
let selected: number[] = [];
let contractContext: {revision: number; action: "bid" | "declare" | "declare-no-talon"} | null = null;
let previous = "";
let startWaitingTable = '';
let busy = false;
let lastError = "";
let updateChecked = false;
let lastUpdateError = "";
let currentPanel = "";
let hintData: HintData | undefined;
let hintPrice = 0;
let dealReview: DealReview | null = null;
let dealStep = 0;
let dealHint: DealHint | null = null;
let dealHintBusy = false;
let dealHintSeat: number | null = null;
let dealSeatPicker = false;
let dealSeatPickerFromReview = false;
let reviewLastPaint: {dealKey: string; stepKey: string; taken: number[]} | null = null;
let reviewFlights: Animation[] = [];
let reviewPaintSeq = 0;
let reviewHoldTimer: number | null = null;
const REVIEW_TRICK_PAUSE_MS = 2000;
let appTab: "game" | "review" = "game";
let dealList: DealInfo[] | null = null;
let dealListLoading = false;
let dealListError = "";
let dealRemoteError = "";
let dealPool: string | null = null;
const safeJoin = (value: string[] | null | undefined, separator = "\n") =>
  (value || []).join(separator);
const suits = ["♠\uFE0E", "♣\uFE0E", "♦\uFE0E", "♥\uFE0E", t("web.main.text268")],
  ranks = ["7", "8", "9", "10", t("web.main.text267"), t("web.main.text266"), t("web.main.text265"), t("web.main.text264")];
const contract = (c: Contract | null): string =>
  c?.noTalon && c.suit === -1 ? t("go.contract.nine_no_talon") : c?.noTalon ? contract({...c,noTalon:false}) + t("go.contract.no_talon_suffix") : !c ? t("web.main.text247") : c.misere ? t("web.main.text098") : `${["", "", "", "", "", "", t("web.main.text263"), t("web.main.text262"), t("web.main.text261"), t("web.main.text260"), t("web.main.text259")][c.level]} ${[t("web.main.text211"), t("web.main.text210"), t("web.main.text209"), t("web.main.text208"), t("web.main.text207")][c.suit]}`;
const stages: Record<string, string> = {
  lobby: t("web.main.text258"),
  auction: t("web.main.text247"),
  discard: t("web.main.text257"),
  contract: t("web.main.text212"),
  defend: t("web.main.text255"),
  catch: t("web.main.text256"),
  option: t("web.main.text255"),
  return: t("web.main.text254"),
  "dealer-choice": t("web.dealer_whist.stage"),
  "dealer-whist": t("web.dealer_whist.stage"),
  mode: t("web.main.text253"),
  play: t("web.main.text252"),
  trick: t("web.main.text251"),
  round: t("web.main.text250"),
  finished: t("web.main.text184"),
};
function tableVoiceIcon(seat:number,own:boolean) {
  if (soloWithBots(status.view)) return "";
  const id=status.room?.table?.players[seat];
  const slot=status.room?.members.find(m=>m.id===id)?.slot;
  return voiceIcon(slot ?? seat,own);
}
// what the voice module needs about the talking bots
function botTalk(s: {view?: View | null}) {
  const view = s.view;
  return {seat: view?.seat ?? 0,
    bots: view?.aiVoiceBots ? view.players.flatMap((p, i) => p.bot ? [i] : []) : []};
}
function ownBotIcons(v: View) {
  if (!v.aiVoiceBots || !v.players.some(p => p.bot)) return '';
  return (soloWithBots(v) ? soloMicIcon(v.seat) : '') + allBotsVoiceIcons();
}
function soloWithBots(view: View | null) {
  return !!view && view.players.filter(p => !p.bot).length === 1;
}
const debugAuction = () => appearance.debugAuction ?? !!appearance.debug;
const debugPlay = () => appearance.debugPlay ?? !!appearance.debug;
const debugEnabled = () => debugAuction() || debugPlay();
function passLabel(v: View): string {
  return appearance.passPriceHint !== false
    ? t("web.pass_price.label", {p0: v.passPrice})
    : t("web.main.text099");
}
// After unbeaten all-passes the auction reminds everyone about them (price of the last all-pass), if the price hint is on.
function passReminder(v: View): string {
  return appearance.passPriceHint !== false && v.stage === "auction" && !v.allPass && v.passStreak > 0
    ? t("web.pass_price.reminder", {p0: v.passPrice})
    : "";
}function role(v: View, i: number): string {
  if (v.stage === "lobby") return v.players[i].ready ? t("web.main.text243") : t("web.main.text249");
  if (v.players.length === 4 && v.dealer === i) return v.dealerWhist ? (v.stage === "play" && v.trickNo === 0 && !v.trick?.length ? (v.open ? t("web.main.text233") : t("web.main.text232")) : t("web.main.text237")) : t("web.main.text248");
  if (v.allPass) return passLabel(v);
  if (v.stage === "discard" && v.passed?.[i]) return t("web.main.text206");
  if (v.stage === "auction")
    return v.passed?.[i]
      ? t("web.main.text206")
      : v.declarer === i
        ? contract(v.bid)
        : t("web.main.text247");
  if (v.declarer === i) return contract(v.contract || v.bid);
  if (v.contract?.misere) return v.defence?.[i] === 2 ? t("web.main.text236") : v.defence?.[i] === 1 ? t("web.main.text235") : t("web.main.text246");
  if (v.stage === "play" && v.trickNo === 0 && !v.trick?.length && v.defence?.[i] === 2 &&
      v.defence.filter(choice => choice === 2).length === 1 && !v.dealerWhist) {
    return v.open ? t("web.main.text233") : t("web.main.text232");
  }
  if(v.halfSeat===i)return halfLabel(v);
  return (
    ({ 1: t("web.main.text206"), 2: t("web.main.text237"), 3: halfLabel(v) } as Record<number, string>)[
      v.defence?.[i]
    ] ||
    (v.contract?.misere || (v.contract?.level === 10 && v.rules?.tenCheck !== false) ? t("web.main.text245") : t("web.main.text244"))
  );
}
const actions: Record<string, string> = {
  "dealer-skip": t("web.dealer_whist.no"),
  "dealer-first": t("web.dealer_whist.first"),
  "dealer-second": t("web.dealer_whist.second"),
  "fill-bots": t("web.main.text161"),
  ready: t("web.main.text243"),
  start: t("web.main.text242"),
  next: t("web.main.text241"),
  collect: t("web.main.text240"),
  pass: t("web.main.text206"),
  bid: t("web.main.text239"),
  declare: t("web.main.text238"),
  "declare-no-talon": t("web.main.text144"),
  whist: t("web.main.text237"),
  catch: t("web.main.text236"),
  trust: t("web.main.text235"),
  half: t("web.main.text234"),
  open: t("web.main.text233"),
  closed: t("web.main.text232"),
  play: t("web.main.text231"),
};
async function rpc<T = unknown>(
  action: string,
  params: Record<string, unknown> = {},
): Promise<T> {
  const res = await fetch("/api", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Preferans-Token": token },
    body: JSON.stringify({ action, ...params }),
  });
  if (!res.ok) throw Error(`${t("web.main.text230", {p0: res.status})}`);
  const body = await res.json();
  if (body.error) throw Error(localizeMessage(body.error));
  return localizeResponse(body.data as T);
}
let noticeTimer: ReturnType<typeof setTimeout> | undefined;
function updateLogFileSize(s: Status) {
  const el=document.querySelector('#log-file-size');
  if(!el)return;
  const bytes=s.logSize;
  if(bytes===undefined || bytes<0){el.textContent=t('web.log.size_unknown');return;}
  const unit=Math.min(3,bytes ? Math.floor(Math.log(bytes)/Math.log(1024)) : 0);
  const size=(bytes/1024**unit).toLocaleString(locale,{maximumFractionDigits:unit ? 1 : 0});
  el.textContent=t('web.log.size',{p0:size,p1:t(['web.log.bytes','web.log.kb','web.log.mb','web.log.gb'][unit])});
  el.setAttribute('title',t('web.log.size',{p0:bytes.toLocaleString(locale),p1:t('web.log.bytes')}));
}
function amnestyText(l: Ledger): string {
  return l.amnestyTricks ? t('web.score.amnesty_tricks',{p0:l.amnestyTricks,p1:(l.amnesty || 0)/l.amnestyTricks}) : t('web.score.amnesty',{p0:l.amnesty || 0});
}
function syncAISettingsTab() {
  const form=document.querySelector('#settings-form');
  if(!form)return;
  const tab=document.querySelector<HTMLButtonElement>('#settings-tab-ai');
  const section=document.querySelector<HTMLElement>('#settings-ai');
  if(status.aiEnabled===false) {
    if(tab?.getAttribute('aria-selected')==='true')document.querySelector<HTMLButtonElement>('#settings-tab-play')?.click();
    tab?.remove();section?.remove();
  } else if(!section) {
    document.querySelector('.settings-tabs')!.insertAdjacentHTML('beforeend',`<button type="button" role="tab" id="settings-tab-ai" data-settings-tab="ai" aria-controls="settings-ai" aria-selected="false">${t('web.ai.tab')}</button>`);
    form.querySelector(':scope > button.primary')!.insertAdjacentHTML('beforebegin','<section id="settings-ai" role="tabpanel" aria-labelledby="settings-tab-ai" hidden></section>');
    void aiUI.mount($('#settings-ai'),appearance.updateURL || '',!!appearance.debug);
  }
}
function notice(s: string) {
  clearTimeout(noticeTimer);
  const panel = $<HTMLDialogElement>('#panel');
  (panel.open ? panel : document.body).append($('#notice'));
  $("#notice").textContent = s;
  $("#notice").classList.toggle("visible", !!s);
  if (s) noticeTimer = setTimeout(() => notice(''), interfaceConfig.noticeDurationMs);
}
const voice = new VoiceChat(rpc, notice);
$('#notice').addEventListener('click', () => notice(''));
$('#panel').addEventListener('close', () => {
  document.body.append($('#notice'));
  if (currentPanel === "contract") { $('#panel-body').innerHTML = ""; contractContext = null;  }
});
document.addEventListener('dblclick', (event) => {
  const target = event.target as HTMLElement;
  if (target.closest('button, input, select, textarea, a, label')) return;
  const text = target.textContent?.trim();
  if (!text || text.length > 20000) return;
  void navigator.clipboard?.writeText(text).then(() => notice(t("web.main.text229")));
});
function card(c: number, selectable = false, disabled = false, reviewSeat?: number) {
  const suit = Math.floor(c / 8);
  const review = reviewSeat !== undefined && !selectable;
  return `<button type="button" class="card ${suit >= 2 ? "red" : ""} ${selected.includes(c) ? "selected" : ""}" data-card-value="${c}" ${selectable ? `data-card="${c}"` : review ? `data-deal-seat="${reviewSeat}"` : 'tabindex="-1"'} ${disabled ? "disabled" : ""} aria-label="${ranks[c % 8]} ${[t("web.main.text228"), t("web.main.text227"), t("web.main.text226"), t("web.main.text225")][suit]}" ${selectable ? `aria-pressed="${selected.includes(c)}"` : ""}>${face(c)}</button>`;
}
function groupedCards(cards: number[], draw: (c: number) => string) {
  return [0, 1, 2, 3].map(suit => {
    const group = ordered(cards).filter(c => (c >> 3) === suit);
    return group.length ? `<div class="suit-group" data-suit="${suit}" style="--suit-count:${group.length}">${group.map(draw).join("")}</div>` : "";
  }).join("");
}
function halfLabel(v: View) {
  return v.contract?.level === 7 ? t("web.main.text224") : t("web.main.text223");
}
function connectionDetail(seat: number): string {
  const reason=status.connectionReasons?.[seat] || 'waiting';
  return t(`web.connection.${reason}`);
}
function talonThrown(v: View) { return v.players.length === 4 && v.talonShown; }
function miniCard(c: number, classes = '', suffix = ''): string {
  return `<div class="mini-card ${(c >> 3) >= 2 ? 'red' : 'black'} ${classes}" role="img" aria-label="${esc(ranks[c % 8] + suits[c >> 3] + suffix)}"><span class="mini-face" aria-hidden="true"><b>${ranks[c % 8]}</b><span>${suits[c >> 3]}</span></span>${classes.includes('was-played') ? '<span class="played-mark" aria-hidden="true">✓</span>' : ''}</div>`;
}
// Seconds of the short pause button (0 — no button); every player sets their own.
function shortPauseSeconds(): number {
  const n = appearance.shortPauseSec;
  return n === undefined || !Number.isFinite(n) ? 5 : Math.min(9, Math.max(0, Math.floor(n)));
}
function shortPauseFrom(d: FormData): number {
  const n = Math.floor(Number(d.get("short-pause")));
  return Number.isFinite(n) ? Math.min(9, Math.max(0, n)) : 5;
}
function shortPauseButton(v: View): string {
  const sec = shortPauseSeconds();
  if (!sec || ["lobby", "finished"].includes(v.stage)) return "";
  if (v.manualPaused) return v.pausedBy === v.seat && v.pauseUntil ? `<button type="button" class="short-pause-button" data-action="resume-play" aria-pressed="true">${t("web.main.text195")}</button>` : "";
  if (status.paused) return "";
  return `<button type="button" class="short-pause-button" data-action="short-pause" title="${esc(t("web.table.short_pause_title", {p0: sec}))}">${t("web.table.short_pause", {p0: sec})}</button>`;
}
let lastTrickOpen = false;
let lastTrickKey = '';
function lastTrick(v: View): string {
  const cards = (v.lastTrick || []).filter(p => p.seat >= 0);
  if (!cards.length || !['play','trick','round','finished'].includes(v.stage)) return '';
  // A new last trick folds the preview back into the button.
  const key = `${v.id}/${v.round}/${cards.map(p => `${p.seat}:${p.card}`).join(',')}`;
  if (key !== lastTrickKey) { lastTrickKey = key; lastTrickOpen = false; }
  const preview = lastTrickOpen ? `<div>${cards.map(p => {
    const relative = (p.seat - v.seat + v.players.length) % v.players.length;
    const position = relative === 0 ? 'self' : relative === 1 ? 'left' : v.players.length === 4 && relative === 2 ? 'top' : 'right';
    return `<div class="mini-seat-${position}" title="${esc(v.players[p.seat]?.name)}">${miniCard(p.card)}</div>`;
  }).join('')}</div>` : '';
  return `<section class="last-trick" aria-label="${t('web.table.last_trick')}">${preview}<button type="button" class="last-trick-button" data-last-trick-toggle aria-expanded="${lastTrickOpen}">${t('web.table.last_trick')}</button></section>`;
}
document.addEventListener('click', e => {
  if (!(e.target as HTMLElement).closest('[data-last-trick-toggle]')) return;
  lastTrickOpen = !lastTrickOpen;
  render();
});
function misereTracker(v: View): string {
  const cards = ordered(v.misereCards!);
  const groups = [0, 1, 2, 3].map(s => cards.filter(c => (c >> 3) === s)).filter(g => g.length);
  return `<section class="misere-tracker" style="--mt-n:${cards.length};--mt-max:${Math.max(...groups.map(g => g.length))}" aria-label="${t("web.main.text221")}"><small>${t("web.main.text222", {p0: v.misereCards!.length})}</small><div class="misere-tracker-grid">${groups.map(g => `<div class="misere-suit">${g.map(c => {
    const played = v.miserePlayed?.includes(c);
    return miniCard(c, `misere-tracker-card ${played ? 'was-played' : ''}`, played ? t("web.main.text220") : '');
  }).join('')}</div>`).join('')}</div></section>`;
}
function trickCount(n: number) { return `${n} ${n === 1 ? t("web.main.text219") : n >= 2 && n <= 4 ? t("web.main.text218") : t("web.main.text217")}`; }
function openClaim() {
  const v = status.view!;
  if (!v.actions.includes("claim")) return;
  showPanel("claim");
  $("#panel-title").textContent = t("web.main.text216");
  const count = 11 - v.trickNo;
  // Заранее выбрана строка, ближайшая к заказанной игре: нужно взять столько, сколько заказано (у мизера — ничего).
  const ordered = v.contract ? (v.contract.misere ? 0 : v.contract.level) : 0;
  const preset = Math.min(count - 1, Math.max(0, ordered - (v.taken[v.seat] || 0)));
  // Список раскрыт целиком (size), а не свёрнут в выпадающий: меньше случайных ошибок выбора.
  $("#panel-body").innerHTML = `<label>${t("web.main.text215")}<select id="claim-tricks" size="${Math.max(2, count)}">${Array.from({length:count},(_,n)=>`<option value="${n}"${n === preset ? " selected" : ""}>${t("web.main.text214", {p1: trickCount(n), p2: (v.taken[v.seat] || 0)+n})}</option>`).join("")}</select></label><button data-action="submit-claim" class="primary">${t("web.main.text154")}</button>`;
  $<HTMLSelectElement>("#claim-tricks").selectedOptions[0]?.scrollIntoView({block: "nearest"});
}
// "Teeth" on an opponent: a tooth button in my whist area opens a choice of + (add) or - (remove) one tooth.
let teethAim = -1;
function teethAllowed(v: View) {
  return !!v.teeth && !["lobby", "finished"].includes(v.stage) && !v.manualPaused && !status.paused;
}
function openTeeth(aim: number) {
  const v = status.view!;
  if (!teethAllowed(v) || aim === v.seat || !v.players[aim]) return;
  teethAim = aim;
  const have = v.teeth?.[v.seat]?.[aim] || 0;
  showPanel("teeth");
  $("#panel-title").textContent = t("web.teeth.title", {p0: esc(v.players[aim].name)});
  $("#panel-body").innerHTML = `<p class="muted">${t("web.teeth.current", {p0: have})}</p><div class="toolbar teeth-choice"><button type="button" data-teeth-delta="1" aria-label="${t("web.teeth.add_one")}" title="${t("web.teeth.add_one")}" ${have >= 9 ? "disabled" : ""}>+</button><button type="button" data-teeth-delta="-1" aria-label="${t("web.teeth.remove_one")}" title="${t("web.teeth.remove_one")}" ${have <= 0 ? "disabled" : ""}>−</button></div>`;
}
async function changeTeeth(delta: number) {
  const v = status.view!;
  await rpc("command", {command: {id: crypto.randomUUID(), seat: v.seat, revision: v.revision, round: v.round, action: "teeth", aim: teethAim, delta}});
  $<HTMLDialogElement>("#panel").close();
}
// The tooth buttons live inside the score drawing, which is itself a button: handle them first.
document.addEventListener("click", e => {
  const el = e.target as Element;
  const tooth = el.closest<SVGElement>("[data-tooth-aim]");
  if (tooth) {
    e.stopPropagation();
    e.preventDefault();
    openTeeth(Number(tooth.dataset.toothAim));
    return;
  }
  const choice = el.closest<HTMLButtonElement>("[data-teeth-delta]");
  if (choice) {
    e.stopPropagation();
    if (!choice.disabled) void run(() => changeTeeth(Number(choice.dataset.teethDelta)));
  }
}, true);
document.addEventListener("keydown", e => {
  if ((e.key === "Enter" || e.key === " ") && (e.target as Element).matches?.("[data-tooth-aim]")) {
    e.stopPropagation();
    e.preventDefault();
    openTeeth(Number((e.target as SVGElement).dataset.toothAim));
  }
}, true);function openContract(action: "bid" | "declare" | "declare-no-talon") {
  const v = status.view!;
  if (!(v.actions || []).includes(action) || (action === "declare" && !talonThrown(v) && selected.length !== 2)) return;
  contractContext = {revision: v.revision, action};
  
  showPanel("contract");
  $("#panel-title").textContent = action === "bid" ? t("web.main.text213") : t("web.main.text212");
  const noTalonDeclaration = action === "declare-no-talon";
  const grid = (noTalonDeclaration ? [9] : [6,7,8,9,10]).flatMap(level => [0,1,2,3,4].map(suit => {
    const index = v.contracts.findIndex(c => !!c.noTalon === noTalonDeclaration && !c.misere && c.level === level && c.suit === suit);
    return `<button class="contract-cell ${suit === 2 || suit === 3 ? "red" : ""}" data-contract-index="${index}" ${index < 0 ? "disabled" : ""} aria-label="${level} ${[t("web.main.text211"),t("web.main.text210"),t("web.main.text209"),t("web.main.text208"),t("web.main.text207")][suit]}">${level}<span>${suits[suit]}</span></button>`;
  })).join("");
  const misere = v.contracts.findIndex(c => c.misere && !c.noTalon);
  const noTalonMisere = v.contracts.findIndex(c => c.misere && c.noTalon);
  const noTalonNines = v.contracts.map((c,index)=>({c,index})).filter(({c})=>c.noTalon && !c.misere && c.suit === -1).map(({c,index})=>`<button data-contract-index="${index}">${contract(c)}</button>`).join("");
  const noTalonBids = `${noTalonMisere >= 0 ? `<button data-contract-index="${noTalonMisere}">${contract(v.contracts[noTalonMisere])}</button>` : ""}${noTalonNines}`;
  // The engine includes the current bid only for the senior of two remaining bidders.
  const here = action === "bid" && v.bid ? v.contracts.findIndex(c => c.level === v.bid!.level && c.suit === v.bid!.suit && !!c.misere === !!v.bid!.misere && !!c.noTalon === !!v.bid!.noTalon) : -1;
  $("#panel-body").innerHTML = `<p class="muted">${action === "bid" ? t("web.main.text204") : noTalonDeclaration ? t("web.contract.no_talon_declare") : talonThrown(v) ? t("web.main.text203") : t("web.main.text202")}</p><div class="contract-grid">${grid}</div>${noTalonBids ? `<div class="contract-no-talon">${noTalonBids}</div>` : ""}<div class="contract-footer">${here >= 0 ? `<button data-contract-index="${here}">${t("web.main.text205")}</button>` : ""}${misere >= 0 ? `<button data-contract-index="${misere}">${t("web.main.text098")}</button>` : ""}${action === "bid" && (v.actions || []).includes("pass") ? `<button data-action="pass">${t("web.main.text206")}</button>` : ""}</div>`;
}
async function submitContract(c: Contract) {
  const v = status.view!;
  const context = contractContext;
  if (!context || context.revision !== v.revision || !(v.actions || []).includes(context.action)) throw Error(t("web.main.text201"));
  await rpc("command", {command: {id: crypto.randomUUID(), revision: v.revision, seat: v.seat, round: v.round, action: context.action, contract: c, cards: context.action === "declare" && !talonThrown(v) ? selected : []}});
  selected = []; 
  $<HTMLDialogElement>("#panel").close();
}
let summaryKey = "";
let summaryHidden = false;
let summaryTimer: ReturnType<typeof setTimeout> | undefined;
function dismissSummary() {
  summaryHidden = true;
  clearTimeout(summaryTimer);
  document.querySelector('[data-dismiss-summary]')?.remove();
}
function syncSummary(v: View | null) {
  const key = v && ["round", "finished"].includes(v.stage) ? `${v.id}/${v.round}/${v.stage}` : "";
  if (key === summaryKey) return;
  clearTimeout(summaryTimer);
  summaryKey = key;
  summaryHidden = false;
  if (key && v?.stage === "round") summaryTimer = setTimeout(dismissSummary, interfaceConfig.roundSummaryDurationMs);
}
document.addEventListener("click", e => {
  const target = e.target as HTMLElement;
  if (target.closest("[data-dismiss-summary]") && (!target.closest("button") || target.closest("[data-close-summary]"))) dismissSummary();
});
document.addEventListener("keydown", e => {
  if ((e.key === "Enter" || e.key === " ") && (e.target as HTMLElement).matches("[data-dismiss-summary]")) {
    e.preventDefault();
    dismissSummary();
  }
});
function clockText(seconds: number): string { return `${Math.floor(seconds/60)}:${String(seconds%60).padStart(2,'0')}`; }
function partyDates(v: {startedAt?: number; finishedAt?: number}): string {
  const format = (time?: number) => time ? new Date(time*1000).toLocaleString(locale, {day:'2-digit',month:'2-digit',year:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false}) : t("web.main.text200");
  return `<p class="party-dates">${t("web.main.text198", {p0: format(v.startedAt)})}<br>${t("web.main.text199", {p1: format(v.finishedAt)})}</p>`;
}
function tableProgress(v: View): string {
  if (v.pausedAt) return `${t("web.main.text194")} <span>${clockText(Math.max(0,Math.floor(Date.now()/1000)-v.pausedAt))}</span><small class="pause-owner">${esc(v.aiReviewSeat!==undefined ? t("web.ai.review-pause",{p0:v.players[v.aiReviewSeat]?.name||""}) : v.manualPaused ? v.players[v.pausedBy || 0]?.name : t("web.main.text197"))}</small>`;
  if (v.rules?.endCondition !== 'time') return `${t("web.main.text006")} <span>${(v.pool || []).reduce((a,b)=>a+b,0)} / ${v.target*(v.players || []).length}</span>`;
  const seconds = v.stage === 'finished' ? 0 : v.deadline ? Math.max(0,v.deadline-Math.floor(Date.now()/1000)) : (v.rules?.minutes || 0)*60;
  return `${t("web.main.text196")} <span>${Math.floor(seconds/60)}:${String(seconds%60).padStart(2,'0')}</span>`;
}
// The seat the table is waiting for (a pause is not taken into account).
function waitedSeat(v: View): number {
  return !["lobby", "trick", "round", "finished"].includes(v.stage) ? (v.stage === "play" && v.claim == null ? v.turn : v.actor) : -1;
}
// When the seat that is to move started thinking; a pause does not count.
let thinkClock: {key: string; since: number; frozenAt: number} | null = null;
// Every player (bots too) who is to move shows the seconds he has been thinking over the move.
function updateThinkTimers() {
  const v = appTab === "review" ? null : status.view;
  const now = Date.now();
  const paused = status.paused || !!v?.pausedAt;
  let seat = -1;
  let since = now;
  const waited = v ? waitedSeat(v) : -1;
  if (v && waited >= 0) {
    const key = `${v.id}/${v.revision}/${waited}`;
    if (thinkClock?.key !== key) thinkClock = {key, since: now, frozenAt: 0};
    if (paused) {
      if (!thinkClock.frozenAt) thinkClock.frozenAt = now;
    } else if (thinkClock.frozenAt) {
      thinkClock.since += now - thinkClock.frozenAt;
      thinkClock.frozenAt = 0;
    }
    if (!paused) { seat = waited; since = thinkClock.since; }
  } else if (!v) thinkClock = null;
  // The host knows exactly when a bot started thinking.
  const bot = paused ? undefined : v?.botThinking;
  if (bot) { seat = bot.seat; since = bot.startedAt; }
  for (const old of document.querySelectorAll<HTMLElement>('.bot-thinking')) if (Number(old.dataset.thinkSeat) !== seat) old.remove();
  if (!v || seat < 0) return;
  const holder = document.querySelector<HTMLElement>(seat === v.seat ? '.hand-label strong' : `.player[data-seat="${seat}"] .player-info strong`);
  if (!holder) return;
  let indicator = holder.querySelector<HTMLElement>(':scope > .bot-thinking');
  if (!indicator) {
    indicator = document.createElement('span');
    indicator.className = 'bot-thinking';
    indicator.dataset.thinkSeat = String(seat);
    indicator.title = t('web.ai.thinking');
    indicator.innerHTML = '<svg viewBox="0 0 16 20" aria-hidden="true"><path d="M2 1h12v4l-5 5 5 5v4H2v-4l5-5-5-5Z" fill="none" stroke="currentColor" stroke-width="1.5"/><path d="M4 17h8l-4-4Z" fill="currentColor"/></svg><span></span>';
    const own = holder.querySelector('.own-taken');
    if (own) own.after(indicator); else holder.append(indicator);
  }
  const elapsed = Math.max(0, Math.floor((now - since) / 1000));
  const text = t('web.ai.elapsed', {p0: elapsed});
  const label = indicator.querySelector('span')!;
  if (label.textContent !== text) label.textContent = text;
  indicator.setAttribute('aria-label', `${t('web.ai.thinking')}: ${text}`);
}
setInterval(updateThinkTimers, 500);
function botModelIcon(v:View,seat:number) {
  if(status.aiEnabled === false && !debugEnabled()) return "";
  if(status.host && v.debugWaitingSeat===seat) return `<button type="button" class="bot-model-icon" data-bot-seat="${seat}" title="${esc(t('web.debug.wait',{p0:v.players[seat].name}))}" aria-label="${esc(t('web.debug.menu',{p0:v.players[seat].name}))}">⏳</button>`;
  const reviewing=status.aiEnabled !== false && status.aiReview?.seat===seat;
  const inspect=!reviewing && status.host && (v.stage==='auction'?debugAuction():debugPlay()) && ["auction","play","trick"].includes(v.stage);
  const editable=status.host && (reviewing || inspect || (status.aiEnabled !== false && (v.stage==="lobby" || v.manualPaused)));
  const label=esc(reviewing ? t("web.ai.review-reopen",{p0:v.players[seat].name}) : inspect ? t(v.debugBotSeat===seat ? "web.debug.hide" : "web.debug.show",{p0:v.players[seat].name}) : `${t("web.ai.tab")}: ${v.players[seat].name}`);
  return `<button type="button" class="bot-model-icon" ${reviewing ? `data-panel="ai-review"` : inspect ? `data-debug-inspect="${seat}" aria-pressed="${v.debugBotSeat===seat}"` : `data-panel="bot-models"`} data-bot-seat="${seat}" aria-label="${label}" title="${label}" ${editable ? "" : "disabled"}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v3m-7 4H3v7h2m14-7h2v7h-2M7 6h10a2 2 0 0 1 2 2v11H5V8a2 2 0 0 1 2-2Z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><circle cx="9" cy="11" r="1.3" fill="currentColor"/><circle cx="15" cy="11" r="1.3" fill="currentColor"/><path d="M9 15h6" stroke="currentColor" stroke-width="1.7"/></svg></button>`;
}
function clearReviewHold() {
  if (reviewHoldTimer !== null) {
    window.clearTimeout(reviewHoldTimer);
    reviewHoldTimer = null;
  }
}
function scheduleReviewHold(review: DealReview, step: number) {
  clearReviewHold();
  // After the third card of a trick the table stays on the completed trick
  // for two seconds before moving on, like the live table before collect.
  // Backward navigation keeps the trick on screen without a timer.
  if (!review.steps[step]?.trick || !review.steps[step + 1]) return;
  reviewHoldTimer = window.setTimeout(() => {
    reviewHoldTimer = null;
    if (dealReview !== review || dealStep !== step || appTab !== "review" || dealSeatPicker || document.body.classList.contains("busy")) return;
    dealStep = step + 1;
    dealHint = null;
    dealHintBusy = false;
    render();
  }, REVIEW_TRICK_PAUSE_MS);
}
function clearReviewFlights() {
  for (const motion of reviewFlights) {
    try { motion.cancel(); } catch {}
  }
  reviewFlights = [];
  document.querySelectorAll('.review-flight').forEach(el => el.remove());
}
function render() {
  requestAnimationFrame(fitCardFans);
  cancelCardDrag();
  clearReviewHold();
  reviewPaintSeq++;
  clearReviewFlights();
  updateRail();
  document.body.classList.toggle("review-tab", appTab === "review");
  if (appTab === "review") {
    const r = dealReview;
    if (r && dealSeatPicker) {
      renderReviewSeatPicker();
    } else if (r && r.steps.length) {
      dealStep = Math.max(0, Math.min(dealStep, r.steps.length - 1));
      const step = r.steps[dealStep];
      renderRoomLabel(null);
      document.querySelector('#pause-game')?.remove();
      syncSummary(null);
      paintTable(step.view, step);
    } else {
      renderReviewPicker();
    }
    return;
  }
  renderGame();
}
function renderRoomLabel(v: View | null) {
  const roomLabel = document.querySelector<HTMLElement>('#header-room')!;
  roomLabel.hidden = !v || !status.room;
  if (v && status.room) {
    const roomText = t('web.table.room', {p0: status.room.name});
    const hostText = t('web.table.host', {p0: v.players[0]?.name || status.room.table?.name || ''});
    const hostName = v.players[0]?.name || status.room.table?.name || '';
    roomLabel.innerHTML = `<span>${t('web.table.room', {p0: `<strong><em>${esc(status.room.name)}</em></strong>`})}</span><span>${t('web.table.host', {p0: `<strong><em>${esc(hostName)}</em></strong>`})}</span>`;
    roomLabel.title = `${roomText}\n${hostText}`;
  } else {
    roomLabel.textContent = '';
    roomLabel.title = '';
  }
}
function renderGame() {
  const v = status.view;
  syncSummary(v);
  if (!v || v.id !== startWaitingTable || v.stage !== 'lobby' || v.players.every(p=>p.ready)) startWaitingTable = '';
  renderRoomLabel(v);
  document.querySelector('#pause-game')?.remove();
  if (v && !['lobby','finished'].includes(v.stage) && (!v.manualPaused || v.pausedBy === v.seat)) {
    document.querySelector('.topbar nav')!.insertAdjacentHTML('afterbegin', `<button id="pause-game" class="quiet" data-action="${v.manualPaused ? 'resume-play' : 'pause'}" aria-pressed="${!!v.manualPaused}">${v.manualPaused ? t("web.main.text195") : t("web.main.text194")}</button>`);
  }
  if (!v) {
    document.body.classList.remove("at-table", "reviewing");
    delete document.body.dataset.stage;
    renderStart();
    return;
  }
  paintTable(v, null);
}
function dealPoolDealsSorted(deals: DealInfo[]): DealInfo[] {
  return deals.slice().sort((a, b) => {
    const ta = a.createdAt || a.finishedAt || 0;
    const tb = b.createdAt || b.finishedAt || 0;
    if (ta !== tb) return ta - tb;
    const fa = a.finishedAt || 0;
    const fb = b.finishedAt || 0;
    if (fa !== fb) return fa - fb;
    return a.id.localeCompare(b.id);
  });
}
function dealReviewPoolInfo(r: DealReview): {deals: DealInfo[]; index: number} {
  const table = r.deal.table || "";
  const seen = new Set<string>();
  const deals: DealInfo[] = [];
  for (const d of dealList || []) {
    if ((d.table || "") !== table || seen.has(d.id)) continue;
    seen.add(d.id);
    deals.push(d);
  }
  if (!seen.has(r.deal.id)) deals.push(r.deal);
  const sorted = dealPoolDealsSorted(deals);
  return {deals: sorted, index: sorted.findIndex(d => d.id === r.deal.id)};
}
function dealPoolTransition(r: DealReview, delta: number): {deal: DealInfo; from: number; to: number} | null {
  const {deals, index} = dealReviewPoolInfo(r);
  if (index < 0) return null;
  const target = index + delta;
  if (target < 0 || target >= deals.length) return null;
  return {deal: deals[target], from: index + 1, to: target + 1};
}
function dealNumberColumnHTML(r: DealReview): string {
  const {deals, index} = dealReviewPoolInfo(r);
  if (!deals.length) return "";
  const items = deals.map((d, i) => {
    const current = i === index;
    const number = i + 1;
    const label = t("web.deals.deal_number", {p0: number});
    const title = d.names?.length ? `${label} · ${d.names.join(" · ")}` : label;
    return `<button type="button" class="deal-number" data-deal-jump="${esc(d.id)}" data-deal-number="${number}"${current ? ' aria-current="true"' : ""} aria-label="${esc(label)}" title="${esc(title)}">${number}</button>`;
  }).join("");
  return `<nav class="deal-numbers" aria-label="${esc(t("web.deals.deal_numbers"))}"><div class="deal-numbers-list">${items}</div></nav>`;
}
async function openReviewDeal(id: string, opts: {confirm?: {from: number; to: number}; seat?: number; initialStep?: "first" | "last"} = {}): Promise<boolean> {
  if (opts.confirm) {
    const ok = await confirmDialog(
      t("web.deals.confirm_move", {p0: opts.confirm.from, p1: opts.confirm.to}),
      t("web.deals.yes"),
      t("web.deals.no"),
      "primary",
    );
    if (!ok) return false;
  }
  const explicitSeat = opts.seat !== undefined && opts.seat >= 0;
  const review = await rpc<DealReview>(
    "deal-review",
    explicitSeat ? {id, reviewSeat: opts.seat} : {id},
  );
  dealReview = review;
  dealStep = opts.initialStep === "last" ? Math.max(0, review.steps.length - 1) : 0;
  dealHint = null;
  dealHintBusy = false;
  dealHintSeat = null;
  dealSeatPickerFromReview = false;
  dealSeatPicker = !explicitSeat && !review.matched && dealReviewPlayers(review).length > 0;
  const panel = document.querySelector<HTMLDialogElement>("#panel");
  if (panel?.open) panel.close();
  appTab = "review";
  render();
  return true;
}
function dealReviewPlayers(r: DealReview): DealReviewPlayer[] {
  const players = (r.players || []).map(p => ({...p}));
  if (players.length) return players.sort((a, b) => a.seat - b.seat);
  return (r.deal.names || []).map((name, seat) => ({seat, name}));
}
function dealReviewPosition(r: DealReview, step: DealReviewStep): string {
  if (step.final) return t("web.deals.final_position");
  const move = (step.eventIndex ?? step.index) + 1;
  const label = t("web.deals.step", {p0: move, p1: r.deal.events});
  return step.trick ? `${label} · ${t("web.deals.trick")}` : label;
}
function dealNextEventForSeat(r: DealReview, from: number, seat: number): {index: number; event: DealEvent} | null {
  for (let i = Math.max(0, from); i < r.steps.length; i++) {
    const ev = r.steps[i].event;
    if (ev && ev.seat === seat) return {index: i, event: ev};
  }
  return null;
}
function dealReviewControls(step: DealReviewStep): string {
  const r = dealReview!;
  let next = `<p class="muted deal-review-help">${t("web.deals.review_help")}</p>`;
  if (dealHintSeat != null) {
    const seat = dealHintSeat;
    const name = esc(dealReviewPlayers(r).find(p => p.seat === seat)?.name || r.deal.names?.[seat] || t("web.deals.seat", {p0: seat + 1}));
    const found = dealNextEventForSeat(r, dealStep, seat);
    if (found) {
      const target = r.steps[found.index];
      const move = (target?.eventIndex ?? found.index) + 1;
      next = `<section class="deal-next-move" data-deal-next><h4>${name} · ${t("web.deals.next_move")}: ${esc(dealCommandText(found.event))}</h4>${dealMeta(found.event)}${found.index === dealStep ? "" : `<button type="button" data-deal-step-to="${found.index}">${t("web.deals.go_to_step", {p0: move})}</button>`}</section>`;
    } else {
      next = `<section class="deal-next-move" data-deal-next><h4>${name}</h4><p class="muted">${t("web.deals.no_next_move")}</p></section>`;
    }
  }
  return `${next}<div class="deal-hint-box" id="deal-hint-box">${renderDealHint()}</div>`;
}
interface ReviewCardSnap {
  zone: string;
  card: number;
  rect: DOMRect;
  html: string;
}
function reviewCardZone(el: HTMLElement): string {
  if (el.closest('.trick-cards')) return 'trick';
  if (el.closest('.hand')) return 'hand';
  if (el.closest('.player-cards')) return 'exposed';
  if (el.closest('.discard-tray')) return 'discard';
  return 'table';
}
function reviewZonePriority(zone: string): number {
  return zone === 'hand' || zone === 'exposed' ? 3 : zone === 'trick' ? 2 : 1;
}
function snapshotReviewCards(): ReviewCardSnap[] {
  const out: ReviewCardSnap[] = [];
  document.querySelectorAll<HTMLElement>('.playing-field .trick-cards .card, .hand-area .hand .card, .playing-field .player .player-cards .card, .playing-field .dealer-hand .card, .discard-tray .card').forEach(el => {
    const raw = el.dataset.cardValue;
    if (raw === undefined) return;
    const card = Number(raw);
    const rect = el.getBoundingClientRect();
    if (!Number.isFinite(card) || !rect.width || !rect.height) return;
    out.push({zone: reviewCardZone(el), card, rect, html: el.outerHTML});
  });
  return out;
}
// Review steps move cards between the hands, the trick and the collected
// stack with the same flight animation the live table uses when a card is
// played; the trick itself is laid out around the fixed bottom seat.
function animateReviewStep(oldCards: ReviewCardSnap[], oldTaken: number[], v: View) {
  if (!oldCards.length || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;
  const duration = interfaceConfig.cardFlightDurationMs;
  const oldByZone = new Map<string, ReviewCardSnap>();
  const oldByCard = new Map<number, ReviewCardSnap>();
  for (const snap of oldCards) {
    oldByZone.set(`${snap.zone}:${snap.card}`, snap);
    const prior = oldByCard.get(snap.card);
    if (!prior || reviewZonePriority(snap.zone) > reviewZonePriority(prior.zone)) oldByCard.set(snap.card, snap);
  }
  const present = new Set<number>();
  const animate = (el: HTMLElement, from: ReviewCardSnap, to: DOMRect, extra?: Keyframe) => {
    if (typeof el.animate !== 'function' || !to.width || !to.height) return;
    const dx = from.rect.left - to.left;
    const dy = from.rect.top - to.top;
    const sx = from.rect.width / to.width;
    const sy = from.rect.height / to.height;
    if (Math.abs(dx) < 1.5 && Math.abs(dy) < 1.5 && Math.abs(sx - 1) < .03 && Math.abs(sy - 1) < .03) return;
    el.style.zIndex = '8';
    const motion = el.animate([
      {...(extra || {}), transformOrigin: 'top left', transform: `translate(${dx}px, ${dy}px) scale(${sx}, ${sy})`},
      {...(extra || {}), transformOrigin: 'top left', transform: 'translate(0px, 0px) scale(1, 1)'},
    ], {duration, easing: 'cubic-bezier(.22,.61,.36,1)'});
    reviewFlights.push(motion);
    const clear = () => el.style.removeProperty('z-index');
    motion.finished.then(clear, clear);
  };
  document.querySelectorAll<HTMLElement>('.playing-field .trick-cards .card, .hand-area .hand .card, .playing-field .player .player-cards .card').forEach(el => {
    const raw = el.dataset.cardValue;
    if (raw === undefined) return;
    const card = Number(raw);
    present.add(card);
    const zone = reviewCardZone(el);
    const from = oldByZone.get(`${zone}:${card}`) || oldByCard.get(card);
    if (!from) return;
    animate(el, from, el.getBoundingClientRect());
  });
  const leaving = oldCards.filter(snap => snap.zone === 'trick' && !present.has(snap.card));
  if (!leaving.length) return;
  const winner = v.players.findIndex((_, i) => (v.taken?.[i] || 0) > (oldTaken[i] || 0));
  if (winner < 0) return;
  const targetEl = winner === v.seat
    ? document.querySelector<HTMLElement>('.hand-area .own-taken')
    : document.querySelector<HTMLElement>(`.player[data-seat="${winner}"] .top-card-stats [data-taken]`);
  const target = targetEl?.getBoundingClientRect();
  if (!target || !target.width) return;
  for (const snap of leaving) {
    const ghost = document.createElement('div');
    ghost.className = 'review-flight';
    ghost.setAttribute('aria-hidden', 'true');
    ghost.style.left = `${snap.rect.left}px`;
    ghost.style.top = `${snap.rect.top}px`;
    ghost.style.width = `${snap.rect.width}px`;
    ghost.style.height = `${snap.rect.height}px`;
    ghost.innerHTML = snap.html.replace(/^<button\b/, '<div').replace(/<\/button>$/, '</div>');
    document.body.append(ghost);
    if (typeof ghost.animate !== 'function') { ghost.remove(); continue; }
    const dx = target.left + target.width / 2 - (snap.rect.left + snap.rect.width / 2);
    const dy = target.top + target.height / 2 - (snap.rect.top + snap.rect.height / 2);
    const scale = Math.max(.2, Math.min(target.width / snap.rect.width, target.height / snap.rect.height));
    const motion = ghost.animate([
      {transform: 'translate(0, 0) scale(1)', opacity: 1},
      {transform: `translate(${dx}px, ${dy}px) scale(${scale})`, opacity: .25},
    ], {duration, easing: 'cubic-bezier(.4, 0, .2, 1)', fill: 'forwards'});
    reviewFlights.push(motion);
    const done = () => ghost.remove();
    motion.finished.then(done, done);
  }
}
function paintTable(v: View, reviewStep: DealReviewStep | null) {
  const review = !!reviewStep;
  const reviewData = review ? dealReview : null;
  const reviewDealKey = review && reviewData ? `${reviewData.deal.id}/${reviewData.seat}` : '';
  const reviewStepKey = review ? `${reviewDealKey}/${dealStep}` : '';
  const previousPaint = review ? reviewLastPaint : null;
  const reviewMoved = review && !!previousPaint && previousPaint.dealKey === reviewDealKey && previousPaint.stepKey !== reviewStepKey;
  const oldCards = reviewMoved ? snapshotReviewCards() : null;
  const oldTaken = reviewMoved && previousPaint ? previousPaint.taken : [];
  document.body.classList.add("at-table");
  document.body.classList.toggle("reviewing", review);
  document.body.dataset.stage = v.stage;
  const mine = !review && v.actor === v.seat;
  const actingSeat = review ? (reviewStep!.event?.seat ?? -1) : (status.paused ? -1 : waitedSeat(v));
  const turnText = review
    ? (actingSeat >= 0 && v.players[actingSeat] ? `${t("web.main.text192", {p0: v.players[actingSeat].name})}` : stages[v.stage])
    : status.paused ? t("web.main.text194") : actingSeat < 0 ? stages[v.stage] : actingSeat === v.seat ? t("web.main.text193") : `${t("web.main.text192", {p0: v.players[actingSeat]?.name || ""})}`;
  const title = v.allPass
    ? passLabel(v)
    : contract(v.contract || v.bid);
  const other = v.players
    .map((p, i) => ({ p, i }))
    .filter((x) => x.i !== v.seat)
    .sort(
      (a, b) =>
        ((a.i - v.seat + v.players.length) % v.players.length) -
        ((b.i - v.seat + v.players.length) % v.players.length),
    );
  const hand = ordered((v.hand || []).filter(c => !(v.stage === "discard" && talonThrown(v) && v.talon?.includes(c))));
  const playedTalon = !v.allPass && ["play", "trick", "round", "finished"].includes(v.stage) && !!v.contract;
  const dealerCollected = Math.max(0, (v.taken?.[v.dealer] || 0) - (v.stage === "trick" && v.winner === v.dealer ? 1 : 0));
  const dealerPassHand = v.trickNo === 0
    ? `<span class="card-back" style="visibility:hidden" aria-hidden="true"></span><div class="card-back" aria-label="${t("web.main.text186")}"></div>`
    : dealerCollected > 0
      ? `<div class="collected-tricks" role="img" aria-label="${t("web.main.text189", {p0: dealerCollected})}" title="${t("web.main.text190", {p1: dealerCollected})}">${Array.from({length: Math.min(dealerCollected * 4, 6)}, (_, i) => `<div class="card-back" style="--stack-index:${i}" aria-hidden="true"></div>`).join("")}</div>`
      : "";
  const dealerHand = v.misereCards?.length ? misereTracker(v) : v.allPass && v.players.length === 4 ? (dealerPassHand ? `<div class="revealed-talon dealer-hand" aria-label="${t("web.main.text188")}">${dealerPassHand}</div>` : "") : v.allPass && v.players.length === 3 ? (v.trickNo < 2 ? `<div class="revealed-talon dealer-hand" aria-label="${t("web.main.text187")}">${[0,1].map(i=>i<v.trickNo ? '<span class="card-back" style="visibility:hidden" aria-hidden="true"></span>' : i<(v.talon?.length || 0) ? card(v.talon![i]) : `<div class="card-back" aria-label="${t("web.main.text186")}"></div>`).join("")}</div>` : "") : v.stage === "auction" || (v.talon?.length && ["discard", "defend", "option", "return", "dealer-choice", "dealer-whist", "mode"].includes(v.stage)) || playedTalon ? `<div class="revealed-talon dealer-hand${v.players.length === 4 && v.stage !== "auction" && !playedTalon && !v.talonShown ? " talon-temp" : ""}" aria-label="${t("web.main.text187")}">${v.stage === "auction" || (playedTalon && !v.talonShown) ? `<div class="card-back" aria-label="${t("web.main.text186")}"></div><div class="card-back" aria-label="${t("web.main.text186")}"></div>` : (v.talon || []).map(c => card(c)).join("")}</div>` : "";
  const canSelect =
    !review && mine && v.claim == null && !status.paused && ((v.stage === "play" && v.turn === v.seat) || (v.stage === "discard" && !talonThrown(v)));
  const mainPlayer = review && reviewData ? (dealReviewPlayers(reviewData).find(p => p.seat === v.seat)?.name || '') : '';
  const heading = review && reviewData
    ? `<section class="table-heading review-heading"><div><div class="heading-title"><h1>${esc(title)}</h1><small class="review-context">${esc((reviewData.deal.names || []).join(" · "))} · ${esc(t("web.deals.round", {p0: reviewData.deal.round}))} · ${esc(stages[v.stage] || v.stage)} · <span class="deal-position">${esc(dealReviewPosition(reviewData, reviewStep!))}</span></small></div><button type="button" class="quiet deal-main-seat" data-deal-seat-change title="${esc(t("web.deals.change_main"))}">${esc(t("web.deals.main_player", {p0: mainPlayer}))}</button><button type="button" class="quiet" data-deal-review-close>← ${t("web.deals.deals_back")}</button></div></section>`
    : `<section class="table-heading"><div><div class="heading-title"><h1>${v.stage === "lobby" ? t("web.main.text163") : esc(title)}</h1>${passReminder(v) ? `<small class="pass-reminder">${esc(passReminder(v))}</small>` : ""}</div><button data-panel="score">${tableProgress(v)}</button></div></section>`;
  const dealNumbers = review && reviewData ? dealNumberColumnHTML(reviewData) : "";
  $("#app").innerHTML =
    `${dealNumbers}${heading}
 <div class="playing-field ${v.players.length === 3 ? "three-player-table" : ""}"><section class="opponents">${other
   .map(
     ({ p, i }) =>
       `<article data-seat="${i}" class="player ${(i-v.seat+v.players.length)%v.players.length === 1 ? 'player-left' : 'player-right'} ${v.players.length === 4 && (i - v.seat + 4) % 4 === 2 ? "player-top" : ""} ${actingSeat === i ? "active" : ""} ${review && dealHintSeat === i ? "hint-seat" : ""} ${!review && !p.bot && !status.connected[i] ? "connection-lost" : ""}"><div class="player-info"><div class="speech">${esc(role(v, i))}</div>${!review && !p.bot && !status.connected[i] ? `<small class="reconnecting-label">${t("web.main.text164")}<span class="connection-detail">${esc(connectionDetail(i))}</span></small>` : ""}${actingSeat === i ? `<span class="turn-badge">${t("web.main.text165")}</span>` : ""}${p.bot ? "" : `<div class="avatar">${esc(p.name.slice(0, 1))}</div>`}<div><strong>${p.bot ? (review ? "" : botModelIcon(v,i)) : ""}${esc(p.name)}</strong>${review ? "" : p.bot ? (v.aiVoiceBots ? botVoiceIcons(i) : "") : tableVoiceIcon(i, false)}<div class="seat-marks">${v.stage !== "lobby" && v.round > 0 ? `<span data-taken title="${t("web.main.text166")}">${v.taken?.[i] || 0}</span>${i === (v.dealer + 1) % v.players.length ? `<span class="first-hand">${t("web.main.text162")}</span>` : ""}` : ""}</div></div></div><div class="player-cards"${review ? ` data-deal-seat="${i}"` : ""}>${(v.players.length === 4 && i === v.dealer ? dealerHand : "") + (p.cards?.length
           ? `<div class="exposed">${groupedCards(p.cards, c => card(c, mine && v.claim == null && !status.paused && v.stage === "play" && v.turn === i, mine && v.stage === "play" && v.turn === i && !(v.legal || []).includes(c), review ? i : undefined))}</div>`
           : p.count
             ? v.players.length === 4 && (i - v.seat + 4) % 4 === 2
               ? `<div class="closed-hand" aria-label="${t("web.main.text167", {p0: p.count})}">${Array.from({length: p.count}, () => `<div class="card-back"></div>`).join("")}</div>`
               : `<div class="card-back" aria-label="${t("web.main.text167", {p0: p.count})}"><span>${p.count}</span></div>`
             : "")}</div><div class="top-card-stats">${v.stage !== "lobby" && v.round > 0 ? `<span data-taken title="${t("web.main.text166")}">${v.taken?.[i] || 0}</span>` : ""}</div></article>`,
   )
   .join("")}</section>

 ${v.stage === "lobby"
     ? `<section class="center lobby"><div class="table-symbol">♠</div><h2>${t("web.main.text173", {p0: v.players.length})}</h2><p>${rulesSummary(v.rules || defaultRules, v.target)}</p>${review ? "" : `<button data-panel="settings" class="quiet">${t("web.main.text174")}</button>${appearance.debug && status.host && !v.players[0].ready ? `<button data-panel="debug-bots">${t("web.main.text172", {p0: debugBotsLabel(v.debugBots)})}</button>` : appearance.debug && v.debugBots ? `<p>${t("web.main.text172", {p0: debugBotsLabel(v.debugBots)})}</p>` : ""}`}</section>`
     : `<section class="center"><div class="table-announcement"><div class="turn-message">${esc(title)}<br>${esc(turnText)}</div>${v.players.length === 3 ? dealerHand : ""}</div>${poolDrawing(v, esc, {teeth: teethAllowed(v), dots: appearance.poolDots !== false})}<div class="trick-label">${v.stage === "trick" ? `${t("web.main.text170", {p0: esc(v.players[v.winner]?.name)})}` : v.stage === "round" || v.stage === "finished" ? t("web.main.text169") : `${t("web.main.text168", {p0: Math.min(v.trickNo + 1, 10)})}`}</div><div class="trick-cards">${(["play", "trick"].includes(v.stage) ? v.trick || [] : []).filter(p => p.seat >= 0).map((p, n) => {
      const rel = p.seat < 0 ? -1 : (p.seat - v.seat + v.players.length) % v.players.length;
      const pos = rel === 0 ? "self" : rel === 1 ? "left" : v.players.length === 4 && rel === 2 ? "top" : "right";
      return `<div class="trick-seat-${pos}" style="--trick-order:${n}">${card(p.card)}<small>${p.seat < 0 ? t("web.main.text171") : esc(v.players[p.seat].name)}</small></div>`;
    }).join("") || ""}</div>${!review && (v.stage === "round" || v.stage === "finished") ? roundSummary(v) : ""}</section>`}
 </div>${!review && v.stage === "discard" && mine && talonThrown(v) ? `<section class="discard-tray-spacer" aria-hidden="true"></section>` : ""}${!review && v.stage === "discard" && mine && !talonThrown(v) ? `<section class="discard-tray" aria-label="${t("web.main.text175")}"><span>${t("web.main.text176", {p0: selected.length})}</span>${selected.map(c => card(c, true)).join("")}</section>` : ""}<section data-seat="${v.seat}" class="hand-area ${actingSeat === v.seat ? "active-hand" : ""} ${review && dealHintSeat === v.seat ? "hint-seat" : ""}"><div class="hand-label"><strong>${esc(v.players[v.seat].name)} ${v.players[v.seat].bot || review ? "" : tableVoiceIcon(v.seat, true) + ownBotIcons(v)} <span class="own-taken" data-taken title="${t("web.main.text166")}">${v.taken?.[v.seat] || 0}</span> <small>${t("web.main.text185", {p10: esc(role(v, v.seat)), p11: v.dealer === v.seat ? t("web.main.text177") : ""})}</small></strong><span>${review ? "" : v.stage === "finished" ? t("web.main.text184") : v.stage === "round" ? t("web.main.text183") : mine && v.claim == null && v.stage === "play" && v.turn !== v.seat ? `${t("web.main.text182", {p0: esc(v.players[v.turn].name)})}` : mine ? t("web.main.text181") : v.stage === "lobby" ? t("web.main.text180") : `${t("web.main.text179", {p0: esc(v.players[v.actor]?.name || t("web.main.text178"))})}`}</span></div>${v.players.length === 4 && v.seat === v.dealer ? dealerHand : ""}<div class="hand"${review ? ` data-deal-seat="${v.seat}"` : ""} style="--count:${Math.max(hand.length, 1)}">${groupedCards(hand.filter(c => v.stage !== "discard" || talonThrown(v) || !selected.includes(c)), c => card(c, canSelect , canSelect && v.stage === "play" && !(v.legal || []).includes(c), review ? v.seat : undefined))}</div><div class="action-area ${review ? "review-area" : ""}">${review ? dealReviewControls(reviewStep!) : actionControls(v)}</div></section>`;
  document.querySelector('.playing-field')?.insertAdjacentHTML('beforeend', lastTrick(v) + (review ? "" : shortPauseButton(v)));
  if (review) {
    reviewLastPaint = {dealKey: reviewDealKey, stepKey: reviewStepKey, taken: [...(v.taken || [])]};
    if (oldCards) {
      const seq = ++reviewPaintSeq;
      requestAnimationFrame(() => {
        if (seq === reviewPaintSeq && document.body.classList.contains('reviewing')) animateReviewStep(oldCards, oldTaken, v);
      });
    }
  } else {
    reviewLastPaint = null;
  }
  if(!review && status.host && v.debugWaitingSeat!=null) {
    document.querySelector<HTMLElement>(`.bot-model-icon[data-bot-seat="${v.debugWaitingSeat}"]`)?.closest<HTMLElement>('.player')?.setAttribute('data-debug-waiting',String(v.debugWaitingSeat));
  }
  if (!review && v.players.length === 3 && v.stage !== 'lobby' && v.round > 0 && v.seat === (v.dealer + 1) % v.players.length) {
    document.querySelector('.hand-label > strong')!.insertAdjacentHTML('beforeend', `<span class="first-hand own-first-hand">${t("web.main.text162")}</span>`);
  }
}
function updateRail() {
  for (const tab of document.querySelectorAll<HTMLButtonElement>('[data-app-tab]')) {
    const active = tab.dataset.appTab === appTab;
    tab.setAttribute('aria-selected', String(active));
    tab.tabIndex = active ? 0 : -1;
  }
  const group = document.querySelector<HTMLElement>('#rail-review');
  if (!group) return;
  const r = dealReview;
  // The review controls keep fixed positions for the whole review: they stay
  // visible and only become disabled while a picker or request is busy.
  const visible = !!r && r.steps.length > 0 && appTab === 'review';
  group.hidden = !visible;
  if (!r || !visible) return;
  const locked = dealSeatPicker || document.body.classList.contains('busy');
  const last = r.steps.length - 1;
  const pool = dealReviewPoolInfo(r);
  const hasPreviousDeal = pool.index > 0;
  const hasNextDeal = pool.index >= 0 && pool.index < pool.deals.length - 1;
  const prev = group.querySelector<HTMLButtonElement>('[data-deal-step="-1"]');
  const next = group.querySelector<HTMLButtonElement>('[data-deal-step="1"]');
  const hint = group.querySelector<HTMLButtonElement>('[data-deal-hint]');
  if (prev) prev.disabled = locked || (dealStep <= 0 && !hasPreviousDeal);
  if (next) next.disabled = locked || (dealStep >= last && !hasNextDeal);
  const step = r.steps[dealStep];
  if (hint) {
    hint.hidden = false;
    hint.disabled = locked || dealHintBusy || !step?.event;
    hint.setAttribute('aria-busy', String(dealHintBusy));
  }
}
function debugBotsLabel(mode?: string) { return mode === "pass" ? t("web.main.text099") : mode === "misere" ? t("web.main.text098") : t("web.main.text100"); }
function actionControls(v: View) {
  if(status.host && v.debugWaitingSeat!=null) return `<span class="drag-hint">${t('web.debug.wait',{p0:esc(v.players[v.debugWaitingSeat].name)})}</span>`;
  const fillBots = status.host && v.stage === "lobby" && status.freeSeats > 0
    ? `<button type="button" data-action="fill-bots" class="fill-bots-icon" aria-label="${t("web.main.text161")}" title="${t("web.main.text161")}"><svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="4" y="7" width="16" height="14" rx="3"/><path d="M12 3v4M2 12v5M22 12v5M9 17h6"/><circle cx="8" cy="12" r="1"/><circle cx="16" cy="12" r="1"/></svg></button>` : '';
  const acts = [...(v.actions || [])].filter(a => a !== "play" && a !== "collect" && a !== "next");
  if(acts.includes('bid') && acts.includes('pass')){acts.splice(acts.indexOf('bid'),1);acts.unshift('bid');}
  if (v.claim != null && !status.paused) return `<span class="drag-hint claim-text">${t("web.main.text160", {p0: esc(v.players[v.declarer].name), p1: trickCount(v.claim), p2: (v.taken[v.declarer] || 0)+v.claim})}</span>${acts.includes("accept-claim") ? `<button data-action="accept-claim" class="primary">${t("web.main.text158")}</button><button data-action="reject-claim">${t("web.main.text159")}</button>` : `<span class="muted">${t("web.main.text157")}</span>`}`;
  if (v.stage === "trick") return `<span class="muted">${t("web.main.text156")}</span>`;
  if ((v.actions || []).includes("play") && !status.paused) return `<span class="drag-hint">${t("web.main.text155")}</span>${acts.includes("claim") ? `<button data-action="claim">${t("web.main.text154")}</button>` : ""}`;
  if (status.paused) return fillBots + `<p class="muted">${v.manualPaused ? `${t(v.pausedBy === v.seat ? "web.main.text153" : "web.pause.wait_owner", {p0: esc(v.players[v.pausedBy || 0]?.name)})}` : t("web.main.text152")}${status.roomMode && status.room && !status.roomOnline ? ` <span>${t("web.connection.server")}</span>` : ""}</p>`;
  // The declarer may still change the choice until a defender has answered.
  if (v.stage === "defend" && v.canRevise) return `<span class="drag-hint">${t("web.main.change_choice")}</span><button data-action="revise" class="primary">${t("web.main.text144")}</button>${v.reviseThree ? `<button data-action="without-three" title="${t("web.main.text147")}">${t("web.main.text148")}</button>` : ""}`;
  if (v.stage === "dealer-choice" && acts.includes("dealer-skip")) {
    const defenders = [1, 2].map(offset => {
      let seat = v.declarer;
      for (let i = 0; i < offset; i++) { do { seat = (seat + 1) % 4; } while (seat === v.dealer); }
      return seat;
    });
    return `<span class="drag-hint">${t("web.dealer_whist.choose")}</span><button data-action="dealer-skip">${t("web.dealer_whist.no")}</button>${defenders.map((seat,i)=>`<button data-action="dealer-${i===0?'first':'second'}">${t(i===0?'web.dealer_whist.first':'web.dealer_whist.second')} · ${esc(v.players[seat].name)}</button>`).join('')}`;
  }
  if (v.stage === "dealer-whist" && acts.includes("whist")) return `<span class="drag-hint">${t("web.dealer_whist.inspect", {p0: esc(v.players[v.dealerLook!].name)})}</span><button data-action="whist" class="primary">${actions.whist}</button><button data-action="pass">${actions.pass}</button>`;
  if (acts.includes("declare")) {
    return `<span class="drag-hint">${talonThrown(v) ? t("web.main.text146") : t("web.main.text145")}</span><button data-action="declare" class="primary" ${!talonThrown(v) && selected.length !== 2 ? "disabled" : ""}>${t("web.main.text144")}</button>${acts.includes("without-three") ? `<button data-action="without-three" title="${t("web.main.text147")}">${t("web.main.text148")}</button>` : ""}${acts.includes("show-talon") ? `<button data-action="show-talon" aria-pressed="${!!v.talonShown}" title="${t("web.main.text151")}">${v.players.length === 4 ? t("web.main.text150") : t("web.main.text149")}</button>` : ""}`;
  }
  const pulseReady = startWaitingTable===v.id && status.host && !v.players[v.seat].ready && v.players.every((p,i)=>i===v.seat || p.ready);
  return `${acts.includes("ready") ? `<label class="contract-picker">${t("web.connection_setup.text008")}<input id="player-name" maxlength="24" value="${esc(v.players[v.seat].name)}"></label>` : ""}${fillBots}${acts.map(a => {
    if (a==='start' && startWaitingTable===v.id) return `<button data-action="start" class="primary" disabled aria-busy="true" title="${esc(t('web.start.not_ready',{p0:v.players.filter(p=>!p.ready).map(p=>p.name).join(', ')}))}"><span class="connection-spinner" aria-hidden="true"></span>${t('web.start.waiting')}</button>`;
    return `<button data-action="${a}" class="${["play","start","next","ready","bid"].includes(a) ? "primary" : ""}${a==='ready' && pulseReady ? ' ready-attention' : ''}" ${a === "play" && selected.length !== 1 ? "disabled" : ""}>${a === "bid" ? t("web.main.text144") : a === "ready" && v.players[v.seat].ready ? t("web.main.text143") : a === "half" ? halfLabel(v) : actions[a]}</button>`;
  }).join("")}`;
}
function roundSummary(v: View) {
  if (summaryHidden) return "";
  const l = v.history?.at(-1);
  const saveDeal = status.host && appearance.dealSaveMode === "manual" ? `<button type="button" data-deal-save>${t("web.deals.save")}</button>` : "";
  return `<div class="round-summary" data-dismiss-summary tabindex="0" aria-label="${t("web.main.text140")}"><button class="summary-close" data-close-summary aria-label="${t("web.main.text141")}">×</button><h2>${v.stage === "finished" ? t("web.main.text137") : t("web.main.text136")}</h2>${v.players.map((p, i) => `<div><span>${esc(p.name)}</span><strong>${v.stage === "finished" ? `${t("web.main.text139", {p0: wholeWhists(v.results)[i].toLocaleString(locale)})}` : `${t("web.main.text138", {p0: l?.pool[i] || 0, p1: l?.mountain[i] || 0})}`}</strong></div>`).join("")}${l?.amnesty ? `<p class="muted">${amnestyText(l)}</p>` : ""}${saveDeal}<button data-panel="score">${t("web.main.text142")}</button></div>`;
}
function updateCreateLimit(r = appearance.tableRules || defaultRules, target = appearance.poolTarget || 30) {
  const form = document.querySelector<HTMLFormElement>('#create-form');
  if (!form) return;
  const timed = r.endCondition === 'time';
  form.querySelector<HTMLElement>('[data-pool-limit]')!.hidden = timed;
  form.querySelector<HTMLElement>('[data-time-limit]')!.hidden = !timed;
  form.querySelector<HTMLInputElement>('[name="target"]')!.value = String(target);
  form.querySelector<HTMLInputElement>('[name="minutes"]')!.value = String(r.minutes);
}
  function renderStart() {
  if(status.roomMode&&!status.room){roomUI.picker($("#app"));return;}
  if ($("#create-form")) return;
    const savedName = appearance.name || t("web.main.text001");
    $("#app").innerHTML =
    `<section class="welcome"><p class="eyebrow">${t("web.main.text123")}</p><h1>${t("web.main.text124")}</h1><p>${t("web.main.text125")}<br>${t("web.main.text126")}</p></section><section class="start-grid"><form id="create-form" class="surface"><h2>${t("web.main.text127")}</h2><label>${t("web.connection_setup.text008")}<input name="name" maxlength="24" value="${t("web.main.text001")}" required></label><div class="form-row"><label>${t("web.main.text128")}<select name="players"><option>3</option><option>4</option></select></label><label>${t("web.main.text129")}<input name="target" type="number" min="1" max="1000" value="${appearance.poolTarget || 30}" required></label></div><label class="check"><input name="bots" type="checkbox"> ${t("web.main.text130")}</label><div class="form-row start-actions"><button class="primary" type="submit">${t("web.main.text131")}</button><button class="secondary" type="button" data-auto-join>${t("web.main.text132")}</button></div></form><div class="surface"><div id="saves"><p class="muted">${t("web.main.text134")}</p></div><button type="button" id="party-history">${t("web.main.text024")}</button><button id="finish-party" class="danger" type="button">${t("web.main.text135")}</button></div></section>`;
    const targetLabel = document.querySelector<HTMLInputElement>('#create-form [name="target"]')!.parentElement!;
    targetLabel.dataset.poolLimit = '';
    targetLabel.insertAdjacentHTML('afterend', `<label data-time-limit hidden>${t("web.main.text007")}<input name="minutes" type="number" min="1" max="1440" value="60" required></label>`);
    updateCreateLimit();
    document.querySelector<HTMLSelectElement>('#create-form [name="players"]')!.value = String(appearance.playerCount || 3);
    const nameInput = document.querySelector<HTMLInputElement>('#create-form input[name="name"]');
    if(status.roomMode){
      document.querySelector('.welcome')!.insertAdjacentHTML('beforebegin','<section id="room-roster"></section>');
      document.querySelector('[data-auto-join]')?.remove();
      const bots=document.querySelector<HTMLInputElement>('[name="bots"]')!;bots.checked=true;
      bots.parentElement!.lastChild!.textContent=t("web.main.text122");
      if(status.roomLocal) {
        bots.disabled=true;
        const hint=document.querySelector('.surface > p');if(hint)hint.textContent=t('web.local.hint'); // раньше здесь было «!»: при отсутствии абзаца отрисовка обрывалась и имя не подставлялось
      }
      const players=document.querySelector<HTMLSelectElement>('[name="players"]')!;players.value=String(appearance.playerCount || (status.room!.members.filter(m=>m.online).length===4?4:3));
      roomUI.paint();
    }
    if (nameInput) nameInput.value = savedName;
    void loadSaves();
}
async function loadSaves() {
  try {
    const saves = await rpc<SaveInfo[]>("list");
    for (const save of saves) save.names = save.names || [];
    if (!$("#saves")) return;
    $("#saves").innerHTML =
      `<h3>${t("web.main.text121", {p0: saves.length})}</h3>${saves.length ? `<select id="saved-party" aria-label="${t("web.main.text118")}" style="width:100%;min-width:0;max-width:100%">${saves.map((s) => `<option value="${esc(s.id)}">${t("web.main.text117", {p1: esc(s.names.join(" · ") || t("web.main.text114")), p2: s.host ? t("web.main.text116") : t("web.main.text115"), p3: s.round, p4: esc(stages[s.stage] || t("web.main.text076")), p5: esc(s.id.slice(0, 8))})}</option>`).join("")}</select><div class="toolbar"><button id="resume-save" class="primary">${t("web.main.text119")}</button><button id="delete-save">${t("web.main.text120")}</button></div>` : `<p class="muted">${t("web.main.text113")}</p>`}`;
  } catch (e) {
    notice(String(e));
  }
}
function dealSourceLabel(source?: string): string {
  const map: Record<string, string> = {
    human: t("web.deals.source_human"),
    "local-bot": t("web.deals.source_local_bot"),
    "ai-model": t("web.deals.source_ai_model"),
    "forced-fallback": t("web.deals.source_forced_fallback"),
  };
  return map[source || "human"] || source || "";
}
function dealCommandText(c: {action: string; cards?: number[]; contract?: Contract | null; tricks?: number; aim?: number}): string {
  const parts = [actions[c.action] || c.action];
  if (c.contract) parts.push(contract(c.contract));
  if (c.tricks) parts.push(String(c.tricks));
  if (c.aim !== undefined) parts.push(String(c.aim));
  const cards = (c.cards || []).map((c) => `${ranks[c % 8]}${suits[c >> 3]}`).join(" ");
  if (cards) parts.push(cards);
  return parts.join(" · ");
}
function dealMeta(ev: DealEvent): string {
  const bits = [`${t("web.deals.source")}: ${esc(dealSourceLabel(ev.source))}`];
  if (ev.model) bits.push(t("web.deals.model", {p0: esc(ev.model)}));
  if (ev.search) bits.push(t("web.deals.search_stats", {p0: ev.search.samples || 0, p1: ev.search.nodes || 0, p2: ev.search.elapsedMs || 0}));
  return `<p class="muted">${bits.join(" · ")}</p>${ev.why ? `<p>${t("web.deals.why")}: ${esc(ev.why)}</p>` : ""}`;
}
function dealCardsRow(cards: number[], label: string): string {
  return cards.length ? `<h4>${label}</h4><div class="deal-trick">${cards.map((c) => miniCard(c)).join("")}</div>` : "";
}
function dealHandsHTML(view: View): string {
  return `<div class="deal-hands">${view.players.map((p, i) => `<div class="deal-hand"><div class="deal-hand-head"><strong>${esc(p.name)}</strong>${i === view.dealer ? ` <small>${t("web.main.text248")}</small>` : ""}${i === view.declarer && (view.contract || view.bid) ? ` <small>${esc(contract(view.contract || view.bid))}</small>` : ""} <small>${t("web.deals.taken")}: ${view.taken?.[i] || 0}</small></div><div class="deal-cards">${(p.cards || []).map((c) => miniCard(c)).join("")}</div></div>`).join("")}</div>`;
}
function dealTrickHTML(view: View): string {
  const trick = view.trick || [];
  if (trick.length) return `<h4>${t("web.deals.trick")}</h4><div class="deal-trick">${trick.map((p) => `<div>${miniCard(p.card)}<small>${esc(view.players[p.seat]?.name || "")}</small></div>`).join("")}</div>`;
  const last = view.lastTrick || [];
  if (last.length) return `<h4>${t("web.deals.last_trick")}</h4><div class="deal-trick">${last.map((p) => `<div>${miniCard(p.card)}<small>${esc(view.players[p.seat]?.name || "")}</small></div>`).join("")}</div>`;
  return "";
}
function dealScoreHTML(view: View): string {
  if (!view.pool?.length || !view.players?.length) return "";
  return `<table class="deal-score"><thead><tr><th></th>${view.players.map((p) => `<th>${esc(p.name)}</th>`).join("")}</tr></thead><tbody><tr><th>${t("web.main.text006")}</th>${view.pool.map((v) => `<td>${v}</td>`).join("")}</tr><tr><th>${t("web.main.text049")}</th>${(view.mountain || []).map((v) => `<td>${v}</td>`).join("")}</tr></tbody></table>`;
}
function renderDealHint(): string {
  if (dealHintBusy) return `<p class="muted">${t("web.deals.hinting")}</p>`;
  const h = dealHint;
  if (!h) return "";
  const lines = [`<p><strong>${t("web.deals.hint_command", {p0: esc(dealCommandText(h.command))})}</strong></p>`];
  lines.push(`<p class="muted">${t("web.deals.source")}: ${esc(dealSourceLabel(h.source))}${h.model ? ` · ${t("web.deals.model", {p0: esc(h.model)})}` : ""}</p>`);
  if (h.why) lines.push(`<p>${t("web.deals.why")}: ${esc(h.why)}</p>`);
  else if (h.source === "ai-model") lines.push(`<p class="muted">${t("web.deals.hint_no_why")}</p>`);
  if (h.search) lines.push(`<p class="muted">${t("web.deals.search_stats", {p0: h.search.samples || 0, p1: h.search.nodes || 0, p2: h.search.elapsedMs || 0})}</p>`);
  lines.push(`<p class="${h.matches ? "deal-hint-same" : "deal-hint-diff"}">${h.matches ? t("web.deals.hint_same") : t("web.deals.hint_diff", {p0: esc(dealCommandText(h.event))})}</p>`);
  return lines.join("");
}
function formatDealDate(when: number): string {
  return when ? new Date(when).toLocaleString(locale, {day:"2-digit",month:"2-digit",year:"numeric",hour:"2-digit",minute:"2-digit",hour12:false}) : "";
}
function dealDate(d: DealInfo): string {
  return formatDealDate(d.finishedAt || d.createdAt || 0);
}
function dealInfoMeta(d: DealInfo): string {
  const parts = [t("web.deals.round", {p0: d.round})];
  const date = dealDate(d);
  if (date) parts.push(date);
  parts.push(t("web.deals.events", {p0: d.events}));
  if (!d.complete) parts.push(t("web.deals.incomplete"));
  return parts.join(" · ");
}
interface DealPool { key: string; table?: string; name?: string; deals: DealInfo[]; first: number; latest: number; }
function dealPools(deals: DealInfo[]): DealPool[] {
  const pools = new Map<string, DealPool>();
  for (const d of deals) {
    const key = d.table || "";
    let pool = pools.get(key);
    if (!pool) { pool = {key, table: d.table, name: "", deals: [], first: 0, latest: 0}; pools.set(key, pool); }
    // Pools are grouped by the internal table id, but the human table name
    // (the host in seat 0) is what the user sees.
    const name = (d.tableName || d.names?.[0] || "").trim();
    if (!pool.name && name) pool.name = name;
    pool.deals.push(d);
    const started = d.createdAt || d.finishedAt || 0;
    const updated = d.finishedAt || d.createdAt || 0;
    if (started && (!pool.first || started < pool.first)) pool.first = started;
    if (updated > pool.latest) pool.latest = updated;
  }
  return [...pools.values()].sort((a, b) => b.latest - a.latest || a.key.localeCompare(b.key));
}
function dealPoolLabel(pool: DealPool): string {
  if (!pool.table) return t("web.deals.pool_unknown");
  return t("web.deals.pool_table", {p0: pool.name || "—"});
}
function dealPoolWhen(pool: DealPool): string {
  const first = formatDealDate(pool.first || pool.latest);
  const latest = formatDealDate(pool.latest || pool.first);
  if (!first) return "";
  if (!latest || latest === first) return first;
  return `${first} — ${latest}`;
}
function dealReviewItemHTML(d: DealInfo): string {
  const code = d.code ? `<div class="deal-code"><code>${esc(d.code)}</code><button type="button" data-deal-copy-code="${esc(d.code)}">${t("web.deals.copy_code")}</button></div>` : "";
  const badge = d.remote ? `<span class="deal-remote-badge">${t("web.deals.remote_badge")}</span>` : "";
  const actions = d.remote
    ? `<button type="button" data-deal-review="${esc(d.id)}">${t("web.deals.review")}</button>`
    : `<button type="button" data-deal-review="${esc(d.id)}">${t("web.deals.review")}</button><button type="button" data-deal-publish="${esc(d.id)}">${t("web.deals.publish")}</button><button type="button" data-deal-delete="${esc(d.id)}">${t("web.deals.delete")}</button>`;
  return `<article class="deal-item deal-review-item"><div class="deal-info"><strong>${esc((d.names || []).join(" · "))} ${badge}</strong><small>${esc(dealInfoMeta(d))}</small>${code}</div><div class="deal-actions">${actions}</div></article>`;
}
function renderReviewPicker() {
  reviewLastPaint = null;
  document.body.classList.remove("at-table", "reviewing");
  delete document.body.dataset.stage;
  renderRoomLabel(null);
  document.querySelector('#pause-game')?.remove();
  const app = $("#app");
  if (dealList === null && !dealListLoading && !dealListError) void loadReviewDeals();
  let body = "";
  if (dealListError) {
    body = `<p class="muted">${t("web.deals.list_error", {p0: esc(dealListError)})}</p><button type="button" data-deal-list-refresh>${t("web.deals.retry")}</button>`;
  } else if (dealList === null) {
    body = `<p class="muted">${t("web.deals.list_loading")}</p>`;
  } else if (!dealList.length) {
    body = `<p class="muted">${t("web.deals.list_empty")}</p>`;
  } else {
    const pools = dealPools(dealList);
    let pool: DealPool | undefined;
    if (dealPool !== null) {
      pool = pools.find(p => p.key === dealPool);
      if (!pool) { dealPool = null; renderReviewPicker(); return; }
    }
    if (!pool) {
      body = `<div class="deal-pools">${pools.map(p => {
        const when = dealPoolWhen(p);
        const title = [dealPoolLabel(p), when].filter(Boolean).join(" · ") || t("web.deals.pool_unknown");
        return `<button type="button" class="pool-item" data-deal-pool="${esc(p.key)}" title="${esc(title)}"><strong>${esc(dealPoolLabel(p))}</strong><small>${esc(t("web.deals.pool_meta", {p0: p.deals.length, p1: when || "—"}))}</small></button>`;
      }).join("")}</div>`;
    } else {
      const when = dealPoolWhen(pool);
      body = `<div class="review-list-head"><button type="button" class="quiet" data-deal-pool-back>← ${t("web.deals.pools_back")}</button><div><strong>${esc(dealPoolLabel(pool))}</strong>${when ? `<small>${esc(when)}</small>` : ""}</div></div><div class="deal-list review-deal-list">${pool.deals.map(dealReviewItemHTML).join("")}</div>`;
    }
  }
  const heading = dealPool === null ? t("web.deals.pools_title") : t("web.deals.deals_title");
  const remoteError = dealRemoteError ? `<p class="muted deal-remote-error">${t("web.deals.remote_error", {p0: esc(dealRemoteError)})}</p>` : "";
  app.innerHTML = `<section class="review-home"><div class="review-top"><div><p class="eyebrow">${t("web.deals.review")}</p><h1>${heading}</h1><p class="muted">${t("web.deals.pools_help")}</p></div><div class="toolbar"><button type="button" data-deal-list-refresh ${dealListLoading ? "disabled" : ""}>${t("web.deals.refresh")}</button></div></div>${remoteError}${body}</section>`;
  updateRail();
}
function renderReviewSeatPicker() {
  const r = dealReview!;
  const players = dealReviewPlayers(r);
  reviewLastPaint = null;
  document.body.classList.remove("at-table", "reviewing");
  delete document.body.dataset.stage;
  renderRoomLabel(null);
  document.querySelector('#pause-game')?.remove();
  syncSummary(null);
  const cancel = dealSeatPickerFromReview
    ? `<button type="button" class="quiet" data-deal-seat-cancel>← ${t("web.deals.back_to_review")}</button>`
    : `<button type="button" class="quiet" data-deal-review-close>← ${t("web.deals.deals_back")}</button>`;
  $("#app").innerHTML = `<section class="review-seat-picker">
    <div class="review-top"><div><p class="eyebrow">${t("web.deals.review")}</p><h1>${t("web.deals.choose_main_title")}</h1><p class="muted">${t("web.deals.choose_main_help")}</p></div>${cancel}</div>
    <div class="seat-picker-list" role="group" aria-label="${esc(t("web.deals.choose_main_title"))}">${players.map(p => {
      const name = p.name || t("web.deals.seat", {p0: p.seat + 1});
      return `<button type="button" class="seat-picker-item ${p.seat === r.seat ? "current" : ""}" data-deal-main-seat="${p.seat}" aria-pressed="${p.seat === r.seat}"><strong>${esc(name)}</strong><small>${t(p.bot ? "web.deals.player_bot" : "web.deals.player_human")} · ${esc(t("web.deals.seat", {p0: p.seat + 1}))}</small></button>`;
    }).join("")}</div>
  </section>`;
  updateRail();
}
async function loadReviewDeals() {
  if (dealListLoading) return;
  dealListLoading = true;
  dealListError = "";
  dealRemoteError = "";
  if (appTab === "review" && !dealReview) renderReviewPicker();
  try {
    type Settled<T> = { ok: true; value: T } | { ok: false; reason: unknown };
    const settle = <T>(promise: Promise<T>): Promise<Settled<T>> =>
      promise.then((value) => ({ ok: true, value }), (reason) => ({ ok: false, reason }));
    // Start both requests together, but show local deals as soon as they are
    // ready so an unreachable shared service never hides them for the timeout.
    const localPromise = settle(rpc<DealInfo[]>("deal-list"));
    const remotePromise = settle(rpc<DealInfo[]>("deal-remote-list"));
    const localResult = await localPromise;
    let local: DealInfo[] = [];
    if (localResult.ok) {
      local = localResult.value || [];
      dealList = local;
      if (dealPool === null && appTab === "review" && !dealReview) renderReviewPicker();
    } else {
      const reason = localResult.reason;
      dealListError = reason instanceof Error ? reason.message : String(reason);
    }
    const remoteResult = await remotePromise;
    if (!remoteResult.ok) {
      const reason = remoteResult.reason;
      dealRemoteError = reason instanceof Error ? reason.message : String(reason);
    }
    if (localResult.ok) {
      const localIDs = new Set(local.map((d) => d.id));
      const remote = remoteResult.ok
        ? (remoteResult.value || []).filter((d) => !localIDs.has(d.id))
        : [];
      dealList = [...local, ...remote];
    }
  } finally {
    dealListLoading = false;
    if (appTab === "review" && !dealReview) renderReviewPicker();
  }
}
async function reloadDealLists() {
  if (dealList !== null || appTab === "review") await loadReviewDeals();
}
function paintDealHint() {
  const box = document.querySelector<HTMLElement>("#deal-hint-box");
  if (box) box.innerHTML = renderDealHint();
  updateRail();
}
function updateDealTokenStatus() {
  const statusEl = document.querySelector<HTMLElement>("#deal-token-status");
  if (statusEl) statusEl.textContent = status.dealTokenSet ? t("web.deals.token_set") : t("web.deals.token_not_set");
  const input = document.querySelector<HTMLInputElement>('#settings-deals [name="deal-token"]');
  if (input) input.placeholder = status.dealTokenSet ? t("web.deals.token_set") : t("web.deals.token_not_set");
}
const rulesHTML = `<p>${t("web.main.text108")}</p><p>${t("web.main.text109")}</p><p>${t("web.main.text110")}</p><p>${t("web.dealer_whist.rule")}</p><p><strong>${t("web.main.text111")}</strong> ${t("web.main.text112")}</p>`;
function previewDeck() {
  const form = document.querySelector<HTMLFormElement>("#settings-form");
  if (!form) return;
  const d = new FormData(form);
  const deck = String(d.get("deck"));
  const frame = d.has(`frame-${deck}`);
  for (const [id] of decks) {
    $(`[data-deck-thumb="${id}"]`).innerHTML = face(6, id, d.has(`frame-${id}`));
  }
  const preview = $("#deck-preview");
  preview.dataset.cardSize = "normal";
  preview.classList.toggle(
    "preview-large",
    d.has("large-indices") || deck === "english",
  );
  preview.innerHTML = [6, 29, 12, 18]
    .map((c) => {
      const suit = Math.floor(c / 8);
      return `<div class="card ${suit >= 2 ? "red" : ""}">${face(c, deck, frame)}</div>`;
    })
    .join("");
}
document.addEventListener("click", e => {
  const tab = (e.target as HTMLElement).closest<HTMLElement>("[data-settings-tab]");
  if (!tab) return;
  document.querySelectorAll<HTMLElement>("[data-settings-tab]").forEach(t => {
    const active = t === tab;
    t.setAttribute("aria-selected", String(active));
    document.getElementById(t.getAttribute("aria-controls")!)!.hidden = !active;
  });
  // Play, Cards, Connection and Deals settings are saved as soon as they change; only Rules and AI need the button.
  const save = document.querySelector<HTMLButtonElement>("#settings-form > button.primary");
  if (save) save.hidden = !["game", "ai"].includes(tab.dataset.settingsTab || "");
});
let settingsSaving = false;
// Изменение, пришедшее во время сохранения, не теряется: оно запомнено и сохраняется следом.
let settingsPending = false;
// Регулятор усиления голоса: значение и звук меняются сразу, пока ползунок двигают (сохранение — по отпусканию).
document.addEventListener("input", e => {
  const el = e.target as HTMLInputElement;
  if (el?.name !== "voice-gain") return;
  const out = document.getElementById("voice-gain-out");
  if (out) out.textContent = `${el.value}%`;
  const on = document.querySelector<HTMLInputElement>("#settings-form [name=voice-boost]");
  if (on?.checked) voice.setBoost(true, Number(el.value), true);
});
document.addEventListener("change", e => {
  const el = e.target as HTMLElement;
  if ((el as HTMLInputElement).name === "deal-token" || (el as HTMLInputElement).name === "deal-code") return;
  if (!el.closest("#settings-play, #settings-cards, #settings-connection, #settings-deals") || !document.querySelector("#settings-form")) return;
  void autosaveSettings();
});
// Имя, уже введённое в поле (выбор комнаты или создание стола), но ещё не сохранённое: без этого переключение настроек
// (например, «Только игра с ботами») заново рисует экран, и имя заменяется сохранённым («Игрок» при первом запуске).
async function saveTypedName() {
  const typed = (document.querySelector<HTMLInputElement>('#room-player-name, #create-form [name="name"]')?.value || "").trim();
  if (typed && typed !== appearance.name) {
    await rpc("profile", {name: typed});
    appearance.name = typed;
  }
}
async function autosaveSettings() {
  if (settingsSaving) {
    settingsPending = true;
    return;
  }
  if (!document.querySelector("#settings-form")) return;
  settingsSaving = true;
  try {
    do {
      settingsPending = false;
      const form = document.querySelector<HTMLFormElement>("#settings-form");
      if (!form) break;
      // A busy app drops user actions; wait for it instead of losing the change.
      for (let i = 0; i < 200 && busy; i++) await new Promise(r => setTimeout(r, 25));
      await run(async () => {
        const d = new FormData(form);
        const voicePath = String(d.get("voice-path") || "auto");
        if (voicePath === "auto" || voicePath === "webrtc" || voicePath === "table") voice.setPath(voicePath);
        voice.setBoost(d.has("voice-boost"), Number(d.get("voice-gain")));
        if (document.querySelector("#settings-form [name=voice-restore]")) voice.setRestoreAfterUnlock(d.has("voice-restore"));
        const serviceCode = String(d.get("room-service-url") || "").trim();
        if (form.querySelector("[name=room-service-url]") && serviceCode !== (appearance.roomServiceURL || "")) await rpc("room-service", {url: serviceCode});
        await saveTypedName();
        const rhVoice = form.querySelector<HTMLInputElement>("#settings-ai [data-ai-rhvoice]");
        await rpc("appearance", {
          appearance: {
            ...appearance,
            localOnly: d.has("local-only"),
            passPriceHint: d.has("pass-price-hint"),
            showVoiceText: d.has("voice-text"),
            rhVoice: rhVoice ? rhVoice.checked : appearance.rhVoice !== false,
            botReplies: String(d.get("bot-replies") || "") as Appearance["botReplies"],
            logHeard: d.has("log-heard"),
            poolDots: d.has("pool-dots"),
            shortPauseSec: shortPauseFrom(d),
            debug: d.has("debug-auction") || d.has("debug-play"),
            debugAuction: d.has("debug-auction"),
            debugPlay: d.has("debug-play"),
            deck: String(d.get("deck")),
            cardFrames: Object.fromEntries(decks.map(([id]) => [id, d.has(`frame-${id}`)])),
            largeIndices: String(d.get("deck")) === "english",
            back: String(d.get("back") || "plaid"),
            toothStyle: d.get("tooth") === "molar" ? "molar" : "shark",
            logDisabled: !d.has("log-enabled"),
            logPath: String(d.get("log-path") ?? appearance.logPath ?? "").trim(),
            autoUpdate: d.has("auto-update"),
            deepSleep: window.PreferansAndroid ? d.has("deep-sleep") : appearance.deepSleep,
            ntfyServers: String(d.get("ntfy-servers") || "").trim(),
            defaultRoom: String(d.get("default-room") ?? appearance.defaultRoom ?? ""),
            dealSaveMode: String(d.get("deal-save-mode") || "all"),
            dealLimit: Number(d.get("deal-limit") || 0),
            dealAutoUpload: d.has("deal-auto-upload"),
            dealServiceURL: String(d.get("deal-service-url") || "").trim(),
          },
        });
      });
    } while (settingsPending && document.querySelector("#settings-form"));
  } finally {
    settingsSaving = false;
  }
}
const aiUI=new AIBotsUI(rpc,()=>void refresh(),{
  enabled:()=>appearance.rhVoice!==false,
  save:async enabled=>{
    const previous=appearance.rhVoice;
    applyAppearance({...appearance,rhVoice:enabled});
    try{
      await rpc("appearance",{appearance:{...appearance,rhVoice:enabled}});
      applyAppearance({...appearance,rhVoice:enabled});
    }
    catch(error){applyAppearance({...appearance,rhVoice:previous});throw error;}
  },
});
const aiReviewUI=new AIReviewUI(rpc,()=>void refresh());
const debugBotUI=new DebugBotUI(rpc,c=>card(c).replace('<button','<div').replace('</button>','</div>'),option=>{
  if(option.action==='claim')return t('web.debug.claim',{p0:option.tricks ?? 0});
  if(option.action==='half' && status.view)return halfLabel(status.view);
  const label=option.contract?contract(option.contract):({'without-three':t('web.main.text148'),'show-talon':t('web.main.text150'),'accept-claim':t('web.main.text158'),'reject-claim':t('web.main.text159')} as Record<string,string>)[option.action] || actions[option.action] || option.label;
  return option.cards?.length?`${option.cards.map(c=>ranks[c%8]+suits[c>>3]).join(' + ')} · ${label}`:label;
},()=>{$<HTMLDialogElement>('#panel').close();void refresh();},(options,view)=>{
  const grid=[6,7,8,9,10].flatMap(level=>[0,1,2,3,4].map(suit=>{
    const index=options.findIndex(o=>o.contract && !o.contract.noTalon && !o.contract.misere && o.contract.level===level && o.contract.suit===suit);
    return `<button type="button" class="contract-cell ${suit===2 || suit===3?'red':''}" data-debug-option="${index}" ${index<0?'disabled':''} aria-label="${level} ${[t('web.main.text211'),t('web.main.text210'),t('web.main.text209'),t('web.main.text208'),t('web.main.text207')][suit]}">${level}<span>${suits[suit]}</span></button>`;
  })).join('');
  const auction=view.stage==='auction';
  const misere=options.findIndex(o=>o.contract?.misere && !o.contract.noTalon);
  const noTalon=options.map((o,i)=>o.contract?.noTalon?`<button type="button" data-debug-option="${i}">${contract(o.contract)}</button>`:'').join('');
  const here=auction && view.bid?options.findIndex(o=>o.contract && o.contract.level===view.bid!.level && o.contract.suit===view.bid!.suit && !!o.contract.misere===!!view.bid!.misere && !!o.contract.noTalon===!!view.bid!.noTalon):-1;
  const pass=auction?options.findIndex(o=>o.action==='pass'):-1;
  return `<p>${t(auction?'web.main.text204':'web.debug.contract')}</p><div class="contract-grid">${grid}</div>${noTalon?`<div class="contract-no-talon">${noTalon}</div>`:''}<div class="contract-footer">${here>=0?`<button type="button" data-debug-option="${here}">${t('web.main.text205')}</button>`:''}${misere>=0?`<button type="button" data-debug-option="${misere}">${t('web.main.text098')}</button>`:''}${pass>=0?`<button type="button" data-debug-option="${pass}">${t('web.main.text206')}</button>`:''}</div>`;
});
installDebugBotMenu(seat=>{
  if(status.host && status.view?.debugWaitingSeat===seat && !$<HTMLDialogElement>('#panel').open)showPanel('debug-turn',undefined,seat);
});
let shownAIReview="";
function showPanel(kind: string, historyView?: View, botSeat?: number) {
 if(status.aiEnabled === false && ["ai-review","bot-models"].includes(kind)) return;
  currentPanel = kind;
  const panel = $<HTMLDialogElement>("#panel");
  panel.dataset.kind = kind;
  $("#panel-title").textContent =
    (
      {
        rules: t("web.main.text107"),
        settings: t("web.main.text106"),
        network: t("web.main.text105"),
        score: t("web.main.text104"),
        about: t("web.about.title"),
      } as Record<string, string>
    )[kind] || kind;
  const v = historyView || status.view;
  if(kind==='debug-turn' && v && status.host && botSeat===v.debugWaitingSeat) {
    $('#panel-title').textContent=t('web.debug.menu',{p0:v.players[botSeat!].name});
    $('#panel-body').innerHTML='<section id="debug-turn"></section>';
    void debugBotUI.mount($('#debug-turn'),{seat:botSeat!,revision:v.revision,name:v.players[botSeat!].name});
  }
  if(kind==="ai-review" && status.aiReview){
    $("#panel-title").textContent=t("web.ai.review-title");
    $("#panel-body").innerHTML='<section id="ai-review"></section>';
    aiReviewUI.mount($("#ai-review"),status.aiReview);
  }
  if (kind === "debug-bots" && appearance.debug && v && status.host && v.stage === "lobby" && !v.players[0].ready) {
    $("#panel-title").textContent = t("web.main.text103");
    $("#panel-body").innerHTML = `<p>${t("web.main.text101")}</p><div class="toolbar">${[["",t("web.main.text100")],["pass",t("web.main.text099")],["misere",t("web.main.text098")]].map(([mode,label])=>`<button data-debug-bots="${mode}" aria-pressed="${(v.debugBots || "")===mode}">${label}</button>`).join("")}</div><p>${t("web.main.text102")}</p>`;
  }
  if (kind === "bot-models" && v && status.host && (v.stage === "lobby" || v.manualPaused)) {
    $("#panel-title").textContent=t("web.ai.tab");
    $("#panel-body").innerHTML=`<section id="bot-models"></section>`;
    void aiUI.assignments($("#bot-models"),v.players,botSeat);
  }
  if (kind === "hint" && hintData) {
    $("#panel-title").textContent = t("web.hint.title");
    $("#panel-body").innerHTML = hintHTML(hintData, hintPrice);
  }
  if (kind === "about") $("#panel-body").innerHTML = `<section class="about-panel"><div class="table-symbol">♠</div><h3>${t("web.shell.text001")}</h3><p class="about-version">${t("web.about.version", {p0: esc(appVersion)})}</p>${releaseNotes ? `<p class="about-notes">${esc(releaseNotes)}</p>` : ""}<p>© 2026 gchet</p><p>${t("web.about.license")}</p><p>${t("web.about.source")}: github.com/gchet/Preferans</p></section>`;
  if (kind === "rules") $("#panel-body").innerHTML = rulesForm(v ? v.rules || defaultRules : appearance.tableRules || defaultRules, v?.target || Number(document.querySelector<HTMLInputElement>('#create-form [name="target"]')?.value || appearance.poolTarget || 30), false, true) + rulesHTML;
  if (kind === "settings")
    $("#panel-body").innerHTML =
      `<div class="settings-tabs" role="tablist" aria-label="${t("web.main.text080")}">${[["play",t("web.main.text078")],["game",t("web.settings.rules")],["cards",t("web.settings.cards_teeth")],["connection",t("web.main.text076")],["deals",t("web.deals.settings_title")],["ai",t("web.ai.tab")]].map(([id,label]) => `<button type="button" role="tab" id="settings-tab-${id}" data-settings-tab="${id}" aria-controls="settings-${id}" aria-selected="${id === "play"}">${label}</button>`).join("")}</div><form id="settings-form"><section id="settings-play" role="tabpanel" aria-labelledby="settings-tab-play"></section><section id="settings-game" role="tabpanel" aria-labelledby="settings-tab-game" hidden></section><section id="settings-cards" role="tabpanel" aria-labelledby="settings-tab-cards" hidden><h3>${t("web.main.text077")}</h3><div class="deck-options">${decks.map(([id, name]) => `<div class="deck-choice"><label class="deck-option"><input type="radio" name="deck" value="${id}" ${appearance.deck === id ? "checked" : ""}><span class="deck-thumb card" data-deck-thumb="${id}">${face(6, id)}</span><strong>${name}</strong></label><label class="check"><input type="checkbox" name="frame-${id}" ${appearance.cardFrames?.[id] !== false ? "checked" : ""}>${t("web.main.text079")}</label></div>`).join("")}</div><div id="deck-preview" class="deck-preview" aria-label="${t("web.main.text081")}"></div><h3>${t("web.main.text082")}</h3><div class="back-options">${backs.map(([id,name]) => `<label class="deck-option"><input type="radio" name="back" value="${id}" ${(appearance.back || "plaid") === id ? "checked" : ""}><span class="card-back back-preview" data-back="${id}"></span><strong>${name}</strong></label>`).join("")}</div><h3>${t("web.settings.tooth_title")}</h3><div class="tooth-options">${(["shark", "molar"] as const).map(id => `<label class="deck-option tooth-option"><input type="radio" name="tooth" value="${id}" ${(appearance.toothStyle || "shark") === id ? "checked" : ""}><svg class="tooth-thumb" viewBox="-14 -14 28 28" aria-hidden="true"><path d="${toothPath(id)}"/></svg><strong>${t(`web.settings.tooth_${id}`)}</strong></label>`).join("")}</div></section><section id="settings-connection" role="tabpanel" aria-labelledby="settings-tab-connection" hidden><div id="service-block" hidden><h3>${t("web.connection.service_title")}</h3><p class="muted">${t("web.connection.service_help")}</p><label>${t("web.connection.service_mine")}<input id="service-code-mine" readonly spellcheck="false" placeholder="${t("web.connection.service_loading")}"></label><button type="button" id="copy-service-code">${t("web.connection.service_copy")}</button><label>${t("web.connection.service_other")}<input name="room-service-url" spellcheck="false" autocomplete="off" value="${esc(appearance.roomServiceURL || "")}" placeholder="PREF2.…"></label><p class="muted">${t("web.connection.service_other_help")}</p></div><h3>${t("web.voice.path_title")}</h3><label>${t("web.voice.path_label")}<select name="voice-path">${(["auto","webrtc","table"] as VoicePath[]).map(m => `<option value="${m}" ${voice.path === m ? "selected" : ""}>${t(`web.voice.path_${m}`)}</option>`).join("")}</select></label><p class="muted">${t("web.voice.path_help")}</p>${voice.boost.available ? `<h3>${t("web.voice.boost_title")}</h3><label class="check"><input type="checkbox" name="voice-boost" ${voice.boost.on ? "checked" : ""}>${t("web.voice.boost_on")}</label><label>${t("web.voice.boost_level")}: <output id="voice-gain-out">${voice.boost.level}%</output><input type="range" name="voice-gain" min="100" max="400" step="25" value="${voice.boost.level}"></label><p class="muted">${t("web.voice.boost_help")}</p>` : ""}<h3>${t("web.connection.ntfy_title")}</h3><label>${t("web.connection.ntfy_label")}<input name="ntfy-servers" spellcheck="false" autocomplete="off" value="${esc(appearance.ntfyServers || "")}" placeholder="https://ntfy.gc-vps.duckdns.org; https://ntfy.sh"></label><p class="muted">${t("web.connection.ntfy_help")}</p>${window.PreferansAndroid ? `<h3>${t("web.sleep.title")}</h3><label class="check"><input type="checkbox" name="deep-sleep" ${appearance.deepSleep !== false ? "checked" : ""}>${t("web.sleep.deep")}</label><p class="muted">${t("web.sleep.help")}</p>` : ""}<label class="check"><input type="checkbox" name="log-enabled" ${!appearance.logDisabled ? "checked" : ""}>${t("web.main.text088")}</label><p class="muted">${t("web.main.text089")} <code>-c</code> ${t("web.main.text090")} <code>--config</code>.</p><h3>${t("web.update.title")}</h3><div class="update-row"><label class="check"><input type="checkbox" name="auto-update" ${appearance.autoUpdate !== false ? "checked" : ""}>${t("web.update.auto")}</label><button type="button" id="update-button">${t("web.update.button")}</button></div><p class="muted">${t("web.update.auto_help")}</p></section><section id="settings-deals" role="tabpanel" aria-labelledby="settings-tab-deals" hidden><h3>${t("web.deals.save_mode")}</h3><label><select name="deal-save-mode" aria-label="${t("web.deals.save_mode")}">${(["all","manual","off"] as const).map(mode => `<option value="${mode}" ${(appearance.dealSaveMode || "all") === mode ? "selected" : ""}>${t(`web.deals.mode_${mode}`)}</option>`).join("")}</select></label><p class="muted">${t("web.deals.save_mode_help")}</p><div class="settings-inline"><span>${t("web.deals.limit")}</span><input name="deal-limit" type="number" min="0" max="5000" value="${appearance.dealLimit ?? 0}"></div><label class="check"><input type="checkbox" name="deal-auto-upload" ${appearance.dealAutoUpload ? "checked" : ""}>${t("web.deals.auto_upload")}</label><label>${t("web.deals.service_url")}<input name="deal-service-url" spellcheck="false" autocomplete="off" value="${esc(appearance.dealServiceURL || "")}" placeholder="https://…"></label><p class="muted">${t("web.deals.service_help")}</p><h3>${t("web.deals.token")}</h3><label>${t("web.deals.token")}<input name="deal-token" type="password" autocomplete="new-password" spellcheck="false" placeholder="${status.dealTokenSet ? t("web.deals.token_set") : t("web.deals.token_not_set")}"></label><div class="toolbar"><button type="button" data-deal-token-save>${t("web.deals.token_save")}</button><button type="button" data-deal-token-delete>${t("web.deals.token_delete")}</button></div><p class="muted" id="deal-token-status" role="status">${status.dealTokenSet ? t("web.deals.token_set") : t("web.deals.token_not_set")}</p><p class="muted">${t("web.deals.token_help")}</p><h3>${t("web.deals.import_title")}</h3><div class="settings-inline"><input name="deal-code" spellcheck="false" autocomplete="off" placeholder="PREFD1.…"><button type="button" data-deal-import>${t("web.deals.import_button")}</button></div><p class="muted">${t("web.deals.import_help")}</p><div id="deal-code-box" class="deal-code-box" hidden><span>${t("web.deals.code")}</span><code id="deal-code-value"></code><button type="button" data-deal-copy>${t("web.deals.copy_code")}</button></div></section><section id="settings-ai" role="tabpanel" aria-labelledby="settings-tab-ai" hidden></section><button class="primary" hidden>${t("web.main.text095")}</button></form>`;
  if (kind === "settings") {
    if(status.aiEnabled !== false) void aiUI.mount($("#settings-ai"), appearance.updateURL || "",!!appearance.debug);
    else { document.querySelector("#settings-tab-ai")?.remove(); document.querySelector("#settings-ai")?.remove(); }
    // Публичное лобби выбирает сервис комнат автоматически: поля кода скрыты (#service-block), код не загружаем.
    // setupServiceCode();
    const logLabel = document.querySelector<HTMLInputElement>('[name="log-enabled"]')!.closest('label')!;
    const logHelp = logLabel.nextElementSibling!;
    if (window.PreferansAndroid) {
      logHelp.textContent = t("web.main.text075");
      logHelp.insertAdjacentHTML('afterend',`<div class="toolbar"><span id="log-file-size" role="status"></span><button type="button" id="clear-log-file">${t("web.log.clear")}</button>${window.PreferansAndroid.saveFullLogToDownloads ? `<button type="button" id="save-full-log">${t('web.log.downloads')}</button>` : ''}</div>`);
      updateLogFileSize(status);
    }
    else {
      logLabel.insertAdjacentHTML('afterend', `<label>${t("web.main.text074")}<input name="log-path" type="text" value="${esc(appearance.logPath || '')}" placeholder="${esc(status.logPath || "C:\\Logs\\preferans.log")}" spellcheck="false"></label>`);
      logHelp.textContent = status.logPathOverride
        ? `${t("web.main.text073", {p0: status.logPath})}`
        : t("web.main.text072");
    }
    if(status.roomMode && !status.roomLocal){$('#settings-connection').insertAdjacentHTML('afterbegin',`<label>${t("web.main.text070")}<select name="default-room"><option value="">${t("web.main.text071")}</option></select></label>`);void roomUI.settings(appearance.defaultRoom || '');}
    $("#settings-game").insertAdjacentHTML("afterbegin", `<section class="conventions"><div class="variant-tabs" role="tablist" aria-label="${t("web.main.text068")}"><button id="tab-leningrad" role="tab" aria-selected="true" aria-controls="leningrad-settings">${t("web.main.text069")}</button>${[t("web.main.text067"),t("web.main.text066"),t("web.main.text065")].map(name => `<button role="tab" aria-selected="false" disabled title="${t("web.main.text063")}">${name}<small>${t("web.main.text064")}</small></button>`).join("")}</div><div id="leningrad-settings" role="tabpanel" aria-labelledby="tab-leningrad">${rulesForm(v ? v.rules || defaultRules : appearance.tableRules || defaultRules, v?.target || Number(document.querySelector<HTMLInputElement>('#create-form [name="target"]')?.value || appearance.poolTarget || 30), !v || (status.host && v.stage==='lobby'))}</div></section>`);
    $("#tab-leningrad").setAttribute("type", "button");
        $("#settings-play").innerHTML = `<label class="check"><input type="checkbox" name="local-only" ${appearance.localOnly?'checked':''}>${t('web.local.setting')}</label><label class="check"><input type="checkbox" name="voice-text" ${appearance.showVoiceText ? "checked" : ""}>${t("web.ai.voice_text")}</label><label>${t("web.ai.replies")}<select name="bot-replies">${([["", "web.ai.replies_all"], ["addressed", "web.ai.replies_addressed"], ["rare", "web.ai.replies_rare"]] as const).map(([value, key]) => `<option value="${value}" ${(appearance.botReplies || "") === value ? "selected" : ""}>${t(key)}</option>`).join("")}</select></label><label class="check"><input type="checkbox" name="log-heard" ${appearance.logHeard ? "checked" : ""}>${t("web.ai.log_heard")}</label><label class="check"><input type="checkbox" name="pass-price-hint" ${appearance.passPriceHint !== false ? "checked" : ""}>${t("web.pass_price.setting")}</label><label class="check"><input type="checkbox" name="pool-dots" ${appearance.poolDots !== false ? "checked" : ""}>${t("web.settings.pool_dots")}</label><div class="settings-inline"><span>${t("web.settings.short_pause")}</span><input name="short-pause" type="number" min="0" max="9" step="1" value="${shortPauseSeconds()}"></div><p class="muted">${t("web.settings.short_pause_help")}</p>${window.PreferansAndroid ? `<label class="check"><input type="checkbox" name="voice-restore" ${voice.restoreAfterUnlock ? "checked" : ""}>${t("web.voice.restore_after_unlock")}</label>` : ""}`;
    $("#settings-play").insertAdjacentHTML("beforeend",`<div class="debug-settings"><strong>${t("web.debug.setting")}:</strong><label class="check"><input type="checkbox" name="debug-auction" ${debugAuction() ? "checked" : ""}>${t("web.debug.auction")}</label><label class="check"><input type="checkbox" name="debug-play" ${debugPlay() ? "checked" : ""}>${t("web.debug.play")}</label></div>`);
    previewDeck();
    $("#panel-body").insertAdjacentHTML("beforeend", `<p class="about-line">${esc(t("web.about.line", {p0: appVersion}))}</p>`);
  }
  if (kind === "network")
    $("#panel-body").innerHTML =
      `<p>${t("web.main.text054")}</p>${status.host && v ? `<div class="connection-list">${v.players.map((p, i) => (i === 0 || p.bot ? "" : `<div><strong>${esc(p.name)}</strong><span>${status.connected?.[i] ? t("web.main.text058") : esc(status.links[i] || t("web.main.text057"))}</span></div>`)).join("")}</div>` : `<p class="connection-waiting">${t("web.main.text056")}</p>`}<details open class="connection-log"><summary>${t("web.main.text059")}</summary><button type="button" id="copy-connection-log">${t("web.main.text060")}</button><button type="button" id="save-connection-log">${t("web.main.text061")}</button><pre id="connection-log-text"></pre></details><p class="muted">${t("web.main.text062")}</p>`;
  if (kind === "network") renderConnectionLog();
  if (kind === "score") {
    $("#panel-body").innerHTML = v
      ? `<div class="score-scroll"><table><thead><tr><th>${t("web.main.text001")}</th><th>${t("web.main.text006")}</th><th>${t("web.main.text049")}</th><th>${t("web.main.text050")}</th></tr></thead><tbody>${v.players.map((p, i) => `<tr><td>${esc(p.name)}</td><td>${v.pool[i]}</td><td>${v.mountain[i]}</td><td>${wholeWhists(v.results)[i].toLocaleString(locale)}</td></tr>`).join("")}</tbody></table><h3>${t("web.main.text051")}</h3><table><thead><tr><th></th>${v.players.map((p) => `<th>${esc(p.name)}</th>`).join("")}</tr></thead><tbody>${v.players.map((p, i) => `<tr><th>${esc(p.name)}</th>${v.whists[i].map((w, j) => `<td>${i === j ? "—" : w}</td>`).join("")}</tr>`).join("")}</tbody></table></div><p class="muted">${t("web.main.text052", {p3: v.stage === "finished" ? t("web.main.text047") : t("web.main.text046")})}</p><h3>${t("web.main.text053")}</h3>${[
          ...(v.history || []),
        ]
          .reverse()
          .map(
            (l) =>
              `<details><summary>№ ${l.round} · ${esc(l.label)}</summary>${l.amnesty ? `<p>${amnestyText(l)}</p>` : ""}${v.players.map((p, i) => `<p>${t("web.main.text048", {p0: esc(p.name), p1: l.pool[i], p2: l.mountain[i], p3: l.whists[i].join(" / ")})}</p>`).join("")}</details>`,
          )
          .join("")}`
      : `<p>${t("web.main.text045")}</p>`;
  }
  updateExitButtons();
  if (kind === 'score' && v?.stage === 'finished') $('#panel-body').insertAdjacentHTML('afterbegin', partyDates(v));
  if (!panel.open) panel.showModal();
  $('#panel-body').scrollTop = 0;
  panel.append($('#notice'));
}
function renderConnectionLog() {
  const el = document.querySelector<HTMLElement>("#connection-log-text");
  if (!el) return;
  el.textContent = (status.logs || []).join("\n") || t("web.main.text044");
  el.scrollTop = el.scrollHeight;
}
function setupServiceCode() {
  const input = document.querySelector<HTMLInputElement>('#service-code-mine');
  if (!input) return;
  rpc<string>('service-code').then(code => { input.value = code; }).catch(e => { input.value = ''; input.placeholder = e instanceof Error ? e.message : String(e); });
}
// Версия установленного приложения: на Android из пакета, иначе подставляется при сборке («dev» — локальная сборка).
const installedVersion = () => window.PreferansAndroid?.getVersionName?.() || appVersion;
// При запуске проверяем новую версию на GitHub (проверку выполняет приложение) и спрашиваем, обновляться ли.
async function checkForUpdate(s: Status) {
  if (updateChecked || s.appearance.autoUpdate === false || installedVersion() === "dev") return;
  updateChecked = true;
  let info: UpdateInfo | null = null;
  try {
    info = await rpc<UpdateInfo | null>("update-check", {version: installedVersion()});
  } catch {
    return;
  }
  if (!info || info.state !== "available") return;
  await applyUpdateInfo(info, true);
}
// Ручное обновление из настроек: список версий GitHub по убыванию, latest по умолчанию, без сравнения версий.
let updateDialogBusy = false;
async function openUpdateDialog() {
  if (updateDialogBusy) return;
  updateDialogBusy = true;
  try {
    let versions: string[];
    try {
      versions = await rpc<string[]>("update-versions");
    } catch (e) {
      notice(t("web.update.list_failed", {p0: e instanceof Error ? e.message : String(e)}));
      return;
    }
    if (!versions.length) {
      notice(t("web.update.no_versions"));
      return;
    }
    const version = await selectDialog(
      t("web.update.version_title"),
      t("web.update.version_label"),
      versions,
      t("web.update.install"),
      t("web.update.version_help"),
    );
    if (!version) return;
    try {
      const info = await rpc<UpdateInfo | null>("update-select", {version});
      if (!info) throw Error(t("web.update.no_versions"));
      await applyUpdateInfo(info, false);
    } catch (e) {
      notice(t("web.update.failed", {p0: e instanceof Error ? e.message : String(e)}));
    }
  } finally {
    updateDialogBusy = false;
  }
}
async function applyUpdateInfo(info: UpdateInfo, ask: boolean) {
  if (ask && !(await confirmDialog(t("web.update.prompt", {p0: info.version}), t("web.update.yes"), t("web.update.no"), "primary",
    info.notes ? {title: t("web.update.whats_new", {p0: info.version}), text: info.notes} : undefined))) return;
  if (info.canInstall) {
    try {
      await rpc("update-install");
      notice(t("web.update.downloading", {p0: 0}));
    } catch (e) {
      notice(t("web.update.failed", {p0: e instanceof Error ? e.message : String(e)}));
    }
  } else if (window.PreferansAndroid?.installUpdate && info.apkUrl && info.apkSha256) {
    window.PreferansAndroid.installUpdate(info.apkUrl, info.apkSha256);
    notice(t("web.update.android_started"));
  }
}
function showUpdateProgress(s: Status) {
  const u = s.update;
  if (!u) return;
  if (u.state === "downloading") notice(t("web.update.downloading", {p0: u.progress}));
  else if (u.state === "installing") notice(t("web.update.restarting"));
  else if (u.state === "error" && u.error && u.error !== lastUpdateError) {
    lastUpdateError = u.error;
    notice(t("web.update.failed", {p0: u.error}));
  }
}
async function run(fn: () => Promise<void>) {
  if (busy) return;
  clearReviewHold();
  busy = true;
  document.body.classList.add("busy");
  try {
    notice("");
    await fn();
    await refresh();
  } catch (e) {
    notice(e instanceof Error ? e.message : String(e));
  } finally {
    busy = false;
    document.body.classList.remove("busy");
    updateRail();
  }
}
async function finishParty() {
  await rpc("leave");
  const panel = document.querySelector<HTMLDialogElement>("#panel");
  if (panel?.open) panel.close();
  currentPanel = "";
  selected = [];
  status.view = null;
  status.current = false;
  previous = "";
  $("#app").innerHTML = "";
  renderStart();
}
// A click or tap on a price header of the hint sorts the table by that column.
function sortHintBy(header: HTMLElement) {
  if (!hintData) return;
  hintPrice = Number(header.dataset.hintPrice);
  $("#hint-table-box").innerHTML = hintTableHTML(hintData, hintPrice);
  document.querySelector<HTMLElement>(`#hint-table-box th[data-hint-price="${hintPrice}"]`)?.focus({preventScroll: true});
}
document.addEventListener("click", (e) => {
  const tab = (e.target as HTMLElement).closest<HTMLElement>("[data-app-tab]");
  if (!tab) return;
  openAppTab(tab.dataset.appTab === "review" ? "review" : "game");
});
document.addEventListener("keydown", (e) => {
  const tab = (e.target as HTMLElement).closest<HTMLElement>("[data-app-tab]");
  if (!tab || !["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"].includes(e.key)) return;
  e.preventDefault();
  openAppTab(tab.dataset.appTab === "review" ? "game" : "review");
  document.querySelector<HTMLElement>('[data-app-tab][aria-selected="true"]')?.focus();
});
function openAppTab(tab: "game" | "review") {
  if (tab === "review") {
    if (appTab === "review" && dealReview) {
      dealPool = dealReview.deal.table || "";
      dealReview = null;
      dealHint = null;
      dealHintBusy = false;
      dealHintSeat = null;
      dealSeatPicker = false;
      dealSeatPickerFromReview = false;
    }
    appTab = "review";
    render();
    void loadReviewDeals();
    return;
  }
  appTab = "game";
  dealReview = null;
  dealHint = null;
  dealHintBusy = false;
  dealHintSeat = null;
  dealSeatPicker = false;
  dealSeatPickerFromReview = false;
  render();
}
document.addEventListener("click", (e) => {
  const header = (e.target as HTMLElement).closest<HTMLElement>("th[data-hint-price]");
  if (header) sortHintBy(header);
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Enter" && e.key !== " ") return;
  const header = (e.target as HTMLElement).closest<HTMLElement>("th[data-hint-price]");
  if (!header) return;
  e.preventDefault();
  sortHintBy(header);
});

document.addEventListener("click", (e) => {
  const seatTarget = (e.target as HTMLElement).closest<HTMLElement>("[data-deal-seat]");
  if (seatTarget && appTab === "review" && dealReview) {
    dealHintSeat = Number(seatTarget.dataset.dealSeat);
    dealHint = null;
    dealHintBusy = false;
    render();
    return;
  }
  const b = (e.target as HTMLElement).closest<HTMLElement>("button,a");
  if (!b) return;
  if (b instanceof HTMLButtonElement && b.disabled) return;
  if (b.dataset.contractIndex !== undefined) {
    const v = status.view!;
    if (!contractContext || v.revision !== contractContext.revision) return;
    const c = v.contracts[Number(b.dataset.contractIndex)];
    if (c) void run(() => submitContract(c));
    return;
  }
  if (b.dataset.debugBots !== undefined) {
    void run(async () => {
      const v=status.view!;
      await rpc("command",{command:{id:crypto.randomUUID(),seat:v.seat,revision:v.revision,round:v.round,action:"debug-bots",debugBots:b.dataset.debugBots}});
      $<HTMLDialogElement>("#panel").close();
    });
    return;
  }
  if (b.dataset.debugInspect!==undefined) {
    void run(async()=>{await rpc("debug-inspect",{seat:Number(b.dataset.debugInspect)});});
    return;
  }
  if (b.dataset.panel) {
    showPanel(b.dataset.panel,undefined,b.dataset.botSeat===undefined ? undefined : Number(b.dataset.botSeat));
    return;
  }
  if (b.id === "update-button") {
    void openUpdateDialog();
    return;
  }
  if (b.id === "copy-service-code") {
    const value = document.querySelector<HTMLInputElement>('#service-code-mine')?.value || '';
    if (value) void navigator.clipboard?.writeText(value).then(() => notice(t("web.main.text013")));
    return;
  }
  if (b.id === "copy-connection-log") {
    const text = (status.logs || []).join("\n");
    void navigator.clipboard?.writeText(text).then(() => notice(t("web.main.text028")));
    return;
  }
  if (b.id === "clear-log-file") {
    void run(async()=>{await rpc('log-clear');notice(t('web.log.cleared'));});
    return;
  }
  if (b.id === "save-full-log") {
    window.PreferansAndroid?.saveFullLogToDownloads?.();
    return;
  }
  if (b.id === "save-connection-log") {
    const log = (status.logs || []).join("\n");
    if (window.PreferansAndroid) {
      window.PreferansAndroid.saveLog(log);
    } else {
      const url = URL.createObjectURL(new Blob([log], {type: "text/plain;charset=utf-8"}));
      const link = document.createElement("a");
      link.href = url;
      link.download = "preferans.log";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    }
    notice(t("web.main.text027"));
    return;
  }
  if (b.id === "close-panel") {
    $<HTMLDialogElement>("#panel").close();
    return;
  }
  if (b.id === "party-history" || b.id === "history-back") void run(async () => {
    const entries = await rpc<HistoryEntry[]>("history");
    showPanel(t("web.main.text024"));
    if (status.room) $('#panel-title').textContent = `${t("web.main.text023", {p0: status.room.name})}`;
    const totals = historyTotals(entries);
    const summary = totals.length ? `<section class="history-totals"><h3>${t('web.history.totals')}</h3><p class="muted">${t('web.history.totals_scope')}</p><table><thead><tr><th>${t('web.history.player')}</th><th>${t('web.history.parties')}</th><th>${t('web.history.whists')}</th></tr></thead><tbody>${totals.map(player => `<tr><td>${esc(player.name)}</td><td>${player.parties}</td><td><strong>${player.whists.toLocaleString(locale)}</strong></td></tr>`).join('')}</tbody></table></section>` : '';
    $("#panel-body").innerHTML = summary + `<p class="muted">${t("web.main.text022")}</p>` + (entries.length ? entries.map(item => {
      const results = wholeWhists(item.results || []);
      return `<article class="history-entry"><div class="history-summary"><div class="history-players">${item.names.map((name, i) => `<div><strong>${esc(name)}</strong><span class="history-whists" title="${t("web.main.text050")}">${results[i] == null ? "—" : results[i].toLocaleString(locale)}</span></div>`).join("")}</div>${partyDates(item)}</div><button data-history-id="${esc(item.id)}">${t("web.main.text021")}</button></article>`;
    }).join("") : `<p>${t("web.main.text019")}</p>`);
  });
  if (b.dataset.historyId) void run(async () => {
    const result = await rpc<View>("history-result", {id:b.dataset.historyId});
    showPanel("history-result", result);
    $('#panel-body').innerHTML = `<button type="button" id="history-back" aria-label="${t("web.history.back")}">← ${t("web.history.back")}</button>${partyDates(result)}<div class="history-pool">${poolDrawing(result, esc, {dots: appearance.poolDots !== false})}</div>`;
    const drawing = $('#panel-body .pool-drawing');
    const staticDrawing = document.createElement('div');
    staticDrawing.className = drawing.className;
    staticDrawing.innerHTML = drawing.innerHTML;
    drawing.replaceWith(staticDrawing);
    $("#panel-title").textContent = t("web.main.text018");
  });
  if (b.id === "brand" && (e.target as Element).closest("small")) {
    e.preventDefault();
    void run(async () => {
      const v = status.view;
      // On the create-table screen the "Players" combo box decides; otherwise the current game does.
      const form = document.querySelector<HTMLSelectElement>("#create-form [name=players]");
      const players = form && form.offsetParent !== null ? (Number(form.value) === 4 ? 4 : 3) : v && v.players.length === 4 ? 4 : 3;
      hintData = await rpc<HintData>("hint", {players, rules: v?.rules});
      // Sort by the price the next all-pass deal costs: 2 before any raspasy, then 4 after those at 2, then 8.
      hintPrice = hintInitialPrice(hintData.prices, v?.passStreak || 0);
      showPanel("hint");
    });
    return;
  }
  if (b.id === "brand") {
    e.preventDefault();
    showPanel("about");
    return;
  }
  if (b.dataset.action)
    void run(async () => {
      const v = status.view!;
      const action = b.dataset.action!;
      if (action==='start' && v.stage==='lobby' && v.players.some(p=>!p.ready)) {
        startWaitingTable=v.id;
        render();
        return;
      }
      if (action === "claim") { openClaim(); return; }
      if (action === "submit-claim") {
        if (!v.actions.includes("claim")) throw Error(t("web.main.text017"));
        await rpc("command", {command:{id:crypto.randomUUID(),seat:v.seat,revision:v.revision,round:v.round,action:"claim",tricks:Number($<HTMLSelectElement>("#claim-tricks").value)}});
        $<HTMLDialogElement>("#panel").close();
        return;
      }
      if (action === "bid" || action === "declare" || action === "declare-no-talon") { openContract(action); return; }
      if (action === "revise") {
        // Take the declaration back: the move returns to the declarer, the defenders wait.
        const prevDiscard = v.discard || [];
        await rpc("command", {command: {id: crypto.randomUUID(), seat: v.seat, revision: v.revision, round: v.round, action: "revise"}});
        await refreshState();
        const now = status.view;
        if (now && now.stage === "discard" && now.actor === now.seat) {
          selected = talonThrown(now) ? [] : prevDiscard.filter(c => now.hand.includes(c)).slice(0, 2);
          render();
          openContract("declare");
        }
        return;
      }
      if (action === "fill-bots") {
        await rpc("fill-bots");
        return;
      }
      const idx = Number($<HTMLSelectElement>("#contract")?.value || 0);
      const playerName = action === "ready"
        ? ($<HTMLInputElement>("#player-name")?.value || v.players[v.seat].name).trim()
        : undefined;
      await rpc("command", {
        command: {
          id: crypto.randomUUID(),
          seat: v.seat,
          revision: v.revision,
          round: v.round,
          action,
          cards: selected,
          name: playerName,
          pauseSec: action === "short-pause" ? shortPauseSeconds() : undefined,
          contract: ["bid", "declare"].includes(action)
            ? v.contracts[idx]
            : undefined,
        },
      });
      if (action === "ready" && playerName) {
        await rpc("profile", { name: playerName });
        appearance.name = playerName;
      }
      selected = [];
      if (currentPanel === "contract") $<HTMLDialogElement>("#panel").close();
    });
  if (b.dataset.dealSave !== undefined) {
    void run(async () => {
      await rpc("deal-save");
      notice(t("web.deals.saved"));
    });
    return;
  }
  if (b.dataset.dealReview) {
    const id = b.dataset.dealReview;
    void run(async () => {
      await openReviewDeal(id);
    });
    return;
  }
  if (b.dataset.dealListRefresh !== undefined) {
    void loadReviewDeals();
    return;
  }
  if (b.dataset.dealPool !== undefined) {
    dealPool = b.dataset.dealPool;
    render();
    return;
  }
  if (b.dataset.dealPoolBack !== undefined) {
    dealPool = null;
    render();
    return;
  }
  if (b.dataset.dealPublish) {
    const id = b.dataset.dealPublish;
    void run(async () => {
      const result = await rpc<{id: string; code: string}>("deal-publish", {id});
      await reloadDealLists();
      const box = document.querySelector<HTMLElement>("#deal-code-box");
      const value = document.querySelector<HTMLElement>("#deal-code-value");
      if (box && value) {
        value.textContent = result.code;
        value.dataset.code = result.code;
        box.hidden = false;
      }
      notice(t("web.deals.published"));
    });
    return;
  }
  if (b.dataset.dealCopyCode !== undefined) {
    void navigator.clipboard?.writeText(b.dataset.dealCopyCode).then(() => notice(t("web.deals.copied")));
    return;
  }
  if (b.dataset.dealCopy !== undefined) {
    const code = document.querySelector<HTMLElement>("#deal-code-value")?.dataset.code || "";
    if (code) void navigator.clipboard?.writeText(code).then(() => notice(t("web.deals.copied")));
    return;
  }
  if (b.dataset.dealDelete) {
    void run(async () => {
      await rpc("deal-delete", {id: b.dataset.dealDelete});
      await reloadDealLists();
      notice(t("web.deals.deleted"));
    });
    return;
  }
  if (b.dataset.dealStep !== undefined && dealReview) {
    const delta = Number(b.dataset.dealStep);
    const current = dealReview;
    const last = current.steps.length - 1;
    const targetStep = dealStep + delta;
    if (targetStep >= 0 && targetStep <= last) {
      const from = dealStep;
      dealStep = targetStep;
      dealHint = null;
      dealHintBusy = false;
      render();
      if (dealStep > from && delta > 0) scheduleReviewHold(current, dealStep);
      return;
    }
    const move = dealPoolTransition(current, delta);
    if (!move) return;
    void run(async () => {
      await openReviewDeal(move.deal.id, {
        confirm: {from: move.from, to: move.to},
        seat: current.seat,
        initialStep: delta > 0 ? "first" : "last",
      });
    });
    return;
  }
  if (b.dataset.dealJump !== undefined && dealReview) {
    const id = b.dataset.dealJump;
    const current = dealReview;
    if (id === current.deal.id) return;
    const info = dealReviewPoolInfo(current);
    const target = info.deals.findIndex(d => d.id === id);
    if (info.index < 0 || target < 0) return;
    void run(async () => {
      await openReviewDeal(id, {
        confirm: {from: info.index + 1, to: target + 1},
        seat: current.seat,
        initialStep: "first",
      });
    });
    return;
  }
  if (b.dataset.dealStepTo !== undefined && dealReview) {
    const from = dealStep;
    dealStep = Math.max(0, Math.min(dealReview.steps.length - 1, Number(b.dataset.dealStepTo)));
    dealHint = null;
    dealHintBusy = false;
    render();
    if (dealStep > from) scheduleReviewHold(dealReview, dealStep);
    return;
  }
  if (b.dataset.dealReviewClose !== undefined) {
    dealPool = dealReview?.deal.table || "";
    dealReview = null;
    dealHint = null;
    dealHintBusy = false;
    dealHintSeat = null;
    dealSeatPicker = false;
    dealSeatPickerFromReview = false;
    appTab = "review";
    render();
    void loadReviewDeals();
    return;
  }
  if (b.dataset.dealSeatChange !== undefined && dealReview) {
    dealSeatPicker = true;
    dealSeatPickerFromReview = true;
    render();
    return;
  }
  if (b.dataset.dealMainSeat !== undefined && dealReview) {
    const id = dealReview.deal.id;
    const seat = Number(b.dataset.dealMainSeat);
    const keepStep = dealStep;
    void run(async () => {
      const review = await rpc<DealReview>("deal-review", {id, reviewSeat: seat});
      dealReview = review;
      dealStep = Math.max(0, Math.min(keepStep, Math.max(0, review.steps.length - 1)));
      dealHint = null;
      dealHintBusy = false;
      dealHintSeat = null;
      dealSeatPicker = false;
      dealSeatPickerFromReview = false;
      appTab = "review";
      render();
    });
    return;
  }
  if (b.dataset.dealSeatCancel !== undefined && dealReview) {
    dealSeatPicker = false;
    dealSeatPickerFromReview = false;
    dealHint = null;
    dealHintBusy = false;
    render();
    return;
  }
  if (b.dataset.dealHint !== undefined && dealReview) {
    const review = dealReview;
    const step = dealStep;
    const eventIndex = review.steps[step]?.eventIndex ?? step;
    dealHint = null;
    dealHintBusy = true;
    paintDealHint();
    void (async () => {
      try {
        const hint = await rpc<DealHint>("deal-hint", {id: review.deal.id, step: eventIndex});
        if (dealReview === review && dealStep === step) dealHint = hint;
      } catch (e) {
        notice(e instanceof Error ? e.message : String(e));
      } finally {
        if (dealReview === review && dealStep === step) {
          dealHintBusy = false;
          paintDealHint();
        }
      }
    })();
    return;
  }
  if (b.dataset.dealTokenSave !== undefined) {
    const input = document.querySelector<HTMLInputElement>('#settings-deals [name="deal-token"]');
    const secret = input?.value.trim() || "";
    if (!secret) {
      notice(t("web.deals.token_not_set"));
      return;
    }
    void run(async () => {
      await rpc("deal-token-save", {secret});
      if (input) input.value = "";
      const st = await rpc<Status>("status");
      status.dealTokenSet = st.dealTokenSet;
      updateDealTokenStatus();
      notice(t("web.deals.token_saved"));
    });
    return;
  }
  if (b.dataset.dealTokenDelete !== undefined) {
    const input = document.querySelector<HTMLInputElement>('#settings-deals [name="deal-token"]');
    void run(async () => {
      await rpc("deal-token-save", {secret: ""});
      if (input) input.value = "";
      const st = await rpc<Status>("status");
      status.dealTokenSet = st.dealTokenSet;
      updateDealTokenStatus();
      notice(t("web.deals.token_deleted"));
    });
    return;
  }
  if (b.dataset.dealImport !== undefined) {
    const input = document.querySelector<HTMLInputElement>('#settings-deals [name="deal-code"]');
    const code = input?.value.trim() || "";
    if (!code) {
      notice(t("web.deals.import_label"));
      return;
    }
    void run(async () => {
      await rpc("deal-import", {code});
      if (input) input.value = "";
      await reloadDealLists();
      notice(t("web.deals.imported"));
    });
    return;
  }
  if (b.id === "delete-save")
    void run(async () => {
      const id = $<HTMLSelectElement>("#saved-party")?.value;
      if (!id) return;
      await rpc("delete-save", { id });
      await loadSaves();
      notice(t("web.main.text016"));
    });
  if (b.dataset.resume || b.id === "resume-save")
    void run(async () => {
      await rpc("resume", { id: b.dataset.resume || $<HTMLSelectElement>("#saved-party").value });
      previous = "";
      $("#app").innerHTML = "";
    });
  if (b.id === "finish-party" || b.id === "finish-party-topbar")
    void run(finishParty);
});
document.addEventListener("submit", (e) => {
  e.preventDefault();
  const f = e.target as HTMLFormElement;
  const d = new FormData(f);
  if (f.id === "create-form")
    void run(async () => {
      await rpc("profile", { name: String(d.get("name") || t("web.main.text001")) });
      if (appearance.tableRules?.endCondition === 'time') {
        const minutes = Number(d.get('minutes'));
        if (minutes !== appearance.tableRules.minutes) {
          await rpc('appearance', {appearance: {...appearance, name: String(d.get('name') || t("web.main.text001")), tableRules: {...appearance.tableRules, minutes}}});
        }
      }
      await rpc("create", {
        name: d.get("name"),
        players: Number(d.get("players")),
        target: Number(d.get("target")),
        bots: d.has("bots"),
      });
      previous = "";
    });
  if (f.id === "settings-form")
    void run(async () => {
      if(status.aiEnabled !== false) await aiUI.save();
      const voicePath = String(d.get('voice-path') || 'auto');
      if (voicePath === 'auto' || voicePath === 'webrtc' || voicePath === 'table') voice.setPath(voicePath);
      voice.setBoost(d.has('voice-boost'), Number(d.get('voice-gain')));
      if (document.querySelector('#settings-form [name=voice-restore]')) voice.setRestoreAfterUnlock(d.has('voice-restore'));
      const serviceCode=String(d.get('room-service-url') || '').trim();
      if(serviceCode!==(appearance.roomServiceURL || ''))await rpc('room-service',{url:serviceCode});
      const editable = !status.view || (status.host && status.view.stage === 'lobby');
      const tableRules = editable ? readRules(d) : appearance.tableRules;
      const target = Number(d.get('rule-target'));
      if (editable && status.view && (JSON.stringify(tableRules)!==JSON.stringify(status.view.rules || defaultRules) || target!==status.view.target)) {
        await rpc('command', {command:{id:crypto.randomUUID(),revision:status.view.revision,round:status.view.round,action:'rules',rules:tableRules,target}});
      }
      await saveTypedName();
      const rhVoice = document.querySelector<HTMLInputElement>('#settings-ai [data-ai-rhvoice]');
      await rpc("appearance", {
        appearance: {
          language,
          poolTarget: editable ? target : appearance.poolTarget,
          playerCount: appearance.playerCount,
          debug: d.has("debug-auction") || d.has("debug-play"),
          debugAuction: d.has("debug-auction"),
          debugPlay: d.has("debug-play"),
          passPriceHint: d.has("pass-price-hint"),
          showVoiceText: d.has("voice-text"),
          rhVoice: rhVoice ? rhVoice.checked : appearance.rhVoice !== false,
          botReplies: String(d.get("bot-replies") || "") as Appearance["botReplies"],
          logHeard: d.has("log-heard"),
          poolDots: d.has("pool-dots"),
          shortPauseSec: shortPauseFrom(d),
          localOnly: d.has('local-only'),
          tableRules,
          deck: String(d.get("deck")),
          cardFrames: Object.fromEntries(decks.map(([id]) => [id, d.has(`frame-${id}`)])),
          size: "normal",
          largeIndices: String(d.get("deck")) === "english",
          back: String(d.get("back") || "plaid"),
          toothStyle: d.get("tooth") === "molar" ? "molar" : "shark",
          logDisabled: !d.has("log-enabled"),
          logPath: String(d.get('log-path') ?? appearance.logPath ?? '').trim(),
          updateURL: appearance.updateURL || "",
          autoUpdate: d.has("auto-update"),
          deepSleep: window.PreferansAndroid ? d.has("deep-sleep") : appearance.deepSleep,
          ntfyServers: String(d.get("ntfy-servers") || "").trim(),
          defaultRoom: String(d.get('default-room') ?? appearance.defaultRoom ?? ''),
          dealSaveMode: String(d.get("deal-save-mode") || "all"),
          dealLimit: Number(d.get("deal-limit") || 0),
          dealAutoUpload: d.has("deal-auto-upload"),
          dealServiceURL: String(d.get("deal-service-url") || "").trim(),
        },
      });
      if (editable && !status.view) {
        updateCreateLimit(tableRules, target);
      }
      $<HTMLDialogElement>("#panel").close();
    });
});
document.addEventListener("change", (e) => {
  const el = e.target as HTMLInputElement;
  if(el.matches('[data-language-picker]')) {
    const next=normalizeLanguage(el.value);
    if(next===language)return;
    void (async()=>{
    // A busy app drops user actions; wait for it instead of losing the language choice.
    for(let i=0;i<200&&busy;i++)await new Promise(r=>setTimeout(r,25));
    if(next===language)return;
    await run(async()=>{
      // Fetch fresh preferences to preserve concurrent edits and table state.
      const latest=await rpc<Status>('status');
      await rpc('appearance',{appearance:{...latest.appearance,language:next}});
      window.PreferansAndroid?.setLanguage?.(next);
      await window.preferansLanguage?.(next);
      voice.preserveMicrophoneOnReload();
      location.reload();
    });
    })();
    return;
  }
  if(el.name.startsWith('debug-') && status.aiEnabled !== false)aiUI.setDebug(!!document.querySelector<HTMLInputElement>('[name="debug-auction"]')?.checked || !!document.querySelector<HTMLInputElement>('[name="debug-play"]')?.checked);
  if (el.name === 'players' && el.closest('#create-form')) {
    const playerCount = Number(el.value);
    void run(async () => {
      await rpc('appearance', {appearance: {...appearance, playerCount}});
    });
  }
  if (el.name === 'rule-end') {
    const form = el.closest('fieldset')!;
    const timed = el.value === 'time';
    form.querySelector('[data-rule-limit-label]')!.textContent = timed ? t("web.main.text007") : t("web.main.text006");
    form.querySelector<HTMLSelectElement>('[name="rule-target"]')!.hidden = timed;
    form.querySelector<HTMLSelectElement>('[name="rule-minutes"]')!.hidden = !timed;
  }
  if (el.name === "deck" || el.name.startsWith("frame-")) previewDeck();
});
function updateExitButtons() {
  for (const button of document.querySelectorAll<HTMLButtonElement>('#finish-party, #finish-party-topbar')) {
    button.textContent = status.host ? t("web.main.text004") : t("web.main.text003");
  }
}
let voiceRoomKeep: ReturnType<typeof roomVoice> = null;
let voiceLostAt = 0;
let lastReported = "";
let lastReportedAt = 0;
// Ошибки интерфейса попадают в журнал приложения: на экране их видно считанные секунды.
function reportClientError(e: unknown) {
  const text = e instanceof Error ? `${e.name}: ${e.message}\n${(e.stack || "").split("\n").slice(0, 6).join("\n")}` : String(e);
  if (!text || (text === lastReported && Date.now() - lastReportedAt < 30000)) return;
  lastReported = text; lastReportedAt = Date.now();
  void rpc("client-error", { message: text }).catch(() => {});
}
// Паузы приложения на Android (каждая рвала связь хозяина стола в партии 06.12): при паузе от 4 с в журнал уходит
// состояние питания устройства, чтобы было видно, кто усыпил приложение (экономия батареи, Doze, экран, нагрев).
let lastBeat = Date.now();
setInterval(() => {
  const now = Date.now(), gap = now - lastBeat;
  lastBeat = now;
  const info = gap >= 4000 ? window.PreferansAndroid?.powerInfo?.() : "";
  if (info) void rpc("device-log", { message: `пауза приложения ${Math.round(gap / 1000)} с; ${info}` }).catch(() => {});
}, 1000);
window.addEventListener("error", ev => reportClientError(ev.error ?? ev.message));
window.addEventListener("unhandledrejection", ev => reportClientError(ev.reason));
let keepAlive = false;
// Android: пока игрок за столом, связь поддерживает служба переднего плана (иначе при блокировке экрана ОС усыпляет сеть).
function setKeepAlive(on: boolean) {
  if (on === keepAlive) return;
  keepAlive = on;
  window.PreferansAndroid?.setKeepAlive?.(on);
}
let refreshing = false;
async function refresh() {
  if (refreshing) return;
  refreshing = true;
  try { await refreshState(); } finally { refreshing = false; }
}
async function refreshState() {
  const s = await rpc<Status>("status");
  window.PreferansAndroid?.setLanguage?.(language);
  // Служба переднего плана (Android): пока идёт партия или в комнате (на экране создания стола) собрались двое и больше.
  const gathered = (s.room?.members ?? []).filter(member => member.online).length > 1;
  setKeepAlive((!!s.view && s.view.stage !== 'finished') || gathered);
  if (s.view) await prepareCards(s.appearance);
  else void prepareCards(s.appearance);
  // Keep the actual button under the finger until the native click is dispatched.
  if(buttonPressActive())return;
  const key = JSON.stringify([
    s.view?.id,
    s.view?.revision,
    s.view?.teeth,
    s.view?.debugBotSeat,
    s.view?.debugWaitingSeat,
    s.aiReview?.id,
    s.view?.aiReviewSeat,    s.view?.aiVoiceBots, s.aiControl,
    s.current,
    s.paused,
    s.connected,
    s.connectionReasons,
    s.roomOnline,
    s.freeSeats,
    s.appearance,
    s.room?.id,
    s.room?.name,
    s.roomMode,
    s.roomLocal,
    s.aiEnabled,
  ]);
  if (s.error && s.error !== lastError) notice(s.error);
  lastError = s.error;
  if (key !== previous) {
    if (s.view?.id !== status.view?.id || s.view?.revision !== status.view?.revision) {
      selected = []; 
      if (currentPanel === "contract") $<HTMLDialogElement>("#panel").close();
      contractContext = null; 
    }
    status = s;
    applyAppearance(s.appearance);
    previous = key;
    render();
  } else status = s;
  if(s.aiReview){
    if(shownAIReview!==s.aiReview.id){shownAIReview=s.aiReview.id;showPanel("ai-review");}
    aiReviewUI.update(s.aiReview);
  }else{
    shownAIReview="";
    if(currentPanel==="ai-review"){ $<HTMLDialogElement>("#panel").close();currentPanel=""; }
  }
  updateThinkTimers();
  syncAISettingsTab();
  roomUI.paint();
  updateLogFileSize(s);
  const solo = s.roomLocal || soloWithBots(s.view);
  let roomVoiceNow = solo ? null : roomVoice(s);
  if (roomVoiceNow) { voiceRoomKeep = roomVoiceNow; voiceLostAt = 0; }
  else if (!solo && voiceRoomKeep && s.room) {
    // Комната есть, но нас в ней на миг не видно (сбой опроса сервиса комнат): не рвём голосовую сессию и не гасим
    // микрофон. При выходе из комнаты (room == null) голос останавливается сразу.
    if (!voiceLostAt) voiceLostAt = Date.now();
    if (Date.now() - voiceLostAt < 10000) roomVoiceNow = voiceRoomKeep; else voiceRoomKeep = null;
  } else voiceRoomKeep = null;
  voice.sync(solo ? {...s, view:null, tableId:s.view?.id, botTalk:botTalk(s)} : {...s, tableId:s.view?.id, ...(roomVoiceNow || {}), botTalk:botTalk(s)});
  renderConnectionLog();
  updateExitButtons();
  if (document.querySelector('#create-form')) {
    const finish = document.querySelector<HTMLButtonElement>('#finish-party');
    if (finish) finish.hidden = !s.current;
  }
  const progress = document.querySelector<HTMLButtonElement>('.table-heading [data-panel="score"]');
  if (progress && s.view) {
    progress.id = 'table-progress';
    progress.innerHTML = tableProgress(s.view);
    if (s.view.rules?.endCondition === 'time') {
      const total = document.querySelector('.pool-total');
      if (total) total.textContent = String(remainingMinutes(s.view));
    }
  }
  void checkForUpdate(s);
  showUpdateProgress(s);
}

const cancelCardDrag = cardDrag(() => {
  const v=status.view;
  return {key:`${v?.id}/${v?.revision}`,mode:v?.stage || "",enabled:!!v && appTab==="game" && !busy && !status.paused && !$<HTMLDialogElement>("#panel").open && ((v.actions || []).includes("play") || ((v.actions || []).includes("declare") && !talonThrown(v)))};
}, async (c,from,to) => {
  const v=status.view;
  if (!v || busy || status.paused) return false;
  if (v.stage==="play" && from==="hand" && to==="table" && (v.actions || []).includes("play") && (v.legal || []).includes(c)) {
    let accepted=false;
    await run(async()=>{await rpc("command",{command:{id:crypto.randomUUID(),seat:v.seat,revision:v.revision,round:v.round,action:"play",cards:[c]}}); accepted=true;});
    return accepted;
  } else if(v.stage==="discard" && !talonThrown(v) && (v.actions || []).includes("declare")) {
    if(from==="hand" && to==="discard" && v.hand.includes(c) && !selected.includes(c) && selected.length<2) selected.push(c);
    else if(from==="discard" && to==="hand") selected=selected.filter(x=>x!==c);
    render();
  }
  return false;
});
async function poll() {
  try {
    await refresh();
  } catch (e) {
    reportClientError(e);
    notice(`${t("web.main.text002", {p0: String(e)})}`);
  }
  setTimeout(poll, interfaceConfig.uiPollIntervalMs);
}
const roomUI=new RoomUI(rpc,run,()=>status,()=>appearance.name || t("web.main.text001"));
void poll();

