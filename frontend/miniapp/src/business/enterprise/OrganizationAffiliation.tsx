import { useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { useLatestRequest, errorMessage } from "@/shared/http/lifecycle";
import { Input } from "@/shared/ui/input";
import { Button } from "@/shared/ui/button";

type Affiliation = components["schemas"]["EnterpriseOrganizationAffiliation"];

export function OrganizationAffiliation({
  enterpriseId,
  disabled,
  onChanged,
}: {
  enterpriseId: string;
  disabled: boolean;
  onChanged: () => void;
}) {
  const { request } = useSession();
  const { run } = useLatestRequest();
  const [organizationId, setOrganizationId] = useState("");
  const [state, setState] = useState<Affiliation>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const blocked = disabled || busy;
  const path = { enterpriseId, organizationId: organizationId.trim() };
  function submit() {
    if (blocked || !path.organizationId) return;
    setBusy(true);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            state
              ? api.PUT(
                  "/api/v1/enterprises/{enterpriseId}/organizations/{organizationId}/affiliation",
                  {
                    params: { path },
                    body: { attached: !state.attached, expectedRevision: state.revision },
                    signal: s,
                  },
                )
              : api.GET(
                  "/api/v1/enterprises/{enterpriseId}/organizations/{organizationId}/affiliation",
                  { params: { path }, signal: s },
                ),
          { signal },
        ),
      (next) => {
        setState(next);
        setBusy(false);
        if (state) {
          setMessage(next.attached ? "已加入組織。" : "已解除企業關聯。");
          onChanged();
        }
      },
      (err) => {
        setState(undefined);
        setBusy(false);
        setMessage(errorMessage(err));
      },
    );
  }
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
      className="grid gap-2"
    >
      <label>
        組織 ID
        <Input
          id="enterprise-affiliation-organization"
          required
          value={organizationId}
          disabled={blocked}
          onChange={(e) => {
            setOrganizationId(e.target.value);
            setState(undefined);
            setMessage("");
          }}
        />
      </label>
      {state && (
        <p>
          {state.attached ? "解除後，依此企業關聯取得的儲存庫讀權會失效。" : "此組織尚未加入企業。"}
        </p>
      )}
      <Button type="submit" disabled={blocked || !organizationId.trim()}>
        {state ? (state.attached ? "確認解除企業關聯" : "確認加入組織") : "讀取組織關聯"}
      </Button>
      {message && <p role="status">{message}</p>}
    </form>
  );
}
