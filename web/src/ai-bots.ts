import {networkConfig} from './network-config';
import {t} from './i18n';
import {passwordToggle} from './password-field';
import {confirmDialog} from './confirm-dialog';
import './ai-bots.css';

type RPC=<T=unknown>(action:string,params?:Record<string,unknown>)=>Promise<T>;
interface Model {id:string;alias:string;provider:string;url:string;model:string;keyID:string;maxTokens:number;temperature:number;conversationOnly?:boolean;ttsModel?:string;voiceName?:string}
interface Key {id:string;name:string;hasValue:boolean}
interface BotProfile {name?:string;voice?:string}
interface Settings {reviewResponses?:boolean;conversation?:boolean;models:Model[];keys:Key[];bots?:BotProfile[];timeoutSeconds:number}
interface VoiceOption {id:string;name:string}
interface VoiceOptions {language:string;system:boolean;voices:VoiceOption[]}
interface Bot {name:string;bot:boolean;botModel?:string}
interface RHVoiceControls {enabled:()=>boolean;save:(enabled:boolean)=>Promise<void>}
const GEMINI={provider:'Google AI Studio',url:'https://generativelanguage.googleapis.com/v1beta/openai/chat/completions',model:'gemini-3.5-flash-lite',ttsModel:'gemini-3.8-flash-lite-tts',voiceName:'Kore',maxTokens:500,temperature:0.8};
const esc=(value:unknown)=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]!));
export class AIBotsUI {
  private root:HTMLElement|null=null;
  private settings:Settings={models:[],keys:[],timeoutSeconds:10};
  private selected='';
  private working=false;
  private debugEnabled=false;
  private rhVoicePending:Promise<void>=Promise.resolve();
  constructor(private rpc:RPC,private changed:()=>void,private rhVoice?:RHVoiceControls){}
  async mount(root:HTMLElement,updateURL:string,debugEnabled=false) {
    this.debugEnabled=debugEnabled;this.root=root;root.textContent=t('web.ai.loading');
    try{this.settings=await this.rpc<Settings>('ai-settings');if(this.root!==root||!root.isConnected)return;this.selected=this.settings.models[0]?.id||'';this.paint(updateURL);}catch(error){root.textContent=String(error);}
  }
  setDebug(enabled:boolean){this.debugEnabled=enabled;const input=this.root?.querySelector<HTMLInputElement>("[data-ai-review]");if(input)input.disabled=!enabled;}
  private input(name:string,label:string,value:unknown,type='text',attrs='') {return `<label>${t(`web.ai.${label}`)}<input data-ai-field="${name}" type="${type}" value="${esc(value)}" ${attrs}></label>`;}
  private paint(updateURL:string) {
    const root=this.root!; const model=this.settings.models.find(m=>m.id===this.selected);
    root.innerHTML=`<div class="ai-help"><button type="button" data-ai-voice-help>${t('web.ai.voice_help')}</button><button type="button" data-ai-key-help>${t('web.ai.key_help')}</button></div><label class="check"><input type="checkbox" data-ai-review ${this.settings.reviewResponses?"checked":""} ${this.debugEnabled?"":"disabled"}>${t("web.ai.review-setting")}</label><p class="muted">${t("web.ai.review-help")}</p><div class="update-row"><label class="check"><input type="checkbox" data-ai-conversation ${this.settings.conversation?"checked":""}>${t("web.ai.conversation")}</label><label class="check"><input type="checkbox" data-ai-rhvoice ${this.rhVoice?.enabled()!==false?"checked":""}>${t("web.ai.rhvoice")}</label><button type="button" data-ai-bots>${t("web.ai.bots")}</button></div><p class="muted">${t("web.ai.conversation-help")}</p><p class="muted">${t("web.ai.gemini-warning")}</p><h3>${t('web.ai.title')}</h3><p>${t('web.ai.help')}</p>${this.input('timeout','timeout',this.settings.timeoutSeconds,'number','min="1" max="120" step="1"')}<div class="ai-model-layout"><div class="ai-model-list"><select size="5" data-ai-model-list aria-label="${t('web.ai.models')}">${this.settings.models.map(m=>`<option value="${esc(m.id)}" ${m.id===this.selected?'selected':''}>${esc(m.alias)}</option>`).join('')}</select><div class="toolbar"><button type="button" data-ai="add">${t('web.ai.add')}</button><button type="button" data-ai="gemini">${t('web.ai.gemini-preset')}</button><button type="button" data-ai="delete" ${!model?'disabled':''}>${t('web.ai.delete')}</button></div></div><div class="ai-model-editor">${model?`${this.input('alias','alias',model.alias,'text','maxlength="40"')}${this.input('provider','provider',model.provider)}${this.input('url','url',model.url,'url')}${this.input('model','model',model.model)}<label>${t('web.ai.key')}<select data-ai-field="keyID"><option value="">${t('web.ai.no-key')}</option>${this.settings.keys.map(k=>`<option value="${esc(k.id)}" ${k.id===model.keyID?'selected':''}>${esc(k.name)}</option>`).join('')}</select></label><div class="ai-parameters">${this.input('maxTokens','tokens',model.maxTokens,'number','min="1" max="131072" step="1"')}${this.input('temperature','temperature',model.temperature,'number','min="0" max="2" step="0.05"')}</div><label class="check"><input type="checkbox" data-ai-field="conversationOnly" ${model.conversationOnly?"checked":""}>${t('web.ai.conversation-only')}</label><p class="muted">${t('web.ai.conversation-only-help')}</p><details class="ai-voice-output"><summary>${t('web.ai.tts-advanced')}</summary>${this.input('ttsModel','tts-model',model.ttsModel||'')}${this.input('voiceName','voice-name',model.voiceName||'Kore','text','maxlength="40"')}</details>`:`<p>${t('web.ai.empty')}</p>`}</div></div><details class="ai-keys"><summary>${t('web.ai.keys')}</summary><p>${t('web.ai.key-help')}</p><div class="ai-key-list">${this.settings.keys.map(k=>`<div><span>${esc(k.name)}</span><button type="button" data-ai-key-edit="${esc(k.id)}">${t('web.ai.edit')}</button><button type="button" data-ai-key-delete="${esc(k.id)}">${t('web.ai.delete')}</button></div>`).join('')}</div><input type="hidden" data-ai-key-id><label>${t('web.ai.key-name')}<input data-ai-key-name maxlength="40"></label><label for="ai-key-value">${t('web.ai.key-value')}</label><div class="password-input"><input id="ai-key-value" type="password" autocomplete="new-password" spellcheck="false" placeholder="${t('web.ai.key-placeholder')}">${passwordToggle('ai-key-value')}</div><div class="toolbar"><button type="button" data-ai="key-save">${t('web.ai.key-save')}</button><button type="button" data-ai="key-new">${t('web.ai.key-new')}</button></div></details><details class="ai-transfer"><summary>${t('web.ai.transfer')}</summary><p>${t('web.ai.transfer-help')}</p><button type="button" data-ai="export">${t('web.ai.transfer-create')}</button><p data-ai-code></p><label>${t('web.ai.transfer-address')}<input data-ai-transfer-url value="${esc(updateURL)}" type="url" placeholder="${esc(networkConfig.updateAddressHint)}"></label><label>${t('web.ai.transfer-code')}<input data-ai-transfer-code type="text" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="off" spellcheck="false"></label><button type="button" data-ai="import">${t('web.ai.transfer-import')}</button></details><p data-ai-status role="status"></p>`;
    // Replace the delegated listener when repainting this section.
    root.removeEventListener('click',this.click);root.addEventListener('click',this.click);
    root.querySelector<HTMLButtonElement>('[data-ai-voice-help]')!.onclick = () => showVoiceHelp(/Android/i.test(navigator.userAgent));
    root.querySelector<HTMLButtonElement>('[data-ai-key-help]')!.onclick = () => this.showKeyHelp(updateURL);
    root.querySelector<HTMLButtonElement>('[data-ai-bots]')!.onclick = () => void this.showBots(updateURL);
    root.onchange=event=>{const el=event.target as HTMLInputElement|HTMLSelectElement;if(el.matches('[data-ai-rhvoice]')){this.toggleRHVoice(el as HTMLInputElement);return;}if(el.matches('[data-ai-model-list]')){this.capture();this.selected=el.value;this.paint(updateURL);}};
    root.dataset.updateUrl=updateURL;
  }
  // The key belongs to the person's Google account, so the steps are theirs;
  // the game only checks the pasted key, saves it and sets up the Gemini model.
  private showKeyHelp(updateURL: string) {
    const android = /Android/i.test(navigator.userAgent);
    const url = 'https://aistudio.google.com/apikey';
    const dialog = document.createElement('dialog');
    dialog.className = 'app-confirm voice-help key-help';
    dialog.innerHTML = `<h2>${t('web.ai.key_help')}</h2><ol>${[t('web.ai.key_step1'), t('web.ai.key_step2'), t('web.ai.key_step3')].map(step => `<li>${esc(step)}</li>`).join('')}</ol>`
      + `<p><a href="${url}" ${android ? '' : 'target="_blank" rel="noopener"'}>${url}</a></p>`
      + `<input type="password" autocomplete="off" spellcheck="false" aria-label="${t('web.ai.key_field')}" placeholder="${t('web.ai.key_field')}">`
      + `<p class="muted" role="status"></p><div class="ai-help"><button type="button" class="primary" data-key-check>${t('web.ai.key_check')}</button><button type="button" data-key-close>${t('web.ai.voice_close')}</button></div>`;
    const input = dialog.querySelector('input')!, status = dialog.querySelector('[role="status"]')!;
    const check = dialog.querySelector<HTMLButtonElement>('[data-key-check]')!;
    check.onclick = async () => {
      // Android WebView does not let a page read the clipboard: the field stays for pasting.
      const secret = input.value.trim() || (await navigator.clipboard?.readText().catch(() => ''))?.trim() || '';
      if (!secret) { status.textContent = t('web.ai.key_paste'); input.focus(); return; }
      check.disabled = true;
      status.textContent = t('web.ai.key_checking');
      try {
        await this.rpc('ai-gemini-check', {secret});
        await this.useGeminiKey(secret);
        input.value = '';
        status.textContent = t('web.ai.key_saved');
        this.paint(updateURL);
        this.changed();
      } catch (error) {
        status.textContent = error instanceof Error ? error.message : String(error);
      } finally {
        check.disabled = false;
      }
    };
    dialog.querySelector<HTMLButtonElement>('[data-key-close]')!.onclick = () => dialog.close();
    dialog.onclose = () => dialog.remove();
    document.body.append(dialog);
    dialog.showModal();
  }

