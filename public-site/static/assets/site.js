'use strict';

const menu = document.querySelector('.menu');
const bar = document.querySelector('.bar');
menu.hidden = false;
bar.classList.add('enhanced');
function toggle(open) {
  bar.classList.toggle('open', open);
  menu.setAttribute('aria-expanded', String(open));
}
menu.addEventListener('click', () => toggle(!bar.classList.contains('open')));
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && bar.classList.contains('open')) {
    toggle(false);
    menu.focus();
  }
});
document.addEventListener('click', event => {
  if (!bar.contains(event.target) || event.target.closest('a')) toggle(false);
});
bar.addEventListener('focusout', event => {
  if (!bar.contains(event.relatedTarget)) toggle(false);
});

for (const copy of document.querySelectorAll('.copy')) {
  if (!navigator.clipboard?.writeText) break;
  copy.hidden = false;
  const status = document.querySelector('[role="status"]');
  copy.addEventListener('click', async () => {
    const code = copy.previousElementSibling;
    try {
      await navigator.clipboard.writeText(code.textContent);
      status.textContent = 'Pull command copied.';
      copy.dataset.result = 'Copied';
    } catch {
      const range = document.createRange();
      range.selectNodeContents(code);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      status.textContent = 'Command selected. Use the copy menu to copy it.';
      copy.dataset.result = 'Selected';
    }
    setTimeout(() => {
      delete copy.dataset.result;
      status.textContent = '';
    }, 2200);
  });
}
