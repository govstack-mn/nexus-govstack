// What moves on the portal: the rings at the head of a page, and a small scene
// beside a service or a step. It has the form of the front page of the
// installation's sites. One button stops all of it; it starts stopped for those
// who asked for less motion, and nothing moves where nobody looks. The pages
// allow no styles inside the markup, so what a scene looks like is in motion.css.
import { h } from './dom.js';
import { readLanguage, words } from './words.js';

const w = words(readLanguage());
const kept = (() => {
  try {
    return localStorage.getItem('motion');
  } catch {
    return null; // the browser keeps nothing
  }
})();
let stopped = kept ? kept === 'off' : matchMedia('(prefers-reduced-motion: reduce)').matches;

// A scene lasts so many seconds on a sheet of 240 by 132. It ends on the
// picture that says it all, and that one stands while the scene waits.
const LASTS = 5;
const drawing = (className, viewBox, inside) => {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', viewBox);
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('class', className);
  svg.innerHTML = inside;
  return svg;
};

// The words scenes are written in. A frame is [second, value].
const anim = (tag, given) => {
  const frames = [...given];
  if (frames[0][0] > 0) frames.unshift([0, frames[0][1]]);
  if (frames.at(-1)[0] < LASTS) frames.push([LASTS, frames.at(-1)[1]]);
  const list = (of) => frames.map(of).join(';');
  const splines = frames.slice(1).map(() => '.4 0 .2 1');
  return `<${tag} dur="${LASTS}s" fill="freeze" calcMode="spline" values="${list((f) => f[1])}" keyTimes="${list((f) => +(f[0] / LASTS).toFixed(3))}" keySplines="${splines.join(';')}"/>`;
};
const attr = (name, frames) => anim(`animate attributeName="${name}"`, frames);
const at = (x, y, what, scale = 1) => `<g transform="translate(${x} ${y}) scale(${scale})">${what}</g>`;
const from = (a, what, b = LASTS) => {
  const frames = [[a, 0], [a + 0.25, 1], ...(b < LASTS ? [[b - 0.2, 1], [b, 0]] : [])]; // prettier-ignore
  return `<g opacity="${frames.at(-1)[1]}">${what}${attr('opacity', frames)}</g>`;
};
const go = (frames, what) => {
  const places = frames.map(([a, x, y]) => [a, `${x} ${y}`]);
  return `<g transform="translate(${places.at(-1)[1]})">${what}${anim('animateTransform attributeName="transform" type="translate"', places)}</g>`;
};
const run = (frames, what) => from(frames[0][0], go(frames, what), frames.at(-1)[0]);
const p = (kind, d) => `<path class="${kind}" d="${d}"/>`;
const line = (d, a, b = a + 0.6, kind = 'l') =>
  `<path class="${kind}" pathLength="1" stroke-dasharray="1" d="${d}">${attr('stroke-dashoffset', [[a, 1], [b, 0]])}</path>`; // prettier-ignore
// One corner is square, as on everything of this look.
const pin = (x, y, r = 7) =>
  `M${-x / 2 + r} ${-y / 2}H${x / 2 - r}a${r} ${r} 0 0 1 ${r} ${r}V${y / 2 - r}a${r} ${r} 0 0 1 ${-r} ${r}H${-x / 2 + 2}a2 2 0 0 1-2-2V${-y / 2 + r}a${r} ${r} 0 0 1 ${r} ${-r}z`;
const card = (x, y, kind = 'f') => p(kind, pin(x, y));
const text = (s, size, y = 0) => `<text class="t" y="${y}" font-size="${size}">${s}</text>`;
const yes = (r = 10) => `<circle class="g" r="${r}"/>${p('w', `M${-r * 0.42} ${r * 0.05}l${r * 0.3} ${r * 0.32} ${r * 0.55}${-r * 0.64}`)}`;
const ball = (inside = '') => `<circle class="y" r="10"/>${inside}`;
const tick = p('k', 'M-4 .5l3 3 5.5-6.5');
const man = (kind = 'b') => `<circle class="${kind}" cy="-9" r="8"/>${p(kind, 'M-14 15a14 13 0 0 1 28 0z')}`;
const house = p('b', 'M-24-8 0-23 24-8zM-22 15H22V20H-22z') + p('l', 'M-15-4V12M-5-4V12M5-4V12M15-4V12');
const registry = p('b', 'M-21-18V18a21 6 0 0 0 42 0V-18') + '<ellipse class="b e" cy="-18" rx="21" ry="6"/>';
const phone = '<rect class="f" x="-22" y="-42" width="44" height="84" rx="8"/>' + p('m', 'M-6-35H6');
const envelope = '<rect class="f" x="-15" y="-10" width="30" height="20" rx="3"/>' + p('l', 'M-13-8 0 2 13-8');
const lens = '<circle class="n lens" r="13"/>' + p('n', 'M9 9 19 19');
const lock = p('l', 'M-6-3V-8a6 6 0 0 1 12 0V-3') + '<rect class="b" x="-10" y="-3" width="20" height="15" rx="3"/>';
const pen = p('b', 'M0 6 4-6 16-18 22-12 10 0z');
const car =
  p('b', 'M-27 8v-9q0-4 4-5l7-2 7-9q2-2 5-2h11q3 0 5 2l6 9 6 2q3 1 3 5v9z') +
  p('c', 'M-10-8l5-6.500h5V-8zM4-14.500h6L14.500-8H4z') +
  '<circle class="wheel" cx="-15" cy="8" r="6"/><circle class="wheel" cx="15" cy="8" r="6"/>';
