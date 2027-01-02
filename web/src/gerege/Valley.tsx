/** Valley is a picture of Terelj: mountains, a river and gers at sunset. */
export function Valley({ label }: { label: string }) {
  return (
    <svg role="img" aria-label={label} viewBox="0 0 840 332" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="valley-sky" x2="0" y2="1">
          <stop stopColor="#729afc" />
          <stop offset=".47" stopColor="#ffc4ab" />
          <stop offset="1" stopColor="#ffefae" />
        </linearGradient>
        <linearGradient id="valley-grass" x2=".9" y2=".35">
          <stop stopColor="#ffe689" />
          <stop offset="1" stopColor="#e78a46" />
        </linearGradient>
        <g id="valley-fir" fill="currentColor">
          <path d="M0 0L-7 23L-4 21L-11 37L-7 35L-14 53L-9 50L-17 68H-2V76H2V68H17L9 50L14 53L7 35L11 37L4 21L7 23Z" />
        </g>
        <g id="valley-ger">
          <ellipse cx="12" cy="0" rx="76" ry="8" fill="#994c49" opacity=".48" />
          <path fill="#fff3d2" d="M-54 0v-30Q-45-42-10-48h20Q45-42 54-30V0Q0 10-54 0" />
          <path fill="#dfa680" d="M5-48Q36-37 32-26V4L54 0V-30Q42-43 5-48" />
          <path fill="none" stroke="#925348" strokeWidth="2.5" d="M-54-29Q0-21 54-29M-54-5Q0 3 54-5M-10-48h20" />
          <path fill="#b3452a" d="M-16 4V-23H5V5Z" />
          <path fill="#ffb53b" d="M-13 4V-20H2V4Z" />
          <path fill="#754037" d="M-8 4V-18H1V4Z" />
          <path stroke="#754037" strokeWidth="4" d="M7-48V-62" />
        </g>
      </defs>
      <path fill="url(#valley-sky)" d="M0 0h840v332H0z" />
      <circle fill="#fff2b8" cx="551" cy="105" r="60" />
      <g fill="#fff1df" opacity=".69">
        <path d="M0 55Q65 40 79 48Q116 24 157 51L278 59H0M610 68Q695 62 717 46Q746 48 762 54Q814 30 840 34V69Z" />
        <path d="M289 92l72-7 94 6zM416 66l112-3 34 3z" />
      </g>
      <path fill="#a587c4" d="M0 172L158 65L256 120L352 78L420 117L487 94L558 133L683 78L840 130V270H0" />
      <path fill="#ffe0ce" d="M274 112L352 78L420 117L359 94L363 102L339 92L310 109L323 97M441 110L487 94L523 114L480 103" />
      <path fill="#6565b5" d="M0 37L90 71L149 109L186 98L270 145L351 123L470 170L640 119L840 70V240H0" />
      <path fill="#fa9d78" d="M0 37L90 71L149 109L81 86L64 88M186 98L270 145L213 123" />
      <path fill="#4353a1" d="M840 25L747 86L705 89L632 131L498 170L330 200H840" />
      <path fill="#ec8a69" d="M840 25L747 86L705 89L632 131L719 100L706 115L780 80L755 85" />
      <path fill="#333c86" d="M0 119Q94 103 192 157T508 192L840 119V250H0" />
      <path fill="url(#valley-grass)" d="M0 185Q190 206 400 188Q680 157 840 205V332H0" />
      <path fill="#88d2eb" d="M386 186C575 193 623 203 433 217S209 250 375 267S492 301 168 332H420C649 289 504 261 403 256S269 233 466 220S549 187 386 186" />
      <path fill="#fff4c9" d="M387 186Q739 199 447 218Q695 201 387 186M372 266Q576 290 275 316Q546 287 372 266" />
      <path fill="#e86a45" d="M0 221Q114 175 315 222Q103 223 0 324M840 200Q561 184 426 253Q634 218 840 288" />
      {[...Array(66)].map((_, i) => {
        const x = (i * 71) % 852;
        const y = 180 + Math.sin(x / 133) * 15;
        return (
          Math.abs(x - 420) > 129 && (
            <use
              key={i}
              href="#valley-fir"
              color="#273975"
              transform={'translate(' + x + ' ' + (y - (i % 6) * 4) + ') scale(' + (0.18 + (i % 6) * 0.06) + ')'}
            />
          )
        );
      })}
      <path fill="url(#valley-grass)" d="M455 265Q718 192 840 227V332H467Q587 290 455 265" />
      <use href="#valley-ger" transform="translate(552 247) scale(.58)" />
      <use href="#valley-ger" transform="translate(666 269) scale(1.04)" />
      <use href="#valley-ger" transform="translate(174 248) scale(.73)" />
      {[...Array(70)].map((_, i) => (
        <path key={i} stroke="#fff1a8" strokeWidth="2" d={'M' + ((i * 113) % 860) + ' ' + (266 + ((i * 83) % 68)) + 'h' + (i % 15)} />
      ))}
      <path fill="#182b60" d="M0 223Q105 301 355 332H0M840 250L568 332H840" />
      {[0, 25, 56, 87, 111, 141, 775, 820, 850, 730].map((x, i) => (
        <use
          href="#valley-fir"
          key={i}
          color={i % 2 ? '#172752' : '#233678'}
          transform={
            'translate(' + x + ' ' + [43, 115, 78, 162, 207, 230, 165, 65, 40, 244][i] + ') scale(' + [3, 2.1, 2.7, 1.75, 1.3, 0.97, 2, 3, 3.3, 1.14][i] + ')'
          }
        />
      ))}
      {[0, 1, 2].map((i) => (
        <path
          key={i}
          transform={'translate(' + (404 + i * 31) + ' ' + [70, 83, 62][i] + ')'}
          d="M0 0Q8-1 12 6Q16-2 26-3"
          stroke="#343b76"
          fill="none"
          strokeWidth="2.5"
        />
      ))}
    </svg>
  );
}
