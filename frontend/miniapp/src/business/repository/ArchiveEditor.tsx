import { useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { PagePanel } from "@/shared/PagePanel";
import { Input } from "@/shared/ui/input";
import { Button } from "@/shared/ui/button";
type Repository = components["schemas"]["Repository"];
export function ArchiveEditor({
  repository,
  onChanged,
}: {
  repository: Repository;
  onChanged: (value: Repository) => void;
}) {
  const { request } = useSession(),
    { run } = useLatestRequest();
  const [busy, setBusy] = useState(false),
    [message, setMessage] = useState("");
  const archive = repository.status === "ACTIVE";
  const action = archive ? "封存儲存庫" : "解除封存";
  const fullName = repository.ownerId + "/" + repository.slug;
  return (
    <PagePanel heading={action}>
      <form
        className="grid gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (busy) return;
          const data = new FormData(e.currentTarget);
          setBusy(true);
          setMessage("");
          void run(
            (signal) =>
              request(
                (api, s) =>
                  api.PUT("/api/v1/repositories/{id}/archive", {
                    params: { path: { id: repository.id } },
                    body: {
                      archived: archive,
                      fullName: String(data.get("fullName") ?? ""),
                      reason: String(data.get("reason") ?? ""),
                      expectedVersion: repository.version,
                    },
                    signal: s,
                  }),
                { signal },
              ),
            (value) => {
              setBusy(false);
              onChanged(value);
            },
            (err) => {
              setBusy(false);
              setMessage(errorMessage(err));
            },
          );
        }}
      >
        {archive && (
          <label>
            封存原因
            <Input name="reason" required maxLength={500} />
          </label>
        )}
        <label>
          輸入完整名稱 {fullName} 以確認
          <Input name="fullName" required autoComplete="off" />
        </label>
        <Button type="submit" disabled={busy}>
          {action}
        </Button>
        {message && <p role="status">{message}</p>}
      </form>
    </PagePanel>
  );
}
