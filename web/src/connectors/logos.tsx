import type { ReactNode } from 'react';
import { Icon } from '../shell/icons';

const sheet = 'M6 2h24l12 12v40a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4V6a4 4 0 0 1 4-4Z';

/** The services' own signs, by the connector's key. */
const logos: Record<string, [string, ReactNode]> = {
  'google-drive': [
    '0 0 87.3 78',
    <>
      <path fill="#0066da" d="m6.6 66.85 3.85 6.65c.8 1.4 1.95 2.5 3.3 3.3L27.5 53H0c0 1.55.4 3.1 1.2 4.5z" />
      <path fill="#00ac47" d="M43.65 25 29.9 1.2c-1.35.8-2.5 1.9-3.3 3.3l-25.4 44A9.06 9.06 0 0 0 0 53h27.5z" />
      <path fill="#ea4335" d="M73.55 76.8c1.35-.8 2.5-1.9 3.3-3.3l1.6-2.75 7.65-13.25c.8-1.4 1.2-2.95 1.2-4.5H59.8l5.85 11.5z" />
      <path fill="#00832d" d="M43.65 25 57.4 1.2C56.05.4 54.5 0 52.9 0H34.4c-1.6 0-3.15.45-4.5 1.2z" />
      <path fill="#2684fc" d="M59.8 53H27.5L13.75 76.8c1.35.8 2.9 1.2 4.5 1.2h50.8c1.6 0 3.15-.45 4.5-1.2z" />
      <path fill="#ffba00" d="m73.4 26.5-12.7-22c-.8-1.4-1.95-2.5-3.3-3.3L43.65 25 59.8 53h27.45c0-1.55-.4-3.1-1.2-4.5z" />
    </>,
  ],
  'google-meet': [
    '0 0 87.5 72',
    <>
      <path fill="#00832d" d="m49.5 36 8.53 9.75 11.47 7.33 2-17.02-2-16.64-11.69 6.44z" />
      <path fill="#0066da" d="M0 51.5V66c0 3.3 2.7 6 6 6h14.5l3-10.96-3-9.54-9.95-3z" />
      <path fill="#e94235" d="M20.5 0 0 20.5l10.55 3 9.95-3 2.95-9.41z" />
      <path fill="#2684fc" d="M20.5 20.5H0v31h20.5z" />
      <path
        fill="#00ac47"
        d="M82.6 8.68 69.5 19.42v33.66l13.16 10.79c1.97 1.54 4.85.13 4.85-2.37V11c0-2.54-2.95-3.93-4.91-2.32zM49.5 36v15.5h-29V72h43c3.3 0 6-2.7 6-6V53.08z"
      />
      <path fill="#ffba00" d="M63.5 0h-43v20.5h29V36l20-16.57V6c0-3.3-2.7-6-6-6z" />
    </>,
  ],
  gmail: [
    '52 42 88 66',
    <>
      <path fill="#4285f4" d="M58 108h14V74L52 59v43c0 3.32 2.69 6 6 6" />
      <path fill="#34a853" d="M120 108h14c3.32 0 6-2.69 6-6V59l-20 15" />
      <path fill="#fbbc04" d="M120 48v26l20-15v-8c0-7.42-8.47-11.65-14.4-7.2" />
      <path fill="#ea4335" d="M72 74V48l24 18 24-18v26L96 92" />
      <path fill="#c5221f" d="M52 51v8l20 15V48l-5.6-4.2c-5.94-4.45-14.4-.22-14.4 7.2" />
    </>,
  ],
  'google-docs': [
    '0 0 44 60',
    <>
      <path fill="#4285f4" d={sheet} />
      <path fill="#a1c2fa" d="M30 2v8a4 4 0 0 0 4 4h8z" />
      <path stroke="#fff" strokeWidth="3" d="M11 27h22M11 34h22M11 41h14" />
    </>,
  ],
  'google-sheets': [
    '0 0 44 60',
    <>
      <path fill="#0f9d58" d={sheet} />
      <path fill="#87ceac" d="M30 2v8a4 4 0 0 0 4 4h8z" />
      <path fill="none" stroke="#fff" strokeWidth="3" d="M11 26h22v18H11zM11 35h22M22 26v18" />
    </>,
  ],
};

/** Logo is a connector's sign, decorative: its name is beside it. The ground is white in the dark too, as the signs are made for it. */
export function Logo({ id }: { id: string }) {
  const logo = logos[id.replace(/^catalog:/, '')];
  return (
    <span aria-hidden className={`grid size-12 shrink-0 place-items-center rounded-2xl border border-line ${logo ? 'bg-white' : 'bg-accent text-link'}`}>
      {logo ? (
        <svg viewBox={logo[0]} className="size-7">
          {logo[1]}
        </svg>
      ) : (
        <Icon name="plug" />
      )}
    </span>
  );
}
