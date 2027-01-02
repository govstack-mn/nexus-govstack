import { useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { Attachment, Conversation, Message, Project } from '../lib/types';
import type { Model } from './models';
import { ApiError, follow, request, stream } from '../lib/api';
import { errorText, useT } from '../lib/i18n';
import { path } from '../lib/tree';
import { ROOT } from '../lib/types';
import { Markdown, Preview } from './Markdown';
import { Composer } from './Composer';
import { conversationKey, conversationsKey } from './keys';
import { isImage } from './attach';
import { Actions } from './actions';
import { usePrompts } from '../prompts/prompts';
import { stamp } from '../lib/date';
import { ModelPicker, RetryWith, label, useModels, usePicked } from './models';
import { Icon } from '../shell/icons';
import { AiMark } from '../shell/AiMark';
import { Loading, Note } from '../ui';

type Pending = {
  draft: string;
  tools: string[];
  error?: unknown;
  retry?: string;
};
/** tries are examples of what to ask: each writes its beginning into the box. */
const tries = ['chat.try.draft', 'chat.try.short', 'chat.try.translate'] as const;
/** Confirm is a connector's call that waits for the person; it goes back as it came. */
type Confirm = { id: string; tool: string; connector: string; args?: Record<string, unknown>; expires_at?: string };

/** Adrift is a question whose answer this page stopped reading: at the person's word (quiet), or because the line was cut. */
type Adrift = { question: string; quiet: boolean };

/**
 * Chat is one conversation: its branch on screen, the answer as it is written,
 * and the controls LibreChat taught people to expect — edit a question, answer
 * again, move between versions.
 */
export function Chat({
  id,
  focus,
  project,
  found,
  onStarted,
}: {
  id: string | null;
  /** Whether the field is written in at once. */
  focus?: boolean;
  /** The project a new conversation is begun in. */
  project?: Project;
  /** What the typed words also find, under the field of a new conversation. */
  found?: (typed: string) => ReactNode;
  onStarted: (id: string) => void;
}) {
  const t = useT();
  const client = useQueryClient();
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const [pending, setPending] = useState<Pending | null>(null);
  const [confirm, setConfirm] = useState<{ call: Confirm; left: number } | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [adrift, setAdrift] = useState<Adrift | null>(null);
  const [temporary, setTemporary] = useState(false);
  const abort = useRef<AbortController | null>(null);
  // The question whose failure was told here: there is nothing to pick up.
  const told = useRef<string | undefined>(undefined);
  // How many times another conversation was opened here.
  const [visit, setVisit] = useState(0);
  const bottom = useRef<HTMLDivElement>(null);
  // The conversation on screen. It runs ahead of `id` once: a conversation
  // started here is shown, its answer streaming, before the address names it.
  const [current, setCurrent] = useState(id);
  const [seen, setSeen] = useState(id);
  if (id !== seen) {
    setSeen(id);
    if (id !== current) {
      setCurrent(id);
      setChosen({});
      setPending(null);
      setConfirm(null);
      setEditing(null);
      setAdrift(null);
      setVisit((n) => n + 1);
    }
  }
  // An answer to the conversation that was left is not written into this one;
  // the server finishes and keeps it.
  useEffect(
    () => () => {
      const left = abort.current;
      abort.current = null;
      left?.abort();
    },
    [visit],
  );

  const { data, isLoading, error } = useQuery({
    queryKey: conversationKey(current ?? ''),
    queryFn: () => request<Conversation>('GET', `/conversations/${current}`),
    enabled: current !== null,
  });

  const models = useModels();
  const prompts = usePrompts();
  const [model] = usePicked(models);
  const messages = data?.messages ?? [];
  const steps = useMemo(() => path(messages, chosen), [messages, chosen]);

  useEffect(() => {
    bottom.current?.scrollIntoView?.({ block: 'end' });
  }, [steps.length, pending?.draft]);

  // An answer still being written when the conversation is opened (a reload,
  // another device), and one this page stopped reading, is picked up where it
  // is, then read back once kept. A question left without an answer says so.
  const last = steps.at(-1)?.message;
  const orphan = current !== null && last?.role === 'user' ? last.id : null;
  const awaited = adrift?.question ?? orphan;
  const quiet = adrift?.quiet ?? false;
  useEffect(() => {
    if (!awaited || !current || abort.current || (!adrift && told.current === awaited)) return;
    const controller = new AbortController();
    const answers = () => client.getQueryData<Conversation>(conversationKey(current))?.messages?.filter((m) => m.parent_id === awaited).length ?? 0;
    const before = answers();
    let draft = '';
    let failed = false;
    let heard = false;
    void follow(
      `/conversations/${current}/live`,
      ({ event, data }) => {
        const value = JSON.parse(data);
        heard = true;
        if (quiet) return;
        if (event === 'delta') draft += value.text;
        if (event === 'delta' || event === 'tool') {
          setPending((p) => ({ draft, tools: event === 'tool' ? [...(p?.tools ?? []), value.tool] : (p?.tools ?? []) }));
        } else if (event === 'error') {
          failed = true;
          setPending({ draft: '', tools: [], error: new ApiError(502, value.code, value.message), retry: awaited });
        }
      },
      controller.signal,
    )
      .catch(() => undefined)
      .then(async () => {
        // Nothing was recorded: what was just being written may be kept shortly.
        if (adrift && !heard) await new Promise((done) => setTimeout(done, 1500));
        if (controller.signal.aborted || failed) return;
        setPending((p) => (p && !p.error ? null : p));
        await client.invalidateQueries({ queryKey: conversationKey(current) });
        if (controller.signal.aborted) return;
        if (answers() > before) setChosen(({ [awaited]: _, ...rest }) => rest);
        else setPending({ draft: '', tools: [], error: new ApiError(502, 'no_answer', ''), retry: awaited });
      });
    return () => controller.abort();
  }, [awaited, quiet, adrift, current, client]);

  const add = (conversation: string, m: Message) => {
    client.setQueryData<Conversation>(conversationKey(conversation), (c) => (c ? { ...c, messages: [...(c.messages ?? []), m] } : c));
    setChosen((c) => ({ ...c, [m.parent_id ?? '']: m.id }));
  };

  const run = async (conversation: string, url: string, body: unknown, retry?: string) => {
    const controller = new AbortController();
    abort.current = controller;
    setPending({ draft: '', tools: [] });
    setConfirm(null);
    setAdrift(null);
    const here = () => abort.current === controller;
    let question = retry;
    let ended = false;
    let left: Adrift | null = null;
    try {
      await stream(
        url,
        body,
        ({ event, data }) => {
          if (!here()) return;
          const value = JSON.parse(data);
          switch (event) {
            case 'question':
              question = value.question.id;
              add(conversation, value.question);
              break;
            case 'delta':
              setPending((p) => (p ? { ...p, draft: p.draft + value.text } : p));
              break;
            case 'tool':
              setPending((p) => (p ? { ...p, tools: [...p.tools, value.tool] } : p));
              break;
            case 'answer':
              ended = true;
              add(conversation, value.answer);
              // By the server's clock: this one may be wrong.
              if (value.confirm) setConfirm({ call: value.confirm, left: Date.parse(value.confirm.expires_at) - Date.parse(value.answer.created_at) });
              setPending(null);
              break;
            case 'error':
              ended = true;
              setPending({
                draft: '',
                tools: [],
                error: new ApiError(502, value.code, value.message),
                retry: question,
              });
              break;
          }
        },
        controller.signal,
      );
      if (here() && !ended) throw new TypeError('the answer was cut off');
    } catch (err) {
      const stopped = (err as Error).name === 'AbortError';
      const reread = () => setTimeout(() => void client.invalidateQueries({ queryKey: conversationKey(conversation) }), 1500);
      if (!here()) return void reread();
      setPending(null);
      if (question && !(err instanceof ApiError)) {
        // The server keeps writing and keeps the answer: follow it again.
        left = { question, quiet: stopped };
      } else if (question) {
        setPending({ draft: '', tools: [], error: err, retry: question });
      } else if (stopped) {
        reread();
      } else {
        // What was not taken goes back to where it was written.
        throw err;
      }
    } finally {
      if (here()) {
        abort.current = null;
        told.current = question;
        if (left) setAdrift(left);
      }
      void client.invalidateQueries({ queryKey: conversationsKey });
    }
  };

  const send = async (text: string, parent?: string, extra?: Record<string, unknown>) => {
    let conversation = current;
    if (!conversation) {
      const created = await request<Conversation>('POST', '/conversations', temporary ? { temporary: true } : project ? { project_id: project.id } : {});
      setTemporary(false);
      client.setQueryData(conversationKey(created.id), {
        ...created,
        messages: [],
      });
      conversation = created.id;
      setCurrent(created.id);
      onStarted(created.id);
    }
    await run(conversation, `/conversations/${conversation}/messages`, {
      text,
      parent_id: parent,
      ...(model ? { model } : {}),
      ...extra,
    });
  };

  const failed = (error: unknown) => setPending({ draft: '', tools: [], error });

  const [draft, setDraft] = useState<{ text: string }>();
  const [typed, setTyped] = useState('');

  const regenerate = (question: string, other?: string) => {
    const pick = other ?? model;
    const query = pick ? `?model=${encodeURIComponent(pick)}` : '';
    if (current) void run(current, `/conversations/${current}/messages/${question}/answers${query}`, {}, question);
  };

  const busy = pending !== null && !pending.error;
  const stop = () => {
    if (abort.current) abort.current.abort();
    else if (awaited) {
      setPending(null);
      setAdrift({ question: awaited, quiet: true });
    }
  };
  // A confirmation is kept as a question with nothing in it: it was allowed
  // once, and there is nothing to edit or ask again.
  const asks = (id: string | null | undefined) => {
    const m = messages.find((q) => q.id === id);
    return !m || !!m.content || !!m.files?.length;
  };

  if (current && isLoading) {
    return <Loading className="p-6" />;
  }
  if (current && error) {
    return (
      <p role="alert" className="p-6 text-danger">
        {errorText(t, error)}
      </p>
    );
  }

  // Nothing is said yet: the field stands in the middle, and searches as well.
  const start = steps.length === 0 && !pending;
  return (
    <div className={`flex h-full flex-col ${start ? 'overflow-y-auto pt-[max(1rem,10vh)] pb-6' : ''}`}>
      <div className={start ? 'flex-none' : 'ui-talk flex-1 overflow-y-auto'}>
        <div className={`mx-auto max-w-3xl px-4 ${start ? 'pb-4' : 'space-y-6 py-6'}`}>
          {current && steps.length > 0 && (
            <Actions key={current} conversation={current} title={data?.title ?? ''} messages={steps.map((step) => step.message)} />
          )}
          {data?.expires_at && (
            <p className="flex items-center justify-center gap-1.5 text-sm text-ink-muted">
              <Icon name="clock" className="size-4" />
              {t('chat.temporaryUntil', { date: stamp(data.expires_at) })}
            </p>
          )}
          {start && (
            <div className="flex flex-col items-center gap-4 text-center">
              <AiMark className="size-16" />
              <h1 className="font-head text-4xl font-extrabold tracking-tight">{t('chat.hello')}</h1>
              {project && !current && (
                <p className="flex items-center gap-2 font-semibold text-ink-muted">
                  <Icon name="folder" />
                  {project.name}
                </p>
              )}
            </div>
          )}
          {steps.map(({ message, index, count }) => (
            <article key={message.id} className={message.role === 'user' ? 'flex flex-col items-end' : ''}>
              {editing === message.id ? (
                <>
                  {message.files && current && <Attachments conversation={current} files={message.files} />}
                  <Composer
                    initial={message.content}
                    label={t('chat.save')}
                    onCancel={() => setEditing(null)}
                    onSend={(text) => {
                      setEditing(null);
                      send(text, message.parent_id ?? ROOT, message.files?.length ? { files_of: message.id } : undefined).catch(failed);
                    }}
                  />
                </>
              ) : message.role === 'user' ? (
                <>
                  {message.files && current && <Attachments conversation={current} files={message.files} />}
                  {(message.content || !message.files?.length) && (
                    <div className="max-w-[85%] whitespace-pre-wrap rounded-mine bg-accent px-5 py-3">{message.content || '✓'}</div>
                  )}
                </>
              ) : (
                <Answer>
                  {message.tools.length > 0 && <p className="mb-1 text-sm text-ink-subtle">{t('chat.tool', { tool: message.tools.join(', ') })}</p>}
                  <Markdown text={message.content} />
                  {message.widgets?.map((w) => (
                    <figure key={w.uri} className="my-3 overflow-hidden rounded-xl border border-line">
                      <figcaption className="bg-muted px-3 py-1.5 text-sm text-ink-subtle">{t('chat.widget', { connector: w.connector })}</figcaption>
                      <Preview html={w.html} title={t('chat.widget', { connector: w.connector })} />
                    </figure>
                  ))}
                  {message.degraded && <p className="mt-1 text-sm text-ink-subtle">{t('chat.degraded')}</p>}
                </Answer>
              )}
              {editing !== message.id && (
                <Controls
                  conversation={current}
                  message={message}
                  index={index}
                  count={count}
                  busy={busy}
                  again={asks(message.role === 'user' ? message.id : message.parent_id)}
                  onPick={(delta) => {
                    const siblings = messages.filter((m) => (m.parent_id ?? '') === (message.parent_id ?? ''));
                    const next = siblings[index + delta];
                    if (next)
                      setChosen((c) => ({
                        ...c,
                        [message.parent_id ?? '']: next.id,
                      }));
                  }}
                  onEdit={() => setEditing(message.id)}
                  models={models}
                  onRegenerate={(other) => message.parent_id && regenerate(message.parent_id, other)}
                />
              )}
            </article>
          ))}
          {pending && (
            <article aria-live="polite">
              <Answer>
                {pending.tools.length > 0 && <p className="mb-1 text-sm text-ink-subtle">{t('chat.tool', { tool: pending.tools.join(', ') })}</p>}
                {pending.error ? (
                  <div role="alert" className="rounded-xl border border-danger/40 p-3 text-sm text-danger">
                    {errorText(t, pending.error)}
                    {pending.retry && asks(pending.retry) && (
                      <button type="button" className="ml-2 underline" onClick={() => regenerate(pending.retry!)}>
                        {t('chat.retry')}
                      </button>
                    )}
                  </div>
                ) : pending.draft ? (
                  <Markdown text={pending.draft} />
                ) : (
                  <p className="animate-pulse text-ink-subtle">{t('chat.writing')}</p>
                )}
              </Answer>
            </article>
          )}
          {confirm && !busy && (
            <Allow
              key={confirm.call.id}
              call={confirm.call}
              left={confirm.left}
              onAllow={() => void send('', last?.id, { confirm: confirm.call }).catch(failed)}
            />
          )}
          <div ref={bottom} />
        </div>
      </div>
      <div className="px-4 pt-2 pb-2">
        <div className="mx-auto max-w-3xl">
          <Composer
            attach
            focus={focus}
            placeholder={start ? t('home.ask') : undefined}
            onType={setTyped}
            draft={draft}
            prompts={prompts.data}
            label={t('chat.send')}
            busy={busy}
            onStop={stop}
            onSend={(text, files) => send(text, last?.id, files.length ? { files: files.map(({ name, mime, data }) => ({ name, mime, data })) } : undefined)}
          />
          <div className="flex items-center justify-between gap-3 pt-2">
            <ModelPicker models={models} />
            <p className="flex-1 text-center text-sm text-ink-subtle">{t('chat.disclaimer')}</p>
          </div>
          {start && found?.(typed)}
          {start && !typed.trim() && (
            <div className="space-y-4 pt-4 text-center">
              <div className="flex flex-wrap justify-center gap-2">
                {tries.map((k) => (
                  <button
                    key={k}
                    type="button"
                    className="min-h-11 rounded-pin bg-pale px-4 font-semibold text-deep hover:bg-sky"
                    onClick={() => setDraft({ text: t(`${k}Text`) })}
                  >
                    {t(k)}
                  </button>
                ))}
              </div>
              {!current && (
                <div className="space-y-2">
                  <button
                    type="button"
                    aria-pressed={temporary}
                    onClick={() => setTemporary((v) => !v)}
                    className={`inline-flex min-h-11 items-center gap-1.5 rounded-full border px-3.5 py-1.5 text-sm ${
                      temporary ? 'border-primary bg-primary text-white' : 'border-line-strong bg-card hover:bg-muted'
                    }`}
                  >
                    <Icon name="clock" className="size-4" />
                    {t('chat.temporary')}
                  </button>
                  {temporary && <p className="text-sm text-ink-muted">{t('chat.temporaryHint')}</p>}
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

/** Allow asks the person to let a connector's call through, showing all it would send, until the server forgets it. */
function Allow({ call, left, onAllow }: { call: Confirm; left: number; onAllow: () => void }) {
  const t = useT();
  const [expired, setExpired] = useState(false);
  useEffect(() => {
    if (Number.isNaN(left)) return;
    const timer = setTimeout(() => setExpired(true), Math.max(left, 0));
    return () => clearTimeout(timer);
  }, [left]);
  if (expired) return <p className="text-sm text-ink-muted">{t('error.confirm_expired')}</p>;
  return (
    <Note>
      <p>{t('chat.confirm', { tool: `${call.connector}: ${call.tool.replace(/^c_.*?__/, '')}` })}</p>
      <dl className="max-h-72 space-y-2 overflow-y-auto text-sm">
        {Object.entries(call.args ?? {}).map(([name, value]) => (
          <div key={name}>
            <dt className="text-ink-muted">{name}</dt>
            <dd className="whitespace-pre-wrap wrap-anywhere">{typeof value === 'string' ? value : JSON.stringify(value, null, 2)}</dd>
          </div>
        ))}
      </dl>
      <button type="button" className="rounded-xl bg-primary px-5 py-2 font-semibold text-white hover:bg-primary-strong" onClick={onAllow}>
        {t('chat.confirm_yes')}
      </button>
    </Note>
  );
}

/** Answer is what the assistant wrote, beside its mark. */
function Answer({ children }: { children: ReactNode }) {
  return (
    <div className="flex gap-3">
      <AiMark className="mt-0.5 size-8" />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

function Controls(props: {
  conversation: string | null;
  message: Message;
  index: number;
  count: number;
  busy: boolean;
  /** again is whether the question can be edited, or answered again. */
  again: boolean;
  onPick: (delta: number) => void;
  onEdit: () => void;
  models: Model[];
  onRegenerate: (model?: string) => void;
}) {
  const t = useT();
  const [copied, setCopied] = useState(false);
  const { message, index, count, busy } = props;
  const button = 'rounded px-1.5 py-0.5 hover:bg-muted hover:text-ink disabled:opacity-40';
  return (
    <div className={`mt-1 flex flex-wrap items-center gap-1 text-sm text-ink-subtle ${message.role === 'user' ? '' : 'pl-9'}`}>
      {count > 1 && (
        <>
          <button type="button" className={button} aria-label={t('chat.prev')} disabled={index === 0} onClick={() => props.onPick(-1)}>
            ‹
          </button>
          <span>
            {index + 1}/{count}
          </span>
          <button type="button" className={button} aria-label={t('chat.next')} disabled={index === count - 1} onClick={() => props.onPick(1)}>
            ›
          </button>
        </>
      )}
      <button
        type="button"
        className={button}
        onClick={() => {
          void navigator.clipboard?.writeText(message.content);
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        }}
      >
        {copied ? t('chat.copied') : t('chat.copy')}
      </button>
      {message.role !== 'user' && props.conversation && <Rate conversation={props.conversation} message={message} className={button} />}
      {message.role === 'user' ? (
        props.again && (
          <button type="button" className={button} disabled={busy} onClick={props.onEdit}>
            {t('chat.edit')}
          </button>
        )
      ) : (
        <>
          {props.again && (
            <>
              <button type="button" className={button} disabled={busy} onClick={() => props.onRegenerate()}>
                {t('chat.regenerate')}
              </button>
              <RetryWith models={props.models} disabled={busy} onPick={(id) => props.onRegenerate(id)} />
            </>
          )}
          {message.model && props.models.length > 1 && <span className="px-1 text-ink-subtle">{label(props.models, message.model)}</span>}
        </>
      )}
    </div>
  );
}

/** Rate is the person's thumbs on an answer; pressing the chosen one again takes it back. */
function Rate({ conversation, message, className }: { conversation: string; message: Message; className: string }) {
  const t = useT();
  const client = useQueryClient();
  const [failed, setFailed] = useState(false);
  const rate = async (rating: number) => {
    const next = message.rating === rating ? 0 : rating;
    setFailed(false);
    try {
      await request('PUT', `/conversations/${conversation}/messages/${message.id}/feedback`, { rating: next });
      client.setQueryData<Conversation>(conversationKey(conversation), (c) =>
        c ? { ...c, messages: c.messages?.map((m) => (m.id === message.id ? { ...m, rating: next || undefined } : m)) } : c,
      );
    } catch {
      setFailed(true);
    }
  };
  return (
    <>
      <button type="button" className={className} aria-label={t('chat.good')} aria-pressed={message.rating === 1} onClick={() => void rate(1)}>
        <Icon name="thumbUp" className={`size-4 ${message.rating === 1 ? 'text-link' : ''}`} />
      </button>
      <button type="button" className={className} aria-label={t('chat.bad')} aria-pressed={message.rating === -1} onClick={() => void rate(-1)}>
        <Icon name="thumbDown" className={`size-4 ${message.rating === -1 ? 'text-danger' : ''}`} />
      </button>
      {failed && <span className="text-danger">{t('common.error')}</span>}
    </>
  );
}

/** Attachments shows a question's files: pictures as thumbnails, documents as links to download. */
function Attachments({ conversation, files }: { conversation: string; files: Attachment[] }) {
  const t = useT();
  return (
    <ul className="mb-2 flex max-w-[85%] flex-wrap justify-end gap-2" aria-label={t('chat.attached')}>
      {files.map((f) => {
        const href = `/api/v1/conversations/${conversation}/files/${f.id}`;
        return (
          <li key={f.id}>
            {isImage(f.mime) ? (
              <a href={href} target="_blank" rel="noreferrer">
                <img src={href} alt={f.name} loading="lazy" className="max-h-48 max-w-64 rounded-2xl border border-line object-cover" />
              </a>
            ) : (
              <a
                href={href}
                download={f.name}
                className="flex max-w-64 items-center gap-2 rounded-2xl border border-line bg-card px-3 py-2 text-sm hover:bg-muted"
              >
                <Icon name="file" className="size-4 shrink-0 text-ink-muted" />
                <span className="truncate">{f.name}</span>
              </a>
            )}
          </li>
        );
      })}
    </ul>
  );
}
