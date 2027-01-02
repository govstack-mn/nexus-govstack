import { useId, type ReactNode } from 'react';
import { useAtom, useSetAtom } from 'jotai';
import { useT, type Key } from '../lib/i18n';
import { calm, lookAtom, looks, themeAtom, type Look, type Theme } from '../lib/theme';
import { amountAtom, amounts, isOwn, names, tintAtom, tints, useWorn } from '../look/wear';
import { Section, pill } from '../ui';
import { staysAtom } from '../home/Action';
import { usePageAction } from '../home/page';

const choice =
  'ui-pick min-w-0 cursor-pointer ui-block rounded-2xl p-2! text-sm/tight font-medium has-checked:bg-primary! has-checked:font-bold has-checked:text-white has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink hover:bg-accent';

/** LookSection is how the page looks, all of it in sight: light or dark, how strong the colours are, every design and every set of colours. A choice is worn at once. */
export function LookSection() {
  const t = useT();
  const worn = useWorn();
  const [theme, setTheme] = useAtom(themeAtom);
  const [own, setOwn] = useAtom(lookAtom);
  const [tint, setTint] = useAtom(tintAtom);
  const setAmount = useSetAtom(amountAtom);
  const [stays, setStays] = useAtom(staysAtom);
  const changed = stays || own !== '' || worn.tint !== '' || worn.amount !== 'full' || theme !== 'system';
  const night = worn.look === 'modern-dark';
  const reset = () => {
    setOwn('');
    setTint('');
    setAmount('full');
    setTheme('system');
    setStays(false);
  };
  usePageAction({
    deeds: [
      changed && { icon: 'again', text: t('settings.designPlatform'), onPress: reset },
      worn.dark
        ? { icon: 'sun', text: t('action.light'), onPress: () => setTheme('light') }
        : { icon: 'moon', text: t('action.dark'), onPress: () => setTheme('dark') },
    ],
  });
  return (
    <Section
      id="look"
      title={t('settings.look')}
      hint={t('settings.lookHint')}
      action={
        changed && (
          <button type="button" className={pill} onClick={reset}>
            {t('settings.designPlatform')}
          </button>
        )
      }
    >
      <div className="space-y-4">
        <div className="flex flex-wrap gap-x-10 gap-y-4">
          <Choices title={t('settings.theme')} hint={night ? t('settings.themeNight') : undefined}>
            {(['system', 'light', 'dark'] as Theme[]).map((v) => (
              <Word key={v} name="theme" disabled={night} checked={night ? v === 'dark' : theme === v} onChoose={() => setTheme(v)}>
                {t(`settings.theme.${v}` as Key)}
              </Word>
            ))}
          </Choices>
          <Choices title={t('settings.amount')}>
            {amounts.map((v) => (
              <Word key={v} name="amount" checked={worn.amount === v} onChoose={() => setAmount(v)}>
                {t(`settings.amount.${v}`)}
              </Word>
            ))}
          </Choices>
          <Choices title={t('settings.action')} hint={t('settings.actionHint')}>
            {[false, true].map((v) => (
              <Word key={String(v)} name="action" checked={stays === v} onChoose={() => setStays(v)}>
                {t(v ? 'settings.action.stays' : 'settings.action.waits')}
              </Word>
            ))}
          </Choices>
        </div>
        <Choices title={t('settings.design')} className="grid grid-cols-[repeat(auto-fill,minmax(6rem,1fr))]">
          {looks.map((l) => (
            <label key={l} className={choice}>
              <input type="radio" name="look" className="sr-only" checked={worn.look === l} onChange={() => setOwn(l)} />
              <Sample look={l} tint={worn.tint} dark={l === 'modern-dark' || (night ? false : worn.dark)} />
              <span className="my-1 block text-center">{t(`settings.design.${l}` as Key)}</span>
            </label>
          ))}
        </Choices>
        <Choices title={t('settings.tint')} className="grid grid-cols-[repeat(auto-fill,minmax(8.25rem,1fr))]">
          {['', ...tints].map((v) => (
            <label key={v} className={`${choice} text-center`}>
              <input type="radio" name="tint" className="sr-only" checked={worn.tint === v} onChange={() => setTint(v)} />
              <Swatch look={worn.look} tint={v} dark={worn.dark} />
              <span className="my-1 block">{t(`settings.tint.${v || 'look'}` as Key)}</span>
            </label>
          ))}
          <label className={`${choice} text-center`}>
            <input type="radio" name="tint" className="sr-only" checked={isOwn(worn.tint)} onChange={() => setTint(isOwn(tint) ? tint : '#0f7b4f')} />
            <input
              type="color"
              aria-label={t('settings.tint.pick')}
              className="block h-7 w-full cursor-pointer rounded-md border border-line-strong bg-card p-0.5"
              value={isOwn(worn.tint) ? worn.tint : '#0f7b4f'}
              onChange={(e) => setTint(e.target.value.toLowerCase())}
            />
            <span className="my-1 block">{t('settings.tint.own')}</span>
          </label>
        </Choices>
      </div>
    </Section>
  );
}

