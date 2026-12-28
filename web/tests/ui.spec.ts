import { test, expect, type Page, type Locator } from "@playwright/test";
import { spawn, ChildProcess } from "node:child_process";
import { resolve } from "node:path";
import { readFile } from 'node:fs/promises';
import { readFileSync } from 'node:fs';
import { clickIdle, startGame, selectLanguage, saveSettings } from './helpers';
let processHandle: ChildProcess;
let url: string;

test('rooms: local language selection persists across screens without changing the game',async({page})=>{
  await page.setViewportSize({width:1024,height:600});
  await page.goto(url);
  const picker=page.locator('.topbar [data-language-picker]');
  await expect(picker).toHaveValue('uk');
  await expect(picker.locator('option[value="uk"]')).toHaveText('UK');
  await expect(page.locator('html')).toHaveAttribute('lang','uk');
  await expect(picker).toHaveValue('uk');
  await page.getByRole('button',{name:'Грати локально з ботами',exact:true}).click();
  await expect(page.locator('#room-roster')).toContainText('Локальна');
  await page.locator('#create-form [name="name"]').fill('Гена');
  await page.getByRole('button',{name:'Налаштування',exact:true}).click();
  await expect(page.getByRole('tab',{name:'Карти + зуби',exact:true})).toBeVisible();
  await expect(page.getByRole('tab',{name:'Підключення',exact:true})).toBeVisible();
  await page.locator('#panel [data-language-picker]').selectOption('en');
  await expect(page.locator('html')).toHaveAttribute('lang','en');
  await expect(page.getByRole('button',{name:'Create table →',exact:true})).toBeVisible();
  await page.getByRole('button',{name:'Settings',exact:true}).click();
  await expect(page.getByRole('tab',{name:'Cards + teeth',exact:true})).toBeVisible();
  await saveSettings(page);
  await page.reload();
  await expect(picker).toHaveValue('en');
  await page.locator('#create-form [name="name"]').fill('Гена');
  await page.locator('#create-form [name="players"]').selectOption('4');
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await clickIdle(page, page.getByRole('button',{name:'Create table →',exact:true}));
  await expect(page.locator('.playing-field')).toContainText('Bot 2');
  await clickIdle(page, page.getByRole('button',{name:'Ready',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Start game',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  const response=await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'status'}});
  const id=(await response.json()).data.view.id;
  await picker.selectOption('uk');
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await expect(page.locator('.playing-field')).toContainText('Гена');
  const after=await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'status'}});
  expect((await after.json()).data.view.id).toBe(id);
  for(const size of [{width:1024,height:600},{width:848,height:360}]) {
    await page.setViewportSize(size);
    for(const lang of ['en','uk','ru']) {
      await selectLanguage(page, picker, lang);
      await expect(page.locator('.hand .card')).toHaveCount(10);
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
      const visible=await picker.evaluate(el=>{const r=el.getBoundingClientRect();return r.left>=0&&r.right<=innerWidth&&r.bottom<=innerHeight;});
      expect(visible).toBeTruthy();
      await page.screenshot({path:`../.build/language-${lang}-${size.width}.png`});
    }
  }
  await picker.selectOption('en');
  await expect(page.locator('html')).toHaveAttribute('lang','en');
  await page.locator('#finish-party-topbar').click();
  await expect(page.locator('#create-form')).toBeVisible();
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await page.locator('#create-form [name="players"]').selectOption('3');
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await clickIdle(page, page.getByRole('button',{name:'Create table →',exact:true}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await clickIdle(page, page.getByRole('button',{name:'Ready',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Start game',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await page.getByRole('button',{name:'Rules',exact:true}).click();
  await expect(page.locator('#panel')).toContainText('Table agreements');
  await expect(page.locator('#panel')).toContainText('“Here” convention');
  await expect(page.locator('#panel [data-language-picker]')).toHaveValue('en');
});

test('about panel opens from the brand and shows version and copyright', async ({page}) => {
  await page.goto(url);
  await page.locator('.brand > span').first().click();
  await expect(page.locator('#panel')).toContainText('© 2026 gchet');
  await expect(page.locator('#panel .about-version')).toContainText(/\d|dev/);
});

test('city name in the header opens the play-or-raspasy hint, sorted by the clicked column', async ({page}) => {
  await page.goto(url);
  // Both lines under the city name open the hint; the brand itself still opens the version panel.
  await expect(page.locator('#brand .brand-sub')).toBeVisible();
  await page.locator('#brand .brand-sub').click();
  const table = page.locator('#panel .hint-table');
  await expect(table).toBeVisible();
  await expect(table).toHaveAttribute('data-players', '3');
  // Ten raspasy rows (taking all ten, with two clean opponents, is not offered), and for a six and for a seven: set by one, set by two, exit without three.
  await expect(table.locator('tbody tr')).toHaveCount(16);
  await expect(table.locator('tbody tr.hint-set')).toHaveCount(6);
  await expect(table.locator('tbody tr.hint-exit')).toHaveCount(2);
  // Without any raspasy before, the table is sorted by the price 2, which the combo box shows.
  await expect(page.locator('#hint-sort')).toHaveCount(0);
  await expect(table.locator('thead th[aria-sort="descending"]')).toHaveAttribute('data-hint-price', '2');
  await expect(table).toHaveAttribute('data-column', '0');
  // A six is offered under the price 2 only, a seven under the dearer prices only.
  await expect(table.locator('tr.hint-set[data-level="6"][data-n="1"] td').nth(0)).toHaveText('−55');
  await expect(table.locator('tr.hint-set[data-level="6"][data-n="1"] td').nth(1)).toHaveText('');
  await expect(table.locator('tr.hint-set[data-level="7"][data-n="1"] td').nth(0)).toHaveText('');
  await expect(table.locator('tr.hint-exit[data-level="7"] td').nth(1)).toHaveText('−160');
  await expect(table.locator('tr.hint-exit[data-level="6"] td').nth(0)).toHaveText('−80');
  // A raspasy cell shows the result with nobody clean and with one clean opponent (who writes to the pool).
  await expect(table.locator('tr[data-kind="raspasy"][data-n="3"] td').nth(1)).toHaveText('+13 / −13');
  await expect(table.locator('tr[data-kind="raspasy"][data-n="9"] td').nth(1)).toHaveText('– / −253');
  await expect(table.locator('thead th').nth(2)).toContainText('нет чистых / есть 1 чистый');
  // Sorted from the best result to the worst under the sorted column; rows without a value come last.
  const sorted = async () => table.evaluate(el => {
    const column = Number(el.getAttribute('data-column'));
    // A raspasy cell reads "nobody clean / one clean"; the left value sorts, the right one when there is none.
    const cells = [...el.querySelectorAll('tbody tr')].map(row => {
      const parts = row.children[column + 1].textContent!.split(' / ').map(p => p.replace('−', '-').replace('+', ''));
      return parts.length === 1 ? parts[0] : (parts[0] !== '–' ? parts[0] : parts[1]);
    });
    const values = cells.filter(c => c !== '').map(Number);
    const firstEmpty = cells.indexOf('');
    return {values, emptyLast: firstEmpty < 0 || cells.slice(firstEmpty).every(c => c === ''), count: cells.length};
  });
  let state = await sorted();
  expect([...state.values].sort((a, b) => b - a)).toEqual(state.values);
  expect(state.emptyLast).toBe(true);
  // A click on a price header re-sorts the table.
  await table.locator('thead th[data-hint-price="8"]').click();
  await expect(table.locator('thead th[aria-sort="descending"]')).toHaveAttribute('data-hint-price', '8');
  await expect(table).toHaveAttribute('data-column', '2');
  state = await sorted();
  expect([...state.values].sort((a, b) => b - a)).toEqual(state.values);
  expect(state.emptyLast).toBe(true);
  expect(state.count).toBe(16);
  await expect(table.locator('tr.hint-set[data-level="6"][data-n="1"] td').nth(2)).toHaveText('');
});

test('on the create-table screen the hint follows the Players combo box', async ({page}) => {
  await page.goto(url);
  await page.locator('#create-form [name="players"]').selectOption('4');
  await page.locator('#brand small').first().click();
  await expect(page.locator('#panel .hint-table')).toHaveAttribute('data-players', '4');
  await page.keyboard.press('Escape');
  await page.locator('#create-form [name="players"]').selectOption('3');
  await page.locator('#brand small').first().click();
  await expect(page.locator('#panel .hint-table')).toHaveAttribute('data-players', '3');
});
test('the hint follows the number of players of the current game', async ({page}) => {
  await page.goto(url);
  await page.locator('[name="players"]').selectOption('4');
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await page.locator('#brand small').first().click();
  const table = page.locator('#panel .hint-table');
  await expect(table).toHaveAttribute('data-players', '4');
  await expect(table.locator('tr.hint-exit[data-level="7"] td').nth(1)).toHaveText('−164');
  await expect(table.locator('tr.hint-exit[data-level="6"] td').nth(0)).toHaveText('−82');
});
test('the hint is sorted first by the price of the next all-pass deal', async ({page}) => {
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Игрок',bots:true}});
  let streak=0;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    if(body.data.view){body.data.view.passStreak=streak;body.data.view.revision=500+streak;}
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  // No raspasy: by 2; after those at 2: by 4; after those at 4 or at 8: by 8.
  for(const [count,price] of [[0,'2'],[1,'4'],[2,'8'],[3,'8']] as const){
    streak=count;
    // The page has to poll the status twice, so that a view with the new streak is surely the one it holds.
    for(let n=0;n<2;n++)await page.waitForResponse(r=>r.url().endsWith('/api')&&r.request().postDataJSON()?.action==='status');
    await page.locator('#brand .brand-sub').click();
    await expect(page.locator('#panel .hint-table thead th[aria-sort="descending"]')).toHaveAttribute('data-hint-price',price);
    await page.keyboard.press('Escape');
    await expect(page.locator('#panel')).not.toBeVisible();
  }
});
test('every player to move shows the seconds spent thinking over the move', async ({page}) => {
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Игрок',bots:true}});
  let actor=1;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json(),v=body.data.view;
    Object.assign(v,{stage:'auction',revision:300+actor,round:1,allPass:false,passStreak:0,actor,turn:0,hand:[],actions:actor===0?['bid','pass']:[],taken:[0,0,0],trick:[],trickNo:0,botThinking:undefined});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  // Another seat (a bot as well as a human one) counts the seconds beside its name.
  const other=page.locator('.player[data-seat="1"] .bot-thinking');
  await expect(other).toHaveCount(1);
  await expect(other.locator('span')).toHaveText(/^\d+ с$/);
  const first=await other.locator('span').textContent();
  await expect(other.locator('span')).not.toHaveText(first!);
  await expect(page.locator('.bot-thinking')).toHaveCount(1);
  // The timer follows the move: it restarts for the seat that is to move now, and so for the player himself.
  actor=0;
  await expect(page.locator('.hand-label .bot-thinking')).toHaveCount(1);
  await expect(page.locator('.player .bot-thinking')).toHaveCount(0);
  await expect(page.locator('.hand-label .bot-thinking span')).toHaveText(/^[0-2] с$/);
});
test.describe('local offline interface',()=>{
  test.use({hasTouch:true,isMobile:true});
  test('rooms: local bots work without TURN and leave by tapping in both orientations',async({page})=>{
    await page.goto(url);
    await page.getByRole('button',{name:'Играть локально с ботами',exact:true}).tap();
    await expect(page.locator('#room-roster')).toContainText('Локальная');
    await expect(page.locator('#room-roster .voice-mic')).toHaveCount(0);
    const bots=page.locator('#create-form [name="bots"]');
    await expect(bots).toBeChecked();await expect(bots).toBeDisabled();
    await page.getByRole('button',{name:'Настройки',exact:true}).tap();
    await page.getByLabel('Только игра с ботами (без интернета)',{exact:true}).check();
    await saveSettings(page);
    await page.reload();
    await expect(page.locator('#create-form')).toBeVisible();
    const externalActions:string[]=[];
    page.on('request',request=>{
      if(!request.url().endsWith('/api'))return;
      const action=request.postDataJSON().action;
      if(action.startsWith('rooms-') || action.startsWith('ai-') || action==='voice-send')externalActions.push(action);
    });
    for(const size of [{width:412,height:915},{width:915,height:412}]){
      await page.setViewportSize(size);
      // Playwright changes the CSS viewport. On mobile emulation the visual
      // viewport can be scaled independently, so wait for layout dimensions.
      await expect.poll(()=>page.evaluate(()=>({width:innerWidth,height:innerHeight}))).toEqual(size);
      await page.evaluate(()=>new Promise<void>(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))));
      await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}), 'tap');
      await expect(page.locator('.center.lobby')).toBeVisible();
      await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}), 'tap');
      await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}), 'tap');
      await expect(page.locator('.hand .card')).toHaveCount(10);
      await page.locator('#finish-party-topbar').tap();
      await expect(page.locator('#create-form')).toBeVisible();
      await expect(page.locator('#room-roster')).toContainText('Локальная');
    }
    expect(externalActions).toEqual([]);
    await page.getByRole('button',{name:'Настройки',exact:true}).tap();
    await expect(page.getByLabel('Только игра с ботами (без интернета)',{exact:true})).toBeChecked();
    await page.getByLabel('Только игра с ботами (без интернета)',{exact:true}).uncheck();
    await saveSettings(page);
    await expect(page.getByRole('button',{name:'Играть локально с ботами',exact:true})).toBeVisible();
  });
});

test('debug discard marks two hand cards then opens the normal contract grid',async({page})=>{
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="debug-auction"]').check();
  await saveSettings(page);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await page.locator('[data-action="pass"]').click();
  await expect(page.locator('.player[data-debug-waiting="1"]')).toBeVisible();
  const rpc=async(action:string,params:Record<string,unknown>={})=>{
    const response=await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action,...params}});
    const body=await response.json();expect(body.error).toBeFalsy();return body.data;
  };
  let v=(await rpc('status')).view;
  await rpc('debug-bot-command',{command:{seat:1,revision:v.revision,action:'bid',contract:{level:6,suit:2,misere:false}}});
  v=(await rpc('status')).view;
  await rpc('debug-bot-command',{command:{seat:2,revision:v.revision,action:'pass'}});
  await expect(page.locator('.player[data-debug-waiting="1"] [aria-label="12 закрытых карт"]')).toBeVisible();
  await expect(page.locator('.player[data-debug-waiting="1"]')).toBeVisible();
  await page.locator('.player[data-debug-waiting="1"]').click({button:'right'});
  await expect(page.locator('.debug-turn-cards .card')).toHaveCount(12);
  await page.getByRole('button',{name:'Выбрать за бота',exact:true}).click();
  const cards=page.locator('[data-debug-card]');
  await expect(cards).toHaveCount(12);
  const bet=page.locator('[data-debug-bet]');
  await expect(bet).toBeDisabled();
  const selected=[Number(await cards.nth(0).getAttribute('data-debug-card')),Number(await cards.nth(1).getAttribute('data-debug-card'))];
  await cards.nth(0).locator('.card').click();
  await expect(bet).toBeDisabled();
  await cards.nth(1).locator('.card').click();
  await expect(page.locator('[data-debug-card][aria-pressed="true"]')).toHaveCount(2);
  await cards.nth(2).click();
  await expect(page.locator('[data-debug-card][aria-pressed="true"]')).toHaveCount(2);
  await cards.nth(1).click();
  await expect(bet).toBeDisabled();
  await cards.nth(1).click();
  await bet.click();
  await expect(page.locator('#debug-turn .contract-grid')).toBeVisible();
  await expect(page.locator('#debug-turn .contract-cell')).toHaveCount(25);
  await page.locator('#debug-turn').getByRole('button',{name:'6 бубен',exact:true}).click();
  await expect(page.locator('#panel')).not.toBeVisible();
  v=(await rpc('status')).view;
  expect(v.contract).toMatchObject({level:6,suit:2});
  expect(v.players[1].count).toBe(10);
  const after=await rpc('debug-bot-options',{seat:v.actor,command:{revision:v.revision}});
  expect(after.view.stage).toBe('defend');
  expect(selected).toHaveLength(2);
});

for(const gesture of ['right-click','long-press'])test(`debug bot turn accepts ${gesture} and host choice`,async({page})=>{
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="debug-auction"]').check();
  await expect(page.locator('[name="debug-play"]')).not.toBeChecked();
  await saveSettings(page);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await page.locator('[data-action="pass"]').click();
  const waiting=page.locator('.player[data-debug-waiting="1"]');
  await expect(waiting).toBeVisible();
  await page.waitForTimeout(600);
  await expect(waiting).toBeVisible();
  if(gesture==='right-click')await waiting.click({button:'right'});
  else {
    await waiting.dispatchEvent('pointerdown',{pointerType:'touch',pointerId:7,clientX:100,clientY:200});
    await expect(page.locator('#debug-turn')).toBeVisible();
    await waiting.dispatchEvent('pointerup',{pointerType:'touch',pointerId:7,clientX:100,clientY:200});
  }
  await expect(page.locator('#panel-title')).toContainText('Отладочный ход: Бот 1');
  await expect(page.locator('.debug-turn-cards .card')).toHaveCount(10);
  await page.getByRole('button',{name:'Выбрать за бота',exact:true}).click();
  if(gesture==='right-click') {
    await page.locator('#debug-turn').getByRole('button',{name:'Ставка',exact:true}).click();
    await expect(page.locator('#debug-turn .contract-cell')).toHaveCount(25);
    await expect(page.locator('#debug-turn').getByRole('button',{name:'Мизер',exact:true})).toBeVisible();
    await expect(page.locator('#debug-turn').getByRole('button',{name:'Пас',exact:true})).toBeVisible();
    await expect(page.locator('#debug-turn .contract-no-talon')).toHaveCount(0);
    await page.locator('#debug-turn').getByRole('button',{name:'6 бубен',exact:true}).click();
  } else await page.locator('#debug-turn').getByRole('button',{name:'Пас',exact:true}).click();
  await expect(page.locator('#panel')).not.toBeVisible();
  const next=page.locator('.player[data-debug-waiting="2"]');
  await expect(next).toBeVisible();
  await next.click({button:'right'});
  await expect(page.locator('#debug-turn')).toBeVisible();
  if(gesture==='right-click') {
    await page.getByRole('button',{name:'Выбрать за бота',exact:true}).click();
    await page.locator('#debug-turn').getByRole('button',{name:'Ставка',exact:true}).click();
    await expect(page.locator('#debug-turn').getByRole('button',{name:'6 пик',exact:true})).toBeDisabled();
  }
  await page.getByRole('button',{name:'Продолжить ход бота',exact:true}).click();
  await expect(page.locator('#panel')).not.toBeVisible();
});

for(const players of [3,4])test(`auction after unbeaten all-passes reminds about them while the price hint is on: ${players}`,async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players,target:30,name:'Игрок',bots:true}});
  let streak=2,stage='auction',allPass=false;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json(),v=body.data.view;
    Object.assign(v,{stage,revision:200+streak+stage.length,round:1,allPass,passStreak:streak,passPrice:4,actor:0,turn:0,hand:[],actions:stage==='auction'?['bid','pass']:[],taken:Array(players).fill(0),trick:[],trickNo:0});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  const reminder=page.locator('.pass-reminder');
  await expect(reminder).toHaveText('Были распасы (4)');
  // Everyone sees it (3 and 4 players): a smaller line under the title in the heading row, never over the pool button.
  const geo=()=>page.evaluate(()=>{const r=document.querySelector('.pass-reminder')?.getBoundingClientRect(),h1=document.querySelector('.table-heading h1')!,t=h1.getBoundingClientRect(),b=document.querySelector('.table-heading button')!.getBoundingClientRect(),hd=document.querySelector('.table-heading')!.getBoundingClientRect(),pf=document.querySelector('.playing-field')!.getBoundingClientRect();return {r:r?{l:r.left,rt:r.right,t:r.top,b:r.bottom,fs:parseFloat(getComputedStyle(document.querySelector('.pass-reminder')!).fontSize)}:null,h1:{l:t.left,b:t.bottom,vis:getComputedStyle(h1).display!=='none',fs:parseFloat(getComputedStyle(h1).fontSize)},btnL:b.left,hd:[hd.top,hd.bottom],pfTop:pf.top,vw:innerWidth};});
  for(const [w,h] of [[1280,720],[1024,600],[919,411],[390,780]]){
    await page.setViewportSize({width:w,height:h});
    const g=await geo();
    expect(await page.evaluate(()=>{const r=document.querySelector('.pass-reminder')!.getBoundingClientRect();return !!document.elementFromPoint(r.left+r.width/2,r.top+r.height/2)?.closest('.pass-reminder');})).toBe(true);
    expect(g.r!.rt).toBeLessThanOrEqual(g.btnL+1);
    expect(g.r!.rt).toBeLessThanOrEqual(g.vw);
    expect(g.r!.b).toBeLessThanOrEqual(g.hd[1]+1);
    if(g.h1.vis){expect(g.r!.t).toBeGreaterThanOrEqual(g.h1.b-1);expect(Math.abs(g.r!.l-g.h1.l)).toBeLessThan(2);expect(g.r!.fs).toBeLessThan(g.h1.fs);}
  }
  await page.setViewportSize({width:1280,height:720});
  const withReminder=await geo();  streak=0;
  await expect(reminder).toHaveCount(0);
  const without=await page.evaluate(()=>({hd:[document.querySelector('.table-heading')!.getBoundingClientRect().top,document.querySelector('.table-heading')!.getBoundingClientRect().bottom],pfTop:document.querySelector('.playing-field')!.getBoundingClientRect().top}));
  expect(without).toEqual({hd:withReminder.hd,pfTop:withReminder.pfTop});
  streak=1;stage='play';allPass=true;
  await expect(reminder).toHaveCount(0);
  streak=2;stage='auction';allPass=false;
  await expect(reminder).toHaveText('Были распасы (4)');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByLabel('Подсказка цены распасов',{exact:true}).uncheck();
  await saveSettings(page);
  await expect(reminder).toHaveCount(0);
});

test('all-pass price hint updates labels and persists when disabled',async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Игрок',bots:true}});
  let price=2;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json(),v=body.data.view;
    Object.assign(v,{stage:'play',revision:100+price,round:1,allPass:true,passPrice:price,actor:0,turn:0,hand:[],actions:[],taken:[0,0,0],trick:[],trickNo:0});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await expect(page.locator('.player-left .speech')).toHaveText('Распасы (по 2)');
  price=4;
  await expect(page.locator('.player-left .speech')).toHaveText('Распасы (по 4)');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByLabel('Подсказка цены распасов',{exact:true}).uncheck();
  await saveSettings(page);
  await expect(page.locator('.player-left .speech')).toHaveText('Распасы');
  await page.reload();
  await expect(page.locator('.player-left .speech')).toHaveText('Распасы');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.getByLabel('Подсказка цены распасов',{exact:true})).not.toBeChecked();
});

