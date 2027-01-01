import type { ReactNode } from 'react';
import { usePlatform } from '../lib/platform';
import { Mark } from '../shell/Mark';

/**
 * Frame is a page outside the shell, for one thing: a sign-in that comes back,
 * an application that asks. A blue band has the platform's name, and the card
 * with what is asked lies over its lower edge.
 */
export function Frame({ children, className = 'max-w-md' }: { children: ReactNode; className?: string }) {
  const { name } = usePlatform();
  return (
    <main className="relative min-h-full bg-page">
      <div className="look-band h-60 bg-brand bg-(image:--rings) bg-[length:auto_100%] bg-right-bottom bg-no-repeat px-4 pt-6 text-white sm:pt-8">
        <div className={`mx-auto ${className}`}>
          <a href="/" className="inline-flex items-center gap-3 font-head text-xl font-extrabold">
            <Mark className="size-10" />
            {name}
          </a>
        </div>
      </div>
      <div className={`relative mx-auto -mt-32 px-4 pb-10 ${className}`}>
        <div className="rounded-card border border-line bg-card p-6 shadow-lg sm:p-8">{children}</div>
      </div>
    </main>
  );
}
