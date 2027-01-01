/**
 * AiGlyph is the sign of the AI assistant: a speech bubble with a spark in it. It
 * takes the colour of the words it stands beside, as the line icons do (icons.tsx).
 */
export function AiGlyph({ className = 'size-5' }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" aria-hidden className={`shrink-0 ${className}`}>
      <path
        d="M14.2 4.3A8.2 8.2 0 0 0 5 15.9L3.8 20.2l4.4-1.1a8.2 8.2 0 0 0 11.9-8.3"
        stroke="currentColor"
        strokeWidth={1.8}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <path d="M11.9 7.6c.5 2.9 1.5 3.9 4.4 4.4-2.9.5-3.9 1.5-4.4 4.4-.5-2.9-1.5-3.9-4.4-4.4 2.9-.5 3.9-1.5 4.4-4.4Z" fill="currentColor" />
      <path d="M19 2.2c.3 1.9.9 2.5 2.8 2.8-1.9.3-2.5.9-2.8 2.8-.3-1.9-.9-2.5-2.8-2.8 1.9-.3 2.5-.9 2.8-2.8Z" fill="currentColor" />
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