test('dealer can inspect one defender and then only whist or pass',async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:4,target:30,name:'Сдающий',bots:true}});
  let phase='dealer-choice';
  const commands:string[]=[];
  await page.route('**/api',async route=>{
    const query=route.request().postDataJSON();
    if(query.action==='command') {
      commands.push(query.command.action);
      phase=query.command.action==='dealer-first'?'dealer-whist':'play';
      return route.fulfill({json:{data:{}}});
    }
    if(query.action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json(),v=body.data.view;
    Object.assign(v,{stage:phase,round:1,revision:100+commands.length,seat:0,actor:0,turn:phase==='play'?1:0,dealer:0,declarer:3,contract:{level:7,suit:1},hand:[],taken:[0,0,0,0],defence:[phase==='play'?2:0,1,1,0],trick:[],trickNo:1,open:phase==='play',dealerWhist:phase==='play',dealerLook:phase==='dealer-choice'?undefined:1,actions:phase==='dealer-choice'?['dealer-skip','dealer-first','dealer-second']:phase==='dealer-whist'?['whist','pass']:['play'],legal:[0],playHand:[0,1,2,3,4,5,6,7,8,9]});
    v.players.forEach((p:any,i:number)=>{p.name=['Сдающий','Первый','Второй','Играющий'][i];p.count=i===0?0:10;p.cards=i===1&&phase!=='dealer-choice'||i===2&&phase==='play'?[0,1,2,3,4,5,6,7,8,9]:[]});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await expect(page.getByRole('button',{name:'Нет',exact:true})).toBeVisible();
  await expect(page.getByRole('button',{name:'2-й вистующий · Второй',exact:true})).toBeVisible();
  await page.getByRole('button',{name:'1-й вистующий · Первый',exact:true}).click();
  await expect(page.locator('.player-left .exposed .card')).toHaveCount(10);
  await expect(page.locator('.player-top .exposed .card')).toHaveCount(0);
  await expect(page.getByRole('button',{name:'Вист',exact:true})).toBeVisible();
  await expect(page.getByRole('button',{name:'Пас',exact:true})).toBeVisible();
  await expect(page.locator('[data-action="half"], [data-action="dealer-second"]')).toHaveCount(0);
  await page.getByRole('button',{name:'Вист',exact:true}).click();
  await expect(page.locator('.player-left .exposed .card')).toHaveCount(10);
  await expect(page.locator('.player-top .exposed .card')).toHaveCount(10);
  await expect(page.locator('.player-left .exposed .card[data-card]')).toHaveCount(10);
  expect(commands).toEqual(['dealer-first','whist']);
});

test('defence decisions and the selected open or closed mode are visible to everyone',async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Игрок',bots:true}});
  let phase:'defend'|'play'='defend';
  let revision=100;
  let open=true;
  let level=6;
  let trick:any[]=[];
  let defence=[0,2,1];
  let viewer=0;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json(),v=body.data.view;
    Object.assign(v,{stage:phase,revision:revision++,seat:viewer,actor:0,turn:0,dealer:1,declarer:0,contract:{level,suit:1},bid:{level,suit:1},defence,halfSeat:defence[2]===3?2:-1,trick,trickNo:0,open,actions:[],hand:[],taken:[0,0,0],players:v.players.map((p:any,i:number)=>({...p,name:['Играющий','Первый вистующий','Второй защитник'][i],count:10,cards:[]}))});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.locator('.topbar [data-language-picker]').selectOption('ru');
  await expect(page.locator('.player-left .speech')).toHaveText('Вист');
  await expect(page.locator('.player-right .speech')).toHaveText('Пас');

  // The half-whist label is shared with every viewer and follows the contract level.
  defence=[0,2,3];
  level=6;
  await expect(page.locator('.player-right .speech')).toHaveText('свои (2)');
  level=7;
  await expect(page.locator('.player-right .speech')).toHaveText('своя (1)');
  defence=[0,2,1];
  for(viewer=0;viewer<3;viewer++) {
    await page.reload();
    await expect(page.locator('body')).toContainText('Вист');
    await expect(page.locator('body')).toContainText('Пас');
  }

  phase='play';
  viewer=0;
  level=7;
  open=true;
  await page.reload();
  await expect(page.locator('.player-left .speech')).toHaveText('Всветлую');
  open=false;
  await page.reload();
  await expect(page.locator('.player-left .speech')).toHaveText('Втёмную');
  trick=[{seat:0,card:0}];
  await page.reload();
  await expect(page.locator('.player-left .speech')).toHaveText('Вист');
});

for (const count of [3,4]) {
  test(`pool whist columns keep their owners for every viewer with ${count} seats`,async({page})=>{
    await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:count,target:30,name:'Player 0',bots:true}});
    let viewer=0;
    const whists=Array.from({length:count},(_,owner)=>Array.from({length:count},(_,opponent)=>owner===opponent?0:100*(owner+1)+opponent+1));
    await page.route('**/api',async route=>{
      if(route.request().postDataJSON().action!=='status')return route.fallback();
      const response=await route.fetch(),body=await response.json(),v=body.data.view;
      Object.assign(v,{stage:'play',round:1,revision:100+viewer,seat:viewer,actor:-1,turn:0,contract:{level:7,suit:3},hand:[],actions:[],taken:Array(count).fill(0),whists,results:Array(count).fill(0)});
      v.players.forEach((p:any,i:number)=>{p.name=`Player ${i}`});
      await route.fulfill({response,json:body});
    });
    await page.goto(url);
    for(viewer=0;viewer<count;viewer++) {
      await expect(page.locator('.pool-drawing > svg > g > .pool-name').first()).toHaveText(`Player ${viewer}`);
      const sectors=await page.locator('.pool-drawing > svg > g').evaluateAll(groups=>groups.map(g=>({
        owner:Number(g.querySelector('.pool-name')!.textContent!.replace('Player ','')),
        columns:[...g.querySelectorAll('.pool-whists')].map(text=>({value:Number(text.lastChild!.textContent),title:text.querySelector('title')!.textContent}))
      })));
      for(const sector of sectors) {
        const opponents=Array.from({length:count-1},(_,i)=>(sector.owner+i+1)%count);
        expect(sector.columns.map(column=>column.value),`viewer ${viewer}, owner ${sector.owner}`).toEqual(opponents.map(opponent=>whists[sector.owner][opponent]));
        sector.columns.forEach((column,index)=>{
          expect(column.title).toContain(`Player ${sector.owner}`);
          expect(column.title).toContain(`Player ${opponents[index]}`);
        });
      }
    }
  });
}

test('start button waits for unready players and becomes available when ready',async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Гена',bots:true}});
  let ready=false,hostReady=true,starts=0;
  await page.route('**/api',async route=>{
    const query=route.request().postDataJSON();
    if(query.action==='command' && query.command.action==='start')starts++;
    if(query.action==='command' && query.command.action==='ready')hostReady=true;
    if(query.action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    body.data.view.revision=!hostReady?102:ready?101:100;
    body.data.view.players[0].ready=hostReady;
    body.data.view.players[1].ready=ready;
    body.data.view.players[1].name='Лена';
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Начать партию',exact:true}).click();
  const waiting=page.getByRole('button',{name:'Ожидание готовности…',exact:true});
  await expect(waiting).toBeDisabled();
  await expect(waiting).toHaveAttribute('aria-busy','true');
  await expect(waiting).toHaveAttribute('title','Ещё не готовы: Лена');
  await expect(waiting.locator('.connection-spinner')).toBeVisible();
  await expect(page.locator('[data-action="ready"]')).not.toHaveClass(/ready-attention/);
  expect(starts).toBe(0);
  ready=true;
  await expect(page.getByRole('button',{name:'Начать партию',exact:true})).toBeEnabled();
  expect(starts).toBe(0);
  hostReady=false;
  await expect(page.getByRole('button',{name:'Готов',exact:true})).toBeVisible();
  await page.getByRole('button',{name:'Начать партию',exact:true}).click();
  const hostButton=page.getByRole('button',{name:'Готов',exact:true});
  await expect(hostButton).toHaveClass(/ready-attention/);
  expect(await hostButton.evaluate(el=>getComputedStyle(el).animationName)).toBe('ready-attention');
  await hostButton.click();
  await expect(page.locator('[data-action="ready"]')).not.toHaveClass(/ready-attention/);
  await expect(page.getByRole('button',{name:'Начать партию',exact:true})).toBeEnabled();
  expect(starts).toBe(0);
});

for (const seats of [3,4]) {
  test(`phone landscape keeps ${seats} player seats inside viewport`, async ({page}) => {
    await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:seats,target:30,name:'Гена',bots:true}});
    await page.route('**/api',async route=>{
      if(route.request().postDataJSON().action!=='status')return route.fallback();
      const response=await route.fetch(),body=await response.json(),v=body.data.view;
      Object.assign(v,{stage:'play',round:1,revision:90,actor:0,turn:0,dealer:2,declarer:0,contract:{level:7,suit:3},taken:Array(seats).fill(0),hand:[0,1,2,8,9,16,17,24,25,26],legal:[0,1,2],actions:['play'],open:true,trick:[],trickNo:1});
      v.players.forEach((p:any,i:number)=>{p.bot=false;p.name=i===seats-1?'Правый игрок':'Игрок';p.count=seats===4&&i===2?0:10;p.cards=i===0||seats===4&&i===2?[]:[3,4,5,10,11,18,19,27,28,29]});
      body.data.connected=Array(seats).fill(true);
      await route.fulfill({response,json:body});
    });
    await page.setViewportSize({width:844,height:390});
    await page.goto(url);
    await expect(page.locator('.player-right:not(.player-top)')).toBeVisible();
    for(const size of [{width:844,height:390},{width:780,height:360},{width:667,height:375}]) {
      await page.setViewportSize(size);
      await page.waitForTimeout(150);
      await page.screenshot({path:`../.build/phone-${seats}-${size.width}.png`});
      const bounds=await page.locator('.player:not(.player-top), .player:not(.player-top) .player-info, .player:not(.player-top) .card, .player:not(.player-top) .voice-control').evaluateAll(es=>es.map(e=>{const r=e.getBoundingClientRect();return {element:e.className,left:r.left,right:r.right,top:r.top,bottom:r.bottom}}));
      expect(bounds.every(r=>r.left>=-1 && r.right<=size.width+1 && r.bottom<=size.height+1),JSON.stringify({size,bounds})).toBeTruthy();
    }
  });
}

test("no-talon continuation has one generic nine and a separate suit declaration",async({page})=>{
  await page.setViewportSize({width:1024,height:700});
  let sent:any=null,phase=0,observedPhase=0;
  await page.route("**/api",async route=>{
    const q=route.request().postDataJSON();
    if(q.action==="command") {
      sent=q.command;
      return route.fulfill({json:{data:null}});
    }
    const response=await route.fetch(),body=await response.json();
    if(q.action==="status") {
      body.data.roomMode=false;body.data.connectionSetup=false;
      if(phase && body.data.view) Object.assign(body.data.view,{
        stage:phase===4?"contract":"auction",round:1,revision:99+phase,seat:0,actor:0,turn:0,
        actions:phase===4?["declare-no-talon"]:["bid","pass"],
        bid:phase===4?{level:9,suit:-1,noTalon:true}:null,
        contracts:phase===1?[{misere:true,level:0,suit:4}]:
          phase===2?[{misere:true,level:0,suit:4,noTalon:true}]:
          phase===3?[{level:9,suit:-1,misere:false,noTalon:true}]:
          [3,4].map(suit=>({level:9,suit,misere:false,noTalon:true}))
      });
    }
    await route.fulfill({response,json:body});
    if(q.action==="status") observedPhase=phase;
  });
  await page.goto(url);
  await page.locator("#create-form [name= bots]").check();
  await clickIdle(page, page.getByRole("button",{name:"Создать стол →"}));
  await expect(page.locator(".center.lobby")).toBeVisible();
  phase=1;
  await page.getByRole("button",{name:"Ставка",exact:true}).click();
  await expect(page.getByRole("button",{name:"Мизер",exact:true})).toBeVisible();
  await expect(page.locator(".contract-no-talon button")).toHaveCount(0);
  await page.keyboard.press("Escape");phase=2;
  await expect(page.locator(".hand-area [data-action=bid]")).toBeVisible();
  await expect.poll(()=>observedPhase).toBe(phase);
  await page.locator(".hand-area [data-action=bid]").click();
  await expect(page.getByRole("button",{name:"Мизер",exact:true})).toHaveCount(0);
  await expect(page.getByRole("button",{name:"Мизер без прикупа",exact:true})).toBeVisible();
  await page.keyboard.press("Escape");phase=3;
  await expect.poll(()=>observedPhase).toBe(phase);
  await page.locator(".hand-area [data-action=bid]").click();
  await expect(page.locator(".contract-no-talon button")).toHaveCount(1);
  await page.getByRole("button",{name:"9 без прикупа",exact:true}).click();
  expect(sent.contract).toEqual({level:9,suit:-1,misere:false,noTalon:true});
  phase=4;
  await page.locator("[data-action=declare-no-talon]").click();
  await expect(page.locator(".contract-grid button")).toHaveCount(5);
  await expect(page.getByRole("button",{name:"9 пик",exact:true})).toBeDisabled();
  await page.getByRole("button",{name:"9 черв",exact:true}).click();
  expect(sent.action).toBe("declare-no-talon");
  expect(sent.contract).toEqual({level:9,suit:3,misere:false,noTalon:true});
  expect(sent.cards).toEqual([]);
});

test('AI review settings persist and dialogue holds the decision until Continue',async({page})=>{
  await page.setViewportSize({width:1024,height:600});
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-review]')).toBeDisabled();
  await page.locator('[data-settings-tab="play"]').click();
  await page.locator('[name="debug-auction"]').check();
  await page.locator('[name="debug-play"]').check();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await page.locator('[data-ai-review]').check();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-review]')).toBeChecked();
  await page.keyboard.press('Escape');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let review:any={id:'review-test',seat:1,bot:'Бот 1 qwen',phase:'play',language:'en',summary:'Ход: 7♠',why:'Сохраняю старшие карты',model:{alias:'qwen',model:'test',maxTokens:500,temperature:0},elapsedMs:1500,promptTokens:200,completionTokens:30,chat:[],questionBusy:false,exchanges:[{phase:'play',systemRU:'Тестовая русская версия промпта',messages:[{role:'system',content:'Test system English'},{role:'user',content:'{"legal_actions":[{"move":0}]}'}],response:'{"choices":[{"message":{"content":"{\"move\":0,\"why\":\"Сохраняю старшие карты\"}"}}]}'}]};
  let continued=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='ai-review-ask'){
      review.chat.push({role:'user',text:q.name},{role:'assistant',text:'Младшая карта сохраняет старшие для последующих взяток.'});
      return route.fulfill({json:{data:'Младшая карта сохраняет старшие для последующих взяток.'}});
    }
    if(q.action==='ai-review-continue'){continued++;review=null;return route.fulfill({json:{data:null}});}
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status'){
      body.data.roomMode=false;body.data.paused=!!review;body.data.aiReview=review;
      Object.assign(body.data.view,{stage:'auction',round:1,revision:90+continued,aiReviewSeat:review?1:undefined});
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('#panel-title')).toHaveText('Разбор решения ИИ');
  await expect(page.locator('.ai-review-decision')).toHaveText('Ход: 7♠');
  await page.getByText('Отправленный промпт и данные',{exact:true}).click();
  await expect(page.locator('.ai-exchange')).toContainText('Test system English');
  await page.getByText('Промпт на русском (справочная версия)',{exact:true}).click();
  await expect(page.locator('.ai-exchange')).toContainText('Тестовая русская версия');
  await page.getByRole('textbox',{name:'Вопрос о решении'}).fill('Почему выбрана младшая карта?');
  await page.getByRole('button',{name:'Спросить модель',exact:true}).click();
  await expect(page.locator('[data-review-chat]')).toContainText('Младшая карта сохраняет');
  expect(continued).toBe(0);
  await page.locator('#panel').screenshot({path:'../.build/ai-review-tablet.png'});
  await page.getByRole('button',{name:'Продолжить',exact:true}).click();
  await expect(page.locator('#panel')).not.toBeVisible();
  expect(continued).toBe(1);
});

test('debug preference gates bot tools and inspection toggles a shared pause',async({page})=>{
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.locator('[name="debug-auction"]')).not.toBeChecked();
  await expect(page.locator('[name="debug-play"]')).not.toBeChecked();
  await page.keyboard.press('Escape');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await expect(page.locator('[data-panel="debug-bots"]')).toHaveCount(0);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="debug-auction"]').check();
  await page.locator('[name="debug-play"]').check();
  await expect(page.locator('[data-ai-field="timeout"]')).toHaveValue('10');
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await expect(page.locator('[data-panel="debug-bots"]')).toBeVisible();
  await page.reload();
  await expect(page.locator('[data-panel="debug-bots"]')).toBeVisible();
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  const bot=page.locator('.bot-model-icon[data-debug-inspect="1"]');
  await bot.click();
  await expect(bot).toHaveAttribute('aria-pressed','true');
  await expect(page.locator('.player-left .exposed .card')).toHaveCount(10);
  await expect(page.locator('.player-left .exposed [data-card]')).toHaveCount(0);
  await page.waitForTimeout(400);
  await expect(bot).toHaveAttribute('aria-pressed','true');
  await bot.click();
  await expect(bot).toHaveAttribute('aria-pressed','false');
  await expect(page.locator('.player-left .exposed')).toHaveCount(0);
});

test('AI key saving reports unavailable native vault without storing a secret', async ({page}) => {
  // Exercise the real unsupported vault on Linux; simulate a native vault
  // failure on Windows so the same error presentation is checked locally.
  if (process.platform === 'win32') await page.route('**/api', async route => {
    if (route.request().postDataJSON().action !== 'ai-key-save') return route.fallback();
    await route.fulfill({json: {error: 'Защищённое хранилище ключей на этом устройстве недоступно.'}});
  });
  await page.goto(url);
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'ИИ боты', exact: true}).click();
  await page.locator('[data-ai="add"]').click();
  await page.locator('.ai-keys summary').click();
  await page.locator('[data-ai-key-name]').fill('Test key');
  await page.locator('#ai-key-value').fill('fake-key-for-test');
  await page.locator('[data-ai="key-save"]').click();
  await expect(page.locator('[data-ai-status]')).toContainText('Защищённое хранилище ключей на этом устройстве недоступно');
  await expect(page.locator('[data-ai-field="keyID"] option')).toHaveCount(1);
});

