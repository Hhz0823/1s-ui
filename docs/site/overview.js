const nodeView = document.querySelector('#node-view');
const nodeTable = document.querySelector('#fleet-table');
nodeView.hidden = false;
nodeView.addEventListener('click', () => {
  const showAgent = nodeTable.classList.toggle('show-agent');
  nodeView.setAttribute('aria-pressed', String(showAgent));
});

const capacity = document.querySelector('#capacity');
const topology = document.querySelector('#topology');
capacity.hidden = false;
capacity.addEventListener('click', () => {
  const full = topology.classList.toggle('at-capacity');
  capacity.setAttribute('aria-pressed', String(full));
  document.querySelector('#selected').textContent = full ? '当前使用中转 B' : '当前使用中转 A';
});

const views = [...document.querySelectorAll('.views a')];
const theme = document.querySelector('#theme');
const mobile = document.querySelector('#mobile-view');
const narrow = window.matchMedia('(max-width: 660px)');
const screenshot = document.querySelector('.stage img');
const openImage = document.querySelector('#open-image');
const caption = document.querySelector('.stage figcaption');
let active = views[0];
let usePhone = narrow.matches;

function showView(view) {
  active = view;
  const dark = theme.getAttribute('aria-pressed') === 'true';
  const phone = usePhone && (dark ? view.dataset.phoneDark : view.dataset.phone);
  const src = phone || (dark ? view.dataset.dark : view.href);
  for (const link of views) link.setAttribute('aria-current', String(link === view));
  mobile.hidden = !view.dataset.phone;
  mobile.setAttribute('aria-pressed', String(!!phone));
  mobile.title = phone ? '切换电脑视图' : '切换手机视图';
  mobile.querySelector('use').setAttribute('href', phone ? '#desktop-icon' : '#mobile-icon');
  openImage.href = document.querySelector('#expand').href = src;
  screenshot.src = src;
  screenshot.alt = view.textContent + (phone ? '手机版' : '') + '，' + view.dataset.caption;
  caption.textContent = view.dataset.caption;
}

document.querySelector('.stage source').remove();
narrow.addEventListener('change', () => {
  usePhone = narrow.matches;
  showView(active);
});
mobile.addEventListener('click', () => {
  usePhone = !usePhone;
  showView(active);
});
for (const view of views) {
  view.addEventListener('click', event => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    showView(view);
  });
}

const segments = document.querySelector('.segments');
const darkShot = document.querySelector('#dark-shot');
const systemMode = window.matchMedia('(prefers-color-scheme: dark)');
function setPreview(dark) {
  darkShot.media = dark ? 'all' : 'not all';
  document.querySelector('#full-preview').href = dark ? darkShot.srcset : document.querySelector('.screenshot img').src;
  for (const button of segments.querySelectorAll('button')) {
    button.setAttribute('aria-pressed', String((button.dataset.mode === 'dark') === dark));
  }
}
let previewPinned = false;
segments.hidden = false;
segments.addEventListener('click', event => {
  const button = event.target.closest('[data-mode]');
  if (!button) return;
  previewPinned = true;
  setPreview(button.dataset.mode === 'dark');
});

const copy = document.querySelector('#copy');
const command = document.querySelector('#command');
const copyStatus = document.querySelector('#copy-status');
if (navigator.clipboard) copy.hidden = false;
let resetCopy;
copy.addEventListener('click', async () => {
  clearTimeout(resetCopy);
  try {
    await navigator.clipboard.writeText(command.textContent);
    copy.querySelector('span').textContent = '已复制';
    copyStatus.textContent = '安装命令已复制';
  } catch {
    const selection = window.getSelection();
    selection.selectAllChildren(command);
    copy.querySelector('span').textContent = '请手动复制';
    copyStatus.textContent = '安装命令已选中，请手动复制';
  }
  resetCopy = setTimeout(() => {
    copy.querySelector('span').textContent = '复制命令';
    copyStatus.textContent = '';
  }, 2200);
});

const root = document.documentElement;
function setTheme(value) {
  if (value) root.dataset.theme = value;
  const dark = value ? value === 'dark' : systemMode.matches;
  if (!previewPinned) setPreview(dark);
  theme.setAttribute('aria-pressed', String(dark));
  showView(active);
  theme.querySelector('use').setAttribute('href', dark ? '#moon-icon' : '#sun-icon');
}
let savedTheme;
try { savedTheme = localStorage.getItem('pages-theme'); } catch {}
setTheme(['light', 'dark'].includes(savedTheme) ? savedTheme : null);
theme.hidden = false;
theme.addEventListener('click', () => {
  const next = theme.getAttribute('aria-pressed') === 'true' ? 'light' : 'dark';
  setTheme(next);
  try { localStorage.setItem('pages-theme', next); } catch {}
});
systemMode.addEventListener('change', () => setTheme(root.dataset.theme));

const opener = document.querySelector('#open-search');
const dialog = document.querySelector('#search-dialog');
const input = document.querySelector('#search-input');
const results = document.querySelector('#search-results');
const entries = [...document.querySelectorAll('.cards a, .release, .install-links a, .platforms a, .nav-links a, .views a')]
  .map(link => ({ title: (link.querySelector('h3, strong') || link).textContent.trim(),
    text: (link.textContent + (link.dataset.caption || '')).toLocaleLowerCase(),
    href: link.dataset.caption ? '#preview' : link.getAttribute('href'), view: link.dataset.caption && link }));
function filterResults() {
  const query = input.value.trim().toLocaleLowerCase();
  results.replaceChildren();
  const matches = entries.filter(item => item.text.includes(query));
  const titleMatch = item => item.title.toLocaleLowerCase().includes(query);
  matches.sort((a, b) => Number(titleMatch(b)) - Number(titleMatch(a)));
  for (const entry of matches) {
    const link = document.createElement('a');
    link.textContent = entry.title;
    link.href = entry.href;
    if (entry.view) link.addEventListener('click', () => showView(entry.view));
    const row = document.createElement('li');
    row.append(link);
    results.append(row);
  }
  document.querySelector('#search-empty').hidden = results.childElementCount > 0;
}
function openSearch() {
  if (dialog.open) return;
  input.value = '';
  filterResults();
  dialog.showModal();
  input.focus();
}
opener.querySelector('kbd').textContent = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';
opener.hidden = false;
opener.addEventListener('click', openSearch);
document.addEventListener('keydown', event => {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault();
    openSearch();
  }
});
input.addEventListener('input', filterResults);
input.addEventListener('keydown', event => {
  if (event.key === 'Escape' && !event.isComposing) {
    event.preventDefault();
    dialog.close();
  }
  if (event.key === 'Enter' && !event.isComposing) results.querySelector('a')?.click();
});
document.querySelector('#close-search').addEventListener('click', () => dialog.close());
results.addEventListener('click', event => { if (event.target.closest('a')) dialog.close(); });