  // The checked RHVoice option is saved at once, so the bot dialog already sees its voices.
  private toggleRHVoice(input: HTMLInputElement) {
    const enabled=input.checked;
    const save=async()=>{
      input.disabled=true;
      try{await this.rhVoice?.save(enabled);}
      catch(error){
        if(input.isConnected)input.checked=!enabled;
        const status=this.root?.querySelector('[data-ai-status]');
        if(status)status.textContent=error instanceof Error?error.message:String(error);
      }
      finally{if(input.isConnected)input.disabled=false;}
    };
    this.rhVoicePending=this.rhVoicePending.then(save,save);
  }

  // The language of the voice list follows the interface language and the installed voices.
  private async showBots(updateURL: string) {
    this.capture();
    await this.rhVoicePending;
    let options: VoiceOptions;
    try {
      options = await this.rpc<VoiceOptions>('ai-voices');
    } catch (error) {
      this.root?.querySelector('[data-ai-status]')?.replaceChildren(document.createTextNode(error instanceof Error ? error.message : String(error)));
      return;
    }
    if (!this.root?.isConnected) return;
    const voices = options.voices || [];
    const profiles = [0, 1, 2].map(i => {
      const saved = this.settings.bots?.[i] || {};
      let voice = saved.voice || '';
      // With three or more voices each bot gets its own one by default.
      if (!voice && voices.length >= 3) voice = voices[i]?.id || '';
      return {name: saved.name || '', voice};
    });
    const dialog = document.createElement('dialog');
    dialog.className = 'app-confirm bots-dialog';
    dialog.dataset.voiceLanguage = options.language;
    dialog.innerHTML = `<h2>${t('web.ai.bots_title')}</h2><p class="muted">${esc(t('web.ai.bots_help'))}</p>`
      + profiles.map((profile, i) => {
        const fallback = t('web.bot.name', {p0: String(i + 1)});
        const voiceOptions = `<option value="">${esc(t('web.ai.bot_voice_default'))}</option>`
          + voices.map(v => `<option value="${esc(v.id)}" ${v.id === profile.voice ? 'selected' : ''}>${esc(v.name)}</option>`).join('')
          + (profile.voice && !voices.some(v => v.id === profile.voice)
            ? `<option value="${esc(profile.voice)}" selected>${esc(t('web.ai.bot_voice_unavailable', {p0: profile.voice}))}</option>` : '');
        return `<div class="bot-profile-row"><label>${esc(t('web.ai.bot_name'))} · ${esc(fallback)}<input data-bot-profile-name="${i}" maxlength="24" value="${esc(profile.name)}" placeholder="${esc(fallback)}"></label><label>${esc(t('web.ai.bot_voice'))}<select data-bot-profile-voice="${i}" ${options.system ? '' : 'disabled'}>${voiceOptions}</select></label></div>`;
      }).join('')
      + (options.system ? '' : `<p class="muted">${esc(t('web.ai.bots_no_voice'))}</p>`)
      + `<p class="muted" role="status" data-bots-status></p><div class="ai-help"><button type="button" class="primary" data-bots-save>${t('web.main.text095')}</button><button type="button" data-bots-close>${t('web.ai.voice_close')}</button></div>`;
    const status = dialog.querySelector<HTMLElement>('[data-bots-status]')!;
    const save = dialog.querySelector<HTMLButtonElement>('[data-bots-save]')!;
    save.onclick = async () => {
      save.disabled = true;
      status.textContent = '';
      try {
        this.capture();
        this.settings.bots = profiles.map((_, i) => ({
          name: dialog.querySelector<HTMLInputElement>(`[data-bot-profile-name="${i}"]`)!.value.trim(),
          voice: dialog.querySelector<HTMLSelectElement>(`[data-bot-profile-voice="${i}"]`)!.value,
        }));
        await this.rpc('ai-save', {ai: this.settings});
        this.paint(updateURL);
        this.changed();
        dialog.close();
      } catch (error) {
        status.textContent = error instanceof Error ? error.message : String(error);
      } finally {
        save.disabled = false;
      }
    };
    dialog.querySelector<HTMLButtonElement>('[data-bots-close]')!.onclick = () => dialog.close();
    dialog.onclose = () => dialog.remove();
    document.body.append(dialog);
    dialog.showModal();
  }

