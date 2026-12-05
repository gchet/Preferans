import {defineConfig} from 'vite';
import {readFileSync, existsSync, writeFileSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
const path = new URL('../config/local/build.json', import.meta.url);
const network = existsSync(path) ? JSON.parse(readFileSync(path, 'utf8')) : {};
// Release comment: the subject of the release commit without the "Версия X.Y.Z:" prefix (or PREFERANS_NOTES).
function releaseNotes(): string {
  if (process.env.PREFERANS_NOTES !== undefined) return process.env.PREFERANS_NOTES.trim();
  try {
    const subject = execFileSync('git', ['log', '-1', '--format=%s'], {encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore']}).trim();
    const match = /^Версия\s+\d+(?:\.\d+)*(?:-[0-9A-Za-z.-]+)?\s*:\s*(.+)$/u.exec(subject);
    return match ? match[1].trim() : '';
  } catch { return ''; }
}
export default defineConfig({
  define: {__BUILD_NETWORK__: JSON.stringify(network), __APP_VERSION__: JSON.stringify(process.env.PREFERANS_VERSION || 'dev'), __RELEASE_NOTES__: JSON.stringify(releaseNotes())},
  plugins: [{name:'keep-web-directory',closeBundle(){writeFileSync('dist/.gitkeep','');}}],
});