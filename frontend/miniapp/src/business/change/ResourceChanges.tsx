import { useState } from "react";
import { createAPIClient, type components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";

const labels: Record<string, string> = {
  state: "狀態",
  closeReason: "結案原因",
  title: "標題",
  body: "內文",
};

type Props = { repositoryId: string; id: string; kind: "issue" | "wiki"; version: number };
type Read = (
  api: ReturnType<typeof createAPIClient>,
  signal: AbortSignal,
) => ReturnType<typeof fetchChanges>;
function fetchChanges(
  api: ReturnType<typeof createAPIClient>,
  signal: AbortSignal,
  props: Props,
  from: number,
  to: number,
) {
  const params = { path: { repositoryId: props.repositoryId, id: props.id }, query: { from, to } };
  return props.kind === "issue"
    ? api.GET("/api/v1/repositories/{repositoryId}/issues/{id}/changes", { params, signal })
    : api.GET("/api/v1/repositories/{repositoryId}/wiki-pages/{id}/changes", { params, signal });
}
export function ResourceChanges(props: Props) {
  const { request } = useSession();
  return <Comparison {...props} load={(read, signal) => request(read, { signal })} />;
}
export function PublicResourceChanges(props: Props) {
  return (
    <Comparison
      {...props}
      load={async (read, signal) => {
        const { data, response } = await read(createAPIClient(window.location.origin), signal);
        if (!data)
          throw Object.assign(new Error("無法讀取版本差異。"), { httpStatus: response.status });
        return data;
      }}
    />
  );
}
function Comparison(
  props: Props & {
    load: (read: Read, signal: AbortSignal) => Promise<components["schemas"]["ResourceChange"]>;
  },
) {
  const { version, load } = props;
  const { run, cancel } = useLatestRequest();
  const [from, setFrom] = useState(String(Math.max(1, version - 1)));
  const [to, setTo] = useState(String(version));
  const [result, setResult] = useState<components["schemas"]["ResourceChange"]>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  function reset() {
    cancel();
    setBusy(false);
    setError("");
    setResult(undefined);
  }
  function compare() {
    reset();
    setBusy(true);
    void run(
      (signal) => load((api, s) => fetchChanges(api, s, props, Number(from), Number(to)), signal),
      (value) => {
        setResult(value);
        setBusy(false);
      },
      (err) => {
        setBusy(false);
        setError(
          (err as { httpStatus?: number })?.httpStatus === 404
            ? "找不到可比較的版本。"
            : errorMessage(err),
        );
      },
    );
  }
  if (version < 2) return <p>目前只有一個版本，無法比較。</p>;
  return (
    <section aria-label="版本比較" className="grid gap-2">
      <div className="flex flex-wrap items-end gap-2">
        <label>
          起始版本
          <Input
            type="number"
            min={1}
            max={version - 1}
            value={from}
            onChange={(e) => {
              reset();
              setFrom(e.target.value);
            }}
          />
        </label>
        <label>
          結束版本
          <Input
            type="number"
            min={2}
            max={version}
            value={to}
            onChange={(e) => {
              reset();
              setTo(e.target.value);
            }}
          />
        </label>
        <Button
          type="button"
          variant="outline"
          disabled={
            busy ||
            !Number.isInteger(Number(from)) ||
            !Number.isInteger(Number(to)) ||
            Number(from) < 1 ||
            Number(to) > version ||
            Number(from) >= Number(to)
          }
          onClick={compare}
        >
          比較版本
        </Button>
      </div>
      {error && <p role="alert">{error}</p>}
      {result && (
        <div>
          <p>
            第 {result.fromVersion} 版 {result.fromAuthor?.displayName}（
            {new Date(result.fromAt).toLocaleString()}）至第 {result.toVersion} 版{" "}
            {result.toAuthor?.displayName}（{new Date(result.toAt).toLocaleString()}）
          </p>
          {result.fields.length === 0 ? (
            <p>可比較的欄位沒有變更。</p>
          ) : (
            <dl>
              {result.fields.map((f) => (
                <div key={f.field}>
                  <dt>{labels[f.field] ?? f.field}</dt>
                  <dd className="whitespace-pre-wrap break-words">變更前：{f.before || "空白"}</dd>
                  <dd className="whitespace-pre-wrap break-words">變更後：{f.after || "空白"}</dd>
                </div>
              ))}
            </dl>
          )}
        </div>
      )}
    </section>
  );
}