test('AI models and encrypted keys persist and can be assigned to individual bots',async({page})=>{
  test.skip(process.platform !== 'win32', 'Native credential storage uses Windows DPAPI; Android supplies its own Keystore.');
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-field="timeout"]')).toHaveValue('10');
  await page.locator('[data-ai="add"]').click();
  await page.locator('[data-ai-field="alias"]').fill('qwen');
  await page.locator('[data-ai-field="model"]').fill('test-model');
  await page.locator('.ai-keys summary').click();
  await page.locator('[data-ai-key-name]').fill('Groq test');
  await page.locator('#ai-key-value').fill('fake-key-for-test');
  await page.locator('[data-password-toggle="ai-key-value"]').click();
  await expect(page.locator('#ai-key-value')).toHaveAttribute('type','text');
  await page.locator('[data-ai="key-save"]').click();
  await expect(page.locator('[data-ai-field="keyID"] option')).toHaveCount(2);
  await page.locator('[data-ai-field="timeout"]').fill('8');
  await page.locator('[data-ai-field="maxTokens"]').fill('700');
  await page.locator('[data-ai-field="temperature"]').fill('0.2');
  await page.screenshot({path:'../.build/ai-model-settings.png'});
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-field="alias"]')).toHaveValue('qwen');
  await expect(page.locator('[data-ai-field="timeout"]')).toHaveValue('8');
  await expect(page.locator('[data-ai-field="maxTokens"]')).toHaveValue('700');
  await expect(page.locator('[data-ai-field="temperature"]')).toHaveValue('0.2');
  await expect(page.locator('#ai-key-value')).toHaveValue('');
  await saveSettings(page);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.table-heading [data-panel="bot-models"]')).toHaveCount(0);
  await page.locator('.bot-model-icon[data-bot-seat="1"]').click();
  await expect(page.locator('#bot-models select')).toHaveCount(1);
  await page.locator('#bot-models select[data-bot-seat="1"]').selectOption({label:'qwen'});
  await expect(page.locator('.player strong').filter({hasText:'Бот 1 qwen'})).toHaveCount(1);
  await page.keyboard.press('Escape');
  await page.setViewportSize({width:1024,height:600});
  await page.locator('.bot-model-icon[data-bot-seat="2"]').click();
  await expect(page.locator('#bot-models select[data-bot-seat="2"]')).toHaveValue('');
  await page.screenshot({path:'../.build/ai-bot-assignments.png'});
  await page.keyboard.press('Escape');
  let thinking=true;
  const startedAt=Date.now()-3000;
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status') {
      body.data.roomMode=false;
      body.data.view.botThinking=thinking ? {seat:1,startedAt} : undefined;
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('.bot-thinking')).toHaveCount(1);
  const timer=page.locator('.bot-thinking > span');
  const first=await timer.textContent();
  await expect(timer).not.toHaveText(first!);
  await page.screenshot({path:'../.build/ai-thinking-tablet.png'});
  thinking=false;
  await expect(page.locator('.bot-thinking')).toHaveCount(0);
});
test('AI conversation settings and Gemini free preset persist',async({page})=>{
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-conversation]')).not.toBeChecked();
  await page.locator('[data-ai="gemini"]').click();
  await expect(page.locator('[data-ai-field="alias"]')).toHaveValue('Gemini');
  await expect(page.locator('[data-ai-field="url"]')).toHaveValue('https://generativelanguage.googleapis.com/v1beta/openai/chat/completions');
  await expect(page.locator('[data-ai-field="model"]')).toHaveValue('gemini-3.5-flash-lite');
  await expect(page.locator('[data-ai-field="ttsModel"]')).toHaveValue('gemini-3.8-flash-lite-tts');
  await expect(page.locator('[data-ai-field="voiceName"]')).toHaveValue('Kore');
  await expect(page.locator('[data-ai-field="conversationOnly"]')).toBeChecked();
  await expect(page.locator('#settings-ai')).toContainText('Google');
  await page.locator('[data-ai-conversation]').check();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-conversation]')).toBeChecked();
  await expect(page.locator('[data-ai-field="conversationOnly"]')).toBeChecked();
  await expect(page.locator('[data-ai-field="ttsModel"]')).toHaveValue('gemini-3.8-flash-lite-tts');
  await expect(page.locator('[data-ai-field="voiceName"]')).toHaveValue('Kore');
  await page.screenshot({path:'../.build/ai-conversation-settings.png'});
});
test('RHVoice voices setting is on by default and persists',async({page})=>{
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  const rhVoice=page.locator('[data-ai-rhvoice]');
  await expect(rhVoice).toBeVisible();
  await expect(rhVoice).toBeChecked();
  await rhVoice.uncheck();
  await expect(rhVoice).toBeEnabled();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-rhvoice]')).not.toBeChecked();
  await page.locator('[data-ai-rhvoice]').check();
  await expect(page.locator('[data-ai-rhvoice]')).toBeEnabled();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('[data-ai-rhvoice]')).toBeChecked();
});
test('bot names and voices are edited in the bots dialog',async({page})=>{
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.route('**/api',async route=>{
    const action=route.request().postDataJSON().action;
    if(action==='ai-voices')return route.fulfill({json:{data:{language:'ru',system:true,voices:[
      {id:'voice-1',name:'Ирина'},{id:'voice-2',name:'Павел'},{id:'voice-3',name:'Алёна'},
    ]}}});
    const response=await route.fetch(),body=await response.json();
    if(action==='status')body.data.roomMode=false;
    await route.fulfill({response,json:body});
  });
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  const row=page.locator('#settings-ai .update-row');
  await expect(row.locator('[data-ai-conversation]')).toBeVisible();
  await expect(row.locator('[data-ai-rhvoice]')).toBeVisible();
  await expect(row.locator('[data-ai-rhvoice]')).toBeChecked();
  const open=row.getByRole('button',{name:'Боты',exact:true});
  await expect(open).toBeVisible();
  const checkboxBox=await row.locator('[data-ai-conversation]').boundingBox();
  const rhVoiceBox=await row.locator('[data-ai-rhvoice]').boundingBox();
  const buttonBox=await open.boundingBox();
  expect(rhVoiceBox!.x).toBeGreaterThan(checkboxBox!.x);
  expect(buttonBox!.x).toBeGreaterThan(rhVoiceBox!.x);
  await open.click();
  const dialog=page.locator('dialog.bots-dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog).toHaveAttribute('data-voice-language','ru');
  for(const [i,name] of ['Бот 1','Бот 2','Бот 3'].entries())await expect(dialog.locator(`[data-bot-profile-name="${i}"]`)).toHaveAttribute('placeholder',name);
  for(const [i,voice] of ['voice-1','voice-2','voice-3'].entries())await expect(dialog.locator(`[data-bot-profile-voice="${i}"]`)).toHaveValue(voice);
  await dialog.locator('[data-bot-profile-name="0"]').fill('Аня');
  await dialog.locator('[data-bot-profile-name="1"]').fill('Борис');
  await dialog.locator('[data-bot-profile-name="2"]').fill('Вика');
  await dialog.locator('[data-bot-profile-voice="1"]').selectOption('voice-3');
  await page.screenshot({path:'../.build/ai-bots-dialog.png'});
  await dialog.locator('[data-bots-save]').click();
  await expect(dialog).toHaveCount(0);
  await open.click();
  await expect(page.locator('dialog.bots-dialog [data-bot-profile-name="0"]')).toHaveValue('Аня');
  await expect(page.locator('dialog.bots-dialog [data-bot-profile-name="1"]')).toHaveValue('Борис');
  await expect(page.locator('dialog.bots-dialog [data-bot-profile-name="2"]')).toHaveValue('Вика');
  await expect(page.locator('dialog.bots-dialog [data-bot-profile-voice="1"]')).toHaveValue('voice-3');
  await page.locator('dialog.bots-dialog [data-bots-close]').click();
  await expect(page.locator('dialog.bots-dialog')).toHaveCount(0);
  await saveSettings(page);
  await page.getByLabel('Боты для отладки').check();
  await page.locator('#create-form [name="players"]').selectOption('4');
  await clickIdle(page,page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.playing-field')).toContainText('Аня');
  await expect(page.locator('.playing-field')).toContainText('Борис');
  await expect(page.locator('.playing-field')).toContainText('Вика');
});
test('bots dialog explains missing system voices for the language',async({page})=>{
  await page.goto(url);
  await page.route('**/api',async route=>{
    const action=route.request().postDataJSON().action;
    if(action==='ai-voices')return route.fulfill({json:{data:{language:'uk',system:false,voices:[]}}});
    const response=await route.fetch(),body=await response.json();
    if(action==='status')body.data.roomMode=false;
    await route.fulfill({response,json:body});
  });
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await page.locator('[data-ai-bots]').click();
  const dialog=page.locator('dialog.bots-dialog');
  await expect(dialog).toContainText('Для языка игры не найдены системные голоса');
  await expect(dialog.locator('[data-bot-profile-voice="0"]')).toBeDisabled();
  await dialog.locator('[data-bots-close]').click();
});
for (const [n,dealer] of [[3,2],[4,2],[4,1],[4,3]]) test(`misere tracker retains twelve cards and marks only played: ${n}/${dealer}`,async({page})=>{
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.locator('[name="players"]').selectOption(String(n));
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let played:number[]=[];
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status'){
      body.data.roomMode=false;
      const v=body.data.view, declarer=dealer===1?2:1;
      Object.assign(v,{stage:'play',round:1,revision:100+played.length,dealer,declarer,actor:0,turn:0,contract:{misere:true,suit:4,level:0},hand:Array.from({length:10},(_,i)=>i+12),actions:['play'],legal:[12],taken:Array(n).fill(0),trick:[],lastTrick:Array.from({length:n},(_,i)=>({seat:i,card:i*8})),trickNo:0,misereCards:[0,1,2,5,8,9,16,17,18,24,25,26],miserePlayed:played});
      v.players.forEach((p:any,i:number)=>{p.count=n===4&&i===dealer?0:10;p.cards=i!==declarer&&i!==dealer?Array.from({length:10},(_,j)=>j+12):[]});
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('.misere-tracker-card')).toHaveCount(12);
  await expect(page.locator('.misere-tracker .was-played')).toHaveCount(0);
  await expect(page.locator('.misere-tracker [data-card]')).toHaveCount(0);
  await expect(page.locator('.misere-tracker img')).toHaveCount(0);
  // The last trick is a button; its cards show only after a click and fold back on the second click.
  await expect(page.locator('.last-trick .mini-card')).toHaveCount(0);
  await page.locator('.last-trick-button').click();
  await expect(page.locator('.last-trick-button')).toHaveAttribute('aria-expanded','true');
  await expect(page.locator('.last-trick .mini-card')).toHaveCount(n);
  const local=(await page.locator('.last-trick .mini-seat-self').boundingBox())!;
  const left=(await page.locator('.last-trick .mini-seat-left').boundingBox())!;
  const right=(await page.locator('.last-trick .mini-seat-right').boundingBox())!;
  expect(left.x).toBeLessThan(local.x);
  expect(right.x).toBeGreaterThan(local.x);
  expect(local.y).toBeGreaterThan(left.y);
  if(n===4) expect((await page.locator('.last-trick .mini-seat-top').boundingBox())!.y).toBeLessThan(left.y);
  const preview=(await page.locator('.last-trick').boundingBox())!;
  const pool=(await page.locator('.pool-drawing').boundingBox())!;
  const own=(await page.locator('.hand-area').boundingBox())!;
  expect(preview.x+preview.width).toBeLessThanOrEqual(pool.x);
  expect(preview.y+preview.height).toBeLessThanOrEqual(own.y);
  played=[2,5];
  await expect(page.locator('.misere-tracker .was-played')).toHaveCount(2);
  await expect(page.locator('.misere-tracker-card')).toHaveCount(12);
  const box=(await page.locator('.misere-tracker').boundingBox())!;
  expect(box.x).toBeGreaterThanOrEqual(0);expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.x+box.width).toBeLessThanOrEqual(1100);expect(box.y+box.height).toBeLessThanOrEqual(800);
  if(n===3){
    // The row is lifted into the heading strip: below the top bar, clear of the heading text and of the side players' cards.
    const lift=await page.evaluate(()=>{const tr=document.querySelector('.misere-tracker')!.getBoundingClientRect(),top=document.querySelector('.topbar')!.getBoundingClientRect(),hit=(sel:string)=>[...document.querySelectorAll(sel)].some(e=>{const r=e.getBoundingClientRect();return r.width>0&&r.left<tr.right&&r.right>tr.left&&r.top<tr.bottom&&r.bottom>tr.top;});return {belowBar:tr.top>=top.bottom,heading:hit('.table-heading > *'),sideCards:hit('.player-left .player-cards > *, .player-right .player-cards > *')};});
    expect(lift).toEqual({belowBar:true,heading:false,sideCards:false});
  }
  // Cards are grouped by suit: the gap between suits is wider than between cards of one suit.
  const gaps=await page.evaluate(()=>{const cs=[...document.querySelectorAll('.misere-tracker .mini-card')];const same:number[]=[],between:number[]=[];for(let i=1;i<cs.length;i++){const a=cs[i-1].getBoundingClientRect(),b=cs[i].getBoundingClientRect();if(Math.abs(a.top-b.top)>1)continue;(cs[i].parentElement===cs[i-1].parentElement?same:between).push(b.left-a.right);}return {same,between};});
  expect(Math.max(...gaps.same)).toBeLessThan(Math.min(...gaps.between));
  // Several rows means one suit per row; otherwise all suits share one row.
  const suitTops=await page.evaluate(()=>[...document.querySelectorAll('.misere-suit')].map(s=>[...s.querySelectorAll('.mini-card')].map(c=>Math.round(c.getBoundingClientRect().top))));
  for(const tops of suitTops) expect(new Set(tops).size).toBe(1);
  const firstTops=suitTops.map(x=>x[0]);
  expect(new Set(firstTops).size===1||new Set(firstTops).size===firstTops.length).toBe(true);
  await page.screenshot({path:`../.build/misere-tracker-${n}-${dealer}.png`});
  await page.setViewportSize({width:1024,height:600});
  await page.waitForTimeout(150);
  for (const card of await page.locator('.misere-tracker .mini-card').all()) {
    const square=(await card.boundingBox())!, face=(await card.locator('.mini-face').boundingBox())!;
    expect(Math.abs(square.width-square.height)).toBeLessThan(1);
    expect(face.height).toBeLessThanOrEqual(square.height);
  }
  await page.setViewportSize({width:1024,height:600});await page.waitForTimeout(200);
  await page.setViewportSize({width:1024,height:600});await page.waitForTimeout(200);
  const compactPreview=(await page.locator('.last-trick').boundingBox())!;
  const compactPool=(await page.locator('.pool-drawing').boundingBox())!;
  expect(compactPreview.x+compactPreview.width).toBeLessThanOrEqual(compactPool.x);
  await page.screenshot({path:`../.build/mini-cards-compact-${n}-${dealer}.png`});
});
test('brand suit sign stays inside the top bar on short landscape screens',async({page})=>{
  await page.setViewportSize({width:919,height:411});
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  const m=await page.evaluate(()=>{const bar=document.querySelector('.topbar')!.getBoundingClientRect(),s=document.querySelector('.brand > span')!,r=s.getBoundingClientRect(),b=document.querySelector('.brand')!.getBoundingClientRect();return {bar:[bar.top,bar.bottom],brand:[b.top,b.bottom],span:[r.top,r.bottom],fs:getComputedStyle(s).fontSize,lh:getComputedStyle(s).lineHeight};});
  expect(m.span[0]).toBeGreaterThanOrEqual(m.bar[0]);
  expect(m.span[1]).toBeLessThanOrEqual(m.bar[1]);
});test('Here button repeats the offered bid and hides when repetition is unavailable',async({page})=>{
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let allowed=true,submitted:any=null;
  const bid={level:7,suit:2,misere:false};
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='command' && q.command.action==='bid'){
      submitted=q.command.contract;return route.fulfill({json:{data:null}});
    }
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status'){
      body.data.roomMode=false;
      Object.assign(body.data.view,{stage:'auction',round:1,revision:allowed?100:101,turn:0,actor:0,dealer:2,declarer:1,bid,passed:[false,false,true],actions:['bid','pass'],contracts:allowed?[bid,{level:7,suit:3,misere:false}]:[{level:7,suit:3,misere:false}]});
    }
    await route.fulfill({response,json:body});
  });
  await page.locator('[data-action="bid"]').click();
  await expect(page.getByRole('button',{name:'Здесь',exact:true})).toBeVisible();
  await page.getByRole('button',{name:'Здесь',exact:true}).click();
  await expect.poll(()=>submitted).toEqual(bid);
  await expect(page.locator('#panel')).not.toBeVisible();
  allowed=false;
  await expect.poll(async()=>{await page.waitForTimeout(300);return page.locator('[data-action="bid"]').count()}).toBe(1);
  await page.waitForTimeout(700);
  await page.locator('[data-action="bid"]').click();
  await expect(page.locator('#panel')).toBeVisible();
  await expect(page.getByRole('button',{name:'Здесь',exact:true})).toHaveCount(0);
});
test('all-pass history shows net penalties after cancelling current tricks',async({page})=>{
  await page.goto(url);
  await page.locator('#create-form [name=bots]').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')Object.assign(body.data.view,{stage:'round',round:6,revision:999,actions:[],allPass:true,taken:[5,1,4],history:[{round:6,label:'Распасы · 8',amnesty:8,amnestyTricks:1,pool:[0,0,0],mountain:[32,0,24],whists:[[0,0,0],[0,0,0],[0,0,0]]}]});
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('.round-summary')).toContainText('число взяток каждого уменьшено на 1');
  await page.locator('.summary-close').click();
  await page.locator('.table-heading [data-panel=score]').click();
  await page.locator('#panel-body details summary').click();
  await expect(page.locator('#panel-body')).toContainText('гора +32');
  await expect(page.locator('#panel-body')).toContainText('гора +0');
  await expect(page.locator('#panel-body')).toContainText('гора +24');
  await expect(page.locator('#panel-body')).not.toContainText('с горы каждого игрока');
});

test('host AI flag hides an already open tab and restores it after leaving',async({page})=>{
  let enabled=true;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    body.data.aiEnabled=enabled;
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('#settings-ai')).toBeVisible();
  enabled=false;
  await expect(page.getByRole('tab',{name:'ИИ боты',exact:true})).toHaveCount(0);
  await expect(page.locator('#settings-play')).toBeVisible();
  await expect(page.locator('#settings-ai')).toHaveCount(0);
  enabled=true;
  await expect(page.getByRole('tab',{name:'ИИ боты',exact:true})).toBeVisible();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await expect(page.locator('#settings-ai')).toBeVisible();
});

test('Android log settings show disk size, export full file and clear it',async({page})=>{
  await page.addInitScript(()=>{
    (window as any).logExports=0;
    (window as any).PreferansAndroid={exitApp(){},saveLog(){},saveFullLogToDownloads(){(window as any).logExports++;}};
  });
  let size=1048576,clears=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='log-clear'){size=0;clears++;return route.fulfill({json:{data:null}});}
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')body.data.logSize=size;
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await expect(page.locator('#log-file-size')).toContainText('1 МБ');
  await page.getByRole('button',{name:'Сохранить в Загрузки',exact:true}).click();
  expect(await page.evaluate(()=>(window as any).logExports)).toBe(1);
  expect(clears).toBe(0);
  await page.getByRole('button',{name:'Очистить',exact:true}).click();
  await expect(page.locator('#log-file-size')).toContainText('0 Б');
  expect(clears).toBe(1);
});

test('pause resume button is visible only to its owner', async ({page})=>{
  await page.goto(url);
  await page.locator('#create-form [name=bots]').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.locator('[data-action=ready]'));
  await startGame(page, page.locator('[data-action=start]'));
  await page.locator('#pause-game').click();
  let owner=1;
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    body.data.view.pausedBy=owner;
    body.data.view.revision+=100+owner;
    body.data.view.players[1].name='Друг';
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('#pause-game')).toHaveCount(0);
  await expect(page.locator('.hand-area')).toContainText('Ждём, когда этот игрок продолжит игру');
  await expect(page.locator('#table-progress')).toContainText('Друг');
  owner=0;
  await expect(page.locator('#pause-game')).toHaveText('Продолжить игру');
});

for (const n of [3,4]) test('table preferences and shared pause clock survive refresh: '+n, async ({page}) => {
  await page.setViewportSize({width:1100,height:800});
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await page.locator('[name="rule-target"]').selectOption('50');
  await page.locator('[name="rule-end"]').selectOption('time');
  await page.locator('[name="rule-minutes"]').selectOption('45');
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await expect(page.getByLabel('Время, минут',{exact:true})).toHaveValue('45');
  await expect(page.getByLabel('Пуля до',{exact:true})).toBeHidden();
  await page.reload();
  await expect(page.locator('[name="target"]')).toHaveValue('50');
  await expect(page.getByLabel('Время, минут',{exact:true})).toHaveValue('45');
  await expect(page.getByLabel('Пуля до',{exact:true})).toBeHidden();
  await page.locator('[name="players"]').selectOption(String(n));
  await page.locator('[name="name"]').fill('Пауза-тест');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.locator('[data-action="ready"]'));
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await startGame(page, page.locator('[data-action="start"]'));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await page.locator('#pause-game').click();
  await expect(page.locator('#pause-game')).toHaveText('Продолжить игру');
  await expect(page.locator('#table-progress')).toContainText('Пауза-тест');
  const timer=await page.locator('#table-progress span').innerText();
  await expect.poll(()=>page.locator('#table-progress span').innerText()).not.toBe(timer);
  await page.reload();
  await expect(page.locator('#pause-game')).toHaveText('Продолжить игру');
  await expect(page.locator('.pool-total')).toHaveText('45');
  await page.screenshot({path:`../.build/pause-table-${n}.png`});
  await page.locator('#pause-game').click();
  await expect(page.locator('#pause-game')).toHaveText('Пауза');
  await expect(page.locator('#table-progress')).toContainText('Время');
});

test('finished result stays visible and history opens without joining',async({page})=>{
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let finalView:any=null, exited=false;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='history')return route.fulfill({json:{data:[{id:finalView.id,names:finalView.players.map((p:any)=>p.name),results:finalView.results,round:3,startedAt:1700000000-2700,finishedAt:1700000000}]}});
    if(q.action==='history-result')return route.fulfill({json:{data:finalView}});
    if(q.action==='leave')exited=true;
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')body.data.roomMode=false;
    if(q.action==='status' && !exited && body.data.view){
      Object.assign(body.data.view,{stage:'finished',round:3,revision:999,results:[30,-15,-15],taken:[0,0,0],actions:[],startedAt:1700000000-2700,finishedAt:1700000000});
      finalView=body.data.view;
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.getByRole('heading',{name:'Итог партии',exact:true})).toBeVisible();
  await page.waitForTimeout(2500);
  await expect(page.getByRole('heading',{name:'Итог партии',exact:true})).toBeVisible();
  await page.locator('#finish-party-topbar').click();
  await page.locator('#party-history').click();
  await expect(page.locator('.party-dates')).toContainText('Начало:');
  await expect(page.locator('.party-dates')).toContainText('Окончание:');
  await expect(page.locator('.party-dates')).toContainText('2023');
  await expect(page.locator('.party-dates')).not.toContainText('не записано');
  await expect(page.locator('.history-whists')).toHaveText(['10','-5','-5']);
  await expect(page.locator('.history-totals')).toContainText('Итоги игроков комнаты');
  await expect(page.locator('.history-totals tbody tr')).toHaveCount(3);
  await expect(page.locator('.history-totals tbody strong')).toHaveText(['10','-5','-5']);
  await page.screenshot({path:'../.build/history-totals.png'});
  await page.locator('[data-history-id]').click();
  await expect(page.locator('#panel-title')).toHaveText('Результат завершённой партии');
  await expect(page.locator('.history-pool svg')).toBeVisible();
  await expect(page.locator('.history-pool .pool-balance')).toHaveText([/10$/,/-5$/,/-5$/]);
  await expect(page.locator('.history-pool [data-panel]')).toHaveCount(0);
  await page.waitForTimeout(500);
  const drawing = (await page.locator('.history-pool svg').boundingBox())!;
  const panel = (await page.locator('#panel').boundingBox())!;
  expect(drawing.y + drawing.height).toBeLessThan(panel.y + panel.height);
  await page.screenshot({path:'../.build/history-pool.png'});
  await expect(page.locator('.party-dates')).toContainText('2023');
  await expect(page.locator('#create-form')).toBeAttached();
  await page.locator('#history-back').click();
  await expect(page.locator('.history-entry')).toHaveCount(1);
  await expect(page.locator('.history-pool')).toHaveCount(0);
});

test('finish-after-passes agreement persists through settings and reload', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await expect(page.getByRole('tab',{name:'Администратор',exact:true})).toHaveCount(0);
  await expect(page.locator('[name="rule-finish-after-pass-exit"]')).toBeChecked();
  await page.locator('[name="rule-finish-after-pass-exit"]').uncheck();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await expect(page.locator('[name="rule-finish-after-pass-exit"]')).not.toBeChecked();
});

test('controlled upper hand accepts dragging across the card face',async({page})=>{
  await page.setViewportSize({width:1100,height:820});
  await page.goto(url);
  await page.locator('[name="players"]').selectOption('4');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status'){
      body.data.roomMode=false;
      Object.assign(body.data.view,{stage:'play',revision:100,round:1,actor:0,turn:2,dealer:3,declarer:1,contract:{misere:true,suit:4},open:true,actions:['play'],legal:[7],hand:[0],trick:[{seat:1,card:1},{seat:0,card:2}],trickNo:0});
      body.data.view.players[2].cards=[7,8,10,15,19,22,23,26,27,28];
    }
    await route.fulfill({response,json:body});
  });
  const card=page.locator('.player-top [data-card="7"]');
  await expect(card).toBeVisible();
  const misses=await card.evaluate(el=>{
    const r=el.getBoundingClientRect(),misses:string[]=[];
    for(const x of [.15,.5,.85])for(const y of [.15,.5,.85]){
      const hit=document.elementFromPoint(r.x+r.width*x,r.y+r.height*y);
      if(hit?.closest('[data-card]')!==el)misses.push(`${x}/${y}: ${hit?.tagName}.${hit?.className}`);
    }
    return misses;
  });
  expect(misses).toEqual([]);
  for(const y of [.15,.5,.85]) {
    const r=(await card.boundingBox())!;
    await page.mouse.move(r.x+r.width*.5,r.y+r.height*y);
    await page.mouse.down();
    await page.mouse.move(r.x+r.width*.5+15,r.y+r.height*y+15,{steps:3});
    await expect(page.locator('.drag-ghost')).toHaveCount(1);
    await page.mouse.move(5,5);
    await page.mouse.up();
    await expect(page.locator('.drag-ghost')).toHaveCount(0);
  }
});

test('player count survives reopening and notices expire',async({page})=>{
  let playerCount=3;
  let deleted=false;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='list')return route.fulfill({json:{data:deleted?[]:[{id:'test-save',names:['Player'],host:true,round:1,stage:'lobby'}]}});
    if(q.action==='delete-save'){deleted=true;return route.fulfill({json:{data:null}});}
    if(q.action==='appearance'){
      playerCount=q.appearance.playerCount;
      return route.fulfill({json:{data:null}});
    }
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status'){
      body.data.roomMode=false;
      body.data.connectionSetup=false;
      body.data.appearance.playerCount=playerCount;
    }
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.locator('[name="players"]').selectOption('4');
  await expect.poll(()=>playerCount).toBe(4);
  await page.reload();
  await expect(page.locator('[name="players"]')).toHaveValue('4');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.locator('#delete-save').click();
  await expect(page.locator('#notice')).toBeVisible();
  await expect(page.locator('#notice')).not.toBeVisible({timeout:4500});
  await page.reload();
  await expect(page.locator('[name="players"]')).toHaveValue('4');
  // A status poll can still be in flight when the test ends; do not wait for it or fail on it.
  await page.unrouteAll({behavior:'ignoreErrors'});
});

test('room owner can close a table without a local game',async({page})=>{
  let closed=false;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='leave'){closed=true;return route.fulfill({json:{data:null}});}
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')Object.assign(body.data,{current:false,view:null,host:false,connectionSetup:false,roomMode:true,roomSelf:'me',roomOnline:true,roomError:'',room:{id:'room',name:'Test',members:[{id:'me',name:'Host',slot:0,online:true}],table:closed?undefined:{id:'lost',host:'me',name:'Host',players:['me','',''],bots:[false,true,true]}}});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await expect(page.locator('#room-roster')).toContainText('партия не восстановлена');
  await expect(page.locator('[data-room-action="rejoin"]')).toHaveCount(0);
  await expect(page.locator('#create-form button[type="submit"]')).toBeDisabled();
  await page.getByRole('button',{name:'Закрыть стол',exact:true}).click();
  await expect(page.locator('.app-confirm')).toBeVisible();
  await page.locator('.app-confirm').getByRole('button',{name:'Отмена',exact:true}).click();
  expect(closed).toBe(false);
  await expect(page.locator('.app-confirm')).toHaveCount(0);
  await page.getByRole('button',{name:'Закрыть стол',exact:true}).click();
  await page.locator('.app-confirm').getByRole('button',{name:'Закрыть стол',exact:true}).click();
  await expect(page.locator('#create-form button[type="submit"]')).toBeEnabled();
  await expect(page.locator('[data-room-action="close-table"]')).toHaveCount(0);
});