const place = p('y', 'M0 28C-14 8-20 2-20-9a20 20 0 0 1 40 0C20 2 14 8 0 28z') + '<circle class="c" cy="-9" r="7"/>';
const rows = (n, x, gap) => Array.from({ length: n }, (_, i) => p('q', `M${-x / 2} ${(i - (n - 1) / 2) * gap}h${i % 2 ? x * 0.65 : x}`)).join('');
const seal = '<circle class="y" r="11"/>' + tick;

const scenes = {
  // Two people sign one contract, and the car goes over to the other.
  vehicle: () =>
    p('q', 'M20 112H220') +
    at(44, 50, man()) +
    at(196, 50, man('mid')) +
    at(120, 44, card(64, 62)) +
    at(120, 30, rows(2, 40, 10)) +
    line('M94 52q7-9 13 0t13 0', 0.4, 1.2, 'yl') +
    line('M122 68q7-9 12 0t12 0', 1.5, 2.3, 'yl') +
    from(2.4, at(152, 16, yes())) +
    go([[2.6, 44, 98], [4.2, 196, 98]], car), // prettier-ignore
  // An office asks a registry over a closed road, and gets an answer.
  data: () =>
    p('tube', 'M72 66H164') +
    at(44, 66, registry, 1.15) +
    at(198, 68, house) +
    run(
      [
        [0.3, 162, 66],
        [1.6, 76, 66],
      ],
      ball(text('?', 13, 4.5)),
    ) + // prettier-ignore
    run(
      [
        [2, 76, 66],
        [3.4, 162, 66],
      ],
      ball(tick),
    ) + // prettier-ignore
    from(3.5, at(118, 65, lock)) +
    from(3.7, at(222, 38, yes())),
  // What is written goes in, and an answer in writing comes back.
  complaint: () =>
    p('d', 'M72 50H164M164 88H72') +
    at(42, 72, man(), 1.4) +
    at(200, 68, house) +
    run(
      [
        [0.4, 76, 50],
        [1.8, 160, 50],
      ],
      envelope,
    ) + // prettier-ignore
    go(
      [
        [2.4, 160, 88],
        [3.8, 96, 88],
      ],
      envelope,
    ) + // prettier-ignore
    from(4, at(112, 76, yes(8))),
  // People come together on a square, once it is allowed.
  event: () =>
    p('q', 'M20 112H220') +
    at(120, 74, p('b', 'M-46-6 0-38 46-6zM-40-2H-32V38H-40zM32-2H40V38H32z') + p('l', 'M0-38V-54') + p('y', 'M2-55 20-49 2-43z')) +
    [[16, 58], [224, 182], [6, 32], [234, 208], [120, 120]] // prettier-ignore
      .map(([a, b], i) =>
        go(
          [
            [0.4 + i * 0.35, a, i === 4 ? 150 : 98],
            [1.6 + i * 0.35, b, 98],
          ],
          at(0, 0, man(i % 2 ? 'mid' : 'b'), 0.8),
        ),
      ) // prettier-ignore
      .join('') +
    from(3.5, at(186, 34, yes(13))),
  // The place on the map becomes a paper.
  address: () =>
    at(68, 72, card(96, 88)) +
    p('q', 'M24 92H112M50 32V112M86 32V72H112') +
    go(
      [
        [0.3, 68, 0],
        [1.2, 68, 60],
      ],
      place,
    ) + // prettier-ignore
    p('d', 'M122 66H142') +
    at(182, 66, card(66, 92)) +
    line('M162 42H202', 1.5) +
    line('M162 58H190', 1.9, 2.5, 'q') +
    line('M162 74H202', 2.3, 2.9, 'q') +
    from(3.2, at(198, 96, seal)),
  // Any other service: a form is filled in and answered.
  paper: () =>
    at(120, 66, card(104, 104)) +
    [34, 54, 74].map((y, i) => at(120, y, card(80, 13, 'dash')) + from(0.5 + i * 0.6, at(120, y, card(80, 13, 'b')))).join('') +
    line('M84 100q8-10 14 0t14 0', 2.4, 3.1, 'yl') +
    from(3.4, at(168, 24, yes(13))),
  find: () =>
    [26, 52, 78, 104].map((y, i) => at(112, y, card(140, 18, i === 2 ? 'b' : 's'))).join('') +
    go(
      [
        [0.3, 60, 26],
        [1.2, 150, 52],
        [2.4, 176, 78],
      ],
      lens,
    ) + // prettier-ignore
    from(2.8, at(62, 78, `<circle class="c" r="6"/>`)),
  signIn: () =>
    at(82, 66, phone, 1.2) +
    [0, 1, 2, 3].map((i) => at(67 + i * 10, 54, '<circle class="s" r="3.500"/>' + from(0.4 + i * 0.4, '<circle class="b" r="3.500"/>'))).join('') +
    from(2.2, at(82, 86, yes(13))) +
    p('d', 'M116 66H150') +
    run(
      [
        [2.5, 116, 66],
        [3.3, 150, 66],
      ],
      ball(),
    ) + // prettier-ignore
    at(182, 68, man(), 1.5) +
    from(3.4, at(206, 40, yes())),
  fill: () =>
    at(104, 66, card(112, 100)) +
    line('M62 38H120', 0.3, 1) +
    line('M62 58H146', 1.1, 1.8) +
    line('M62 78H106', 1.9, 2.5) +
    go([[0.3, 64, 36], [1, 122, 36], [1.1, 64, 56], [1.8, 148, 56], [1.9, 64, 76], [2.5, 108, 76]], pen) + // prettier-ignore
    from(2.9, go([[2.9, 150, 98], [4, 202, 34]], envelope)), // prettier-ignore
  answer: () =>
    at(70, 66, phone, 1.2) +
    from(0.4, at(70, 66, yes(13))) +
    p('d', 'M104 66H132') +
    go([[1.2, 70, 200], [1.3, 180, 170], [2.4, 180, 66]], card(82, 92) + at(0, -18, rows(3, 50, 12)) + at(22, 26, seal)), // prettier-ignore
  // The code of a certificate is looked at. No tick: whether it is real, only the answer says.
  verify: () =>
    at(104, 66, card(112, 100)) +
    at(92, 42, rows(3, 64, 12)) +
    at(104, 96, text('XXXX-XXXX', 13)) +
    go([[0.3, 70, 36], [1.4, 130, 54], [2.6, 72, 92], [4, 150, 92]], lens), // prettier-ignore
};

