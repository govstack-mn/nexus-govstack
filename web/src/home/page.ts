import { useEffect, useId, useRef } from 'react';
import { atom, useSetAtom } from 'jotai';
import type { IconName } from '../shell/icons';

/** Deed is a line of Action: what it is, and the way to it (href), or what a press does. */
export type Deed = { icon: IconName; text: string; href?: string; onPress?: () => void };

/** PageAction is what a page, or a part of it, has for Action: what waits for the person there, and what they can do there. */
export type PageAction = { todo?: (Deed | false | undefined | null)[]; deeds?: (Deed | false | undefined | null)[] };

type Said = { todo: Deed[]; deeds: Deed[] };

/** saidAtom is what the parts of the open page have said, each under its own id. */
export const saidAtom = atom<Record<string, Said>>({});

const kept = (all: PageAction['todo'] = []) => all.filter((one): one is Deed => !!one);

/**
 * usePageAction puts what waits on this page and what can be done on it in
 * Action, at its right. Every page has its own: what one does not say is not
 * there, and with the page it goes. More parts of a page may each say theirs.
 */
export function usePageAction({ todo, deeds }: PageAction) {
  const id = useId();
  const say = useSetAtom(saidAtom);
  const now: Said = { todo: kept(todo), deeds: kept(deeds) };
  const last = useRef(now);
  useEffect(() => {
    last.current = now;
  });
  // The words say whether anything is new; a press does what the page means by then.
  const words = JSON.stringify(now);
  useEffect(() => {
    const own = (kind: keyof Said) =>
      last.current[kind].map((one, n) => ({ ...one, ...(one.onPress && { onPress: () => last.current[kind][n]?.onPress?.() }) }));
    say((all) => ({ ...all, [id]: { todo: own('todo'), deeds: own('deeds') } }));
  }, [id, say, words]);
  useEffect(
    () => () =>
      say((all) => {
        const { [id]: _, ...rest } = all;
        return rest;
      }),
    [id, say],
  );
}

/** ForAction is usePageAction as a part of the page, for one that knows its deeds only after it has read something. */
export function ForAction(own: PageAction) {
  usePageAction(own);
  return null;
}
