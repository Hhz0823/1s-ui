const capacity = document.querySelector('#capacity');
const topology = document.querySelector('#topology');
capacity.hidden = false;
capacity.addEventListener('click', () => {
  const full = topology.classList.toggle('at-capacity');
  capacity.setAttribute('aria-pressed', String(full));
  document.querySelector('#selected').textContent = full ? '当前使用中转 B' : '当前使用中转 A';
});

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
function followSystem() { setPreview(systemMode.matches); }
followSystem();
segments.hidden = false;
systemMode.addEventListener('change', followSystem);
segments.addEventListener('click', event => {
  const button = event.target.closest('[data-mode]');
  if (!button) return;
  systemMode.removeEventListener('change', followSystem);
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