export const scene = (name) => drawing('scene', '0 0 240 132', scenes[name]());

// The portal draws any service. What its key names decides the scene.
const kinds = [
  [/vehicle|car\b/, 'vehicle'],
  [/data|registry/, 'data'],
  [/complain|appeal/, 'complaint'],
  [/event/, 'event'],
  [/address/, 'address'],
];
export const sceneOf = (key) => scene(kinds.find(([is]) => is.test(key))?.[1] || 'paper');

const marks = [
  'M4 16v-4l2-5h12l2 5v4zM4 12h16M7 16v2.500M17 16v2.500',
  'M3 6h18v12H3zM3 7l9 7 9-7',
  'M5 3h14v18H5zM9 12l2 2 4-5',
  'M12 21c-5-6-7-8.500-7-11a7 7 0 0 1 14 0c0 2.500-2 5-7 11zM12 12a2 2 0 1 0 0-4 2 2 0 0 0 0 4z',
  'M4 6h16v14H4zM4 10h16M8 4v4M16 4v4',
  'M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM3 19a6 6 0 0 1 12 0M16 11a3 3 0 0 0 0-6M18 19h3a6 6 0 0 0-4-5.600',
  'M4 11l8-7 8 7v9H4zM10 20v-6h4v6',
  'M4 20l1-5L16 4l4 4L9 19zM13 7l4 4',
];
// rings is the head of a page: the yellow one swings. On the front page what
// people come for goes round the phone they do it with.
export function rings(front) {
  const spin = (how, seconds) => `<animateTransform attributeName="transform" type="rotate" ${how} dur="${seconds}s" repeatCount="indefinite"/>`;
  const round = marks.map((d, i) => {
    const a = (i * Math.PI) / 4;
    const mark = `<circle r="25" fill="#fff"/><path class="mark" transform="scale(1.15) translate(-12 -12)" d="${d}"/>${spin('from="0" to="-360"', 90)}`;
    return `<g transform="translate(${(262 * Math.cos(a)).toFixed(2)} ${(262 * Math.sin(a)).toFixed(2)})"><g>${mark}</g></g>`;
  });
  return drawing(
    `rings${front ? ' front' : ''}`,
    '0 0 640 320',
    `<g transform="translate(400 300)" fill="none">
      <circle r="262" stroke="#134ce8" stroke-width="54"/><circle r="165" stroke="#1f58f2" stroke-width="46"/>
      <g><path d="M-165 0a165 165 0 0 1 165-165" stroke="#ffc21a" stroke-width="46"/>${spin('values="0;90;0" keyTimes="0;.5;1" calcMode="spline" keySplines=".45 0 .55 1;.45 0 .55 1"', 24)}</g>
      <circle r="90" fill="#1f58f2"/>
      ${front ? `<g>${round.join('')}${spin('from="0" to="360"', 90)}</g><g transform="translate(0 -76) scale(1.1)"><rect x="-24" y="-42" width="48" height="84" rx="8" fill="#fff"/><path class="mark" d="M-6-35H6"/><circle r="14" fill="#ffc21a"/><path class="done" d="M-6 .5l4.500 4.500 8-9.500"/></g>` : ''}
    </g>`,
  );
}

