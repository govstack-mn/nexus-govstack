/** How round the drawn corners are. 1 is as the parts come. nexus: the look that is worn sets it. */
let CORNER = 1;
export const setCorner = (corner: number) => void (CORNER = corner);

/** The corner of a drawn shape, in px or a list of them, as round as the style wants it. */
export const soften = <T extends number | readonly number[]>(corner: T): T =>
  (typeof corner === 'number' ? corner * CORNER : corner.map((one) => one * CORNER)) as T;