  // Saves the checked key and gives it to the Google models that have none, or adds one.
  private async useGeminiKey(secret: string) {
    this.capture();
    const taken = new Set(this.settings.keys.map(k => k.name.toLowerCase()));
    let name = 'Gemini';
    for (let n = 2; taken.has(name.toLowerCase()); n++) name = `Gemini ${n}`;
    const id = await this.rpc<string>('ai-key-save', {id: '', name, secret});
    this.settings.keys = (await this.rpc<Settings>('ai-settings')).keys;
    const working = new Set(this.settings.keys.filter(k => k.hasValue && k.id !== id).map(k => k.id));
    const google = this.settings.models.filter(m => m.url.startsWith('https://generativelanguage.googleapis.com/'));
    for (const model of google) if (!working.has(model.keyID)) model.keyID = id;
    if (!google.some(m => m.keyID === id)) {
      const aliases = new Set(this.settings.models.map(m => m.alias.toLowerCase()));
      let alias = 'Gemini';
      for (let n = 2; aliases.has(alias.toLowerCase()); n++) alias = `Gemini ${n}`;
      const model = {id: crypto.randomUUID(), alias, ...GEMINI, keyID: id, conversationOnly: true};
      this.settings.models.push(model);
      this.selected = model.id;
    }
    await this.rpc('ai-save', {ai: this.settings});
  }

