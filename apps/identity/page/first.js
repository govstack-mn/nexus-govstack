// Before the page is drawn: light or dark, as the person chose in this browser,
// or as the device is. The e-ID dialog reads the same data-theme.
const KEPT = 'identity.theme';
const root = document.documentElement;
const device = matchMedia('(prefers-color-scheme: dark)');
let chosen = null;
try {
  chosen = localStorage.getItem(KEPT);
} catch {
  // Storage may be off; then it is as the device is.
}
const draw = () => {
  root.dataset.theme = chosen === 'light' || chosen === 'dark' ? chosen : device.matches ? 'dark' : 'light';
};
root.dataset.js = '';
draw();
device.addEventListener('change', draw);
addEventListener('DOMContentLoaded', () => {
  const button = document.getElementById('scheme');
  if (!button) return;
  button.hidden = false;
  button.addEventListener('click', () => {
    chosen = root.dataset.theme === 'dark' ? 'light' : 'dark';
    draw();
    try {
      localStorage.setItem(KEPT, chosen);
    } catch {
      // It holds for this page.
    }
  });
});
