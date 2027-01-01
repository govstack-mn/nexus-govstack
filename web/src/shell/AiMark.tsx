/**
 * AiGlyph is the sign of the AI assistant: three sparks, a large one and two small.
 * Our own drawing. It takes the colour of the words it stands beside, as the line icons do (icons.tsx).
 */
export function AiGlyph({ className = 'size-5' }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" aria-hidden className={`shrink-0 ${className}`}>
      <path
        d="M8.7 5.1Q10.56 10.14 15.6 12Q10.56 13.86 8.7 18.9Q6.84 13.86 1.8 12Q6.84 10.14 8.7 5.1ZM18.4 2.2Q19.29 4.61 21.7 5.5Q19.29 6.39 18.4 8.8Q17.51 6.39 15.1 5.5Q17.51 4.61 18.4 2.2ZM18.4 15.2Q19.29 17.61 21.7 18.5Q19.29 19.39 18.4 21.8Q17.51 19.39 15.1 18.5Q17.51 17.61 18.4 15.2Z"
        stroke="currentColor"
        strokeWidth={1.7}
        strokeLinejoin="round"
      />
    </svg>
  );
}

/** AiMark is that sign on its own ground, as the face of the assistant. The name stands beside it, so it is decorative. */
export function AiMark({ className = 'size-9' }: { className?: string }) {
  return (
    <span aria-hidden className={`ai-mark ${className}`}>
      <AiGlyph className="size-[66%]" />
    </span>
  );
}