function Choices({ title, hint, className = 'flex flex-wrap', children }: { title: string; hint?: string; className?: string; children: ReactNode }) {
  const id = useId();
  return (
    <fieldset role="radiogroup" aria-describedby={hint ? id : undefined} className="min-w-0">
      <legend className="font-medium">{title}</legend>
      {hint && (
        <p id={id} className="mt-0.5 text-sm text-ink-muted">
          {hint}
        </p>
      )}
      <div className={`mt-2 gap-2 ${className}`}>{children}</div>
    </fieldset>
  );
}

function Word({
  name,
  checked,
  disabled,
  onChoose,
  children,
}: {
  name: string;
  checked: boolean;
  disabled?: boolean;
  onChoose: () => void;
  children: ReactNode;
}) {
  return (
    <label className={`ui-choice ${disabled ? 'text-ink-muted' : ''}`}>
      <input type="radio" name={name} checked={checked} disabled={disabled} onChange={onChoose} />
      {children}
    </label>
  );
}

/** What the two looks with a style sheet of their own have in place of names. */
const PLAIN = {
  bold: [
    { page: '#edeff5', card: '#fff', c1: '#0a43e0', c2: '#6a9dff', c3: '#bfd4ff', c5: '#0b1442', text: '#17181c', line: '#dee0e5' },
    { page: '#111214', card: '#1b1c20', c1: '#2f62f5', c2: '#6a9dff', c3: '#bfd4ff', c5: '#2a3566', text: '#f2f3f5', line: '#303238' },
  ],
  soft: [
    { page: '#f5f7fc', card: '#fff', c1: '#1869eb', c2: '#7ab0ff', c3: '#c5dcff', c5: '#0f1a4a', text: '#0f1a4a', line: '#e3e8f3' },
    { page: '#0b1020', card: '#141b33', c1: '#2467d6', c2: '#8ab8ff', c3: '#c5dcff', c5: '#27325a', text: '#eef2ff', line: '#27325a' },
  ],
} as const;

const coloursOf = (look: Look, tint: string, dark: boolean): Record<string, string> =>
  names(look, tint, dark) ?? PLAIN[look === 'soft' ? 'soft' : 'bold'][dark ? 1 : 0];

/** Sample is a look in small: its menu, its cards and its corners, in the colours it would have now. */
function Sample({ look, tint, dark }: { look: Look; tint: string; dark: boolean }) {
  const n = coloursOf(look, tint, dark);
  const round = calm(look) ? 5 : Number(n.corner) * 5;
  const edge = look === 'neubrutalism' ? 1.5 : n.border === '1px' || look === 'soft' ? 0.8 : 0;
  const shape = { rx: round, stroke: look === 'glass' ? n['line-strong'] : n.line, strokeWidth: edge };
  if (look === 'crystal') return <Glass n={n} dark={dark} />;
  return (
    <svg viewBox="0 0 160 100" aria-hidden className="block w-full rounded-lg">
      <rect width="160" height="100" fill={n.page} />
      {look === 'gerege' ? (
        [25, 38, 51, 64].map((y, i) => (
          <g key={y}>
            {i === 1 && <rect x="5" y={y - 6} width="36" height="12" rx="4" fill={n.c3} />}
            <circle cx="12" cy={y} r="4" fill={i === 1 ? n.c1 : n.c2} />
            <rect x="19" y={y - 2} width={[18, 14, 17, 12][i]} height="4" rx="2" fill={i === 1 ? n['on-c3'] : n.text} />
          </g>
        ))
      ) : (
        <>
          <rect x="6" y="20" width="34" height="74" {...shape} rx={round * 1.3} fill={n.c1} />
          {[30, 41, 52].map((y, i) => (
            <rect key={y} x="12" y={y} width={[22, 17, 20][i]} height="4" rx="2" fill={n['on-c1'] ?? '#fff'} opacity={i ? 0.6 : 1} />
          ))}
        </>
      )}
      <rect width="160" height="14" fill={n.card} />
      <rect y="14" width="160" height={Math.max(edge, 0.6)} fill={n.line} />
      <rect x="8" y="5" width="36" height="4" rx="2" fill={n.text} />
      {look === 'gerege' ? (
        <>
          <rect x="46" y="20" width="72" height="14" {...shape} fill={n.card} />
          {[n.c3, n.c1, n.c2, n.c4].map((fill, i) => (
            <rect key={i} x={46 + i * 18.5} y="39" width="16.5" height="25" rx="4" fill={fill} />
          ))}
          <rect x="46" y="69" width="72" height="40" {...shape} fill={n.card} />
          <rect x="51" y="75" width="40" height="4" rx="2" fill={n.text} />
          {[24, 40, 52, 64].map((y, i) => (
            <rect key={y} x="125" y={y} width={[28, 20, 24, 18][i]} height="4" rx="2" fill={i ? n.muted : n.text} />
          ))}
        </>
      ) : (
        <>
          {[n.c1, n.c2, n.c3].map((fill, i) => (
            <rect key={i} x={46 + i * 37} y="20" width="34" height="32" {...shape} fill={fill} />
          ))}
          <rect x="46" y="58" width="108" height="36" {...shape} fill={n.card} />
          {[14, 22, 10, 26, 18, 23].map((h, i) => (
            <rect key={i} x={54 + i * 16} y={90 - h} width="10" height={h} rx={round / 3} fill={i === 3 ? n.c1 : n.c2} />
          ))}
        </>
      )}
    </svg>
  );
}