test('button contact and click have separate feedback without duplicate actions',async({page})=>{
  await page.goto(url);
  const button=page.getByRole('button',{name:'Правила',exact:true});
  const r=(await button.boundingBox())!;
  await page.mouse.move(r.x+r.width/2,r.y+r.height/2);await page.mouse.down();
  await expect(button).toHaveClass(/button-contact/);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.mouse.up();
  await expect(page.locator('#panel')).toBeVisible();
  await expect(page.locator('.button-click-feedback')).toHaveCount(1);
  await expect(page.locator('.button-contact')).toHaveCount(0);
  await expect(page.locator('.button-click-feedback')).toHaveCount(0);
  await page.locator('#close-panel').click();
  const cdp=await page.context().newCDPSession(page);
  await cdp.send('Emulation.setTouchEmulationEnabled',{enabled:true});
  const touch={x:r.x+r.width/2,y:r.y+r.height/2,id:1};
  await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[touch]});
  await expect(button).toHaveClass(/button-contact/);
  await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});
  await expect(page.locator('#panel')).toBeVisible();
  await expect(page.locator('.button-contact')).toHaveCount(0);
  await cdp.detach();
});
test('Windows log path can be saved in connection settings', async ({page}) => {
  test.skip(process.platform !== 'win32', 'The configurable desktop log path is a Windows feature.');
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  const path=resolve('..', '.build', `settings-log-${Date.now()}.log`);
  await page.getByLabel('Путь к журналу Windows',{exact:true}).fill(path);
  await page.locator('[name="log-enabled"]').check();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await expect.poll(async () => { try { return await readFile(path,'utf8'); } catch { return ''; } }).toContain('Путь журнала применён');
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await expect(page.getByLabel('Путь к журналу Windows',{exact:true})).toHaveValue(path);
});
test('dealer backs match settings and solo bots have no microphone', async ({page}) => {
  await page.goto(url);
  await expect(page.locator('.topbar [data-exit-app] svg')).toBeVisible();
  await page.locator('[name="players"]').selectOption('4');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button', {name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await expect(page.locator('#app .voice-mic')).toHaveCount(0);
  let back = 'plaid', humanGuest = false;
  await page.route('**/api', async route => {
    const response = await route.fetch(), body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      body.data.appearance.back = back;
      const v = body.data.view;
      Object.assign(v, {stage:'auction', revision:900 + ['plaid','diamonds','ornament','waves','classic'].indexOf(back) + Number(humanGuest)*10,
        round:1, dealer:0, actor:1, turn:1, hand:[], actions:[]});
      v.players[0].count = 0;
      v.players[1].bot = !humanGuest;
      v.players.slice(1).forEach((p:any) => {p.count=10;p.cards=[];});
    }
    await route.fulfill({response,json:body});
  });
  for (const chosen of ['plaid','diamonds','ornament','waves','classic']) {
    back = chosen;
    await expect(page.locator('body')).toHaveAttribute('data-back',chosen);
    await expect(page.locator('.hand-area .dealer-hand .card-back')).toHaveCount(2);
    const styles = await page.locator('#app .card-back').evaluateAll(cards => cards.map(card => {
      const s=getComputedStyle(card); return [s.backgroundImage,s.backgroundColor,s.backgroundSize];
    }));
    expect(styles.length).toBeGreaterThan(2);
    for (const style of styles) expect(style).toEqual(styles[0]);
    await expect(page.locator('#app .voice-mic')).toHaveCount(0);
  }
  humanGuest = true;
  await expect(page.locator('#app .voice-mic')).toHaveCount(2);
});
for (const shell of ['windows', 'android']) {
  test(`application exit: ${shell} bridge from home, dialog and table`, async ({page}) => {
    await page.addInitScript((shell) => {
      (window as any).exitCalls = 0;
      const exit = () => { (window as any).exitCalls++; };
      if (shell === 'android') (window as any).PreferansAndroid = {exitApp: exit};
      else (window as any).preferansExit = async () => exit();
    }, shell);
    await page.goto(url);
    const exit = page.getByRole('button', {name:'Выход из приложения', exact:true});
    await exit.click();
    await expect.poll(() => page.evaluate(() => (window as any).exitCalls)).toBe(1);
    await page.getByRole('button', {name:'Правила', exact:true}).click();
    await page.locator('#panel [data-exit-app]').click();
    await expect.poll(() => page.evaluate(() => (window as any).exitCalls)).toBe(2);
    await page.locator('#close-panel').click();
    await page.locator('[name="bots"]').check();
    await clickIdle(page, page.getByRole('button', {name:'Создать стол →'}));
    await expect(page.locator('body')).toHaveClass(/at-table/);
    await exit.click();
    await expect.poll(() => page.evaluate(() => (window as any).exitCalls)).toBe(3);
    // Exit must not call "leave" and remove the current saved game.
    await expect(page.locator('body')).toHaveClass(/at-table/);
  });
}
async function dragCard(page: Page, source: Locator, target: Locator) {
  const from = await source.boundingBox(), to = await target.boundingBox();
  if (!from || !to) throw Error('Missing drag source or destination');
  await page.mouse.move(from.x+8, from.y+20);
  await page.mouse.down();
  await page.mouse.move(to.x+to.width/2,to.y+to.height/2,{steps:8});
  await page.mouse.up();
  await expect(page.locator('.drag-ghost')).toHaveCount(0);
}
test.beforeEach(async ({page},info) => {
  const root = resolve("..");
  processHandle = spawn(
    resolve(root, ".build/preferans-test.exe"),
    ["-headless", "-update-port", "-1", "-data", resolve(root, `.build/ui-${Date.now()}`)],
    { cwd: root, windowsHide: true, env:info.title.startsWith('rooms: local')?{...process.env,PREFERANS_ROOMS_URL:'http://127.0.0.1:1'}:process.env },
  );
  url = await new Promise<string>((resolve, reject) => {
    processHandle.stdout!.once("data", (b) => resolve(String(b).trim()));
    processHandle.once("error", reject);
    processHandle.once("exit", (c) => reject(Error(`App exited ${c}`)));
  });
  // Existing gameplay cases intentionally run in Russian; the language case
  // exercises the unconfigured device's Ukrainian default.
  if(!info.title.startsWith('rooms: local language')) {
    const headers={'X-Preferans-Token':new URL(url).hash.slice(1)};
    const endpoint=new URL('/api',url).href;
    const state=await (await page.request.post(endpoint,{headers,data:{action:'status'}})).json();
    await page.request.post(endpoint,{headers,data:{action:'appearance',appearance:{...state.data.appearance,language:'ru'}}});
  }
  // Serve the current built UI with the isolated backend, without relinking Go for CSS edits.
  await page.route('**/*', async route => {
    const requested = new URL(route.request().url());
    if (requested.origin === new URL(url).origin && /^\/cards\/[^/]+\/[^/]+\.svg$/.test(requested.pathname)) {
      return route.fulfill({body: readFileSync(resolve('dist', requested.pathname.slice(1))), contentType:'image/svg+xml'});
    }
    if(requested.origin === new URL(url).origin && (requested.pathname==='/' || /^\/assets\/[^/]+\.(js|css)$/.test(requested.pathname))) {
      const file = requested.pathname==='/' ? 'index.html' : requested.pathname.slice(1);
      let body=readFileSync(resolve('dist',file));
      if(file==='index.html') {
        const bootstrap=await route.fetch();
        const language=(await bootstrap.text()).match(/data-language="(ru|uk|en)"/)?.[1] || 'ru';
        body=Buffer.from(body.toString().replace('<html',`<html data-language="${language}"`));
      }
      return route.fulfill({body,contentType:file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html'});
    }
    await route.continue();
  });
});
test.beforeEach(async ({page},info)=>{
  if(info.title.startsWith('rooms:'))return;
  // Legacy table tests exercise gameplay directly; room entry is covered separately.
  await page.route('**/api',async route=>{
    if(route.request().postDataJSON().action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();body.data.roomMode=false;
    await route.fulfill({response,json:body});
  });
});

test('rooms: rejoin indicator persists until authenticated connection',async({page})=>{
  await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'create',players:3,target:30,name:'Host',bots:true}});
  let connected=false,offline=false,requests=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='room-rejoin'){requests++;return route.fulfill({json:{data:null}});}
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status'){
      const view=connected?body.data.view:null;
      if(view){view.id='table';view.seat=1;view.players[0].bot=false;view.players[1].bot=false;}
      Object.assign(body.data,{current:connected,view,host:false,connected:connected?[true,true,true]:[],connectionSetup:false,roomMode:true,roomSelf:'me',roomOnline:!offline,roomError:'',room:{id:'room',name:'Test',members:[{id:'me',name:'Guest',slot:1,online:true}],table:{id:'table',host:'host',name:'Host',players:['host','me',''],bots:[false,false,true]}}});
    }
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Вернуться к столу',exact:true}).click();
  const button=page.locator('[data-room-action=rejoin]');
  await expect(button).toContainText('Подключаемся');
  await expect(button).toBeDisabled();
  await expect(button.locator('.connection-spinner')).toBeVisible();
  offline=true;
  await expect(page.locator('#room-roster')).toContainText('Нет связи');
  await expect(button).toBeDisabled();
  expect(requests).toBe(1);
  offline=false;connected=true;
  await expect(page.locator('.center.lobby')).toBeVisible();
  await expect(page.locator('.connection-spinner')).toHaveCount(0);
});

test('rooms: waiting message shows a timer and can be skipped',async({page})=>{
  let skipped=0,wait='offline',sec=17;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='room-skip-wait'){skipped++;wait='';return route.fulfill({json:{data:null}});}
    if(q.action.startsWith('voice-'))return route.fulfill({json:{data:q.action==='voice-poll'?[]:null}});
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,roomSelf:'me',roomOnline:wait!=='offline',roomGathering:wait==='gathering',roomWait:wait,roomWaitSec:sec,roomError:'',room:{id:'room',name:'Test',members:[{id:'me',name:'Гена',slot:0,online:true}]}});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  const roster=page.locator('#room-roster');
  await expect(roster).toContainText('Нет связи с сервисом комнат');
  await expect(roster.locator('.room-wait-timer')).toHaveText('17 с');
  sec=18;
  await expect(roster.locator('.room-wait-timer')).toHaveText('18 с');
  await roster.getByRole('button',{name:'Не ждать'}).click();
  await expect.poll(()=>skipped).toBe(1);
  await expect(roster.locator('[data-room-action="skip-wait"]')).toHaveCount(0);
  wait='gathering';sec=5;
  await expect(roster.locator('#room-gathering .room-wait-timer')).toHaveText('5 с');
  await expect(roster.locator('#room-gathering [data-room-action="skip-wait"]')).toBeVisible();
});

test('connection settings offer the deep sleep option only on Android, on by default',async({page,context})=>{
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[data-settings-tab="connection"]').click();
  await expect(page.locator('[name="deep-sleep"]')).toHaveCount(0);
  const android=await context.newPage();
  await android.addInitScript(()=>{(window as any).PreferansAndroid={setKeepAlive(){},powerInfo(){return '';}};});
  await android.goto(url);
  await android.getByRole('button',{name:'Настройки',exact:true}).click();
  await android.locator('[data-settings-tab="connection"]').click();
  const box=android.locator('[name="deep-sleep"]');
  await expect(box).toBeChecked();
  await expect(android.getByText('Закрывать сетевой узел после долгого бездействия')).toBeVisible();
  await box.uncheck();
  await saveSettings(android);
  await android.reload();
  await android.getByRole('button',{name:'Настройки',exact:true}).click();
  await android.locator('[data-settings-tab="connection"]').click();
  await expect(android.locator('[name="deep-sleep"]')).not.toBeChecked();
});
test('rooms: an unreachable host shows the saved list without live data, a live list shows members',async({page})=>{
  let stale=true;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='rooms-list'){
      const room={id:'r1',name:'Север',creatorName:'Гена',members:stale?[]:[{id:'m1',name:'Лена',slot:1,online:true}]};
      return route.fulfill({json:{data:{rooms:[room],stale}}});
    }
    if(q.action.startsWith('voice-'))return route.fulfill({json:{data:q.action==='voice-poll'?[]:null}});
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,room:null,roomSelf:'me',roomOnline:true});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  const table=page.locator('#room-table');
  await expect(page.locator('#room-directory-error')).toContainText('сохранённый список');
  await expect(table).toContainText('Север');
  await expect(table).toContainText('нет данных');
  await expect(table).not.toContainText('/4');
  await expect(page.locator('#room-select option')).toHaveText(['Север']);
  // ведущий снова доступен: живой список с участниками, без пометки
  stale=false;
  await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
  await expect.poll(async()=>page.locator('#room-directory-error').textContent(),{timeout:15000}).toBe('');
  await expect(table).toContainText('Лена');
  await expect(table).toContainText('/4');
});
test('rooms: the room list shows the wait for the room host and can skip it',async({page})=>{
  let skipped=0,held=true,sec=20;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='room-skip-wait'){skipped++;held=false;return route.fulfill({json:{data:null}});}
    if(q.action==='rooms-list')return route.fulfill({json:{data:{rooms:[]}}});
    if(q.action.startsWith('voice-'))return route.fulfill({json:{data:q.action==='voice-poll'?[]:null}});
    const response=await route.fetch(),body=await response.json();
    if(q.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,room:null,roomSelf:'me',roomOnline:true,roomHeld:held,roomHeldSec:sec});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  const held$=page.locator('#room-held');
  await expect(held$).toBeVisible();
  await expect(held$).toContainText('Идёт определение общего сервиса комнат');
  await expect(held$.locator('.room-wait-timer')).toHaveText('20 с');
  // через минуту текст объясняет, что происходит
  sec=65;
  await expect(held$).toContainText('Лучший ведущий комнат недоступен этому устройству');
  await expect(held$.locator('.room-wait-timer')).toHaveText('65 с');
  await held$.getByRole('button',{name:'Не ждать'}).click();
  await expect.poll(()=>skipped).toBe(1);
  await expect(held$).toBeHidden();
});
test('rooms: directory, lobby, voice controls and default room',async({page})=>{
  await page.setViewportSize({width:1100,height:800});
  let room:any=null,defaultRoom='',catalog:any[]=[];
  await page.route('**/api',async route=>{
    const req=route.request().postDataJSON();
    if(req.action==='rooms-list')return route.fulfill({json:{data:{rooms:catalog}}});
    if(req.action==='rooms-create'){const r={id:'room-a',name:req.name,members:[]};catalog.push(r);return route.fulfill({json:{data:{room:r}}});}
    if(req.action==='rooms-rename'){catalog[0].name=req.name;return route.fulfill({json:{data:{room:catalog[0]}}});}
    if(req.action==='rooms-delete'){catalog=[];return route.fulfill({json:{data:{}}});}
    if(req.action==='room-enter'){room={...catalog[0],members:[{id:'me',name:'Гена',slot:0,online:true},{id:'friend',name:'Друг',slot:1,online:true}]};return route.fulfill({json:{data:null}});}
    if(req.action==='room-exit'){room=null;return route.fulfill({json:{data:null}});}
    if(req.action==='appearance')defaultRoom=req.appearance.defaultRoom;
    if(req.action.startsWith('voice-'))return route.fulfill({json:{data:req.action==='voice-poll'?[]:null}});
    const response=await route.fetch(),body=await response.json();
    if(req.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,room,roomSelf:'me',roomOnline:true});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await expect(page.locator('#room-picker')).toBeVisible();
  await page.getByText('Управление комнатами',{exact:true}).click();
  await page.locator('#room-name').fill('   ');
  await page.locator('[data-room-action="create"]').click();
  await expect(page.locator('#notice')).toContainText('Введите название комнаты');
  expect(catalog).toHaveLength(0);
  await page.locator('#room-name').fill('Друзья');
  await page.locator('[data-room-action="create"]').click();
  await expect(page.locator('#room-select')).toContainText('Друзья');
  await page.locator('#room-name').fill('Вечерний стол');
  await page.locator('[data-room-action="rename"]').click();
  await expect(page.locator('#room-select')).toContainText('Вечерний стол');
  await page.locator('[data-room-action="enter"]').click();
  await expect(page.locator('#room-roster')).toContainText('Друг');
  await expect(page.locator('.room-heading h2')).toHaveCount(0);
  await expect(page.locator('.room-member-label').first()).toContainText('в комнате Вечерний стол');
  await expect(page.locator('.room-member-label em').first()).toHaveText('Вечерний стол');
  await expect(page.locator('#room-roster [data-microphone]')).toHaveCount(1);
  await expect(page.locator('#room-roster [data-voice-seat]')).toHaveCount(1);
  await expect(page.locator('[data-auto-join]')).toHaveCount(0);
  await page.screenshot({path:'../.build/room-lobby.png'});
  const bounds=await page.locator('#create-form').boundingBox();
  expect(bounds!.y+bounds!.height).toBeLessThanOrEqual(800);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await page.locator('[name="default-room"]').selectOption('room-a');
  await saveSettings(page);
  await expect.poll(()=>defaultRoom).toBe('room-a');
  await expect(page.locator('body')).not.toHaveClass(/busy/);
  await page.locator('[data-room-action="exit"]').click();
  await expect(page.locator('#room-picker')).toBeVisible();
});

test('deal settings autosave and do not show saved deals', async ({page}) => {
  const endpoint=new URL('/api',url).href;
  const headers={'X-Preferans-Token':new URL(url).hash.slice(1)};
  let dealListCalls=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list'){
      dealListCalls++;
      return route.fulfill({json:{data:[]}});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Раздачи',exact:true}).click();
  await expect(page.locator('#settings-deals')).toBeVisible();
  await expect(page.locator('#settings-form > button.primary')).toBeHidden();
  await expect(page.locator('#settings-deals')).not.toContainText('Сохранённые раздачи');
  await expect(page.locator('#deal-list')).toHaveCount(0);
  expect(dealListCalls).toBe(0);

  await page.locator('[name="deal-save-mode"]').selectOption('manual');
  await page.locator('[name="deal-limit"]').fill('25');
  await page.locator('[name="deal-auto-upload"]').check();
  await page.locator('[name="deal-service-url"]').fill('https://deals.example.test');
  await page.locator('[name="deal-service-url"]').press('Tab');
  await expect.poll(async()=>{
    const response=await page.request.post(endpoint,{headers,data:{action:'status'}});
    const s=(await response.json()).data.appearance;
    return [s.dealSaveMode,s.dealLimit,s.dealAutoUpload,s.dealServiceURL];
  }).toEqual(['manual',25,true,'https://deals.example.test']);
  await expect(page.locator('body')).not.toHaveClass(/\bbusy\b/);
  await page.keyboard.press('Escape');
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Раздачи',exact:true}).click();
  await expect(page.locator('[name="deal-save-mode"]')).toHaveValue('manual');
  await expect(page.locator('[name="deal-limit"]')).toHaveValue('25');
  await expect(page.locator('[name="deal-auto-upload"]')).toBeChecked();
  await expect(page.locator('[name="deal-service-url"]')).toHaveValue('https://deals.example.test');
  await expect(page.locator('#deal-list')).toHaveCount(0);
});

test('host can save a finished deal from the round summary in manual mode', async ({page}) => {
  test.setTimeout(60000);
  const endpoint=new URL('/api',url).href;
  const headers={'X-Preferans-Token':new URL(url).hash.slice(1)};
  const initial=(await (await page.request.post(endpoint,{headers,data:{action:'status'}})).json()).data;
  await page.request.post(endpoint,{headers,data:{action:'appearance',appearance:{...initial.appearance,dealSaveMode:'manual'}}});
  await page.goto(url);
  await page.locator('#create-form [name=bots]').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let saved=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-save'){
      saved++;
      return route.fulfill({json:{data:{id:'deal-1',table:'t',round:1,names:['A','B','C'],complete:true,events:5}}});
    }
    if(q.action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    Object.assign(body.data,{host:true});
    Object.assign(body.data.view,{stage:'finished',round:1,revision:998,actions:[],results:[0,0,0],history:[{round:1,label:'6♠',pool:[0,0,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]]}]});
    await route.fulfill({response,json:body});
  });
  const summary=page.locator('.round-summary');
  await expect(summary).toBeVisible();
  const save=summary.locator('[data-deal-save]');
  await expect(save).toHaveText('Сохранить раздачу');
  await save.click();
  await expect.poll(()=>saved).toBe(1);
  await expect(page.locator('#notice')).toContainText('Раздача сохранена');
  await expect(summary).toBeVisible();
});

test('deal service settings save token, publish code and import by code', async ({page}) => {
  const endpoint=new URL('/api',url).href;
  const headers={'X-Preferans-Token':new URL(url).hash.slice(1)};
  let tokenSet=false;
  const savedSecrets:string[]=[];
  const imported:string[]=[];
  let deals=[{id:'deal-a',round:3,names:['Гена','Бот 1','Бот 2'],createdAt:1700000000000,finishedAt:1700000100000,complete:true,events:12,code:''}];
  const published='PREFD1.deal-a.KEYKEYKEYKEYKEYKEYKEYKEYKEYKEYKEYKEYKEYKEYKEY';
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:deals}});
    if(q.action==='deal-token-save'){
      savedSecrets.push(q.secret);
      tokenSet=!!q.secret;
      return route.fulfill({json:{data:null}});
    }
    if(q.action==='deal-publish'){
      deals=deals.map(d=>d.id===q.id?{...d,code:published}:d);
      return route.fulfill({json:{data:{id:q.id,code:published}}});
    }
    if(q.action==='deal-import'){
      imported.push(q.code);
      if(!deals.some(d=>d.id==='deal-imported')){
        deals=[{id:'deal-imported',round:1,names:['Импорт'],complete:true,events:4,code:q.code},...deals];
      }
      return route.fulfill({json:{data:deals[0]}});
    }
    if(q.action!=='status')return route.fallback();
    const response=await route.fetch(),body=await response.json();
    body.data.dealTokenSet=tokenSet;
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Раздачи',exact:true}).click();
  const status=page.locator('#deal-token-status');
  await expect(status).toHaveText('Токен не задан');
  await page.locator('[name="deal-token"]').fill('secret-token');
  await page.locator('[data-deal-token-save]').click();
  await expect(status).toHaveText('Токен сохранён');
  await expect.poll(()=>savedSecrets).toEqual(['secret-token']);
  await expect(page.locator('[name="deal-token"]')).toHaveValue('');
  await page.locator('[data-deal-token-delete]').click();
  await expect(status).toHaveText('Токен не задан');
  await expect.poll(()=>savedSecrets).toEqual(['secret-token','']);

  await page.locator('[name="deal-code"]').fill(published);
  await page.locator('[data-deal-import]').click();
  await expect.poll(()=>imported).toEqual([published]);
  await expect(page.locator('#notice')).toContainText('Раздача загружена');

  await page.keyboard.press('Escape');
  await page.locator('.app-rail').getByRole('tab',{name:'Разбор',exact:true}).click();
  await expect(page.locator('.review-home h1')).toHaveText('Пули');
  await page.locator('[data-deal-pool=""]').click();
  await expect(page.locator('.review-deal-list .deal-review-item')).toHaveCount(2);
  await page.locator('[data-deal-publish="deal-a"]').click();
  const item=page.locator('.review-deal-list .deal-review-item').filter({has:page.locator('[data-deal-publish="deal-a"]')});
  await expect(item).toContainText(published);
  await expect(page.locator('#notice')).toContainText('Код для просмотра на другом устройстве готов');
  await item.locator('[data-deal-copy-code]').click();
  await expect(page.locator('#notice')).toContainText('Код скопирован');
});

