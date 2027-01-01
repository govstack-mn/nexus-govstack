import { useId, useState, type ReactNode } from 'react';
import { useAtom, useSetAtom } from 'jotai';
import { useT, type Key } from '../lib/i18n';
import { calm, lookAtom, looks, themeAtom, type Look, type Theme } from '../lib/theme';
import { amountAtom, amounts, isOwn, names, tintAtom, tints, useWorn } from '../look/wear';
import { Popup, Row, Section, Switcher, pill, rows } from '../ui';

const choice =
  'relative cursor-pointer rounded-2xl border border-line-strong bg-card p-2.5 has-checked:border-link has-checked:ring-2 has-checked:ring-link has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink';

/** LookSection is how the page looks: light or dark and how strong the colours are at once, the design and its colours in a popup. A choice is worn at once. */
export function LookSection() {
  const t = useT();
  const worn = useWorn();
  const [theme, setTheme] = useAtom(themeAtom);
  const [own, setOwn] = useAtom(lookAtom);
  const setTint = useSetAtom(tintAtom);
  const setAmount = useSetAtom(amountAtom);
  const [open, setOpen] = useState<Part | null>(null);
  const changed = own !== '' || worn.tint !== '' || worn.amount !== 'full' || theme !== 'system';
  const night = worn.look === 'modern-dark';
  return (
    <Section id="look" title={t('settings.look')} hint={t('settings.lookHint')}>
      <ul className={`${rows} mb-4 border-b border-line`}>
        <Row
          lead={
            <span className="w-20 shrink-0">
              <Sample look={worn.look} tint={worn.tint} dark={worn.dark} />
            </span>
          }
          title={t('settings.design')}
          text={t(`settings.design.${worn.look}` as Key)}
          onOpen={() => setOpen('design')}
        />
        <Row
          lead={<Swatch look={worn.look} tint={worn.tint} dark={worn.dark} />}
          title={t('settings.tint')}
          text={t(`settings.tint.${isOwn(worn.tint) ? 'own' : worn.tint || 'look'}` as Key)}
          onOpen={() => setOpen('tint')}
        />
      </ul>
      <div className="space-y-4">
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
        {changed && (
          <button
            type="button"
            className={pill}
            onClick={() => {
              setOwn('');
              setTint('');
              setAmount('full');
              setTheme('system');
            }}
          >
            {t('settings.designPlatform')}
          </button>
        )}
      </div>
      {open && <Wardrobe part={open} onPart={setOpen} onClose={() => setOpen(null)} />}
    </Section>
  );
}

type Part = 'design' | 'tint';

/** Wardrobe is every design and every set of colours, one or the other. */
function Wardrobe({ part, onPart, onClose }: { part: Part; onPart: (part: Part) => void; onClose: () => void }) {
  const t = useT();
  const worn = useWorn();
  const setOwn = useSetAtom(lookAtom);
  const [tint, setTint] = useAtom(tintAtom);
  const night = worn.look === 'modern-dark';
  return (
    <Popup title={t('settings.look')} wide onClose={onClose}>
      <Switcher
        label={t('settings.look')}
        value={part}
        onChange={onPart}
        options={[
          { id: 'design', text: t('settings.design') },
          { id: 'tint', text: t('settings.tint') },
        ]}
      />
      {part === 'design' ? (
        <div role="radiogroup" aria-label={t('settings.design')} className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {looks.map((l) => (
            <label key={l} className={choice}>
              <Sample look={l} tint={worn.tint} dark={l === 'modern-dark' || (night ? false : worn.dark)} />
              <span className="mt-2 flex items-center gap-2 font-medium">
                <input type="radio" name="look" className="size-5 shrink-0 accent-primary" checked={worn.look === l} onChange={() => setOwn(l)} />
                <span className="min-w-0">{t(`settings.design.${l}` as Key)}</span>
              </span>
            </label>
          ))}
        </div>
      ) : (
        <div role="radiogroup" aria-label={t('settings.tint')} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {['', ...tints].map((v) => (
            <label key={v} className={`${choice} flex items-center gap-3`}>
              <input type="radio" name="tint" className="size-5 shrink-0 accent-primary" checked={worn.tint === v} onChange={() => setTint(v)} />
              <Swatch look={worn.look} tint={v} dark={worn.dark} />
              <span className="min-w-0 font-medium">{t(`settings.tint.${v || 'look'}` as Key)}</span>
            </label>
          ))}
          <label className={`${choice} flex items-center gap-3`}>
            <input
              type="radio"
              name="tint"
              className="size-5 shrink-0 accent-primary"
              checked={isOwn(worn.tint)}
              onChange={() => setTint(isOwn(tint) ? tint : '#0f7b4f')}
            />
            <input
              type="color"
              aria-label={t('settings.tint.pick')}
              className="h-9 w-20 shrink-0 cursor-pointer rounded-lg border border-line-strong bg-card p-0.5"
              value={isOwn(worn.tint) ? worn.tint : '#0f7b4f'}
              onChange={(e) => setTint(e.target.value.toLowerCase())}
            />
            <span className="min-w-0 font-medium">{t('settings.tint.own')}</span>
          </label>
        </div>
      )}
    </Popup>
  );
}