  private capture() {
    const root=this.root;if(!root)return;
    const field=(name:string)=>root.querySelector<HTMLInputElement|HTMLSelectElement>(`[data-ai-field="${name}"]`)?.value;
    this.settings.reviewResponses=!!root.querySelector<HTMLInputElement>("[data-ai-review]")?.checked;
    this.settings.conversation=!!root.querySelector<HTMLInputElement>("[data-ai-conversation]")?.checked;
    this.settings.timeoutSeconds=Number(field('timeout'));
    const model=this.settings.models.find(m=>m.id===this.selected);if(!model)return;
    model.alias=field('alias')?.trim()||'';model.provider=field('provider')?.trim()||'';model.url=field('url')?.trim()||'';model.model=field('model')?.trim()||'';model.keyID=field('keyID')||'';model.maxTokens=Number(field('maxTokens'));model.temperature=Number(field('temperature'));
    model.conversationOnly=!!root.querySelector<HTMLInputElement>('[data-ai-field="conversationOnly"]')?.checked;
    model.ttsModel=field('ttsModel')?.trim()||'';model.voiceName=field('voiceName')?.trim()||'';
  }
  async save(){if(!this.root?.isConnected)return;if(this.working||!this.root.querySelector('[data-ai-field="timeout"]'))throw Error(t('web.ai.loading'));this.capture();await this.rpc('ai-save',{ai:this.settings});}
  private click=(event:Event)=>{
    const button=(event.target as Element).closest<HTMLButtonElement>('button');if(!button||!this.root?.contains(button)||!button.matches('[data-ai],[data-ai-key-edit],[data-ai-key-delete]'))return;
    void this.perform(async()=>{
      const root=this.root!;this.capture();const action=button.dataset.ai;
      if(action==='add'){const blank=this.settings.models.find(m=>!m.alias&&!m.model);if(blank){this.selected=blank.id;this.paint(root.dataset.updateUrl||'');return;}const id=crypto.randomUUID();this.settings.models.push({id,alias:'',provider:'Groq',url:'https://api.groq.com/openai/v1/chat/completions',model:'',keyID:'',maxTokens:500,temperature:0});this.selected=id;this.paint(root.dataset.updateUrl||'');}
      if(action==='gemini'){const same=this.settings.models.find(m=>m.url===GEMINI.url&&m.model===GEMINI.model&&!!m.conversationOnly);if(same){this.selected=same.id;this.paint(root.dataset.updateUrl||'');return;}const id=crypto.randomUUID();this.settings.models.push({id,alias:'Gemini',...GEMINI,keyID:'',conversationOnly:true});this.selected=id;this.paint(root.dataset.updateUrl||'');}
      if(action==='delete'&&await confirmDialog(t('web.ai.delete-model-warning'),t('web.ai.delete'))){this.settings.models=this.settings.models.filter(m=>m.id!==this.selected);this.selected=this.settings.models[0]?.id||'';this.paint(root.dataset.updateUrl||'');}
      if(action==='key-new'){root.querySelector<HTMLInputElement>('[data-ai-key-id]')!.value='';root.querySelector<HTMLInputElement>('[data-ai-key-name]')!.value='';root.querySelector<HTMLInputElement>('#ai-key-value')!.value='';}
      if(button.dataset.aiKeyEdit){const key=this.settings.keys.find(k=>k.id===button.dataset.aiKeyEdit)!;root.querySelector<HTMLInputElement>('[data-ai-key-id]')!.value=key.id;root.querySelector<HTMLInputElement>('[data-ai-key-name]')!.value=key.name;root.querySelector<HTMLInputElement>('#ai-key-value')!.value='';}
      if(button.dataset.aiKeyDelete&&await confirmDialog(t('web.ai.delete-key-warning'),t('web.ai.delete'))){await this.rpc('ai-key-delete',{id:button.dataset.aiKeyDelete});this.settings.keys=(await this.rpc<Settings>('ai-settings')).keys;this.paint(root.dataset.updateUrl||'');}
      if(action==='key-save'){
        const value=root.querySelector<HTMLInputElement>('#ai-key-value')!;
        const id=await this.rpc<string>('ai-key-save',{id:root.querySelector<HTMLInputElement>('[data-ai-key-id]')!.value,name:root.querySelector<HTMLInputElement>('[data-ai-key-name]')!.value,secret:value.value});value.value='';
        this.settings.keys=(await this.rpc<Settings>('ai-settings')).keys;const m=this.settings.models.find(m=>m.id===this.selected);if(m&&!m.keyID)m.keyID=id;this.paint(root.dataset.updateUrl||'');
      }
      if(action==='export'){await this.rpc('ai-save',{ai:this.settings});const code=await this.rpc<string>('ai-transfer-create');root.querySelector('[data-ai-code]')!.textContent=t('web.ai.code-ready',{p0:code});}
      if(action==='import'&&await confirmDialog(t('web.ai.import-warning'),t('web.ai.transfer-import'))){await this.rpc('ai-transfer-import',{name:root.querySelector<HTMLInputElement>('[data-ai-transfer-url]')!.value,code:root.querySelector<HTMLInputElement>('[data-ai-transfer-code]')!.value});this.settings=await this.rpc<Settings>('ai-settings');this.selected=this.settings.models[0]?.id||'';this.paint(root.dataset.updateUrl||'');this.root!.querySelector('[data-ai-status]')!.textContent=t('web.ai.imported');}
    });
  };
  private async perform(action:()=>Promise<void>) {
    if(this.working)return;this.working=true;
    try{await action();this.changed();}catch(error){this.root?.querySelector('[data-ai-status]')?.replaceChildren(document.createTextNode(error instanceof Error?error.message:String(error)));}
    finally{this.working=false;}
  }
  async assignments(root:HTMLElement,players:Bot[],selectedSeat?:number) {
    const settings=await this.rpc<Settings>('ai-settings');if(!root.isConnected)return;
    const label=(m:Model)=>esc(m.alias)+(m.conversationOnly?` ${t('web.ai.conversation-only-short')}`:'');
    root.innerHTML=`<p>${t('web.ai.assignment-help')}</p>${players.map((p,seat)=>p.bot && (selectedSeat===undefined || seat===selectedSeat)?`<label>${esc(p.name)}<select data-bot-seat="${seat}"><option value="">${t('web.ai.local')}</option>${settings.models.map(m=>`<option value="${esc(m.id)}" ${m.id===p.botModel?'selected':''}>${label(m)}</option>`).join('')}</select></label>`:'').join('')}<p data-bot-status role="status"></p>`;
    root.onchange=event=>{const select=event.target as HTMLSelectElement;if(select.dataset.botSeat===undefined)return;select.disabled=true;void this.rpc('ai-assign',{seat:Number(select.dataset.botSeat),modelID:select.value}).then(()=>this.changed()).catch(error=>root.querySelector('[data-bot-status]')!.textContent=String(error)).finally(()=>select.disabled=false);};
  }
}