test('deal review opens from the left rail, shows pools and deals, steps on the table and shows a player next move', async ({page}) => {
  const hands=(prefix:number)=>[0,1,2,3,4,5,6,7,8,9].map(i=>i+prefix);
  const players=(a:number[]=hands(0),b:number[]=hands(8),c:number[]=hands(16))=>[
    {name:'Аня',bot:false,ready:true,count:a.length,cards:a},
    {name:'Боб',bot:true,ready:true,count:b.length,cards:b},
    {name:'Вика',bot:true,ready:true,count:c.length,cards:c},
  ];
  const base={
    id:'r',version:'1',revision:1,stage:'auction',dealer:1,declarer:0,actor:0,turn:0,allPass:false,round:1,target:30,
    contract:null,bid:{level:6,suit:1,misere:false},taken:[0,0,0],pool:[0,0,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
    history:[],defence:[0,0,0],passed:[false,false,false],passStreak:0,passPrice:0,halfSeat:-1,trick:[],trickNo:0,lastTrick:[],
    hand:hands(0),actions:['pass','bid','half','whist'],legal:[],contracts:[],rules:{tenCheck:true},players:players(),
  };
  const view=(seat:number,extra:any={})=>{
    const p=extra.players || players();
    return {...base,...extra,seat,hand:extra.hand ?? p[seat].cards,players:p};
  };
  const finalView=view(0,{stage:'round',contract:{level:6,suit:1,misere:false},taken:[8,1,1],pool:[2,0,0],lastTrick:[{seat:0,card:3}],players:players([],[],[])});
  const step1=view(0,{stage:'play',contract:{level:6,suit:1,misere:false},trick:[{seat:0,card:0}],players:players(hands(0).slice(1))});
  const step2=view(0,{stage:'play',contract:{level:6,suit:1,misere:false},trick:[{seat:0,card:0},{seat:1,card:8}],players:players(hands(0).slice(1),hands(8).slice(1))});
  const review={deal:{id:'deal-r',round:2,names:['Аня','Боб','Вика'],complete:true,events:3},seat:0,matched:true,players:[
    {seat:0,name:'Аня'},
    {seat:1,name:'Боб',bot:true},
    {seat:2,name:'Вика',bot:true},
  ],steps:[
    {index:0,event:{id:'e1',round:1,seat:0,action:'bid',contract:{level:6,suit:1,misere:false},source:'human'},view:view(0)},
    {index:1,event:{id:'e2',round:1,seat:1,action:'pass',source:'local-bot',search:{samples:50,nodes:800,elapsedMs:12}},view:step1},
    {index:2,event:{id:'e3',round:1,seat:2,action:'whist',source:'ai-model',model:'deepseek',why:'Сильная карта в червах',search:{samples:10,nodes:100,elapsedMs:5}},view:step2},
    {index:3,final:true,view:finalView},
  ]};
  const hinted:number[]=[];
  const deals=[{...review.deal},{id:'deal-other',table:'table-x',tableName:'Дача',round:1,names:['Гена','Бот 1','Бот 2'],createdAt:1700000000000,complete:true,events:1}];
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:deals}});
    if(q.action==='deal-review')return route.fulfill({json:{data:review}});
    if(q.action==='deal-hint'){
      hinted.push(q.step);
      return route.fulfill({json:{data:{step:q.step,event:review.steps[q.step].event,command:{action:'bid',contract:{level:6,suit:1,misere:false}},source:'local-bot',search:{samples:120,nodes:3000,elapsedMs:42},matches:true}}});
    }
    return route.fallback();
  });
  const rail = page.locator('.app-rail');
  const reviewRail = page.locator('#rail-review');
  await page.addInitScript(() => {
    const w = window as any;
    w.__reviewFlights = 0;
    const original = Element.prototype.animate;
    Element.prototype.animate = function(this: Element, ...args: any[]) {
      if (document.body?.classList.contains('reviewing')) w.__reviewFlights++;
      return (original as any).apply(this, args);
    } as any;
  });
  await page.goto(url);
  await expect(rail.getByRole('tab',{name:'Игра',exact:true})).toHaveAttribute('aria-selected','true');
  await expect(reviewRail).toBeHidden();
  await rail.getByRole('tab',{name:'Разбор',exact:true}).click();
  await expect(rail.getByRole('tab',{name:'Разбор',exact:true})).toHaveAttribute('aria-selected','true');
  await expect(page.locator('.review-home h1')).toHaveText('Пули');
  await expect(page.locator('[data-deal-pool]')).toHaveCount(2);
  await expect(page.locator('[data-deal-pool="table-x"]')).toContainText('Стол Дача');
  await expect(page.locator('[data-deal-pool="table-x"]')).toContainText(/1 · \d{2}\.\d{2}\.2023, \d{2}:\d{2}/);
  await expect(page.locator('[data-deal-pool="table-x"]')).not.toContainText('table-x');
  await page.locator('[data-deal-pool="table-x"]').click();
  await expect(page.locator('.review-list-head')).toContainText('Стол Дача');
  await expect(page.locator('.review-list-head small')).toContainText(/\d{2}\.\d{2}\.2023, \d{2}:\d{2}/);
  await page.locator('[data-deal-pool-back]').click();
  await expect(page.locator('.review-home h1')).toHaveText('Пули');
  await page.locator('[data-deal-pool=""]').click();
  await expect(page.locator('.review-home h1')).toHaveText('Раздачи');
  await expect(page.locator('.review-list-head')).toContainText('Без пули');
  await page.locator('[data-deal-review="deal-r"]').click();

  await expect(page.locator('body')).toHaveClass(/at-table/);
  await expect(page.locator('body')).toHaveClass(/reviewing/);
  await expect(page.locator('#panel')).not.toHaveAttribute('open','');
  await expect(page.locator('.deal-position')).toHaveText('Ход 1 из 3');
  await expect(page.locator('.review-context')).toContainText('Аня · Боб · Вика');
  await expect(page.locator('.deal-main-seat')).toContainText('Основной: Аня');
  await expect(page.locator('.player-cards[data-deal-seat="0"]')).toHaveCount(0);
  await expect(page.locator('.player-cards[data-deal-seat="1"] .card')).toHaveCount(10);
  await expect(page.locator('.hand-area [data-deal-seat="0"] .card')).toHaveCount(10);
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Аня');
  await expect(page.locator('#pause-game')).toHaveCount(0);
  await expect(page.locator('#finish-party-topbar')).toBeHidden();
  // Back / Forward / Bot hint live in the left rail below the tabs, not on the table.
  await expect(reviewRail).toBeVisible();
  await expect(reviewRail.locator('.rail-control')).toHaveCount(3);
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeDisabled();
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeEnabled();
  await expect(reviewRail.locator('[data-deal-hint]')).toBeVisible();
  const tabBox = (await rail.locator('[data-app-tab="review"]').boundingBox())!;
  const navBox = (await reviewRail.locator('[data-deal-step="1"]').boundingBox())!;
  expect(navBox.y).toBeGreaterThan(tabBox.y + tabBox.height);

  await page.locator('[data-deal-hint]').click();
  await expect(page.locator('#deal-hint-box')).toContainText('Рекомендуемый ход');
  await expect(page.locator('#deal-hint-box')).toContainText('Локальный бот');
  await expect(page.locator('#deal-hint-box')).toContainText('выборок 120');
  await expect(page.locator('#deal-hint-box')).toContainText('Совпадает с записанным выбором');
  await expect.poll(()=>hinted).toEqual([0]);

  // Choosing a player's card shows their next recorded move and the reason when present.
  await page.locator('.player-cards[data-deal-seat="1"] .card').last().click();
  const next=page.locator('[data-deal-next]');
  await expect(page.locator('#deal-hint-box')).toBeEmpty();
  await expect(next).toContainText('Боб');
  await expect(next).toContainText('Пас');
  await expect(next).toContainText('Локальный бот');
  await expect(next).toContainText('выборок 50');
  await expect(next.locator('[data-deal-step-to]')).toHaveText('К ходу 2');
  await next.locator('[data-deal-step-to]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 2 из 3');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Аня');
  await expect(page.locator('.hand-area [data-deal-seat="0"] .card')).toHaveCount(9);
  await expect(page.locator('.player-cards[data-deal-seat="1"] .card')).toHaveCount(10);
  await expect(next).toContainText('Пас');
  await expect(next.locator('[data-deal-step-to]')).toHaveCount(0);
  // Moving to the next step flies cards across the table like live play.
  await expect.poll(()=>page.evaluate(()=>(window as any).__reviewFlights)).toBeGreaterThan(0);

  await page.locator('.player-cards[data-deal-seat="2"] .card').last().click();
  await expect(next).toContainText('Вика');
  await expect(next).toContainText('Вист');
  await expect(next).toContainText('ИИ-модель');
  await expect(next).toContainText('deepseek');
  await expect(next).toContainText('Сильная карта в червах');
  await expect(next.locator('[data-deal-step-to]')).toHaveText('К ходу 3');
  await next.locator('[data-deal-step-to]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Аня');
  await expect(next).toContainText('Сильная карта в червах');
  await expect(next.locator('[data-deal-step-to]')).toHaveCount(0);

  await reviewRail.locator('[data-deal-hint]').click();
  await expect(page.locator('#deal-hint-box')).toContainText('Рекомендуемый ход');
  await expect.poll(()=>hinted).toEqual([0,2]);
  const beforeFinal = await page.evaluate(()=>(window as any).__reviewFlights);
  await reviewRail.locator('[data-deal-step="1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Итог раздачи');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Аня');
  // The hint stays in place and only becomes disabled when there is no move.
  await expect(reviewRail.locator('[data-deal-hint]')).toBeVisible();
  await expect(reviewRail.locator('[data-deal-hint]')).toBeDisabled();
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeVisible();
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeEnabled();
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeVisible();
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeDisabled();
  const finalNavBox = (await reviewRail.locator('[data-deal-step="1"]').boundingBox())!;
  expect(finalNavBox.x).toBeCloseTo(navBox.x, 1);
  expect(finalNavBox.y).toBeCloseTo(navBox.y, 1);
  expect(finalNavBox.width).toBeCloseTo(navBox.width, 1);
  expect(finalNavBox.height).toBeCloseTo(navBox.height, 1);
  await expect(page.locator('.round-summary')).toHaveCount(0);
  await expect(page.locator('.last-trick-button')).toBeVisible();
  await expect(next).toContainText('больше нет записанных ходов');
  await expect.poll(()=>page.evaluate(()=>(window as any).__reviewFlights)).toBeGreaterThan(beforeFinal);
  await reviewRail.locator('[data-deal-step="-1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3');

  await page.locator('[data-deal-review-close]').click();
  await expect(page.locator('body')).not.toHaveClass(/at-table|reviewing/);
  await expect(reviewRail).toBeHidden();
  await expect(page.locator('.review-home h1')).toHaveText('Раздачи');
  await expect(page.locator('[data-deal-review="deal-r"]')).toBeVisible();
  await page.locator('[data-deal-pool-back]').click();
  await expect(page.locator('.review-home h1')).toHaveText('Пули');
  await rail.getByRole('tab',{name:'Игра',exact:true}).click();
  await expect(rail.getByRole('tab',{name:'Игра',exact:true})).toHaveAttribute('aria-selected','true');
  await expect(page.locator('#create-form')).toBeVisible();
  await expect(page.locator('body')).not.toHaveClass(/at-table|reviewing/);

  // Saved deals live in Review only; settings do not render the list.
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Раздачи',exact:true}).click();
  await expect(page.locator('#settings-deals')).toBeVisible();
  await expect(page.locator('#deal-list')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await rail.getByRole('tab',{name:'Разбор',exact:true}).click();
  await expect(page.locator('.review-home h1')).toHaveText('Пули');
  await page.locator('[data-deal-pool=""]').click();
  await expect(page.locator('[data-deal-review="deal-r"]')).toBeVisible();
});

test('deal review holds a completed trick for two seconds and Back returns the cards from the final step', async ({page}) => {
  const hand=(first:number)=>Array.from({length:10},(_,i)=>first+i);
  const players=(a=hand(0),b=hand(10),c=hand(20))=>[
    {name:'Аня',bot:false,ready:true,count:a.length,cards:a},
    {name:'Боб',bot:true,ready:true,count:b.length,cards:b},
    {name:'Вика',bot:true,ready:true,count:c.length,cards:c},
  ];
  const contract={level:6,suit:1,misere:false};
  const base={
    id:'t',version:'1',revision:1,stage:'play',dealer:1,declarer:0,actor:0,turn:0,allPass:false,round:1,target:30,
    contract,bid:contract,taken:[0,0,0],pool:[0,0,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
    history:[],defence:[0,0,0],passed:[false,false,false],passStreak:0,passPrice:0,halfSeat:-1,trick:[],trickNo:0,lastTrick:[],
    hand:hand(0),actions:[],legal:[],contracts:[],rules:{tenCheck:true},players:players(),winner:-1,
  };
  const view=(extra:any={})=>{
    const p=extra.players || players();
    return {...base,...extra,seat:0,hand:extra.hand ?? p[0].cards,players:p};
  };
  const played=[{seat:0,card:0},{seat:1,card:10},{seat:2,card:20}];
  const step0=view();
  const step1=view({trick:played.slice(0,1),turn:1,actor:1,players:players(hand(1).slice(0,9),hand(10),hand(20))});
  const step2=view({trick:played.slice(0,2),turn:2,actor:2,players:players(hand(1).slice(0,9),hand(11).slice(0,9),hand(20))});
  const trick=view({stage:'trick',trick:played,winner:1,taken:[0,1,0],players:players(hand(1).slice(0,9),hand(11).slice(0,9),hand(21).slice(0,9))});
  const finalView=view({stage:'round',trick:[],lastTrick:played,taken:[0,1,0],players:players([],[],[]),hand:[]});
  const event=(seat:number,card:number)=>({id:`e${seat}`,round:1,seat,action:'play',cards:[card],source:'human'});
  const review={
    deal:{id:'deal-trick',round:1,names:['Аня','Боб','Вика'],complete:true,events:3},
    seat:0,matched:true,
    players:[{seat:0,name:'Аня'},{seat:1,name:'Боб',bot:true},{seat:2,name:'Вика',bot:true}],
    steps:[
      {index:0,eventIndex:0,event:event(0,0),view:step0},
      {index:1,eventIndex:1,event:event(1,10),view:step1},
      {index:2,eventIndex:2,event:event(2,20),view:step2},
      {index:3,eventIndex:2,trick:true,view:trick},
      {index:4,eventIndex:3,final:true,view:finalView},
    ],
  };
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:[review.deal]}});
    if(q.action==='deal-review')return route.fulfill({json:{data:review}});
    return route.fallback();
  });
  await page.goto(url);
  await page.locator('.app-rail').getByRole('tab',{name:'Разбор',exact:true}).click();
  await page.locator('[data-deal-pool=""]').click();
  await page.locator('[data-deal-review="deal-trick"]').click();
  const rail=page.locator('#rail-review');
  const controlBox = async (selector: string) => {
    const control=rail.locator(selector);
    await expect(control).toBeVisible();
    const box=await control.boundingBox();
    expect(box).not.toBeNull();
    return box!;
  };
  const startPrev = await controlBox('[data-deal-step="-1"]');
  const startNext = await controlBox('[data-deal-step="1"]');
  const expectSameBox = (actual: {x: number; y: number; width: number; height: number}, expected: {x: number; y: number; width: number; height: number}) => {
    expect(actual.x).toBeCloseTo(expected.x, 1);
    expect(actual.y).toBeCloseTo(expected.y, 1);
    expect(actual.width).toBeCloseTo(expected.width, 1);
    expect(actual.height).toBeCloseTo(expected.height, 1);
  };
  await expect(rail.locator('.rail-control')).toHaveCount(3);
  await expect(page.locator('.deal-position')).toHaveText('Ход 1 из 3');
  await expect(page.locator('.trick-cards .card')).toHaveCount(0);
  await expect(rail.locator('[data-deal-step="-1"]')).toBeVisible();
  await expect(rail.locator('[data-deal-step="-1"]')).toBeDisabled();
  await expect(rail.locator('[data-deal-step="1"]')).toBeEnabled();
  await expect(rail.locator('[data-deal-hint]')).toBeVisible();
  await expect(rail.locator('[data-deal-hint]')).toBeEnabled();
  await rail.locator('[data-deal-step="1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 2 из 3');
  await expect(page.locator('.trick-cards .card')).toHaveCount(1);
  await rail.locator('[data-deal-step="1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3');
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
  await rail.locator('[data-deal-step="1"]').click();
  // The third card leaves the completed trick on the table for two seconds.
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3 · Взятка');
  await expect(page.locator('body')).toHaveAttribute('data-stage','trick');
  await expect(page.locator('.trick-cards .card')).toHaveCount(3);
  // The controls stay visible at the same coordinates and only get disabled.
  await expect(rail.locator('[data-deal-hint]')).toBeVisible();
  await expect(rail.locator('[data-deal-hint]')).toBeDisabled();
  await expectSameBox(await controlBox('[data-deal-step="-1"]'), startPrev);
  await expectSameBox(await controlBox('[data-deal-step="1"]'), startNext);
  await page.waitForTimeout(600);
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3 · Взятка');
  await expect(page.locator('.deal-position')).toHaveText('Итог раздачи',{timeout:3000});
  await expect(page.locator('.trick-cards .card')).toHaveCount(0);
  await expect(page.locator('.hand-area .hand .card')).toHaveCount(0);
  await expect(page.locator('.player-cards .card')).toHaveCount(0);
  await expect(rail.locator('[data-deal-step="-1"]')).toBeVisible();
  await expect(rail.locator('[data-deal-step="-1"]')).toBeEnabled();
  await expect(rail.locator('[data-deal-step="1"]')).toBeVisible();
  await expect(rail.locator('[data-deal-step="1"]')).toBeDisabled();
  await expect(rail.locator('[data-deal-hint]')).toBeVisible();
  await expect(rail.locator('[data-deal-hint]')).toBeDisabled();
  await expectSameBox(await controlBox('[data-deal-step="-1"]'), startPrev);
  await expectSameBox(await controlBox('[data-deal-step="1"]'), startNext);
  // Back from the final position returns to the completed trick with its cards
  // and keeps it on screen instead of auto-advancing again.
  await rail.locator('[data-deal-step="-1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3 · Взятка');
  await expect(page.locator('body')).toHaveAttribute('data-stage','trick');
  await expect(page.locator('.trick-cards .card')).toHaveCount(3);
  await page.waitForTimeout(2300);
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3 · Взятка');
  await expect(page.locator('.trick-cards .card')).toHaveCount(3);
  await rail.locator('[data-deal-step="-1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 3 из 3');
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
  await expect(page.locator('.hand-area .hand .card')).toHaveCount(9);
  await expect(page.locator('.player-cards .card')).toHaveCount(19);
});

test('deal review navigates across all deals of the pool with confirmation and shows the deal number column', async ({page}) => {
  const hands=(prefix:number)=>[0,1,2,3,4,5,6,7,8,9].map(i=>i+prefix);
  const players=()=>[
    {name:'Аня',bot:false,ready:true,count:10,cards:hands(0)},
    {name:'Боб',bot:true,ready:true,count:10,cards:hands(8)},
    {name:'Вика',bot:true,ready:true,count:10,cards:hands(16)},
  ];
  const base={
    id:'n',version:'1',revision:1,stage:'auction',dealer:1,declarer:0,actor:0,turn:0,allPass:false,round:1,target:30,
    contract:null,bid:{level:6,suit:1,misere:false},taken:[0,0,0],pool:[0,0,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
    history:[],defence:[0,0,0],passed:[false,false,false],passStreak:0,passPrice:0,halfSeat:-1,trick:[],trickNo:0,lastTrick:[],
    hand:hands(0),actions:[],legal:[],contracts:[],rules:{tenCheck:true},players:players(),
  };
  const view=(extra:any={})=>({...base,...extra,seat:0,hand:hands(0),players:players()});
  const steps=[
    {index:0,event:{id:'e1',round:1,seat:0,action:'bid',contract:{level:6,suit:1,misere:false},source:'human'},view:view()},
    {index:1,final:true,view:view({stage:'round',contract:{level:6,suit:1,misere:false},taken:[8,1,1],pool:[2,0,0],players:players().map(p=>({...p,count:0,cards:[]})),hand:[]})},
  ];
  const deals=[
    {id:'pool-deal-a',table:'table-pool',tableName:'Пуля',round:1,names:['Аня','Боб','Вика'],createdAt:1700000000000,finishedAt:1700000100000,complete:true,events:1},
    {id:'pool-deal-b',table:'table-pool',tableName:'Пуля',round:2,names:['Аня','Боб','Вика'],createdAt:1700000200000,finishedAt:1700000300000,complete:true,events:1},
  ];
  const calls:string[]=[];
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:deals}});
    if(q.action==='deal-review'){
      calls.push(q.id);
      const deal=deals.find(d=>d.id===q.id)!;
      return route.fulfill({json:{data:{deal,seat:0,matched:true,players:deals[0].names.map((name,i)=>({seat:i,name,bot:i>0})),steps}}});
    }
    return route.fallback();
  });
  const rail=page.locator('.app-rail');
  const reviewRail=page.locator('#rail-review');
  await page.goto(url);
  await rail.getByRole('tab',{name:'Разбор',exact:true}).click();
  await page.locator('[data-deal-pool="table-pool"]').click();
  await page.locator('[data-deal-review="pool-deal-a"]').click();
  await expect(page.locator('body')).toHaveClass(/reviewing/);
  const numbers=page.locator('.deal-numbers [data-deal-number]');
  await expect(numbers).toHaveCount(2);
  await expect(numbers).toHaveText(['1','2']);
  await expect(page.locator('[data-deal-number="1"]')).toHaveAttribute('aria-current','true');
  await expect(page.locator('[data-deal-number="2"]')).not.toHaveAttribute('aria-current','true');
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeDisabled();
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeEnabled();
  await reviewRail.locator('[data-deal-step="1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Итог раздачи');
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeEnabled();
  await reviewRail.locator('[data-deal-step="1"]').click();
  const confirm=page.locator('dialog.app-confirm');
  await expect(confirm).toBeVisible();
  await expect(confirm.locator('#app-confirm-message')).toHaveText('Перейти от Раздачи 1 к Раздаче 2?');
  await confirm.getByRole('button',{name:'Нет',exact:true}).click();
  await expect(confirm).toHaveCount(0);
  await expect.poll(()=>calls).toEqual(['pool-deal-a']);
  await reviewRail.locator('[data-deal-step="1"]').click();
  await confirm.getByRole('button',{name:'Да',exact:true}).click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 1 из 1');
  await expect.poll(()=>calls).toEqual(['pool-deal-a','pool-deal-b']);
  await expect(page.locator('[data-deal-number="2"]')).toHaveAttribute('aria-current','true');
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeEnabled();
  await reviewRail.locator('[data-deal-step="-1"]').click();
  await expect(confirm.locator('#app-confirm-message')).toHaveText('Перейти от Раздачи 2 к Раздаче 1?');
  await confirm.getByRole('button',{name:'Да',exact:true}).click();
  await expect(page.locator('.deal-position')).toHaveText('Итог раздачи');
  await expect.poll(()=>calls).toEqual(['pool-deal-a','pool-deal-b','pool-deal-a']);
  await expect(page.locator('[data-deal-number="1"]')).toHaveAttribute('aria-current','true');
  await reviewRail.locator('[data-deal-step="-1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 1 из 1');
  await expect(reviewRail.locator('[data-deal-step="-1"]')).toBeDisabled();
  await expect(reviewRail.locator('[data-deal-step="1"]')).toBeEnabled();
  await page.locator('[data-deal-number="2"]').click();
  await expect(confirm.locator('#app-confirm-message')).toHaveText('Перейти от Раздачи 1 к Раздаче 2?');
  await confirm.getByRole('button',{name:'Да',exact:true}).click();
  await expect(page.locator('[data-deal-number="2"]')).toHaveAttribute('aria-current','true');
  await expect.poll(()=>calls).toEqual(['pool-deal-a','pool-deal-b','pool-deal-a','pool-deal-b']);
});

test('deal review asks for the main player, keeps that seat at the bottom and switches it from the table header', async ({page}) => {
  const hands=(prefix:number)=>[0,1,2,3,4,5,6,7,8,9].map(i=>i+prefix);
  const names=['Аня','Боб','Вика'];
  const players=()=>[
    {name:'Аня',bot:false,ready:true,count:10,cards:hands(0)},
    {name:'Боб',bot:true,ready:true,count:10,cards:hands(8)},
    {name:'Вика',bot:true,ready:true,count:10,cards:hands(16)},
  ];
  const base={
    id:'p',version:'1',revision:1,stage:'auction',dealer:1,declarer:0,actor:0,turn:0,allPass:false,round:1,target:30,
    contract:null,bid:{level:6,suit:1,misere:false},taken:[0,0,0],pool:[0,0,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
    history:[],defence:[0,0,0],passed:[false,false,false],passStreak:0,passPrice:0,halfSeat:-1,trick:[],trickNo:0,lastTrick:[],
    hand:hands(0),actions:[],legal:[],contracts:[],rules:{tenCheck:true},players:players(),
  };
  const view=(seat:number,extra:any={})=>{
    const p=extra.players || players();
    return {...base,...extra,seat,hand:extra.hand ?? p[seat].cards,players:p};
  };
  const stepsFor=(seat:number)=>[
    {index:0,event:{id:'e1',round:1,seat:0,action:'bid',contract:{level:6,suit:1,misere:false},source:'human'},view:view(seat)},
    {index:1,event:{id:'e2',round:1,seat:1,action:'pass',source:'local-bot'},view:view(seat,{stage:'play',contract:{level:6,suit:1,misere:false},trick:[{seat:0,card:0}]})},
    {index:2,final:true,view:view(seat,{stage:'round',contract:{level:6,suit:1,misere:false},taken:[8,1,1],pool:[2,0,0],lastTrick:[{seat:0,card:3}],players:players().map(p=>({...p,count:0,cards:[]})),hand:[]})},
  ];
  const deal={id:'deal-p',round:1,names,complete:true,events:2};
  const roster=players().map((p,i)=>({seat:i,name:names[i],bot:p.bot}));
  const reviewCalls:(number|null)[]=[];
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:[deal]}});
    if(q.action==='deal-review'){
      reviewCalls.push(q.reviewSeat ?? null);
      const seat=q.reviewSeat ?? 0;
      return route.fulfill({json:{data:{deal,seat,matched:q.reviewSeat!==undefined,players:roster,steps:stepsFor(seat)}}});
    }
    return route.fallback();
  });
  const rail=page.locator('.app-rail');
  const reviewRail=page.locator('#rail-review');
  await page.goto(url);
  await rail.getByRole('tab',{name:'Разбор',exact:true}).click();
  await page.locator('[data-deal-pool=""]').click();
  await page.locator('[data-deal-review="deal-p"]').click();

  // No name matched the local profile: ask who the main player is before replaying.
  await expect(page.locator('.review-seat-picker h1')).toHaveText('Кто основной игрок?');
  await expect(page.locator('.seat-picker-item')).toHaveText([/Аня/,/Боб/,/Вика/]);
  await expect(page.locator('[data-deal-main-seat="0"]')).toHaveAttribute('aria-pressed','true');
  await expect(page.locator('body')).not.toHaveClass(/at-table|reviewing/);
  await expect(reviewRail).toBeVisible();
  await expect(reviewRail.locator('.rail-control')).toHaveCount(3);
  await expect(reviewRail.locator('.rail-control:enabled')).toHaveCount(0);
  await expect.poll(()=>reviewCalls).toEqual([null]);
  await page.locator('.review-seat-picker [data-deal-review-close]').click();
  await expect(page.locator('.review-home h1')).toHaveText('Раздачи');
  await expect(page.locator('body')).not.toHaveClass(/at-table|reviewing/);

  await page.locator('[data-deal-review="deal-p"]').click();
  await expect(page.locator('.review-seat-picker h1')).toHaveText('Кто основной игрок?');
  await page.locator('[data-deal-main-seat="1"]').click();
  await expect(page.locator('body')).toHaveClass(/at-table/);
  await expect(page.locator('body')).toHaveClass(/reviewing/);
  await expect(page.locator('.deal-main-seat')).toContainText('Основной: Боб');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Боб');
  await expect(page.locator('.hand-area [data-deal-seat="1"] .card')).toHaveCount(10);
  await expect(page.locator('.player-cards[data-deal-seat="0"] .card')).toHaveCount(10);
  await expect(page.locator('.player-cards[data-deal-seat="1"]')).toHaveCount(0);
  await expect(reviewRail).toBeVisible();
  await expect.poll(()=>reviewCalls).toEqual([null,null,1]);

  await reviewRail.locator('[data-deal-step="1"]').click();
  await expect(page.locator('.deal-position')).toHaveText('Ход 2 из 2');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Боб');

  // Changing the main player opens the picker; cancel returns to the same step.
  await page.locator('[data-deal-seat-change]').click();
  await expect(page.locator('.review-seat-picker h1')).toHaveText('Кто основной игрок?');
  await expect(page.locator('[data-deal-main-seat="1"]')).toHaveAttribute('aria-pressed','true');
  await expect(page.locator('body')).not.toHaveClass(/at-table|reviewing/);
  // The navigation controls stay visible and disabled while the picker is open.
  await expect(reviewRail).toBeVisible();
  await expect(reviewRail.locator('.rail-control:enabled')).toHaveCount(0);
  await expect(page.locator('.review-seat-picker [data-deal-seat-cancel]')).toHaveText(/Назад к разбору/);
  await page.locator('[data-deal-seat-cancel]').click();
  await expect(page.locator('body')).toHaveClass(/reviewing/);
  await expect(page.locator('.deal-position')).toHaveText('Ход 2 из 2');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Боб');
  await expect(reviewRail).toBeVisible();

  await page.locator('[data-deal-seat-change]').click();
  await page.locator('[data-deal-main-seat="2"]').click();
  await expect.poll(()=>reviewCalls).toEqual([null,null,1,2]);
  await expect(page.locator('.deal-position')).toHaveText('Ход 2 из 2');
  await expect(page.locator('.deal-main-seat')).toContainText('Основной: Вика');
  await expect(page.locator('.hand-area .hand-label > strong')).toContainText('Вика');
  await expect(page.locator('.hand-area [data-deal-seat="2"] .card')).toHaveCount(10);
  await expect(page.locator('.player-cards[data-deal-seat="2"]')).toHaveCount(0);
  await expect(page.locator('body')).toHaveClass(/at-table/);
  await expect(reviewRail.locator('.rail-control')).toHaveCount(3);
});

