// Захват коротких голосовых реплик игрока для реакции ИИ-ботов.
// Звук не сохраняется: короткий WAV уходит только на устройство ведущего
// (своего или через игровой канал) и оттуда — в разговорную модель.
const TARGET_RATE = 16000;
const SPEECH_ON = 0.018;
const SPEECH_OFF = 0.008;
const PRE_SECONDS = 0.4;
const SILENCE_SECONDS = 0.7;
const MAX_SECONDS = 8;
const MIN_VOICED_SECONDS = 0.3; // loud blocks only: a click or a cough is shorter

function wavHeader(dataLen: number): Uint8Array {
  const h = new Uint8Array(44);
  const v = new DataView(h.buffer);
  const tag = (off: number, s: string) => { for (let i = 0; i < s.length; i++) h[off + i] = s.charCodeAt(i); };
  tag(0, 'RIFF'); v.setUint32(4, 36 + dataLen, true); tag(8, 'WAVE');
  tag(12, 'fmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true);
  v.setUint32(24, TARGET_RATE, true); v.setUint32(28, TARGET_RATE * 2, true);
  v.setUint16(32, 2, true); v.setUint16(34, 16, true);
  tag(36, 'data'); v.setUint32(40, dataLen, true);
  return h;
}

// Пересэмплирует моно-запись в 16 кГц, 16 бит, и добавляет WAV-заголовок.
export function encodeRemarkWav(samples: Float32Array, sampleRate: number): Uint8Array {
  const ratio = sampleRate / TARGET_RATE;
  const outLen = Math.max(1, Math.floor(samples.length / ratio));
  const wav = new Uint8Array(44 + outLen * 2);
  wav.set(wavHeader(outLen * 2), 0);
  const view = new DataView(wav.buffer);
  for (let i = 0; i < outLen; i++) {
    const pos = i * ratio;
    const i0 = Math.floor(pos);
    const frac = pos - i0;
    const a = samples[Math.min(i0, samples.length - 1)] || 0;
    const b = samples[Math.min(i0 + 1, samples.length - 1)] || 0;
    const x = Math.max(-1, Math.min(1, a + (b - a) * frac));
    view.setInt16(44 + i * 2, x < 0 ? x * 32768 : x * 32767, true);
  }
  return wav;
}

export function bytesToBase64(bytes: Uint8Array): string {
  let out = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    const part = bytes.subarray(i, i + chunk);
    let s = '';
    for (let j = 0; j < part.length; j++) s += String.fromCharCode(part[j]);
    out += s;
  }
  return btoa(out);
}

// Слушает микрофон через WebAudio и отдаёт готовый WAV после короткой паузы.
// Пока бот говорит (suppressed), запись сбрасывается, чтобы бот не реагировал на сам себя.
export class RemarkCapture {
  private src?: MediaStreamAudioSourceNode;
  private proc?: ScriptProcessorNode;
  private sink?: GainNode;
  private pre: Float32Array[] = [];
  private preSamples = 0;
  private frames: Float32Array[] = [];
  private frameSamples = 0;
  private active = false;
  private onset = 0;
  private silence = 0;
  private voiced = 0;

  constructor(
    private ctx: AudioContext,
    private onWav: (wav: Uint8Array) => void,
    private suppressed: () => boolean,
    private log: (message: string) => void,
  ) {}

  start(stream: MediaStream) {
    this.stop();
    try {
      this.src = this.ctx.createMediaStreamSource(stream);
      this.proc = this.ctx.createScriptProcessor(4096, 1, 1);
      this.sink = this.ctx.createGain();
      this.sink.gain.value = 0;
      this.proc.onaudioprocess = e => this.process(e.inputBuffer.getChannelData(0));
      this.src.connect(this.proc);
      this.proc.connect(this.sink);
      this.sink.connect(this.ctx.destination);
    } catch (e) {
      this.stop();
      this.log(`реплики ИИ: запись голоса недоступна: ${e instanceof Error ? e.message : String(e)}`);
    }
  }

  stop() {
    if (this.proc) { this.proc.onaudioprocess = null; try { this.proc.disconnect(); } catch { /* уже отключён */ } }
    if (this.src) { try { this.src.disconnect(); } catch { /* уже отключён */ } }
    if (this.sink) { try { this.sink.disconnect(); } catch { /* уже отключён */ } }
    this.src = undefined; this.proc = undefined; this.sink = undefined;
    this.reset();
  }

  private reset() {
    this.pre = []; this.preSamples = 0;
    this.frames = []; this.frameSamples = 0;
    this.active = false; this.onset = 0; this.silence = 0; this.voiced = 0;
  }

  private process(input: Float32Array) {
    if (!this.src || !this.proc || input.length === 0) return;
    const sr = this.ctx.sampleRate || 48000;
    if (this.suppressed()) { this.reset(); return; }
    let sum = 0;
    for (let i = 0; i < input.length; i++) sum += input[i] * input[i];
    const rms = Math.sqrt(sum / input.length);
    const chunk = new Float32Array(input);
    if (!this.active) {
      this.pre.push(chunk);
      this.preSamples += chunk.length;
      const maxPre = Math.floor(sr * PRE_SECONDS);
      while (this.preSamples > maxPre && this.pre.length > 1) this.preSamples -= this.pre.shift()!.length;
      if (rms >= SPEECH_ON) this.onset++; else this.onset = 0;
      if (this.onset >= 2) {
        this.active = true;
        this.frames = this.pre.slice();
        this.frameSamples = this.preSamples;
        this.voiced = chunk.length * this.onset;
        this.pre = []; this.preSamples = 0;
        this.silence = 0; this.onset = 0;
      }
      return;
    }
    this.frames.push(chunk);
    this.frameSamples += chunk.length;
    if (rms < SPEECH_OFF) this.silence += chunk.length; else this.silence = 0;
    if (rms >= SPEECH_ON) this.voiced += chunk.length;
    if (this.silence >= sr * SILENCE_SECONDS || this.frameSamples >= sr * MAX_SECONDS) this.finish(sr);
  }

  private finish(sr: number) {
    const frames = this.frames;
    const total = this.frameSamples;
    const voiced = this.voiced;
    this.reset();
    if (voiced < sr * MIN_VOICED_SECONDS) return;
    const samples = new Float32Array(total);
    let offset = 0;
    for (const frame of frames) { samples.set(frame, offset); offset += frame.length; }
    try {
      const wav = encodeRemarkWav(samples, sr);
      if (wav.length > 44) this.onWav(wav);
    } catch (e) {
      this.log(`реплики ИИ: не удалось подготовить голос: ${e instanceof Error ? e.message : String(e)}`);
    }
  }
}
