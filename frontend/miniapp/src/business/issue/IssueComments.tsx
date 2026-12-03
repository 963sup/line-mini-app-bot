import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { CommentByline } from "@/shared/CommentByline";
import { errorMessage, rejectedAttempt, useLatestRequest } from "@/shared/http/lifecycle";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { FormField } from "@/shared/FormField";
import { Button } from "@/shared/ui/button";
import { Textarea } from "@/shared/ui/textarea";

type Comment = components["schemas"]["IssueComment"];
const commentsPath = "/api/v1/repositories/{repositoryId}/issues/{id}/comments";

export function IssueComments({
  repositoryId,
  id,
  disabled,
  onStateChange,
}: {
  repositoryId: string;
  id: string;
  disabled: boolean;
  onStateChange: (dirty: boolean, blocked: boolean) => void;
}) {
  const { request, user } = useSession();
  const read = useLatestRequest(),
    write = useLatestRequest();
  const [items, setItems] = useState<Comment[]>([]),
    [cursor, setCursor] = useState("");
  const [loaded, setLoaded] = useState(false),
    [reading, setReading] = useState(false);
  const [readError, setReadError] = useState(""),
    [status, setStatus] = useState("");
  const [body, setBody] = useState(""),
    [busy, setBusy] = useState(false),
    [unknown, setUnknown] = useState(false);
  const pending = useRef<{ body: string; key: string } | null>(null),
    locked = useRef(false);
  const load = useCallback(
    (after = "") => {
      setReadError("");
      setReading(true);
      void read.run(
        (signal) =>
          request(
            (api, s) =>
              api.GET(commentsPath, {
                params: { path: { repositoryId, id }, query: { cursor: after || undefined } },
                signal: s,
              }),
            { signal },
          ),
        (page) => {
          setItems((previous) => (after ? [...previous, ...page.items] : page.items));
          setCursor(page.nextCursor);
          setReading(false);
          setLoaded(true);
        },
        (err) => {
          setItems([]);
          setCursor("");
          setReading(false);
          setLoaded(false);
          setReadError(errorMessage(err));
        },
      );
    },
    [read.run, request, repositoryId, id],
  );
  useEffect(() => {
    if (user) load();
    return read.cancel;
  }, [load, read.cancel, user]);
  useEffect(() => {
    onStateChange(body.length > 0, busy || unknown);
  }, [body, busy, unknown, onStateChange]);
  useEffect(() => () => onStateChange(false, false), [onStateChange]);
  function submit(event: FormEvent) {
    event.preventDefault();
    if (!user || disabled || locked.current || (!loaded && !unknown) || !body.trim()) return;
    const attempt = pending.current ?? { body: body.trim(), key: crypto.randomUUID() };
    const retry = unknown;
    pending.current = attempt;
    locked.current = true;
    setBusy(true);
    setStatus("");
    onStateChange(true, true);
    void write.run(
      (signal) =>
        request(
          (api, s) =>
            api.POST(commentsPath, {
              params: { path: { repositoryId, id }, header: { "Idempotency-Key": attempt.key } },
              body: { body: attempt.body },
              signal: s,
            }),
          { signal },
        ),
      () => {
        locked.current = false;
        pending.current = null;
        setBody("");
        setBusy(false);
        setUnknown(false);
        setStatus("已新增問題留言。");
        load();
      },
      (err) => {
        locked.current = false;
        setBusy(false);
        const uncertain = retry || !rejectedAttempt(err);
        if (!uncertain) pending.current = null;
        setUnknown(uncertain);
        setStatus(errorMessage(err) + (uncertain ? " 結果待確認，請重試原留言。" : ""));
        if ([401, 403, 404].includes((err as { httpStatus?: number })?.httpStatus ?? 0)) {
          read.cancel();
          setItems([]);
          setCursor("");
          setLoaded(false);
          setReading(false);
          setReadError(errorMessage(err));
        }
      },
    );
  }
  return (
    <section aria-label="問題留言" className="grid gap-3">
      <h3 className="font-semibold">留言</h3>
      <ReadFeedback
        busy={reading}
        message={readError}
        onRetry={readError ? () => load() : undefined}
      />
      {items.length > 0 && (
        <ul className="grid gap-3">
          {items.map((entry) => (
            <li key={entry.id}>
              <p className="text-sm text-muted-foreground">
                <CommentByline author={entry.author} createdAt={entry.createdAt} />
              </p>
              <p className="whitespace-pre-wrap break-words">{entry.body}</p>
            </li>
          ))}
        </ul>
      )}
      {loaded && items.length === 0 && <p>尚無留言。</p>}
      {cursor && (
        <Button variant="outline" disabled={reading || busy} onClick={() => load(cursor)}>
          載入更多留言
        </Button>
      )}
      {user && (loaded || unknown) && (
        <form onSubmit={submit} className="grid gap-2">
          <FormField>
            問題留言內容
            <Textarea
              required
              maxLength={4000}
              value={body}
              disabled={disabled || busy || unknown}
              onChange={(e) => setBody(e.target.value)}
            />
          </FormField>
          <Button type="submit" disabled={disabled || busy || !body.trim()}>
            {unknown ? "重試原留言" : "新增問題留言"}
          </Button>
        </form>
      )}
      {status && <p role="status">{status}</p>}
    </section>
  );
}
