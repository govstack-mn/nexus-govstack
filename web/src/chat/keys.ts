/** What the conversations are kept under in the query cache; apart from Chat, which is loaded when it is opened. */
export const conversationKey = (id: string) => ['conversation', id] as const;
export const conversationsKey = ['conversations'] as const;
export const projectsKey = ['projects'] as const;
