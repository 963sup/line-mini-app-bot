import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/router";
import Link from "next/link";
import { useSession } from "@/identity/Session";
import { useOrganizationSelection } from "./OrganizationSelection";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { FormField } from "@/shared/FormField";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";

type Creation = { name: string; requestId: string; organizationId?: string };

export function CreateOrganization({ actor }: { actor: string }) {
  const { request } = useSession();
  const { refresh } = useOrganizationSelection();
  const router = useRouter();
  const storageKey = "organization:create:" + actor;
  const [name, setName] = useState("");
  const [command, setCommand] = useState<Creation>();
  const [message, setMessage] = useState("");
  const [ready, setReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const { run } = useLatestRequest();
  useEffect(() => {
    try {
      const raw = window.sessionStorage.getItem(storageKey);
      if (raw) {
        const saved = JSON.parse(raw) as Creation;
        if (
          typeof saved.name !== "string" ||
          typeof saved.requestId !== "string" ||
          (saved.organizationId !== undefined && typeof saved.organizationId !== "string")
        )
          throw new Error("無法讀取建立紀錄。");
        setCommand(saved);
        setName(saved.name);
      }
      setReady(true);
    } catch (err) {
      setMessage(errorMessage(err));
    }
  }, [storageKey]);
  const href = (id: string) => "/miniapp?" + new URLSearchParams({ organization: id });
  function submit(event: FormEvent) {
    event.preventDefault();
    if (!ready || sending.current || command?.organizationId) return;
    const next: Creation = command ?? { name: name.trim(), requestId: crypto.randomUUID() };
    if (!next.name) return;
    try {
      window.sessionStorage.setItem(storageKey, JSON.stringify(next));
    } catch (err) {
      setMessage(errorMessage(err));
      return;
    }
    sending.current = true;
    setBusy(true);
    setCommand(next);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.POST("/api/v1/organizations", {
              signal: s,
              body: { name: next.name, requestId: next.requestId },
            }),
          { signal },
        ),
      (created) => {
        const saved = { ...next, organizationId: created.organizationId };
        setCommand(saved);
        setBusy(false);
        sending.current = false;
        try {
          window.sessionStorage.setItem(storageKey, JSON.stringify(saved));
        } catch (err) {
          setMessage(errorMessage(err));
        }
        refresh();
        void router
          .push(href(created.organizationId))
          .catch((err) => setMessage(errorMessage(err)));
      },
      (err) => {
        setMessage(errorMessage(err));
        setBusy(false);
        sending.current = false;
        if ((err as { httpStatus?: number }).httpStatus === 400) {
          window.sessionStorage.removeItem(storageKey);
          setCommand(undefined);
        }
      },
    );
  }
  return (
    <form onSubmit={submit}>
      <FormField>
        新組織名稱
        <Input
          required
          maxLength={120}
          value={name}
          disabled={!!command || !ready}
          onChange={(e) => setName(e.target.value)}
        />
      </FormField>
      {command?.organizationId ? (
        <>
          <Link href={href(command.organizationId)}>開啟已建立的組織</Link>
          <Button
            type="button"
            onClick={() => {
              window.sessionStorage.removeItem(storageKey);
              setName("");
              setCommand(undefined);
              setMessage("");
            }}
          >
            建立另一個組織
          </Button>
        </>
      ) : (
        <Button type="submit" disabled={!ready || busy || !name.trim()}>
          {command ? "重試建立組織" : "確認建立組織"}
        </Button>
      )}
      {message && <p role="alert">{message}</p>}
    </form>
  );
}
