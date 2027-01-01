import { letters } from '../ui';

/** Person is the round sign of a person: their letters, on a colour that stays theirs. */
export function Person({ name, small }: { name: string; small?: boolean }) {
  const ground = [...name].reduce((sum, c) => (sum * 31 + c.codePointAt(0)!) % 997, 7) % 5;
  return (
    <span aria-hidden className="gerege-person" data-ground={ground} data-small={small || undefined}>
      {letters(name)}
    </span>
  );
}