function Choices({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  const id = useId();
  return (
    <fieldset aria-describedby={hint ? id : undefined}>
      <legend className="font-medium">{title}</legend>
      {hint && (
        <p id={id} className="mt-0.5 text-sm text-ink-muted">
          {hint}
        </p>
      )}
      <div className="mt-2 flex flex-wrap gap-2">{children}</div>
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
    <label
      className={`flex min-h-11 items-center gap-2 rounded-xl border border-line-strong px-3 font-medium has-checked:border-link has-checked:ring-2 has-checked:ring-link has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink ${disabled ? 'text-ink-muted' : 'cursor-pointer'}`}
    >
      <input type="radio" name={name} className="size-5 accent-primary" checked={checked} disabled={disabled} onChange={onChoose} />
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
  return (
    <svg viewBox="0 0 160 100" aria-hidden className="block w-full rounded-lg">
      <rect width="160" height="100" fill={n.page} />
      <rect x="6" y="20" width="34" height="74" {...shape} rx={round * 1.3} fill={n.c1} />
      {[30, 41, 52].map((y, i) => (
        <rect key={y} x="12" y={y} width={[22, 17, 20][i]} height="4" rx="2" fill={n['on-c1'] ?? '#fff'} opacity={i ? 0.6 : 1} />
      ))}
      <rect width="160" height="14" fill={n.card} />
      <rect y="14" width="160" height={Math.max(edge, 0.6)} fill={n.line} />
      <rect x="8" y="5" width="36" height="4" rx="2" fill={n.text} />
      {look === 'gerege' ? (
        <>
          <rect x="46" y="20" width="72" height="14" {...shape} fill={n.card} />
          <rect x="46" y="40" width="72" height="54" {...shape} fill={n.card} />
          <rect x="51" y="54" width="62" height="35" rx="4" fill={n.c3} />
          <rect x="124" y="20" width="30" height="34" {...shape} fill={n.card} />
          <rect x="134" y="32" width="10" height="12" rx="3" fill={n.c1} />
          <rect x="124" y="60" width="30" height="34" {...shape} fill={n.card} />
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

function Swatch({ look, tint, dark }: { look: Look; tint: string; dark: boolean }) {
  const n = coloursOf(look, tint, dark);
  return (
    <svg viewBox="0 0 80 36" aria-hidden className="h-9 w-20 shrink-0 overflow-hidden rounded-lg">
      {[n.c1, n.c2, n.c3, n.c5].map((fill, i) => (
        <rect key={i} x={i * 20} width="20.5" height="36" fill={fill} />
      ))}
    </svg>
  );
}