test('deal review shows shared service deals without local publish or delete actions', async ({page}) => {
  let failRemote=false;
  const local={id:'local-deal-1',table:'local-table',tableName:'Дом',round:2,names:['Гена','Бот 1','Бот 2'],createdAt:1700000000000,finishedAt:1700000100000,complete:true,events:4};
  const remote={id:'remote-deal-1',table:'remote-table',tableName:'Дача',round:1,names:['Аня','Боб','Вика'],createdAt:1700000200000,finishedAt:1700000300000,complete:true,events:7,remote:true};
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list')return route.fulfill({json:{data:[local]}});
    if(q.action==='deal-remote-list'){
      return failRemote ? route.fulfill({json:{error:'service down'}}) : route.fulfill({json:{data:[remote]}});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.locator('.app-rail').getByRole('tab',{name:'Разбор',exact:true}).click();
  await expect(page.locator('.pool-item')).toHaveCount(2);
  await page.locator('.pool-item').filter({hasText:'Стол Дача'}).click();
  const sharedItem=page.locator('.deal-review-item').filter({hasText:'Аня · Боб · Вика'});
  await expect(sharedItem).toHaveCount(1);
  await expect(sharedItem.locator('.deal-remote-badge')).toHaveText('Общая');
  await expect(sharedItem.locator('[data-deal-review="remote-deal-1"]')).toBeVisible();
  await expect(sharedItem.locator('[data-deal-publish]')).toHaveCount(0);
  await expect(sharedItem.locator('[data-deal-delete]')).toHaveCount(0);
  await page.locator('[data-deal-pool-back]').click();
  await expect(page.locator('.pool-item')).toHaveCount(2);
  failRemote=true;
  await page.getByRole('button',{name:'Обновить',exact:true}).click();
  await expect(page.locator('.deal-remote-error')).toContainText('service down');
  await expect(page.locator('.pool-item')).toHaveCount(1);
  await expect(page.locator('.pool-item')).toContainText('Стол Дом');
});

test('deal review list shows a loading error, retries and shows the empty list', async ({page}) => {
  let fail=true, calls=0;
  await page.route('**/api',async route=>{
    const q=route.request().postDataJSON();
    if(q.action==='deal-list'){
      calls++;
      return fail ? route.fulfill({json:{error:'offline'}}) : route.fulfill({json:{data:[]}});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.getByRole('tab',{name:'Разбор',exact:true}).click();
  await expect(page.locator('.review-home')).toContainText('Не удалось загрузить раздачи: offline');
  fail=false;
  await page.getByRole('button',{name:'Повторить',exact:true}).click();
  await expect(page.locator('.review-home')).toContainText('Сохранённых раздач пока нет.');
  await expect.poll(()=>calls).toBe(2);
  await page.getByRole('button',{name:'Обновить',exact:true}).click();
  await expect.poll(()=>calls).toBe(3);
});

test.afterEach(async ({page}) => {
  await page.unrouteAll({behavior:'wait'});
  processHandle?.kill();
});

test('finish party is available before the first deal', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await expect(page.locator('#finish-party-topbar')).toBeHidden();
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button', {name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await expect(page.locator('#finish-party-topbar')).toBeVisible();
  await expect(page.locator('#finish-party-topbar')).toHaveText('Завершить партию');
  await page.locator('#finish-party-topbar').click();
  await expect(page.getByRole('button', {name:'Создать стол →'})).toBeVisible();
  await expect(page.locator('#finish-party-topbar')).toBeHidden();
});

test('guest sees Exit on the table and in settings', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status') {
      body.data.host=false;
      body.data.view.revision+=100;
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('#finish-party-topbar')).toHaveText('Выйти');
  // The settings no longer carry a separate leave button.
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.locator('#leave')).toHaveCount(0);
});

for(const players of [3,4]) test(`edited SVG layout ${players} players uses equal cards`, async ({page})=>{
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.locator('[name="players"]').selectOption(String(players));
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let stage='auction', revision=980;
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status'){
      const v=body.data.view;
      Object.assign(v,{stage,revision,round:3,actor:0,turn:0,open:stage==='play',declarer:0,dealer:players-1,actions:stage==='play'?['play']:['pass','bid'],hand:[0,1,7,8,9,16,18,24,26,31],playHand:[0,1,7,8,9,16,18,24,26,31],legal:[0],trick:[],defence:players===3?[0,2,1]:[0,2,1,0]});
      v.players.forEach((p:any,i:number)=>{p.count=i===players-1&&players===4&&stage!=='play'?0:10;p.cards=stage==='play'&&i>0&&p.count?[2,3,6,10,11,17,19,25,27,30]:[];});
      if (players===4 && stage==='play') v.dealer=0;
    }
    await route.fulfill({response,json:body});
  });
  for(const mode of ['auction','play']){
    stage=mode;revision++;
    await expect(page.locator('body')).toHaveAttribute('data-stage',mode);
    for(const [width,height] of [[1440,900],[1100,800],[1000,600],[844,390],[390,844]]){
      await page.setViewportSize({width,height});
      await page.mouse.move(0, 0);
      await page.screenshot({path:`../.build/layout-${players}-${mode}-${width}.png`});
      const sizes=await page.locator('.hand .card,.exposed .card,.player-cards .card-back').evaluateAll(es=>es.map(e=>{const r=e.getBoundingClientRect();return {own:!!e.closest('.hand'),w:r.width,h:r.height,b:r.bottom,l:r.left,r:r.right};}));
      const base=sizes.find(r=>!r.own)!;
      expect(sizes.every(r=>Math.abs(r.h-base.h*(width>700&&r.own?1.12:1))<1)).toBeTruthy();
      expect(sizes.every(r=>r.b<=height)).toBeTruthy();
      expect(sizes.every(r=>r.l>=0&&r.r<=width),JSON.stringify({width,height,sizes})).toBeTruthy();
      if (width > 700 && (height > 650 || players === 4)) {
        const layout = await page.evaluate(() => {
          const area = document.querySelector('.hand-area')!.getBoundingClientRect();
          const info = document.querySelector('.hand-label > strong')!.getBoundingClientRect();
          const actions = document.querySelector('.action-area')!.getBoundingClientRect();
          const hand = [...document.querySelectorAll('.hand .card')].map(e => e.getBoundingClientRect());
          const side = [...document.querySelectorAll('.player:not(.player-top) .exposed .card')].map(e => e.getBoundingClientRect());
          return {
            separate: side.every(r => r.bottom < area.top),
            horizontal: hand.every(r => r.left >= info.right && r.right <= actions.left),
            contained: hand.every(r => r.top >= area.top && r.bottom <= area.bottom),
          };
        });
        expect(layout, `horizontal player area at ${width}x${height}`).toEqual({separate:true,horizontal:true,contained:true});
      }
      const images = page.locator('.hand .card-image, .exposed .card-image');
      expect(await images.count()).toBeGreaterThan(0);
      await expect.poll(() => images.evaluateAll(es => es.every(e => (e as HTMLImageElement).complete && (e as HTMLImageElement).naturalWidth > 0))).toBeTruthy();
      if (players === 4 && width > 700) {
        if (mode==='play' && height>=500) {
          const overlaps = await page.evaluate(() => {
            const upper=[...document.querySelectorAll('.player-top .exposed .card')].map(e=>e.getBoundingClientRect());
            return [...document.querySelectorAll('.player:not(.player-top) .exposed .card')].some(e=>{
              const r=e.getBoundingClientRect();
              return upper.some(u=>r.left<u.right && r.right>u.left && r.top<u.bottom && r.bottom>u.top);
            });
          });
          expect(overlaps, `upper/side cards at ${width}x${height}`).toBe(false);
        }
        const gap = await page.evaluate(() => document.querySelector('.player-top')!.getBoundingClientRect().top - document.querySelector('.table-heading')!.getBoundingClientRect().top);
        expect(Math.abs(gap), `upper seat heading gap at ${width}x${height}`).toBeLessThan(2);
        await expect(page.locator('.player-info p, .player-info small, .top-card-stats p, .top-card-stats small')).toHaveCount(0);
        const centers = await page.evaluate(() => {
          const cards = document.querySelector('.player-top .player-cards')!.getBoundingClientRect();
          const counter = document.querySelector('.player-top .top-card-stats > span')!.getBoundingClientRect();
          return Math.abs(cards.top+cards.height/2-counter.top-counter.height/2);
        });
        expect(centers).toBeLessThan(3);
        const counters = await page.locator('.seat-marks > [title="Взяток"]:visible, .own-taken:visible, .top-card-stats > [title="Взяток"]:visible').evaluateAll(es => es.map(e => { const r=e.getBoundingClientRect(); return {w:r.width,h:r.height,font:getComputedStyle(e).fontSize}; }));
        expect(counters).toHaveLength(4);
        expect(counters.every(c => Math.abs(c.w-counters[0].w)<1 && Math.abs(c.h-counters[0].h)<1 && c.font===counters[0].font)).toBeTruthy();
      }
    }
  }
});

test('single whister drags cards from the passed hand at its seat', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let played: number[] = [];
  await page.route('**/api', async route => {
    const req = route.request().postDataJSON();
    if(req.action === 'command' && req.command.action === 'play') {
      played = req.command.cards;
      return route.fulfill({json:{data:null}});
    }
    const response = await route.fetch(), body = await response.json();
    if(req.action === 'status') {
      Object.assign(body.data.view,{stage:'play',revision:900+played.length,round:1,actor:0,turn:1,open:true,declarer:2,actions:['play'],hand:[24,25],playHand:played.length?[1]:[0,1],legal:[0],trick:played.length?[{seat:1,card:0}]:[],defence:[2,1,0]});
      body.data.view.players[1].cards=played.length?[1]:[0,1];
    }
    await route.fulfill({response,json:body});
  });
  await expect(page.locator('.player.active .exposed [data-card="0"]')).toBeVisible();
  await expect(page.locator('.hand [data-card]')).toHaveCount(0);
  await expect(page.locator('.player.active .exposed [data-card="1"]')).toBeDisabled();
  await dragCard(page,page.locator('.player.active .exposed [data-card="0"]'),page.locator('.playing-field .center'));
  await expect.poll(()=>played).toEqual([0]);
});

test('table agreements save before creation and freeze on start', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{Offer:{kind:''},Answer:{kind:''}}}));
  await page.goto(url);
  await expect(page.locator('#finish-party')).toBeHidden();
  await page.locator('[data-panel="settings"]').first().click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await page.locator('[name="rule-end"]').selectOption('time');
  await expect(page.locator('[name="rule-target"]')).toBeHidden();
  await expect(page.locator('[name="rule-minutes"] option')).toHaveText(['30','45','60','90','120']);
  await expect(page.locator('[name="rule-target"] option')).toHaveText(['10','20','30','40','50']);
  await page.locator('[name="rule-minutes"]').selectOption('45');
  await page.locator('[name="rule-end"]').selectOption('pool');
  await expect(page.locator('[name="rule-minutes"]')).toBeHidden();
  await expect(page.locator('[name="rule-target"]')).toBeVisible();
  await page.locator('[name="rule-end"]').selectOption('time');
  await expect(page.locator('[name="rule-minutes"]')).toHaveValue('45');
  await page.locator('[name="rule-prices"]').fill('1 2 4');
  await page.locator('[name="rule-exit"]').selectOption('8');
  await page.locator('[name="rule-stalingrad"]').uncheck();
  const exit = await page.locator('[name="rule-exit"]').boundingBox();
  const here = await page.locator('[name="rule-here"]').boundingBox();
  // These controls share a grid column; intervening agreements can change rows.
  expect(Math.abs(exit!.x-here!.x)).toBeLessThan(1);
  expect(Math.abs(exit!.width-here!.width)).toBeLessThan(1);
  await page.locator('#panel').screenshot({path:'../.build/rules-settings.png'});
  await page.getByRole('button',{name:'Сохранить',exact:true}).click();
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.locator('[data-panel="rules"]').first().click();
  await expect(page.locator('#panel-body select, #panel-body input')).toHaveCount(0);
  await expect(page.locator('#panel-body')).toContainText('Время, минут');
  await page.locator('#panel').screenshot({path:'../.build/rules-text.png'});
  await page.keyboard.press('Escape');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toContainText('Время 45 мин');
  await expect(page.locator('.center.lobby')).toContainText('распасы 1–2–4');
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await page.locator('[data-panel="settings"]').first().click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await page.locator('[name="rule-whist"]').selectOption('greedy');
  await page.getByRole('button',{name:'Сохранить',exact:true}).click();
  await expect(page.getByRole('button',{name:'Готов',exact:true})).toBeVisible();
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('#table-progress')).toContainText('Время');
  await expect(page.locator('.pool-total')).toHaveText('45');
  await expect(page.locator('.table-announcement .dealer-hand .card-back')).toHaveCount(2);
  await expect(page.locator('.player .dealer-hand')).toHaveCount(0);
  await page.screenshot({path:'../.build/table-announcement.png'});
  const initial = await page.locator('#table-progress').textContent();
  await expect(page.locator('#table-progress')).not.toHaveText(initial!);
  await page.locator('[data-panel="settings"]').first().click();
  await expect(page.locator('[name="rule-whist"]')).toHaveValue('greedy');
  await expect(page.locator('[name="rule-whist"]')).toBeDisabled();
  await expect(page.locator('[name="rule-stalingrad"]')).not.toBeChecked();
});

test('round summary closes by timer, tap and cross; turn follows the played hand', async ({page}) => {
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let stage = 'round', round = 1, revision = 1000;
  await page.route('**/api', async route => {
    const response = await route.fetch(), body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      body.data.roomMode=false;
      Object.assign(body.data.view, {stage, round, revision, actor:0, turn:1, actions:[], trick:[{seat:0,card:0},{seat:1,card:1},{seat:2,card:2}], hand:[3,4,5], pool:[0,0,0], mountain:[0,0,0], results:[0,0,0]});
    }
    await route.fulfill({response,json:body});
  });
  await page.reload();
  await expect(page.locator('[data-dismiss-summary]')).toBeVisible();
  await expect(page.locator('[data-dismiss-summary]')).toHaveCount(0, {timeout:3000});
  await expect(page.locator('.trick-cards .card')).toHaveCount(0);
  revision++;
  await page.waitForTimeout(700);
  await expect(page.locator('[data-dismiss-summary]')).toHaveCount(0);
  round++; revision++;
  await expect(page.locator('[data-close-summary]')).toBeVisible();
  await page.locator('[data-close-summary]').click();
  await expect(page.locator('[data-dismiss-summary]')).toHaveCount(0);
  round++; revision++;
  await expect(page.locator('.round-summary h2')).toBeVisible();
  await page.locator('.round-summary h2').click();
  await expect(page.locator('[data-dismiss-summary]')).toHaveCount(0);
  stage = 'play'; revision++;
  await expect(page.locator('.player.active')).toContainText('Бот 1');
  await expect(page.locator('.turn-message')).toContainText('Ход: Бот 1');
  await expect(page.locator('.active-hand')).toHaveCount(0);
  await expect(page.locator('.trick-cards .card')).toHaveCount(3);
  stage = 'auction'; revision++;
  await expect(page.locator('body')).toHaveAttribute('data-stage', 'auction');
  const first = page.locator('.hand .card').first();
  const before = await first.boundingBox();
  const background = await first.evaluate(e => getComputedStyle(e).backgroundColor);
  await first.hover({position:{x:8,y:20}});
  await page.waitForTimeout(250);
  const after = await first.boundingBox();
  expect(after!.y).toBe(before!.y);
  expect(await first.evaluate(e => getComputedStyle(e).backgroundColor)).toBe(background);
  await expect(page.locator('.hand [data-card]')).toHaveCount(0);
});

test('reference open hands form vertical columns and score stays in sectors', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  // A fixed view fixture tests rendering independently of random deals and bot choices.
  await page.route('**/api', async route => {
    const response = await route.fetch();
    const body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      const v = body.data.view;
      Object.assign(v,{revision:1000,stage:'play',actor:0,turn:0,open:true,contract:{level:6,suit:3,misere:false},declarer:0,actions:['play'],trick:[],pool:[2,0,0],mountain:[0,0,0],whists:[[0,0,0],[16,0,0],[0,0,0]],results:[30,9,-39],defence:[0,2,1]});
      v.players[1].cards = [0,1,7,8,9,16,18,24,26,31];
      v.players[2].cards = [2,3,6,10,11,17,19,25,27,30];
      v.playHand = v.hand; v.legal = v.hand;
    }
    await route.fulfill({response,json:body});
  });
  await page.reload();
  await expect(page.locator('.pool-balance')).toHaveText([/10$/,/3$/,/-13$/]);
  await expect(page.locator('.pool-points')).toHaveText([/2$/, /0$/, /0$/]);
  const pool = page.locator('.pool-drawing');
  const poolBackground = await pool.evaluate(e => getComputedStyle(e).backgroundColor);
  await pool.hover();
  await page.waitForTimeout(200);
  expect(await pool.evaluate(e => getComputedStyle(e).backgroundColor)).toBe(poolBackground);
  await pool.click();
  await expect(page.locator('#panel')).toContainText('Пуля и расчёт');
  await page.getByRole('button', {name:'Закрыть', exact:true}).click();
  for (const [width,height] of [[1440,900],[1000,600],[844,390],[390,844]]) {
    await page.setViewportSize({width,height});
    await expect.poll(()=>page.evaluate(()=>({width:innerWidth,height:innerHeight}))).toEqual({width,height});
    // fitCardFans runs on the next frame after resize; wait for the fitted layout before measuring.
    await expect.poll(()=>page.evaluate(h=>Array.from(document.querySelectorAll('.exposed')).every(e=>Array.from(e.children).every(g=>g.getBoundingClientRect().bottom<=h)),height),{timeout:5000}).toBeTruthy();
    const columns = await page.locator('.exposed').evaluateAll(es=>es.map(e=>Array.from(e.children).map(g=>{
      const r=g.getBoundingClientRect(); return {x:r.x,y:r.y,bottom:r.bottom};
    })));
    for (const groups of columns) {
      expect(groups.length).toBe(4);
      expect(groups.every((g,i)=>!i || g.y>groups[i-1].y)).toBeTruthy();
      expect(groups.every(g=>g.bottom<=height),JSON.stringify({width,height,groups})).toBeTruthy();
    }
    await page.screenshot({path:`../.build/reference-open-${width}.png`});
  }
});

for (const [mode,label] of [['pass','Распасы'],['misere','Мизер']]) test(`debug bots ${mode} selected before readiness`, async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="debug-auction"]').check();
  await page.locator('[name="debug-play"]').check();
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await page.locator('[data-panel="debug-bots"]').click();
  await page.locator(`[data-debug-bots="${mode}"]`).click();
  await expect(page.locator('[data-panel="debug-bots"]')).toContainText(label);
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await expect(page.locator('[data-panel="debug-bots"]')).toHaveCount(0);
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await page.locator('[data-action="pass"]').click();
  if (mode==='misere') {
    // Step the debug preset through bot bidding, discard and catcher selection.
    for(let i=0;i<30;i++) {
      const response=await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'status'}});
      const view=(await response.json()).data.view;
      if(view.debugWaitingSeat==null && view.actions?.includes('catch'))break;
      if(view.debugWaitingSeat!=null) await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'debug-bot-continue',seat:view.debugWaitingSeat,command:{revision:view.revision}}});
      await page.waitForTimeout(150);
    }
    await expect(page.locator('[data-action="catch"]')).toHaveText('Ловлю');
    await expect(page.locator('[data-action="trust"]')).toHaveText('Доверяю');
    await page.locator('[data-action="catch"]').click();
  }
  for(let i=0;i<30;i++) {
    const response=await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'status'}});
    const view=(await response.json()).data.view;
    if(view.stage==='play')break;
    if(view.debugWaitingSeat!=null) await page.request.post(new URL('/api',url).href,{headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},data:{action:'debug-bot-continue',seat:view.debugWaitingSeat,command:{revision:view.revision}}});
    await page.waitForTimeout(150);
  }
  await expect(page.locator('body')).toHaveAttribute('data-stage','play');
  await expect(page.locator('.turn-message')).toContainText(label);
});

test('three player pass talon stays separate from player trick cards', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let trickNo=0;
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status') Object.assign(body.data.view,{
      revision:700+trickNo,stage:'play',round:1,allPass:true,passPrice:2,trickNo,
      talon:trickNo===0?[7]:[7,15],trick:[{seat:-1,card:trickNo===0?7:15},{seat:0,card:0},{seat:1,card:1}],
      hand:[2,3,4],legal:[],actions:[],turn:2,actor:2
    });
    await route.fulfill({response,json:body});
  });
  const talon=page.locator('.table-announcement .dealer-hand');
  await expect(talon.locator('.card')).toHaveCount(1);
  await expect(talon.locator('.card-back')).toHaveCount(1);
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
  const first=await talon.boundingBox();
  trickNo=1;
  await expect(talon.locator('.card')).toHaveCount(1);
  await expect(talon.locator('.card-back')).toBeHidden();
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
  const second=await talon.boundingBox();
  expect(Math.abs(first!.x-second!.x)).toBeLessThan(1);
  expect(Math.abs(first!.y-second!.y)).toBeLessThan(1);
  trickNo=2;
  await expect(talon).toHaveCount(0);
});

test('four player pass talon keeps the second card at the dealer until its turn', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.locator('[name="players"]').selectOption('4');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let trickNo=0, taken=0, collecting=false;
  await page.route('**/api',async route=>{
    const response=await route.fetch(),body=await response.json();
    if(route.request().postDataJSON().action==='status') Object.assign(body.data.view,{
      revision:800+trickNo+taken*10+Number(collecting)*100,stage:collecting?'trick':'play',round:1,dealer:2,allPass:true,passPrice:2,trickNo,
      taken:[0,0,taken,0],winner:2,
      talon:trickNo===0?[7]:[7,15],trick:[{seat:2,card:trickNo===0?7:15},{seat:0,card:0}],
      hand:[2,3,4],legal:[],actions:[],turn:1,actor:1
    });
    await route.fulfill({response,json:body});
  });
  const talon=page.locator('.player-top .dealer-hand');
  await expect(talon.locator('[aria-label="Закрытая карта прикупа"]')).toBeVisible();
  await expect(talon.locator('.card')).toHaveCount(0);
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
  taken=1;
  collecting=true;
  await expect(page.locator('body')).toHaveAttribute('data-stage','trick');
  await expect(talon.locator('.collected-tricks')).toHaveCount(0);
  trickNo=1;
  collecting=false;
  await expect(talon.locator('.collected-tricks')).toHaveAttribute('aria-label','Взятки сдающего: 1');
  await expect(talon.locator('.collected-tricks .card-back')).toHaveCount(4);
  await expect(talon.locator('.card')).toHaveCount(0);
  trickNo=2;
  taken=2;
  await expect(talon.locator('.collected-tricks')).toHaveAttribute('aria-label','Взятки сдающего: 2');
  await expect(talon.locator('.collected-tricks .card-back')).toHaveCount(6);
  taken=0;
  await expect(talon).toHaveCount(0);
  await expect(page.locator('.trick-cards .card')).toHaveCount(2);
});