const rhvoiceList = 'https://github.com/RHVoice/RHVoice/blob/master/doc/en/Binaries.md';
const rhvoicePlay = 'https://play.google.com/store/apps/details?id=com.github.olga_yakovleva.rhvoice.android';

function showVoiceHelp(android: boolean) {
  const dialog = document.createElement('dialog');
  dialog.className = 'app-confirm voice-help';
  const url = android ? rhvoicePlay : rhvoiceList;
  const steps = android
    ? [t('web.ai.voice_android1'), t('web.ai.voice_android2'), t('web.ai.voice_android3'), t('web.ai.voice_restart')]
    : [t('web.ai.voice_windows1'), t('web.ai.voice_windows2'), t('web.ai.voice_windows3'), t('web.ai.voice_restart')];
  // Android opens a link to another site in the browser by itself; a new window is for Windows.
  dialog.innerHTML = `<h2>${t('web.ai.voice_help')}</h2><ol>${steps.map(step => `<li>${esc(step)}</li>`).join('')}</ol>`
    + `<p><a href="${url}" ${android ? '' : 'target="_blank" rel="noopener"'}>${esc(url)}</a></p><button type="button" class="primary">${t('web.ai.voice_close')}</button>`;
  dialog.querySelector('button')!.onclick = () => dialog.close();
  dialog.onclose = () => dialog.remove();
  document.body.append(dialog);
  dialog.showModal();
}
