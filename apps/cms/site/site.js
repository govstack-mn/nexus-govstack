// The page can be read and used without this: it puts tabs in place of sections
// one after the other, and buttons beside a slider that can be moved by hand.
import './look/head.js';

for (const box of document.querySelectorAll('.tabbed')) {
  const panels = [...box.children];
  const list = document.createElement('div');
  list.className = 'tab-list';
  list.setAttribute('role', 'tablist');
  const tabs = panels.map((panel, i) => {
    const tab = document.createElement('button');
    tab.type = 'button';
    tab.setAttribute('role', 'tab');
    tab.textContent = panel.dataset.title;
    panel.id ||= `${box.parentElement.id}-${i}`;
    tab.id = `${panel.id}-tab`;
    tab.setAttribute('aria-controls', panel.id);
    panel.setAttribute('role', 'tabpanel');
    panel.setAttribute('aria-labelledby', tab.id);
    panel.tabIndex = 0;
    panel.querySelector('.tab-title').hidden = true;
    tab.addEventListener('click', () => choose(i));
    return tab;
  });
  const choose = (n, focus) => {
    tabs.forEach((tab, i) => {
      tab.setAttribute('aria-selected', i === n);
      tab.tabIndex = i === n ? 0 : -1;
      panels[i].hidden = i !== n;
    });
    if (focus) tabs[n].focus();
  };
  list.addEventListener('keydown', (event) => {
    const now = tabs.indexOf(document.activeElement);
    const to = { ArrowRight: now + 1, ArrowLeft: now - 1, Home: 0, End: tabs.length - 1 }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    choose((to + tabs.length) % tabs.length, true);
  });
  list.append(...tabs);
  box.prepend(list);
  const wanted = panels.findIndex((p) => location.hash.length > 1 && p.querySelector(`#${CSS.escape(location.hash.slice(1))}`));
  if (tabs.length) choose(Math.max(0, wanted));
}

for (const slides of document.querySelectorAll('.slides')) {
  if (slides.children.length < 2) continue;
  const buttons = document.createElement('p');
  buttons.className = 'slide-buttons';
  for (const [text, way] of [
    [slides.dataset.previous, -1],
    [slides.dataset.next, 1],
  ]) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'quiet';
    b.textContent = text;
    b.addEventListener('click', () => {
      const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
      slides.scrollBy({ left: way * slides.clientWidth, behavior: calm ? 'auto' : 'smooth' });
    });
    buttons.append(b);
  }
  slides.after(buttons);
}
// On a phone the list of the section is closed at first.
if (matchMedia('(max-width: 60rem)').matches) document.querySelectorAll('.section details').forEach((d) => (d.open = false));