for (const rejected of [false,true]) test(`touch drop keeps card out of hand while command is pending: rejected=${rejected}`, async ({page}) => {
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.route('http://signaling.example.org:8080/**',route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let played=false, received=false;
  let release!:()=>void;
  const gate=new Promise<void>(resolve=>release=resolve);
  await page.route('**/api',async route=>{
    const req=route.request().postDataJSON();
    if(req.action==='command' && req.command.action==='play') {
      received=true; await gate; played=!rejected;
      return route.fulfill({json:rejected?{ok:false,error:'Ход отклонён'}:{ok:true}});
    }
    const response=await route.fetch(),body=await response.json();
    if(req.action==='status') Object.assign(body.data.view,{revision:900+Number(played),stage:'play',round:1,seat:0,actor:0,turn:0,
      hand:played?[1,2]:[0,1,2],playHand:played?[1,2]:[0,1,2],legal:[0],actions:['play'],trick:played?[{seat:0,card:0}]:[]});
    await route.fulfill({response,json:body});
  });
  const source=page.locator('.hand [data-card="0"]');
  await expect(source).toBeVisible();
  const from=await source.boundingBox(),to=await page.locator('.center').boundingBox();
  const start={pointerId:7,pointerType:'touch',isPrimary:true,button:0,clientX:from!.x+8,clientY:from!.y+20};
  await source.dispatchEvent('pointerdown',start);
  await source.dispatchEvent('pointermove',{...start,clientX:to!.x+to!.width/2,clientY:to!.y+to!.height/2});
  await source.dispatchEvent('pointerup',{...start,clientX:to!.x+to!.width/2,clientY:to!.y+to!.height/2});
  await expect.poll(()=>received).toBe(true);
  await expect(page.locator('.drag-ghost')).toBeVisible();
  await expect(source).toBeHidden();
  release();
  if(!rejected) {
    await expect.poll(()=>page.locator('.drag-ghost').evaluateAll(els=>els.some(el=>el.getAnimations().length>0))).toBe(true);
    const travel=await page.locator('.drag-ghost').evaluate(el=>{
      const animation=el.getAnimations()[0];
      animation.pause(); animation.currentTime=0;
      const start=el.getBoundingClientRect();
      animation.currentTime=210;
      const middle=el.getBoundingClientRect();
      animation.play();
      return {distance:Math.hypot(middle.x-start.x,middle.y-start.y),duration:animation.effect!.getTiming().duration};
    });
    expect(travel.duration).toBe(420);
    expect(travel.distance).toBeGreaterThan(5);
    await expect(page.locator('.trick-cards .card')).toBeHidden();
  }
  await expect(page.locator('.drag-ghost')).toHaveCount(0);
  if(rejected) await expect(source).toBeVisible();
  else {
    await expect(source).toHaveCount(0);
    await expect(page.locator('.trick-cards .card')).toHaveCount(1);
  }
});

for (const level of [7, 10]) test(`claim controls show all remaining results and defender responses: ${level}`, async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route=>route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  let responder=false, pending=false, submitted=-1;
  await page.route('**/api', async route=>{
    const request=route.request().postDataJSON();
    if(request.action==='command' && ['claim','reject-claim'].includes(request.command.action)) {
      pending=request.command.action==='claim';submitted=request.command.tricks ?? submitted;
      return route.fulfill({json:{ok:true}});
    }
    const response=await route.fetch(),body=await response.json();
    if(request.action==='status') {
      Object.assign(body.data.view,{stage:'play',revision:950+Number(pending)+Number(responder)*2,seat:0,actor:pending?1:0,turn:0,declarer:responder?1:0,contract:{level,suit:1},trickNo:6,taken:responder?[2,4,0]:[4,2,0],hand:[0,1,2,3],playHand:[0,1,2,3],legal:[0],trick:[],claim:pending?3:null,actions:pending?(responder?['accept-claim','reject-claim']:[]):['play','claim']});
    }
    await route.fulfill({response,json:body});
  });
  await page.getByRole('button',{name:'Предложить',exact:true}).click();
  await expect(page.locator('#claim-tricks option')).toHaveCount(5);
  await expect(page.locator('#claim-tricks')).toHaveAttribute('size', '5');
  await expect(page.locator('#claim-tricks')).toHaveValue(String(Math.min(level - 4, 4)));
  await expect(page.locator('#claim-tricks option[value="3"]')).toHaveText('Беру ещё 3 взятки (всего 7)');
  await page.locator('#claim-tricks').selectOption('3');
  await page.locator('[data-action="submit-claim"]').click();
  await expect.poll(()=>submitted).toBe(3);
  await expect(page.locator('.action-area')).toContainText('Ожидаем согласия');
  responder=true;
  await expect(page.getByRole('button',{name:'Принять',exact:true})).toBeVisible();
  await expect(page.getByRole('button',{name:'Отказаться',exact:true})).toBeVisible();
  expect(await page.locator('.claim-text').evaluate(e=>parseFloat(getComputedStyle(e).fontSize))).toBeGreaterThanOrEqual(16);
  await page.getByRole('button',{name:'Отказаться',exact:true}).click();
  await expect(page.getByRole('button',{name:'Предложить',exact:true})).toBeVisible();
});

test('four player talon toggle skips manual discard without scrolling', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.locator('[name="players"]').selectOption('4');
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await page.locator('[data-action="bid"]').click();
  await page.getByRole('button',{name:'8 без козыря',exact:true}).click();
  const toggle = page.getByRole('button',{name:'Прикуп в морду',exact:true});
  await expect(toggle).toBeVisible();
  for (const [width,height] of [[1440,900],[1100,800],[1000,600]]) {
    await page.setViewportSize({width,height});
    await expect(page.locator('[data-action="declare"]')).toBeDisabled();
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-pressed','true');
    await expect(page.locator('.discard-tray')).toHaveCount(0);
    await expect(page.locator('.hand .card')).toHaveCount(10);
    await expect(page.locator('[data-action="declare"]')).toBeEnabled();
    const layout = await page.locator('.action-area').evaluate(e => ({overflow:getComputedStyle(e).overflowY,bottom:e.getBoundingClientRect().bottom}));
    expect(layout.overflow).toBe('visible');
    expect(layout.bottom).toBeLessThanOrEqual(height);
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-pressed','false');
    await expect(page.locator('.hand .card')).toHaveCount(12);
    await expect(page.locator('.discard-tray')).toBeVisible();
  }
  await toggle.click();
  await page.locator('[data-action="declare"]').click();
  await page.getByRole('button',{name:'8 без козыря',exact:true}).click();
  await expect(page.locator('body')).not.toHaveAttribute('data-stage','discard');
});

for (const players of [3,4]) test(`reference settings, contract grid and reversible discard: ${players}`, async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await expect(page.getByRole('tab',{name:'Ленинград'})).toHaveAttribute('aria-selected','true');
  for (const name of ['Сочи','Классика','Ростов']) await expect(page.getByRole('tab',{name:new RegExp(name)})).toBeDisabled();
  await expect(page.locator('[name="rule-prices"]')).toHaveValue('2 4 8');
  await page.screenshot({path:'../.build/reference-settings.png'});
  await page.getByRole('button',{name:'Закрыть',exact:true}).click();
  await page.locator('[name="players"]').selectOption(String(players));
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await page.locator('[data-action="bid"]').click();
  await expect(page.locator('.contract-cell')).toHaveCount(25);
  await page.screenshot({path:'../.build/reference-contract.png'});
  await page.getByRole('button',{name:'8 без козыря',exact:true}).click();
  await expect(page.locator('.discard-tray')).toBeVisible();
  await expect(page.locator('.revealed-talon .card')).toHaveCount(2);
  await expect(page.locator('.hand .card')).toHaveCount(12);
  const readRevision = () => page.evaluate(async () => {
    const r = await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json','X-Preferans-Token':sessionStorage.getItem('preferans-token')!},body:JSON.stringify({action:'status'})});
    return (await r.json()).data.view.revision;
  });
  const revision = await readRevision();
  // The complete tray, including its corners and caption, accepts drops.
  for(const [x,y] of [[.05,.1],[.95,.1],[.05,.9],[.95,.9],[.5,.5]]) {
    const a=(await page.locator('.hand [data-card]').first().boundingBox())!;
    const b=(await page.locator('.discard-tray').boundingBox())!;
    await page.mouse.move(a.x+8,a.y+20);
    await page.mouse.down();
    await page.mouse.move(b.x+b.width*x,b.y+b.height*y,{steps:8});
    await page.mouse.up();
    await expect(page.locator('.discard-tray .card')).toHaveCount(1);
    await expect(page.locator('.drag-ghost')).toHaveCount(0);
    await dragCard(page,page.locator('.discard-tray [data-card]').first(),page.locator('.hand'));
    await expect(page.locator('.discard-tray .card')).toHaveCount(0);
    await expect(page.locator('.drag-ghost')).toHaveCount(0);
  }
  await page.locator('.hand [data-card]').first().click({position:{x:8,y:20}});
  await expect(page.locator('.discard-tray .card')).toHaveCount(0);
  await dragCard(page,page.locator('.hand [data-card]').first(),page.locator('.topbar'));
  await expect(page.locator('.hand .card')).toHaveCount(12);
  await dragCard(page,page.locator('.hand [data-card]').first(),page.locator('.discard-tray'));
  await expect(page.locator('.discard-tray .card')).toHaveCount(1);
  await expect(page.locator('[data-action="declare"]')).toBeDisabled();
  await dragCard(page,page.locator('.discard-tray [data-card]').first(),page.locator('.hand'));
  await expect(page.locator('.hand .card')).toHaveCount(12);
  // Exercise the same path with touch PointerEvents (Android WebView input).
  await page.evaluate(() => {
    const source=document.querySelector('.hand [data-card]')!, target=document.querySelector('.discard-tray')!;
    const a=source.getBoundingClientRect(), b=target.getBoundingClientRect();
    const init={pointerId:77,pointerType:'touch',isPrimary:true,button:0,buttons:1,bubbles:true,cancelable:true};
    source.dispatchEvent(new PointerEvent('pointerdown',{...init,clientX:a.x+8,clientY:a.y+20}));
    document.dispatchEvent(new PointerEvent('pointermove',{...init,clientX:b.x+b.width/2,clientY:b.y+b.height/2}));
    document.dispatchEvent(new PointerEvent('pointerup',{...init,buttons:0,clientX:b.x+b.width/2,clientY:b.y+b.height/2}));
  });
  await expect(page.locator('.discard-tray .card')).toHaveCount(1);
  await expect(page.locator('.drag-ghost')).toHaveCount(0);
  await dragCard(page,page.locator('.hand [data-card]').first(),page.locator('.discard-tray'));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await expect(page.locator('.discard-tray .card')).toHaveCount(2);
  await dragCard(page,page.locator('.hand [data-card]').first(),page.locator('.discard-tray'));
  await expect(page.locator('.discard-tray .card')).toHaveCount(2);
  await page.screenshot({path:'../.build/reference-discard.png'});
  await expect(page.locator('.discard-tray .card')).toHaveCount(2);
  expect(await readRevision()).toBe(revision);
  await page.locator('[data-action="declare"]').click();
  expect(await readRevision()).toBe(revision);
  await page.locator('.contract-cell:enabled').first().click();
  await expect(page.locator('#panel')).not.toBeVisible();
  await expect.poll(readRevision).toBeGreaterThan(revision);
});

test("fill empty seats and manage saves from compact selector", async ({ page }) => {
  await page.goto(url);
  await clickIdle(page, page.getByRole("button", { name: "Создать стол →" }));
  await expect(page.locator('[data-action="fill-bots"] svg')).toBeVisible();
  await expect(page.locator('[data-action="fill-bots"]')).toHaveText('');
  await page.getByRole("button", { name: "Заполнить свободные места ботами" }).click();
  await expect(page.getByRole("button", { name: "Заполнить свободные места ботами" })).toHaveCount(0);
  await expect(page.locator(".opponents")).toContainText("Бот 1");
  await page.evaluate(async () => {
    const rpc = async (action: string, params = {}) => fetch('/api', {
      method: 'POST', headers: {'Content-Type':'application/json', 'X-Preferans-Token': sessionStorage.getItem('preferans-token')!},
      body: JSON.stringify({action,...params}),
    });
    await rpc('leave');
    for (let i = 0; i < 12; i++) {
      await rpc('create', {players:3,target:30,name:`Партия ${i}`});
      await rpc('leave');
    }
  });
  await page.reload();
  await expect(page.locator('#saved-party option')).toHaveCount(13);
  await expect(page.locator('#saved-party')).toBeVisible();
  await page.getByRole('button', {name:'Удалить выбранную'}).click();
  await expect(page.locator('#saved-party option')).toHaveCount(12);
  await page.reload();
  await expect(page.locator('#saved-party option')).toHaveCount(12);
  await page.getByRole('button', {name:'Продолжить', exact:true}).click();
  await expect(page.getByRole('heading', {name:'Ваш стол'})).toBeVisible();
});
test("create, trade, play, score and responsive layout", async ({ page }) => {
  test.setTimeout(150000);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(url);
  await expect(
    page.getByRole("heading", { name: "Создать стол" }),
  ).toBeVisible();
  await page.getByLabel("Ваше имя").fill("Тестовый игрок");
  await page.getByLabel("Боты для отладки").check();
  await clickIdle(page, page.getByRole("button", { name: "Создать стол →" }));
  await expect(page.getByRole("heading", { name: "Ваш стол" })).toBeVisible();
  await clickIdle(page, page.getByRole("button", { name: "Готов", exact: true }));
  await startGame(page, page.getByRole("button", { name: "Начать партию", exact: true }));
  await expect(page.locator('[data-action="bid"]')).toBeVisible();
  await expect(page.locator(".pool-drawing")).toBeVisible();
  await page.locator(".pool-drawing").click();
  await expect(page.locator("#panel")).toBeVisible();
  await page.getByRole("button", { name: "Закрыть", exact: true }).click();
  const displayedSuits = await page
    .locator(".hand .card")
    .evaluateAll((es) =>
      es.map((e) => e.getAttribute("aria-label")!.split(" ").at(-1)),
    );
  const suitOrder = ["пики", "трефы", "бубны", "червы"];
  expect(displayedSuits.map((s) => suitOrder.indexOf(s!))).toEqual(
    displayedSuits.map((s) => suitOrder.indexOf(s!)).sort((a, b) => a - b),
  );
  await page.locator('[data-action="bid"]').click();
  await page.getByRole('button',{name:'8 без козыря',exact:true}).click();
  await expect(page.locator('.discard-tray')).toBeVisible();
  // Search-based bots can take longer on shared CI runners. Observe the
  // persistent ledger, rather than racing the automatically dismissed summary.
  const endpoint = new URL('/api', url).href;
  const headers = {'X-Preferans-Token': new URL(url).hash.slice(1)};
  const roundHistory = async () => {
    const response = await page.request.post(endpoint, {headers, data: {action: 'status'}});
    return (await response.json()).data.view.history ?? [];
  };
  const deadline = Date.now() + 110000;
  while (Date.now() < deadline) {
    if ((await roundHistory()).length) break;
    if (await page.locator('.discard-tray').count()) {
      await dragCard(page,page.locator(".hand [data-card]").first(),page.locator('.discard-tray'));
      await dragCard(page,page.locator(".hand [data-card]").first(),page.locator('.discard-tray'));
      await expect(page.locator('.discard-tray .card')).toHaveCount(2);
      await page.locator('[data-action="declare"]').click();
      await page.locator('.contract-cell:enabled').first().click();
      await expect(page.locator('#panel')).not.toBeVisible();
      await expect(page.locator('[data-action="declare"]')).toHaveCount(0);
    } else if (await page.locator('[data-action="bid"]').count()) {
      await page.locator('.action-area [data-action="pass"]').click();
    } else if (await page.locator('[data-action="open"]').count()) {
      await page.locator('[data-action="open"]').click();
    } else if (await page.locator('[data-action="whist"]').count()) {
      await page.locator('[data-action="whist"]').click();
    } else if (await page.locator('.hand [data-card]:enabled').count()) {
      await dragCard(page,page.locator(".hand [data-card]:enabled").first(),page.locator('.playing-field .center'));
    }
    await page.waitForTimeout(250);
  }
  await expect.poll(async () => (await roundHistory()).length).toBeGreaterThan(0);
  // Recorded results remain accessible after the temporary summary disappears.
  await page.locator('.table-heading [data-panel="score"]').click();
  await expect(page.locator("#panel")).toContainText("История раздач");
  await page.getByRole("button", { name: "Закрыть", exact: true }).click();
    await expect(page.locator('[data-dismiss-summary]')).toHaveCount(0, {timeout: 3000});
  // The next deal starts automatically after the summary delay.
  await expect(page.locator('[data-action="bid"]')).toBeVisible();
  for (const [width, height] of [
    [1440, 900],
    [1200, 600],
    [1000, 480],
    [844, 390],
  ]) {
    await page.setViewportSize({ width, height });
    await page.waitForTimeout(150);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    const cards = await page.locator(".hand .card").evaluateAll((es) =>
      es.map((el) => {
        const r = el.getBoundingClientRect();
        return { left: r.left, right: r.right };
      }),
    );
    expect(cards.every((r) => r.left >= 0 && r.right <= width)).toBeTruthy();
    expect(await page.evaluate(() => document.documentElement.scrollHeight <= innerHeight)).toBeTruthy();
    const controls = await page.locator('.action-area button').evaluateAll(es => es.map(el => {
      const r = el.getBoundingClientRect();
      const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
      return r.top >= 0 && r.bottom <= innerHeight && (hit === el || el.contains(hit));
    }));
    expect(controls.length).toBeGreaterThan(0);
    expect(controls.every(Boolean)).toBeTruthy();
    await page.screenshot({
      path: `../.build/ui-${width}.png`,
      fullPage: true,
    });
  }
  await page.reload();
  await expect(page.locator(".table-heading")).toBeVisible();
  expect(errors).toEqual([]);
});
test("connection settings and invalid invitation API", async ({ page }) => {
  const response=await page.request.post(new URL('/api',url).href,{
    headers:{'X-Preferans-Token':new URL(url).hash.slice(1)},
    data:{action:'join',code:'bad-code'},
  });
  expect((await response.json()).error).toContain('PREF2');
  await page.goto(url);
  await page.getByRole("button", {name:"Настройки",exact:true}).click();
  await page.getByRole("tab", {name:"Подключение",exact:true}).click();
  await expect(page.locator('[name="stun"]')).toHaveCount(0);
  await expect(page.locator('[name="turn-server"]')).toHaveCount(0);
  // поля кода сервиса скрыты: сервис выбирается автоматически публичным лобби
  await expect(page.locator('#service-block')).toBeHidden();
  await saveSettings(page);
  await expect(page.locator("#panel")).not.toBeVisible();
});

test('all 96 SVG cards load with distinct suit-specific figures', async ({page}) => {
  await page.goto(url);
  const result = await page.evaluate(async () => {
    const decks = ['atlas','english','woodcut'];
    const ranks = ['7','8','9','10','jack','queen','king','ace'];
    const suits = ['spades','clubs','diamonds','hearts'];
    const cards = [];
    for (const deck of decks) for (const rank of ranks) for (const suit of suits) {
      const src = `/cards/${deck}/${rank}-${suit}.svg`;
      const response = await fetch(src);
      const svg = await response.text();
      const doc = new DOMParser().parseFromString(svg,'image/svg+xml');
      const img = new Image(); img.src = src; await img.decode();
      const canvas = document.createElement('canvas'); canvas.width=360; canvas.height=540;
      const ctx=canvas.getContext('2d')!; ctx.drawImage(img,0,0,360,540);
      const framed=canvas.toDataURL();
      const plain=new Image(); plain.src=src+'#no-frame'; await plain.decode();
      ctx.clearRect(0,0,360,540); ctx.drawImage(plain,0,0,360,540);
      cards.push({src, frameChanges:framed!==canvas.toDataURL(), ok:response.ok && img.naturalWidth > 0 && !doc.querySelector('parsererror'), raster:!!doc.querySelector('image'), svg});
    }
    return cards;
  });
  expect(result).toHaveLength(96);
  expect(result.every(c => c.ok && !c.raster)).toBeTruthy();
  expect(new Set(result.map(c => c.svg)).size).toBe(96);
  expect(result.filter(c=>!c.frameChanges).map(c=>c.src)).toEqual([]);
});

test('three SVG deck choices preview and persist', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Карты + зубы',exact:true}).click();
  await expect(page.locator('[name="deck"]')).toHaveCount(3);
  await expect(page.locator('[name="card-size"]')).toHaveCount(0);
  await page.locator('[name="frame-atlas"]').uncheck();
  await page.locator('[name="frame-woodcut"]').uncheck();
  for(const deck of ['atlas','english','woodcut']) {
    await page.locator(`[name="deck"][value="${deck}"]`).check();
    await expect(page.locator('#deck-preview .card-image')).toHaveCount(4);
    await expect.poll(() => page.locator('#deck-preview .card-image').evaluateAll(es => es.every(e => (e as HTMLImageElement).complete && (e as HTMLImageElement).naturalWidth > 0))).toBeTruthy();
    await page.locator('#deck-preview').screenshot({path:`../.build/deck-${deck}.png`});
  }
  await saveSettings(page);
  await expect(page.locator('#panel')).not.toBeVisible();
  await page.reload();
  await expect(page.locator('body')).toHaveAttribute('data-deck','woodcut');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Карты + зубы',exact:true}).click();
  await expect(page.locator('[name="frame-atlas"]')).not.toBeChecked();
  await expect(page.locator('[name="frame-english"]')).toBeChecked();
  await expect(page.locator('[name="frame-woodcut"]')).not.toBeChecked();
  await expect(page.locator('#deck-preview .card-image').first()).toHaveAttribute('data-card-frame','off');
});

test("four seats around the score sheet", async ({ page }) => {
  await page.goto(url);
  await page.locator('select[name="players"]').selectOption("4");
  await page.getByLabel("Боты для отладки").check();
  await clickIdle(page, page.getByRole("button", { name: "Создать стол →" }));
  await clickIdle(page, page.getByRole("button", { name: "Готов", exact: true }));
  await startGame(page, page.getByRole("button", { name: "Начать партию", exact: true }));
  await expect(page.locator(".pool-drawing")).toBeVisible();
  await expect(page.locator(".pool-drawing .pool-name")).toHaveCount(5);
  for (const width of [1440, 1024]) {
    await page.setViewportSize({ width, height: 900 });
    const boxes = await page
      .locator(".player .card-back, .pool-drawing")
      .evaluateAll((es) =>
        es.map((e) => {
          const r = e.getBoundingClientRect();
          return { l: r.left, r: r.right, t: r.top, b: r.bottom };
        }),
      );
    const pool = boxes.at(-1)!;
    expect(
      boxes
        .slice(0, -1)
        .every(
          (b) =>
            b.r <= pool.l || b.l >= pool.r || b.b <= pool.t || b.t >= pool.b,
        ),
      JSON.stringify({width, boxes})).toBeTruthy();
    await page.screenshot({
      path: `../.build/ui-four-${width}.png`,
      fullPage: true,
    });
  }
});

test('rooms: management table shows creator and history, actions only on own rooms',async({page})=>{
  await page.setViewportSize({width:1200,height:800});
  const now=Math.floor(Date.now()/1000);
  const catalog=[
    {id:'mine',name:'Моя комната',creator:'me',creatorName:'Гена',created:now-86400,members:[{id:'me',name:'Гена',slot:0,online:true}],parties:[
      {id:'p1',host:'me',players:[{id:'me',name:'Гена',bot:false},{id:'f',name:'Лена',bot:false},{id:'',name:'Бот',bot:true}],stage:'finished',round:12,startedAt:now-7200,finishedAt:now-3600,updatedAt:now-3600},
      {id:'p2',host:'f',players:[{id:'f',name:'Лена',bot:false},{id:'me',name:'Гена',bot:false},{id:'x',name:'Игорь',bot:false}],stage:'play',round:3,startedAt:now-600,finishedAt:0,updatedAt:now-60},
    ]},
    {id:'theirs',name:'Чужая',creator:'other',creatorName:'Игорь',created:now-3600,members:[],parties:[]},
    {id:'old',name:'Старая',members:[]},
  ];
  const deleted:string[]=[];
  await page.route('**/api',async route=>{
    const req=route.request().postDataJSON();
    if(req.action==='rooms-list')return route.fulfill({json:{data:{rooms:catalog}}});
    if(req.action==='rooms-delete'){deleted.push(req.id);return route.fulfill({json:{data:{}}});}
    const response=await route.fetch(),body=await response.json();
    if(req.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,room:null,roomSelf:'me',roomOnline:true});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  await page.getByText('Управление комнатами',{exact:true}).click();
  const rows=page.locator('.rooms-table tbody tr');
  await expect(rows).toHaveCount(3);
  await expect(page.locator('.rooms-table th')).toHaveText(['Комната','Создатель','Участники','История партий','Действия']);
  await expect(rows.nth(0)).toContainText('Гена');
  await expect(rows.nth(0)).toContainText('(вы)');
  await expect(rows.nth(0)).toContainText('Партий: 2, завершено: 1');
  await rows.nth(0).locator('summary').click();
  await expect(rows.nth(0)).toContainText('Ведущий: Лена');
  await expect(rows.nth(0)).toContainText('Игроки: Лена · Гена · Игорь');
  await expect(rows.nth(1)).toContainText('Игорь');
  await expect(rows.nth(1).locator('[data-room-action]')).toHaveCount(0);
  await expect(rows.nth(0).locator('[data-room-action]')).toHaveCount(2);
  await expect(rows.nth(2).locator('[data-room-action]')).toHaveCount(2);
  await rows.nth(0).locator('[data-room-action="delete"]').click();
  await page.locator('dialog button.primary, dialog button:has-text("Удалить")').last().click();
  await expect.poll(()=>deleted).toEqual(['mine']);
});

const updateInfo = {state: 'available', version: '9.9.9', progress: 0, canInstall: false,
  apkUrl: 'https://github.com/gchet/Preferans/releases/download/v9.9.9/Preferans.apk', apkSha256: 'a'.repeat(64)};
async function androidShell(page: Page) {
  await page.addInitScript(() => {
    (window as any).installs = [];
    (window as any).PreferansAndroid = {exitApp() {}, saveLog() {}, getVersionName: () => '2.0.0', getVersionCode: () => 1,
      installUpdate: (url: string, sha: string) => { (window as any).installs.push([url, sha]); }};
  });
}

test('update: startup question, Yes passes the APK address and checksum to the Android installer', async ({page}) => {
  await androidShell(page);
  const checks: string[] = [];
  await page.route('**/api', route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') { checks.push(req.version); return route.fulfill({json: {data: updateInfo}}); }
    return route.fallback();
  });
  await page.goto(url);
  const dialog = page.locator('dialog.app-confirm');
  await expect(dialog).toContainText('Есть новая версия 9.9.9. Обновить?');
  await expect(dialog.getByRole('button')).toHaveText(['Нет', 'Да']);
  await dialog.getByRole('button', {name: 'Да', exact: true}).click();
  await expect.poll(() => page.evaluate(() => (window as any).installs)).toEqual([[updateInfo.apkUrl, updateInfo.apkSha256]]);
  await expect(page.locator('#notice')).toContainText('откроется установщик Android');
  await page.waitForTimeout(1500);
  await expect(dialog).toHaveCount(0);
  expect(checks).toEqual(['2.0.0']);
});