let playing = []; // what the page that is open has to do when motion stops, starts, or it is left
const each = (what) => playing.forEach((one) => one[what]());
const runs = () => !stopped && !document.hidden;

// swing moves the rings while they are seen.
function swing(svg) {
  let seen = false;
  const turn = () => svg[seen && runs() ? 'unpauseAnimations' : 'pauseAnimations']();
  const eye = new IntersectionObserver((e) => {
    seen = e.at(-1).isIntersecting;
    turn();
  });
  eye.observe(svg);
  turn();
  return { turn, end: () => eye.disconnect() };
}

// inTurn plays the scenes of a page one after another, only those that are
// seen; the one under the pointer, at once.
function inTurn(list) {
  const near = new Set();
  let now = null;
  let timer = 0;
  const rest = () => {
    clearTimeout(timer);
    timer = 0;
    now?.pauseAnimations();
    now?.setCurrentTime(LASTS);
    now?.parentElement?.classList.remove('playing');
    now = null;
  };
  const play = (first) => {
    rest();
    if (!runs()) return;
    const i = list.findIndex((_, n) => near.has(list[(first + n) % list.length]));
    if (i < 0) return;
    const mine = (first + i) % list.length;
    now = list[mine];
    now.parentElement?.classList.add('playing');
    now.setCurrentTime(0);
    now.unpauseAnimations();
    timer = setTimeout(() => {
      rest();
      timer = setTimeout(() => play(mine + 1), 500);
    }, LASTS * 1000);
  };
  const eye = new IntersectionObserver(
    (e) => {
      e.forEach((x) => near[x.isIntersecting ? 'add' : 'delete'](x.target));
      if (now && !near.has(now)) play(list.indexOf(now) + 1);
      else if (!timer) play(0);
    },
    { threshold: 0.6 },
  );
  list.forEach((svg, i) => {
    svg.pauseAnimations();
    svg.setCurrentTime(LASTS);
    eye.observe(svg);
    svg.parentElement.addEventListener('pointerenter', (e) => {
      if (e.pointerType === 'mouse' && now !== svg && near.has(svg)) play(i);
    });
  });
  return {
    turn: () => play(0),
    end: () => {
      eye.disconnect();
      rest();
    },
  };
}

// move starts what a page shows. It is called whenever the page is drawn anew.
export function move(page) {
  each('end');
  const list = [...page.querySelectorAll('.scene')];
  playing = [...page.querySelectorAll('.rings')].map(swing);
  if (list.length) playing.push(inTurn(list));
}
document.addEventListener('visibilitychange', () => each('turn'));

const name = h('span', {});
const stop = h('button', {
  type: 'button',
  id: 'motion',
  onclick: () => {
    stopped = !stopped;
    try {
      localStorage.setItem('motion', stopped ? 'off' : 'on');
    } catch {
      // it is asked for again next time
    }
    said();
    each('turn');
  },
});
function said() {
  name.textContent = stopped ? w.play : w.pause;
  stop.replaceChildren(drawing('', '0 0 24 24', `<path d="${stopped ? 'M8 5v14l11-7z' : 'M7 5h3v14H7zM14 5h3v14h-3z'}"/>`), name);
  document.documentElement.classList.toggle('still', stopped);
}
said();
document.body.append(stop);
