import { useAtom } from 'jotai';
import { langAtom, useT } from '../lib/i18n';
import type { Lang } from '../lib/i18n';

const languages: { code: Lang; short: string; name: string }[] = [
  { code: 'mn', short: 'МН', name: 'Монгол' },
  { code: 'en', short: 'EN', name: 'English' },
];

/** Language is the switcher that every site has: both are seen, the one that is read is raised. */
export function Language({ className = '' }: { className?: string }) {
  const t = useT();
  const [lang, setLang] = useAtom(langAtom);
  return (
    <div role="group" aria-label={t('common.language')} className={`flex shrink-0 rounded-full bg-muted p-[3px] ${className}`}>
      {languages.map((l) => (
        <button
          key={l.code}
          type="button"
          lang={l.code}
          aria-label={l.name}
          aria-pressed={l.code === lang}
          onClick={() => setLang(l.code)}
          className={`h-[2.125rem] min-w-10 rounded-full px-2.5 text-sm font-semibold ${
            l.code === lang ? 'bg-card text-link shadow-sm' : 'text-ink-muted hover:text-ink'
          }`}
        >
          {l.short}
        </button>
      ))}
    </div>
  );
}