/** Glass is the same for the design of that name (crystal): clear drops and a clear menu over folds of colour, and sheets to read on. */
function Glass({ n, dark }: { n: Record<string, string>; dark: boolean }) {
  const glass = { fill: '#fff', fillOpacity: dark ? 0.16 : 0.45, stroke: '#fff', strokeOpacity: dark ? 0.45 : 1, strokeWidth: 0.8 };
  const sheet = { fill: n.card, fillOpacity: 0.86 };
  const id = useId();
  return (
    <svg viewBox="0 0 160 100" aria-hidden className="block w-full rounded-lg">
      <filter id={id} x="-50%" y="-50%" width="200%" height="200%">
        <feGaussianBlur stdDeviation="2" />
      </filter>
      <rect width="160" height="100" fill={n.page} />
      <g filter={`url(#${id})`} opacity={dark ? 0.55 : 0.8}>
        <circle cx="128" cy="8" r="30" fill={n.c4} />
        <circle cx="10" cy="34" r="34" fill={n.c2} />
        <circle cx="150" cy="86" r="26" fill={n.c1} />
      </g>
      <rect x="46" y="4" width="62" height="11" rx="5.5" {...glass} />
      <rect x="111" y="4" width="11" height="11" rx="5.5" {...glass} />
      <rect x="125" y="4" width="29" height="11" rx="5.5" fill={n.c1} />
      <rect x="8" y="7.5" width="22" height="4" rx="2" fill={n.text} />
      <rect x="6" y="20" width="34" height="74" rx="9" {...glass} />
      <rect x="9" y="26" width="28" height="11" rx="5.5" fill="#fff" fillOpacity={dark ? 0.25 : 0.8} />
      {[29.5, 43, 54].map((y, i) => (
        <rect key={y} x="14" y={y} width={[17, 14, 16][i]} height="4" rx="2" fill={i ? n.text : n.c1} opacity={i ? 0.6 : 1} />
      ))}
      {[46, 83, 120].map((x) => (
        <rect key={x} x={x} y="20" width="34" height="32" rx="8" {...sheet} />
      ))}
      <rect x="46" y="58" width="108" height="36" rx="8" {...sheet} />
      {[14, 22, 10, 26, 18, 23].map((h, i) => (
        <rect key={i} x={54 + i * 16} y={90 - h} width="10" height={h} rx="3" fill={i === 3 ? n.c1 : n.c2} />
      ))}
    </svg>
  );
}

function Swatch({ look, tint, dark }: { look: Look; tint: string; dark: boolean }) {
  const n = coloursOf(look, tint, dark);
  return (
    <svg viewBox="0 0 80 36" aria-hidden preserveAspectRatio="none" className="block h-7 w-full rounded-md">
      {[n.c1, n.c2, n.c3, n.c5].map((fill, i) => (
        <rect key={i} x={i * 20} width="20.5" height="36" fill={fill} />
      ))}
    </svg>
  );
}