test('update: answering No installs nothing and does not ask again in this session', async ({page}) => {
  await androidShell(page);
  let checks = 0;
  await page.route('**/api', route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') { checks++; return route.fulfill({json: {data: updateInfo}}); }
    return route.fallback();
  });
  await page.goto(url);
  const dialog = page.locator('dialog.app-confirm');
  await dialog.getByRole('button', {name: 'Нет', exact: true}).click();
  await expect(dialog).toHaveCount(0);
  await page.waitForTimeout(2000);
  await expect(dialog).toHaveCount(0);
  expect(await page.evaluate(() => (window as any).installs)).toEqual([]);
  expect(checks).toBe(1);
});

test('update: on Windows Yes asks the app to install itself and shows download progress', async ({page}) => {
  await androidShell(page); // задаёт установленную версию 2.0.0; ветку выбирает canInstall из ответа приложения
  let installs = 0;
  await page.route('**/api', async route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') return route.fulfill({json: {data: {...updateInfo, canInstall: true}}});
    if (req.action === 'update-install') { installs++; return route.fulfill({json: {data: null}}); }
    if (req.action === 'status') {
      const response = await route.fetch(), body = await response.json();
      if (installs) body.data.update = {state: 'downloading', version: '9.9.9', progress: 42, canInstall: true};
      return route.fulfill({response, json: body});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.locator('dialog.app-confirm').getByRole('button', {name: 'Да', exact: true}).click();
  await expect.poll(() => installs).toBe(1);
  await expect(page.locator('#notice')).toContainText('Скачивание обновления… 42%');
  expect(await page.evaluate(() => (window as any).installs)).toEqual([]);
});

test('update: automatic update setting is on by default, can be switched off and then skips the check', async ({page}) => {
  await androidShell(page);
  let saved: any = null, checks = 0;
  await page.route('**/api', route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') { checks++; return route.fulfill({json: {data: null}}); }
    if (req.action === 'appearance') saved = req.appearance;
    return route.fallback();
  });
  await page.goto(url);
  await expect.poll(() => checks).toBe(1);
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'Подключение', exact: true}).click();
  const box = page.getByLabel('Автоматическое обновление', {exact: true});
  await expect(box).toBeChecked();
  await box.uncheck();
  await saveSettings(page);
  await expect.poll(() => saved?.autoUpdate).toBe(false);
  await page.reload();
  await page.waitForTimeout(1500);
  expect(checks).toBe(1);
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'Подключение', exact: true}).click();
  await expect(page.getByLabel('Автоматическое обновление', {exact: true})).not.toBeChecked();
  // возвращаем настройку: приложение для тестов одно на весь файл
  await page.getByLabel('Автоматическое обновление', {exact: true}).check();
  await saveSettings(page);
  await expect.poll(() => saved?.autoUpdate).toBe(true);
});

test('update: manual button lists versions descending and installs chosen one without newer check', async ({page}) => {
  await androidShell(page);
  const versions = ['2.0.12', '2.0.9', '2.0.3'];
  let saved: any = null, selected = '', installs = 0, listRequests = 0;
  await page.route('**/api', async route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') return route.fulfill({json: {data: null}});
    if (req.action === 'update-versions') { listRequests++; return route.fulfill({json: {data: versions}}); }
    if (req.action === 'update-select') {
      selected = req.version;
      return route.fulfill({json: {data: {...updateInfo, version: req.version, canInstall: true}}});
    }
    if (req.action === 'update-install') { installs++; return route.fulfill({json: {data: null}}); }
    if (req.action === 'appearance') saved = req.appearance;
    if (req.action === 'status') {
      const response = await route.fetch(), body = await response.json();
      if (installs) body.data.update = {state: 'downloading', version: selected, progress: 42, canInstall: true};
      return route.fulfill({response, json: body});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'Подключение', exact: true}).click();
  const row = page.locator('.update-row');
  await expect(row.getByRole('button', {name: 'Обновить', exact: true})).toBeVisible();
  await row.getByLabel('Автоматическое обновление', {exact: true}).uncheck();
  await expect.poll(() => saved?.autoUpdate).toBe(false);
  await row.getByRole('button', {name: 'Обновить', exact: true}).click();
  const dialog = page.locator('dialog.app-confirm');
  await expect(dialog).toContainText('Выбор версии');
  const select = dialog.getByLabel('Версия с GitHub');
  await expect(select.locator('option')).toHaveText(versions);
  await expect(select).toHaveValue('2.0.12');
  await select.selectOption('2.0.3');
  await dialog.getByRole('button', {name: 'Установить', exact: true}).click();
  await expect.poll(() => selected).toBe('2.0.3');
  await expect.poll(() => installs).toBe(1);
  await expect(page.locator('#notice')).toContainText('Скачивание обновления… 42%');
  expect(listRequests).toBe(1);
  await page.reload();
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'Подключение', exact: true}).click();
  await page.locator('.update-row').getByLabel('Автоматическое обновление', {exact: true}).check();
  await expect.poll(() => saved?.autoUpdate).toBe(true);
});

test('update: manual selection defaults to latest and passes its APK to the Android installer', async ({page}) => {
  await androidShell(page);
  let selected = '';
  await page.route('**/api', route => {
    const req = route.request().postDataJSON();
    if (req.action === 'update-check') return route.fulfill({json: {data: null}});
    if (req.action === 'update-versions') return route.fulfill({json: {data: ['2.0.12', '2.0.9']}});
    if (req.action === 'update-select') {
      selected = req.version;
      const apkUrl = `https://github.com/gchet/Preferans/releases/download/v${req.version}/Preferans.apk`;
      return route.fulfill({json: {data: {...updateInfo, version: req.version, apkUrl, apkSha256: 'b'.repeat(64)}}});
    }
    return route.fallback();
  });
  await page.goto(url);
  await page.getByRole('button', {name: 'Настройки', exact: true}).click();
  await page.getByRole('tab', {name: 'Подключение', exact: true}).click();
  await page.locator('.update-row').getByRole('button', {name: 'Обновить', exact: true}).click();
  const dialog = page.locator('dialog.app-confirm');
  await expect(dialog.getByLabel('Версия с GitHub')).toHaveValue('2.0.12');
  await dialog.getByRole('button', {name: 'Установить', exact: true}).click();
  await expect.poll(() => selected).toBe('2.0.12');
  await expect.poll(() => page.evaluate(() => (window as any).installs)).toEqual([
    ['https://github.com/gchet/Preferans/releases/download/v2.0.12/Preferans.apk', 'b'.repeat(64)],
  ]);
});

test('pool and mountain show a running tally like a handwritten score sheet', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  const entry = (pool: number[], mountain: number[]) => ({round:1,label:'x',pool,mountain,whists:[[0,0,0],[0,0,0],[0,0,0]]});
  await page.route('**/api', async route => {
    const response = await route.fetch();
    const body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      const v = body.data.view;
      Object.assign(v,{revision:1001,pool:[20,2,0],mountain:[0,0,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
        history:[entry([2,0,0],[0,0,0]),entry([8,2,0],[0,0,0]),entry([10,0,0],[0,0,0])]});
      v.history.push(...[2,4,6,8,10,12,14,16].map(x => entry([0,0,0],[x,0,0])));
      v.mountain = [72,0,0];
    }
    await route.fulfill({response,json:body});
  });
  await page.reload();
  await expect(page.locator('.pool-points').first()).toHaveText(/2\.10\.20$/);

  await expect(page.locator('.pool-points').nth(1)).toHaveText(/2$/);
  await expect(page.locator('.pool-mountain').first()).toHaveText(/2\.6\.12\.\.56\.72$/);
  // The dots can be switched off in the Play tab of the settings: plain totals are shown then.
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="pool-dots"]').uncheck();
  await expect(page.locator('.pool-points').first()).toHaveText(/(^|[^.\d])20$/);
  await expect(page.locator('.pool-points').nth(1)).toHaveText(/2$/);
  await expect(page.locator('.pool-mountain').first()).toHaveText(/(^|[^.\d])72$/);
});

test('mountain hundreds are written with the diameter sign', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  const entry = (mountain: number[]) => ({round:1,label:'x',pool:[0,0,0],mountain,whists:[[0,0,0],[0,0,0],[0,0,0]]});
  await page.route('**/api', async route => {
    const response = await route.fetch();
    const body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      const v = body.data.view;
      Object.assign(v,{revision:1001,pool:[0,0,0],mountain:[132,232,0],whists:[[0,0,0],[0,0,0],[0,0,0]],results:[0,0,0],
        history:[entry([120,220,0]),entry([4,4,0]),entry([8,8,0])]});
    }
    await route.fulfill({response,json:body});
  });
  await page.reload();
  await expect(page.locator('.pool-mountain').first()).toHaveText(/⌀20\.24\.32$/);
  await expect(page.locator('.pool-mountain').nth(1)).toHaveText(/⌀⌀20\.24\.32$/);
  // Plain totals stay as they are when the dots are switched off.
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('[name="pool-dots"]').uncheck();
  await expect(page.locator('.pool-mountain').first()).toHaveText(/(^|[^.\d⌀])132$/);
  await expect(page.locator('.pool-mountain').nth(1)).toHaveText(/(^|[^.\d⌀])232$/);
});
test('teeth are added and removed one by one from the tooth button in my whist area', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await expect(page.locator('.pool-tooth')).toHaveCount(0);
  // Only my own whist area has tooth buttons: one per opponent.
  await expect(page.locator('.tooth-button')).toHaveCount(2);
  const add = async () => { await page.locator('.tooth-button').first().click(); await page.locator('[data-teeth-delta="1"]').click(); };
  await add();
  await add();
  await expect(page.locator('.pool-tooth')).toHaveCount(2);
  // The game keeps running: teeth never change the revision a player acts on.
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await page.locator('.tooth-button').first().click();
  await expect(page.locator('[data-teeth-delta="-1"]')).toBeEnabled();
  await page.locator('[data-teeth-delta="-1"]').click();
  await expect(page.locator('.pool-tooth')).toHaveCount(1);
  // Nothing to remove on the other opponent.
  await page.locator('.tooth-button').nth(1).click();
  await expect(page.locator('[data-teeth-delta="-1"]')).toBeDisabled();
});
test('the Cards + teeth settings tab offers two tooth drawings and the chosen one is drawn', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Карты + зубы',exact:true}).click();
  // Both drawings are about the same size and the shark tooth is the default.
  const thumbs = page.locator('.tooth-option .tooth-thumb');
  await expect(thumbs).toHaveCount(2);
  const [shark, molar] = await Promise.all([thumbs.nth(0).locator('path').boundingBox(), thumbs.nth(1).locator('path').boundingBox()]);
  expect(Math.abs(shark!.height - molar!.height) / shark!.height).toBeLessThan(0.25);
  await expect(page.locator('[name="tooth"][value="shark"]')).toBeChecked();
  await page.locator('[name="tooth"][value="molar"]').check();
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Карты + зубы',exact:true}).click();
  await expect(page.locator('[name="tooth"][value="molar"]')).toBeChecked();
  await page.reload();
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await expect(page.locator('.hand .card')).toHaveCount(10);
  await page.locator('.tooth-button').first().click();
  await page.locator('[data-teeth-delta="1"]').click();
  await expect(page.locator('.pool-tooth')).toHaveCount(1);
  const drawn = await page.locator('.pool-tooth').first().getAttribute('d');
  expect(drawn).not.toContain('M0-12');
});
test('teeth over a whist number are more transparent than teeth beside it', async ({page}) => {
  await page.route('http://signaling.example.org:8080/**', route => route.fulfill({json:{}}));
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button',{name:'Создать стол →'}));
  await clickIdle(page, page.getByRole('button',{name:'Готов',exact:true}));
  await startGame(page, page.getByRole('button',{name:'Начать партию',exact:true}));
  await page.route('**/api', async route => {
    const response = await route.fetch();
    const body = await response.json();
    if (route.request().postDataJSON().action === 'status') {
      Object.assign(body.data.view, {revision: 2001, whists: [[0,12,0],[0,0,0],[0,0,0]], teeth: [[0,8,0],[0,0,0],[0,0,0]]});
    }
    await route.fulfill({response,json:body});
  });
  await page.reload();
  await expect(page.locator('.pool-tooth')).toHaveCount(8);
  const over = await page.locator('.pool-tooth.over-number').count();
  expect(over).toBeGreaterThan(0);
  expect(over).toBeLessThan(8);
  await expect(page.locator('.pool-tooth').first()).not.toHaveClass(/over-number/);
});

test('settings: the Play tab saves on change, the Save button stays on the Rules and AI tabs', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  const save = page.locator('#settings-form > button.primary');
  await expect(page.locator('[data-settings-tab="play"]')).toHaveAttribute('aria-selected','true');
  await expect(page.locator('#settings-play [name="local-only"]')).toBeVisible();
  await expect(page.locator('#settings-play [name="pass-price-hint"]')).toBeChecked();
  await expect(page.locator('#settings-play [name="pool-dots"]')).toBeChecked();
  await expect(page.locator('#settings-play [name="bot-bid-risk"]')).toHaveCount(0);
  await expect(page.locator('#settings-play [name="debug-auction"]')).toBeVisible();
  await expect(page.locator('#settings-play [name="debug-play"]')).toBeVisible();
  await expect(save).toBeHidden();
  await page.getByRole('tab',{name:'Правила',exact:true}).click();
  await expect(save).toBeVisible();
  await expect(page.locator('#settings-game [name="debug-auction"]')).toHaveCount(0);
  await page.getByRole('tab',{name:'Карты + зубы',exact:true}).click();
  await expect(save).toBeHidden();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await expect(save).toBeHidden();
  await page.locator('[data-settings-tab="play"]').click();
  await page.locator('[name="pool-dots"]').uncheck();
  await page.locator('[name="pass-price-hint"]').uncheck();
  await page.locator('[name="debug-play"]').check();
  // No Save pressed: closing and reopening shows the stored values.
  await page.waitForTimeout(600);
  await expect(page.locator('body')).not.toHaveClass(/busy/);
  await page.keyboard.press('Escape');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.locator('[name="pool-dots"]')).not.toBeChecked();
  await expect(page.locator('[name="pass-price-hint"]')).not.toBeChecked();
  await expect(page.locator('[name="debug-play"]')).toBeChecked();
});

test('rooms: local-only toggle keeps the name typed in the room picker', async ({page}) => {
  await page.goto(url);
  await page.locator('#room-player-name').fill('Гена');
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.locator('#settings-play [name="local-only"]').check();
  await page.waitForTimeout(600);
  await expect(page.locator('body')).not.toHaveClass(/busy/);
  await page.keyboard.press('Escape');
  await expect(page.locator('#create-form [name="name"]')).toHaveValue('Гена');
});
test('voice boost setting is hidden outside the Android app', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await expect(page.locator('[name="voice-path"]')).toBeVisible();
  await expect(page.locator('[name="voice-boost"]')).toHaveCount(0);
  await expect(page.locator('[name="voice-gain"]')).toHaveCount(0);
});

test('voice boost setting is saved on this device and restored after reload', async ({page}) => {
  // The pretended old Android version is offered the real latest release; refuse it.
  await page.addLocatorHandler(page.getByText('Есть новая версия'), async () => { await page.getByRole('button',{name:'Нет',exact:true}).click(); });
  await page.addInitScript(() => { (window as unknown as {PreferansAndroid: object}).PreferansAndroid = {getVersionName: () => '2.0.17'}; });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  const on=page.locator('[name="voice-boost"]'), level=page.locator('[name="voice-gain"]');
  await expect(on).not.toBeChecked();
  await on.check();
  await level.fill('300');
  await expect(page.locator('#voice-gain-out')).toHaveText('300%');
  await expect.poll(() => page.evaluate(() => [localStorage.getItem('preferans-voice-boost'), localStorage.getItem('preferans-voice-gain')])).toEqual(['1','300']);
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'Подключение',exact:true}).click();
  await expect(page.locator('[name="voice-boost"]')).toBeChecked();
  await expect(page.locator('[name="voice-gain"]')).toHaveValue('300');
  await page.locator('[name="voice-boost"]').uncheck();
  await expect.poll(() => page.evaluate(() => localStorage.getItem('preferans-voice-boost'))).toBe('0');
});

test('voice restore setting exists only in the Android app and is saved on this device', async ({page}) => {
  // The pretended old Android version is offered the real latest release; refuse it.
  await page.addLocatorHandler(page.getByText('Есть новая версия'), async () => { await page.getByRole('button',{name:'Нет',exact:true}).click(); });
  await page.addInitScript(() => { (window as unknown as {PreferansAndroid: object}).PreferansAndroid = {getVersionName: () => '2.0.17'}; });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  const box=page.locator('[name="voice-restore"]');
  await expect(box).toBeVisible();
  await expect(box).toBeChecked();
  await box.uncheck();
  await expect.poll(() => page.evaluate(() => localStorage.getItem('preferans-voice-restore'))).toBe('0');
  await page.reload();
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.locator('[name="voice-restore"]')).not.toBeChecked();
  await page.locator('[name="voice-restore"]').check();
  await expect.poll(() => page.evaluate(() => localStorage.getItem('preferans-voice-restore'))).toBe('1');
});

test('voice restore setting is hidden outside the Android app', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await expect(page.locator('[name="pool-dots"]')).toBeVisible();
  await expect(page.locator('[name="voice-restore"]')).toHaveCount(0);
});

test('android foreground service starts when more than one player has gathered in the room', async ({page}) => {
  await page.addInitScript(() => {
    const calls: boolean[] = [];
    (window as unknown as {__keepAlive: boolean[]}).__keepAlive = calls;
    (window as unknown as {PreferansAndroid: object}).PreferansAndroid = {setKeepAlive: (on: boolean) => { calls.push(on); }};
  });
  let members=[{id:'me',name:'Гена',slot:0,online:true}];
  await page.route('**/api',async route=>{
    const req=route.request().postDataJSON();
    if(req.action==='rooms-list')return route.fulfill({json:{data:{rooms:[]}}});
    const response=await route.fetch(),body=await response.json();
    if(req.action==='status')Object.assign(body.data,{roomMode:true,connectionSetup:false,room:{id:'r1',name:'Север',members},roomSelf:'me',roomOnline:true});
    await route.fulfill({response,json:body});
  });
  await page.goto(url);
  const last=() => page.evaluate(() => (window as unknown as {__keepAlive: boolean[]}).__keepAlive.at(-1) ?? null);
  await expect.poll(last).toBe(null);
  members=[...members,{id:'f',name:'Лена',slot:1,online:true}];
  await expect.poll(last,{timeout:15000}).toBe(true);
  members=[members[0],{id:'f',name:'Лена',slot:1,online:false}];
  await expect.poll(last,{timeout:15000}).toBe(false);
});

test('every player switches the bot microphones and speakers for themselves', async ({page}) => {
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button', {name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  const sent: string[] = [];
  await page.route('**/api', async route => {
    const action = route.request().postDataJSON().action;
    sent.push(action);
    const response = await route.fetch(), body = await response.json();
    // A guest: not the host of the table, yet the bots talk.
    if (action === 'status') { body.data.aiControl = false; Object.assign(body.data.view, {aiVoiceBots:true, revision:body.data.view.revision + 500}); }
    await route.fulfill({response, json:body});
  });
  for (const kind of ['mic', 'speaker']) {
    const button = (which: string) => page.locator(`#app [data-bot-${kind}="${which}"]`).first();
    await expect(button('1')).toBeEnabled();
    await expect(button('all')).toHaveAttribute('aria-pressed','true');
    await button('1').click();
    await expect(button('1')).toHaveAttribute('aria-pressed','false');
    await expect(button('2')).toHaveAttribute('aria-pressed','true');
    await button('all').click();
    for (const which of ['1','2','all']) await expect(button(which)).toHaveAttribute('aria-pressed','false');
    await button('all').click();
    for (const which of ['1','2','all']) await expect(button(which)).toHaveAttribute('aria-pressed','true');
  }
  expect(sent).not.toContain('ai-bot-mic');
});

test('voice instructions are always available', async ({page}) => {
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await page.getByRole('button',{name:'Инструкция для голосов'}).click();
  await expect(page.locator('dialog.voice-help')).toContainText('SAPI 5');
  await page.locator('dialog.voice-help button').click();
  await expect(page.locator('dialog.voice-help')).toHaveCount(0);
});

test('the speaker of the talking bot is animated', async ({page}) => {
  await page.goto(url);
  await page.getByLabel('Боты для отладки').check();
  await clickIdle(page, page.getByRole('button', {name:'Создать стол →'}));
  await expect(page.locator('.center.lobby')).toBeVisible();
  // Three seconds of silence: 8 kHz, mono, 16 bit.
  const wav = Buffer.alloc(44 + 48000);
  wav.write('RIFF'); wav.writeUInt32LE(36 + 48000, 4); wav.write('WAVEfmt ', 8); wav.writeUInt32LE(16, 16);
  wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22); wav.writeUInt32LE(8000, 24); wav.writeUInt32LE(16000, 28);
  wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(48000, 40);
  let said = false;
  await page.route('**/api', async route => {
    const action = route.request().postDataJSON().action;
    if (action === 'ai-voice-poll') {
      const events = said ? [] : [{seq:1, voice:{seat:1, name:'Бот 1', text:'Проверка', wav:wav.toString('base64')}}];
      said = true;
      return route.fulfill({json:{data:{events, last:1}}});
    }
    const response = await route.fetch(), body = await response.json();
    if (action === 'status') { body.data.aiVoice = true; Object.assign(body.data.view, {aiVoiceBots:true, revision:body.data.view.revision + 500}); }
    await route.fulfill({response, json:body});
  });
  const speaker = (which: string) => page.locator(`#app [data-bot-speaker="${which}"]`).first();
  await expect(speaker('1')).toHaveClass(/speaking/);
  await expect(speaker('2')).not.toHaveClass(/speaking/);
  await expect(speaker('1')).not.toHaveClass(/speaking/, {timeout:10_000});
});

test('a pasted Gemini key is checked, saved and given to a model', async ({page}) => {
  // Saving a key needs the secure storage of Windows or Android; CI runs on Linux.
  test.skip(process.platform !== 'win32', 'no secure key storage');
  const checked: string[] = [];
  await page.route('**/api', async route => {
    const body = route.request().postDataJSON();
    if (body.action === 'ai-gemini-check') {
      checked.push(body.secret);
      return route.fulfill({json: body.secret === 'bad' ? {error:'Gemini не принял этот ключ.'} : {data:null}});
    }
    await route.continue();
  });
  await page.goto(url);
  await page.getByRole('button',{name:'Настройки',exact:true}).click();
  await page.getByRole('tab',{name:'ИИ боты',exact:true}).click();
  await page.getByRole('button',{name:'Инструкция для Gemini ключа'}).click();
  const dialog = page.locator('dialog.key-help');
  await expect(dialog.locator('a')).toHaveAttribute('href','https://aistudio.google.com/apikey');
  await dialog.getByLabel('Ключ Gemini').fill('bad');
  await dialog.getByRole('button',{name:'Вставить и проверить'}).click();
  await expect(dialog.getByRole('status')).toContainText('не принял');
  await dialog.getByLabel('Ключ Gemini').fill('AQ.good-test-key');
  await dialog.getByRole('button',{name:'Вставить и проверить'}).click();
  await expect(dialog.getByRole('status')).toContainText('Ключ работает');
  expect(checked).toEqual(['bad','AQ.good-test-key']);
  await dialog.getByRole('button',{name:'Закрыть'}).click();
  await expect(page.locator('[data-ai-model-list] option')).toContainText(['Gemini']);
});

test('the update question tells what is new', async ({page}) => {
  await page.addInitScript(() => { (window as unknown as {PreferansAndroid:unknown}).PreferansAndroid = {getVersionName: () => '2.0.1'}; });
  await page.route('**/api', async route => {
    if (route.request().postDataJSON().action === 'update-check')
      return route.fulfill({json:{data:{state:'available', version:'9.9.9', progress:0, canInstall:false, notes:'- Первое\n- Второе'}}});
    await route.continue();
  });
  await page.goto(url);
  const dialog = page.locator('dialog.app-confirm');
  await expect(dialog.getByRole('heading', {name:'Что нового в версии 9.9.9:'})).toBeVisible();
  await expect(dialog.locator('.whats-new p')).toContainText('Второе');
  await dialog.getByRole('button', {name:'Нет', exact:true}).click();
  await expect(dialog).toHaveCount(0);
});

