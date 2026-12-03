import { useRef, useState, type ReactNode } from "react";
import { Button } from "@/shared/ui/button";
import { errorMessage, rejectedAttempt, useLatestRequest } from "@/shared/http/lifecycle";
// A later rejection only describes that attempt; it cannot resolve a prior unknown result.
export function ResourceAction({
  label,
  children,
  execute,
  onChanged,
  onDenied,
}: {
  label: string;
  children: ReactNode;
  execute: (data: FormData, signal: AbortSignal) => Promise<unknown>;
  onChanged: () => void;
  onDenied?: (error: unknown) => void;
}) {
  const { run } = useLatestRequest();
  const pending = useRef<((signal: AbortSignal) => Promise<unknown>) | null>(null);
  const writing = useRef(false);
  const [busy, setBusy] = useState(false),
    [retry, setRetry] = useState(false),
    [message, setMessage] = useState("");
  return (
    <form
      aria-label={label}
      className="grid gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        if (writing.current) return;
        const data = new FormData(event.currentTarget);
        pending.current ??= (signal) => execute(data, signal);
        writing.current = true;
        setBusy(true);
        setMessage("");
        void run(
          pending.current,
          () => {
            pending.current = null;
            writing.current = false;
            setBusy(false);
            setRetry(false);
            setMessage("已完成。");
            onChanged();
          },
          (error) => {
            writing.current = false;
            setBusy(false);
            const response = error as { httpStatus?: number } | undefined;
            const uncertain = retry || !rejectedAttempt(error, ["conflict", "not_configured"]);
            if (!uncertain) pending.current = null;
            setRetry(uncertain);
            setMessage(errorMessage(error) + (uncertain ? " 結果待確認，請重試原操作。" : ""));
            if ([401, 403, 404].includes(response?.httpStatus ?? 0)) onDenied?.(error);
          },
        );
      }}
    >
      <fieldset disabled={busy || retry} className="grid min-w-0 gap-2">
        {children}
      </fieldset>
      <Button className="justify-self-start" disabled={busy}>
        {retry ? "重試原操作" : label}
      </Button>
      {message && <p role="status">{message}</p>}
    </form>
  );
}
