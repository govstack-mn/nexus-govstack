// Finds what somebody typed, whichever way they write: Мөнхцэцэг, Munkhtsetseg
// and monhceceg are the same, and words may come in any order. It is
// backend/pkg/find for a page; same.json there has the examples both are tested with.
const from = [...'абвгдезийклмноөпрстуүфыьъэқңғұіһәöüoqw'],
  to = 'abvgdeziiklmnuuprstuufiiieknguihauuukv';
const one = new Map(from.map((c, i) => [c, to[i]]));
const steps = [
  ['ё', 'yu'],
  ['ю', 'yu'],
  ['я', 'ya'],
  ['ж', 'j'],
  ['х', 'kh'],
  ['ц', 'ts'],
  ['ч', 'ch'],
  ['ш', 'sh'],
  ['щ', 'sh'],
  ['ye', 'e'],
  ['y', 'i'],
  ['zh', 'j'],
  ['sh', '\x01'],
  ['ch', '\x02'],
  ['kh', 'h'],
  ['x', 'h'],
  ['h', 'kh'],
  ['c', 'ts'],
  ['\x01', 'sh'],
  ['\x02', 'ch'],
  ['-', ''],
  ['.', ' '],
  ...[...'abcdefghijklmnopqrstuvwxyz'].map((c) => [c + c, c]),
];

export const fold = (text) => steps.reduce((all, [a, b]) => all.replaceAll(a, b), [...String(text ?? '').toLowerCase()].map((c) => one.get(c) ?? c).join(''));

// asked is the words of what was typed: none for nothing typed, which everything matches.
export const asked = (typed) => {
  const words = fold(typed).split(/\s+/).filter(Boolean);
  return words.length || !String(typed ?? '').trim() ? words : ['\x01'];
};

// finds says whether every word typed is somewhere in the texts.
export const finds = (typed, ...texts) => {
  const all = fold(texts.flat().filter(Boolean).join('\n'));
  return asked(typed).every((word) => all.includes(word));
};
