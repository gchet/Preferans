import {t} from './i18n';

// Keep confirmations inside the app instead of exposing the WebView origin.
export function confirmDialog(message: string, acceptLabel: string, cancelLabel = t('web.confirm.cancel'), acceptClass = 'danger', details?: {title: string; text: string}): Promise<boolean> {
  return new Promise(resolve => {
    const dialog = document.createElement('dialog');
    dialog.className = 'app-confirm';
    dialog.setAttribute('aria-labelledby', 'app-confirm-title');
    dialog.setAttribute('aria-describedby', 'app-confirm-message');
    const title = document.createElement('h2');
    title.id = 'app-confirm-title';
    title.textContent = t('web.confirm.title');
    const text = document.createElement('p');
    text.id = 'app-confirm-message';
    text.textContent = message;
    const actions = document.createElement('div');
    actions.className = 'toolbar';
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.textContent = cancelLabel;
    const accept = document.createElement('button');
    accept.type = 'button';
    accept.className = acceptClass;
    accept.textContent = acceptLabel;
    cancel.onclick = () => dialog.close('cancel');
    accept.onclick = () => dialog.close('accept');
    dialog.addEventListener('cancel', event => {
      event.preventDefault();
      dialog.close('cancel');
    });
    dialog.addEventListener('close', () => {
      const accepted = dialog.returnValue === 'accept';
      dialog.remove();
      resolve(accepted);
    }, {once:true});
    actions.append(cancel, accept);
    dialog.append(title, text);
    if (details) {
      const section = document.createElement('section');
      section.className = 'whats-new';
      const heading = document.createElement('h3');
      heading.textContent = details.title;
      const body = document.createElement('p');
      body.textContent = details.text;
      section.append(heading, body);
      dialog.append(section);
    }
    dialog.append(actions);
    document.body.append(dialog);
    dialog.showModal();
    cancel.focus();
  });
}

// Sorted options (first = default choice) inside the same in-app modal as confirmations.
export function selectDialog(title: string, label: string, options: string[], acceptLabel: string, help?: string): Promise<string | null> {
  return new Promise(resolve => {
    const dialog = document.createElement('dialog');
    dialog.className = 'app-confirm';
    dialog.setAttribute('aria-labelledby', 'app-select-title');
    const heading = document.createElement('h2');
    heading.id = 'app-select-title';
    heading.textContent = title;
    const row = document.createElement('label');
    row.textContent = label;
    const select = document.createElement('select');
    select.id = 'app-select-value';
    select.className = 'app-select-value';
    for (const value of options) {
      const option = document.createElement('option');
      option.value = value;
      option.textContent = value;
      select.append(option);
    }
    row.append(select);
    const actions = document.createElement('div');
    actions.className = 'toolbar';
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.textContent = t('web.confirm.cancel');
    const accept = document.createElement('button');
    accept.type = 'button';
    accept.className = 'primary';
    accept.textContent = acceptLabel;
    cancel.onclick = () => dialog.close('cancel');
    accept.onclick = () => dialog.close('accept');
    dialog.addEventListener('cancel', event => {
      event.preventDefault();
      dialog.close('cancel');
    });
    dialog.addEventListener('close', () => {
      const accepted = dialog.returnValue === 'accept';
      const value = select.value;
      dialog.remove();
      resolve(accepted && value ? value : null);
    }, {once: true});
    actions.append(cancel, accept);
    dialog.append(heading, row);
    if (help) {
      const text = document.createElement('p');
      text.className = 'muted';
      text.textContent = help;
      dialog.append(text);
    }
    dialog.append(actions);
    document.body.append(dialog);
    dialog.showModal();
    select.focus();
  });
}
