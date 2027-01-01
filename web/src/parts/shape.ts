/** How round the drawn corners are. 1 is as the parts come, a style has its own number here. */
export const CORNER: number = 1;

/** The corner of a drawn shape, in px or a list of them, as round as the style wants it. */
export const soften = <T extends number | readonly number[]>(corner: T): T =>
  (typeof corner === 'number' ? corner * CORNER : corner.map((one) => one * CORNER)) as T;
