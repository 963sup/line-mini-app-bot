import { OrganizationPage } from "../src/business/organization/OrganizationPage";
import { OrganizationTeams } from "../src/business/team/OrganizationTeams";
import { TeamPeople } from "../src/business/team/TeamPeople";
import { pressButton } from "./sidebar_dom";
import { Enterprise } from "../src/business/enterprise/Enterprise";
import React from "react";
import { test } from "node:test";
import assert from "node:assert/strict";
import { act } from "react";
import { flush, fixture } from "./workflow_fixture";
test("enterprise creation retains its original name after a lost response and later denial", async () => {
  const names: string[] = [];
  let saved = "";
  const f = await fixture(
    <Enterprise
      id="new"
      canCreate
      onSaved={(id) => {
        saved = id;
      }}
    />,
    "",
    async (r, next) => {
      if (!r.url.endsWith("/enterprises") || r.method !== "POST") return next(r);
      names.push((await r.clone().json()).name);
      if (names.length === 1) throw new Error("connection lost");
      if (names.length === 2)
        return Response.json(
          { error: { code: "forbidden", message: "denied", retrySameRequest: false } },
          { status: 403 },
        );
      return Response.json({ id: "existing", name: names[0] });
    },
  );
  try {
    const input = document.querySelector<HTMLInputElement>("input[name=value]")!;
    const submit = async () =>
      act(async () => {
        input.form!.requestSubmit();
        await flush();
      });
    input.value = "原企業";
    await submit();
    assert.equal(input.readOnly, true);
    input.value = "編輯後名稱";
    await submit();
    await submit();
    assert.deepEqual(names, ["原企業", "原企業", "原企業"]);
    assert.equal(saved, "existing");
  } finally {
    await f.dispose();
  }
});

test("enterprise management denial refreshes permissions and removes stale data", async () => {
  let denied = false;
  const f = await fixture(<Enterprise id="hq" onSaved={() => {}} />, "", async (r, next) => {
    if (r.url.endsWith("/enterprises/hq/membership") && r.method === "GET")
      return Response.json({ version: 1 });
    if (r.url.endsWith("/enterprises/hq/membership") && r.method === "PUT") {
      denied = true;
      return Response.json(
        { error: { code: "forbidden", message: "權限已變更" } },
        { status: 403 },
      );
    }
    if (r.url.endsWith("/enterprises/hq"))
      return Response.json({
        id: "hq",
        name: "企業",
        canManage: !denied,
        teams: [],
        organizations: denied ? [] : [{ id: "private", name: "過期組織" }],
      });
    return next(r);
  });
  try {
    assert.ok(document.body.textContent?.includes("過期組織"));
    const management = [...document.querySelectorAll<HTMLElement>('[role="tab"]')].find(
      (tab) => tab.textContent === "企業管理",
    )!;
    await act(async () => {
      pressButton(management as HTMLButtonElement);
      await flush();
    });
    await act(async () => {
      pressButton(
        [...document.querySelectorAll("button")].find((b) => b.textContent === "管理正式成員角色")!,
      );
      await flush();
    });
    const owner = [...document.querySelectorAll("form")].find((form) =>
      form.textContent?.includes("更新企業資格"),
    )!;
    owner.querySelector("input")!.value = "member";
    await act(async () => {
      owner.requestSubmit();
      await flush();
    });
    assert.ok(denied);
    assert.ok(
      [...document.querySelectorAll("h2")].some((heading) => heading.textContent === "企業"),
    );
    assert.doesNotMatch(document.body.textContent!, /更新企業資格|加入組織|過期組織/);
  } finally {
    await f.dispose();
  }
});

test("organization team binding uses the selected scope and reloads its list", async () => {
  let bound = false,
    reads = 0;
  const f = await fixture(<OrganizationTeams organizationId="org1" />, "", async (r, next) => {
    if (r.url.endsWith("/teams/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/management")) {
      assert.equal(r.method, "PUT");
      assert.deepEqual(await r.json(), {
        managementScope: "organization",
        managementId: "org1",
        initialMaintainerUserId: "maintainer",
        groupId: "C" + "a".repeat(32),
      });
      bound = true;
      return new Response(null, { status: 204 });
    }
    if (r.url.endsWith("/organizations/org1/teams")) {
      reads++;
      return Response.json({
        canBindTeam: true,
        teams: bound
          ? [
              {
                teamId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
                name: "排班組",
                managementScope: "organization",
              },
            ]
          : [],
      });
    }
    return next(r);
  });
  try {
    const form = document.querySelector("form")!;
    form.querySelector("input")!.value = "C" + "a".repeat(32);
    form.querySelector<HTMLInputElement>('[name="teamId"]')!.value =
      "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    form.querySelector<HTMLInputElement>('[name="maintainer"]')!.value = "maintainer";
    await act(async () => {
      form.requestSubmit();
      await flush();
    });
    assert.ok(bound);
    assert.equal(reads, 2);
    assert.match(document.body.textContent!, /排班組/);
  } finally {
    await f.dispose();
  }
});

for (const role of ["member", "maintainer", "removed"] as const) {
  test(`team roster submits ${role} with the current member version and refreshes on 204`, async () => {
    const userId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    let version = 2;
    let currentRole = role === "member" ? "maintainer" : "member";
    const f = await fixture(<TeamPeople teamId="team1" />, "", async (r, next) => {
      const path = new URL(r.url).pathname;
      if (path === "/api/v1/teams/team1/members" && r.method === "GET")
        return Response.json({
          canManageMembers: true,
          canManageMaintainers: true,
          members: [
            {
              memberId: "member",
              userId,
              version,
              role: currentRole,
              active: currentRole !== "removed",
            },
          ],
        });
      if (path === `/api/v1/teams/team1/members/${userId}` && r.method === "PUT") {
        const body = await r.clone().json();
        assert.equal(body.role, role);
        assert.equal(body.expectedVersion, 2);
        assert.match(body.requestId, /^[0-9a-f-]{36}$/);
        version++;
        currentRole = role;
        return new Response(null, { status: 204 });
      }
      return next(r);
    });
    try {
      const rosterReads = () =>
        f.requests.filter((r) => r.method === "GET" && r.url.endsWith("/team1/members")).length;
      const initialReads = rosterReads();
      await act(async () => {
        const selectMember = [...document.querySelectorAll("button")].find(
          (button) => button.textContent === "選取成員",
        );
        assert.ok(selectMember);
        pressButton(selectMember);
        await flush();
      });
      await act(async () => {
        const select = document.querySelector<HTMLSelectElement>('select[name="role"]')!;
        select.value = role;
        select.dispatchEvent(new Event("change", { bubbles: true }));
        select.form!.requestSubmit();
        await flush();
      });
      assert.equal(version, 3);
      assert.equal(f.requests.filter((r) => r.method === "PUT").length, 1);
      assert.equal(rosterReads(), initialReads + 1);
      const roster = document.querySelector("ul")?.textContent ?? "";
      if (role === "removed") assert.doesNotMatch(roster, new RegExp(userId));
      else
        assert.match(
          roster,
          new RegExp(`${userId}（${role === "maintainer" ? "維護者" : "成員"}）`),
        );
    } finally {
      await f.dispose();
    }
  });
}

test("organization owner confirms transfer to the selected member and loses management controls", async () => {
  const memberId = "a".repeat(64);
  const transfers: unknown[] = [];
  let changed = 0;
  const f = await fixture(
    <OrganizationPage organizationId="org1" onChanged={() => changed++} onLeave={() => {}}>
      {null}
    </OrganizationPage>,
    "",
    async (r, next) => {
      if (r.url.endsWith("/organizations/org1/members")) {
        const isOwner = transfers.length === 0;
        return Response.json({
          organizationName: "工程組織",
          isOwner,
          canLeave: !isOwner,
          canTransferOwnership: isOwner,
          members: [{ memberId, self: false, owner: !isOwner, canReceiveOwnership: isOwner }],
        });
      }
      if (r.url.endsWith("/organizations/org1/owner") && r.method === "PUT") {
        transfers.push(await r.clone().json());
        return new Response(null, { status: 204 });
      }
      return next(r);
    },
  );
  try {
    await act(async () => {
      const management = [...document.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find(
        (button) => button.textContent === "管理",
      );
      assert.ok(management);
      pressButton(management);
      await flush();
    });
    const control = [...document.querySelectorAll("button")].find(
      (b) => b.textContent === "移轉所有權",
    )!;
    assert.equal(control.disabled, true);
    await act(async () => {
      const select = [...document.querySelectorAll("label")]
        .find((label) => label.textContent?.includes("新擁有者"))!
        .querySelector("select")!;
      select.value = memberId;
      select.dispatchEvent(new Event("change", { bubbles: true }));
      await flush();
      pressButton(control);
      await flush();
    });
    assert.deepEqual(transfers, []);
    const dialog = document.querySelector('[role="alertdialog"]');
    assert.ok(dialog?.textContent?.includes(memberId));
    await act(async () => {
      const confirm = [...dialog!.querySelectorAll("button")].find(
        (b) => b.textContent === "移轉所有權",
      );
      assert.ok(confirm);
      pressButton(confirm);
      await flush();
    });
    assert.deepEqual(transfers, [{ memberId }]);
    assert.equal(changed, 1);
    assert.doesNotMatch(document.body.textContent!, /新擁有者|移轉所有權/);
  } finally {
    await f.dispose();
  }
});

test("enterprise teams bind, assign and remove through existing APIs and retain uncertain inputs", async () => {
  let reads = 0,
    writes = 0;
  const calls: { method: string; path: string; body?: unknown }[] = [];
  const f = await fixture(<Enterprise id="hq" onSaved={() => {}} />, "", async (r, next) => {
    if (r.url.endsWith("/enterprises/hq")) {
      reads++;
      return Response.json({
        id: "hq",
        name: "總公司",
        canManage: false,
        canManageTeams: true,
        organizations: [{ id: "ineligible", name: "僅供查看" }],
        assignableOrganizations: [
          { id: "org1", name: "台灣" },
          { id: "org2", name: "日本" },
        ],
        teams: [{ id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", name: "資安組" }],
      });
    }
    if (r.url.endsWith("/teams/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/management")) {
      calls.push({ method: r.method, path: new URL(r.url).pathname, body: await r.json() });
      return new Response(null, { status: 204 });
    }
    if (r.url.includes("/enterprise-teams/")) {
      calls.push({ method: r.method, path: new URL(r.url).pathname });
      writes++;
      return writes === 1
        ? Response.json(
            { error: { code: "unavailable", message: "連線中斷", retrySameRequest: true } },
            { status: 503 },
          )
        : writes === 2
          ? Response.json(
              { error: { code: "invalid_input", message: "本次被拒絕", retrySameRequest: false } },
              { status: 400 },
            )
          : new Response(null, { status: 204 });
    }
    return next(r);
  });
  try {
    const tab = [...document.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find(
      (t) => t.textContent === "企業團隊",
    )!;
    await act(async () => {
      pressButton(tab);
      await flush();
    });
    const binding = document.querySelector("form")!;
    binding.querySelector("input")!.value = "C" + "a".repeat(32);
    binding.querySelector<HTMLInputElement>('[name="teamId"]')!.value =
      "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    binding.querySelector<HTMLInputElement>('[name="maintainer"]')!.value = "maintainer";
    await act(async () => {
      binding.requestSubmit();
      await flush();
    });
    assert.deepEqual(calls[0].body, {
      managementScope: "enterprise",
      managementId: "hq",
      initialMaintainerUserId: "maintainer",
      groupId: "C" + "a".repeat(32),
    });
    const assignment = [...document.querySelectorAll("form")].find((f) =>
      f.textContent?.includes("送出指派設定"),
    )!;
    assert.doesNotMatch(assignment.textContent!, /僅供查看/);
    await act(async () => {
      assignment.requestSubmit();
      await flush();
    });
    assert.match(assignment.textContent!, /結果待確認/);
    assert.ok(assignment.querySelector("fieldset")!.disabled);
    // Even if the controls are changed programmatically, retry sends the original request.
    assignment.querySelector<HTMLSelectElement>('[name="organizationId"]')!.value = "org2";
    await act(async () => {
      assignment.requestSubmit();
      await flush();
    });
    assert.ok(
      assignment.querySelector("fieldset")!.disabled,
      "a later rejection cannot resolve an earlier unknown outcome",
    );
    await act(async () => {
      assignment.requestSubmit();
      await flush();
    });
    assert.deepEqual(calls[1], calls[3]);
    assert.deepEqual(calls[1], calls[2]);
    assert.equal(
      calls[2].path,
      "/api/v1/organizations/org1/enterprise-teams/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
    );
    assignment.querySelector<HTMLSelectElement>('[name="action"]')!.value = "remove";
    await act(async () => {
      assignment.requestSubmit();
      await flush();
    });
    assert.equal(calls[4].method, "DELETE");
    assert.equal(
      calls[4].path,
      "/api/v1/organizations/org2/enterprise-teams/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
    );
    assert.equal(reads, 4);
  } finally {
    await f.dispose();
  }
});

test("team binding denial stays visible and enterprise permissions refresh", async () => {
  let denied = false;
  let finishRefresh!: () => void;
  const refresh = new Promise<void>((resolve) => {
    finishRefresh = resolve;
  });
  const f = await fixture(<Enterprise id="hq" onSaved={() => {}} />, "", async (r, next) => {
    if (r.url.endsWith("/teams/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/management")) {
      denied = true;
      return Response.json(
        { error: { code: "forbidden", message: "團隊管理權限已變更", retrySameRequest: false } },
        { status: 403 },
      );
    }
    if (r.url.endsWith("/enterprises/hq")) {
      if (denied) await refresh;
      return Response.json({
        id: "hq",
        name: "總公司",
        canManage: !denied,
        canManageTeams: !denied,
        organizations: [],
        teams: [],
      });
    }
    return next(r);
  });
  try {
    await act(async () => {
      pressButton(
        [...document.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find(
          (t) => t.textContent === "企業團隊",
        )!,
      );
      await flush();
    });
    const form = document.querySelector("form")!;
    form.querySelector("input")!.value = "C" + "a".repeat(32);
    form.querySelector<HTMLInputElement>('[name="teamId"]')!.value =
      "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    form.querySelector<HTMLInputElement>('[name="maintainer"]')!.value = "maintainer";
    await act(async () => {
      form.requestSubmit();
      await flush();
    });
    assert.ok(denied);
    assert.doesNotMatch(document.body.textContent!, /設定團隊|送出指派設定/);
    await act(async () => {
      finishRefresh();
      await flush();
    });
    assert.match(document.body.textContent!, /團隊管理權限已變更/);
    assert.doesNotMatch(document.body.textContent!, /設定團隊|送出指派設定|企業管理/);
  } finally {
    await f.dispose();
  }
});

for (const scope of ["企業", "組織"]) {
  test(scope + " audit tab and its team's audit tab keep separate scopes", async () => {
    const view =
      scope === "企業" ? (
        <Enterprise id="hq" onSaved={() => {}} />
      ) : (
        <OrganizationPage organizationId="org1" onChanged={() => {}} onLeave={() => {}}>
          <OrganizationTeams organizationId="org1" />
        </OrganizationPage>
      );
    const team = {
      id: "g1",
      teamId: "g1",
      name: "排班組",
      managementScope: "organization",
      auditHistoryStatus: "unavailable",
    };
    const f = await fixture(view, "", async (request, next) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/enterprises/hq"))
        return Response.json({
          id: "hq",
          name: "測試企業",
          organizations: [],
          teams: [team],
          auditHistoryStatus: "unavailable",
        });
      if (path.endsWith("/org1/members"))
        return Response.json({
          organizationName: "測試組織",
          members: [],
          auditHistoryStatus: "unavailable",
        });
      if (path.endsWith("/org1/teams")) return Response.json({ teams: [team] });
      return next(request);
    });
    const clickTab = async (list: string, label: string) => {
      const tabs = document.querySelector(`[role=tablist][aria-label="${list}"]`);
      const tab = [...tabs!.querySelectorAll<HTMLButtonElement>("[role=tab]")].find(
        (item) => item.textContent === label,
      );
      assert.ok(tab);
      await act(async () => {
        pressButton(tab);
        await flush();
      });
    };
    try {
      await clickTab(scope + "功能", "稽核");
      assert.match(
        document.body.textContent!,
        new RegExp("測試" + scope + "的修改歷史尚未開放查詢"),
      );
      await clickTab(scope + "功能", scope === "組織" ? "團隊" : "企業團隊");
      document.querySelector("details")!.open = true;
      await clickTab("排班組團隊功能", "稽核");
      assert.match(document.body.textContent!, /排班組的修改歷史尚未開放查詢/);
    } finally {
      await f.dispose();
    }
  });
}

test("enterprise management retries only the original action and target", async () => {
  const changes: unknown[] = [];
  const f = await fixture(<Enterprise id="hq" onSaved={() => {}} />, "", async (r, next) => {
    if (r.url.endsWith("/enterprises/hq"))
      return Response.json({
        id: "hq",
        name: "企業",
        canManage: true,
        teams: [],
        organizations: [],
      });
    if (!r.url.endsWith("/membership")) return next(r);
    if (r.method === "GET") return Response.json({ version: 1 });
    changes.push(await r.json());
    if (changes.length === 1)
      return Response.json(
        { error: { code: "unavailable", message: "待確認", retrySameRequest: true } },
        { status: 503 },
      );
    return new Response(null, { status: 204 });
  });
  try {
    const tab = [...document.querySelectorAll<HTMLElement>('[role="tab"]')].find(
      (t) => t.textContent === "企業管理",
    )!;
    await act(async () => {
      pressButton(tab as HTMLButtonElement);
      await flush();
    });
    await act(async () => {
      pressButton(
        [...document.querySelectorAll("button")].find((b) => b.textContent === "管理正式成員角色")!,
      );
      await flush();
    });
    const owner = [...document.forms].find((form) => form.textContent?.includes("更新企業資格"))!;
    const org = [...document.forms].find((form) => form.textContent?.includes("加入組織"))!;
    const input = owner.querySelector("input")!;
    input.value = "member-A";
    const submit = async () =>
      act(async () => {
        owner.requestSubmit();
        await flush();
      });
    await submit();
    assert.equal(org.querySelector("button")!.disabled, true);
    input.value = "member-B";
    await submit();
    assert.equal(changes.length, 2);
    assert.equal((changes[0] as { userId: string }).userId, "member-A");
    assert.deepEqual(changes, [changes[0], changes[0]]);
  } finally {
    await f.dispose();
  }
});

for (const role of ["member", "manager", "owner", "removed"]) {
  test(`enterprise ${role} submission requires the current revision and retains it on retry`, async () => {
    let versionReads = 0;
    const bodies: unknown[] = [];
    const f = await fixture(<Enterprise id="hq" onSaved={() => {}} />, "", async (r, next) => {
      if (r.url.endsWith("/enterprises/hq"))
        return Response.json({
          id: "hq",
          name: "HQ",
          canManage: true,
          organizations: [],
          teams: [],
        });
      if (!r.url.endsWith("/enterprises/hq/membership")) return next(r);
      if (r.method === "GET") {
        versionReads++;
        return versionReads === 1
          ? Response.json({ error: { code: "not_found", message: "資格已變更" } }, { status: 404 })
          : Response.json({ version: 7 });
      }
      bodies.push(await r.json());
      return bodies.length === 1
        ? Response.json(
            { error: { code: "unavailable", message: "待確認", retrySameRequest: true } },
            { status: 503 },
          )
        : new Response(null, { status: 204 });
    });
    try {
      const tab = [...document.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find(
        (t) => t.textContent === "企業管理",
      )!;
      await act(async () => {
        pressButton(tab);
        await flush();
      });
      const manage = [...document.querySelectorAll("button")].find(
        (b) => b.textContent === "管理正式成員角色",
      )!;
      await act(async () => {
        pressButton(manage);
        await flush();
      });
      assert.match(document.body.textContent!, /資格已變更/);
      assert.equal(document.querySelector('select[name="role"]'), null);
      assert.equal(bodies.length, 0);
      await act(async () => {
        pressButton(manage);
        await flush();
      });
      const form = [...document.forms].find((f) => f.querySelector('select[name="role"]'))!;
      form.querySelector("input")!.value = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
      form.querySelector("select")!.value = role;
      for (let i = 0; i < 2; i++)
        await act(async () => {
          form.requestSubmit();
          await flush();
        });
      assert.equal(bodies.length, 2);
      assert.deepEqual(bodies[0], bodies[1]);
      assert.equal((bodies[0] as { expectedVersion: number }).expectedVersion, 7);
      assert.equal((bodies[0] as { role: string }).role, role);
      assert.match(document.body.textContent!, /已更新企業資格/);
    } finally {
      await f.dispose();
    }
  });
}

for (const isOwner of [false, true]) {
  test(
    isOwner
      ? "the organization owner cannot exit before transfer"
      : "a member confirms an exit for the selected organization",
    async () => {
      let changed = 0;
      let left = 0;
      const requests: Request[] = [];
      const f = await fixture(
        <OrganizationPage organizationId="org1" onChanged={() => changed++} onLeave={() => left++}>
          {null}
        </OrganizationPage>,
        "",
        async (r, next) => {
          if (r.url.endsWith("/organizations/org1/members") && r.method === "GET")
            return Response.json({
              organizationName: "測試組織",
              isOwner,
              canLeave: !isOwner,
              members: [],
            });
          if (r.method === "DELETE") {
            requests.push(r);
            return new Response(null, { status: 204 });
          }
          return next(r);
        },
      );
      const click = async (button: HTMLButtonElement) =>
        act(async () => {
          pressButton(button);
          await flush();
        });
      try {
        const manage = [...document.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find(
          (tab) => tab.textContent === "管理",
        );
        assert.ok(manage);
        await click(manage);
        const trigger = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
          (button) => button.textContent === "退出組織",
        );
        if (isOwner) {
          assert.equal(trigger, undefined);
          assert.equal(requests.length, 0);
          return;
        }
        assert.ok(trigger);
        await click(trigger);
        assert.equal(requests.length, 0);
        const confirm = [
          ...document.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button'),
        ].find((button) => button.textContent === "退出組織");
        assert.ok(confirm);
        await click(confirm);
        assert.equal(requests.length, 1);
        assert.equal(new URL(requests[0].url).pathname, "/api/v1/organizations/org1/membership");
        assert.ok(requests[0].headers.get("Idempotency-Key"));
        assert.equal(changed, 1);
        assert.equal(left, 1);
      } finally {
        await f.dispose();
      }
    },
  );
}

for (const outcome of ["member", "removed", "revoked"]) {
  test(`organization roster and removal use the selected organization: ${outcome}`, async () => {
    const isOwner = outcome !== "member";
    const memberId = "b".repeat(64);
    const requests: Request[] = [];
    const rosters: string[] = [];
    const f = await fixture(
      <OrganizationPage organizationId="org1" onChanged={() => {}} onLeave={() => {}}>
        {null}
      </OrganizationPage>,
      "",
      async (r, next) => {
        const path = new URL(r.url).pathname;
        if (r.method === "GET" && path === "/api/v1/organizations/org1/members") {
          rosters.push(path);
          if (requests.length > 0 && outcome === "revoked")
            return Response.json(
              { error: { code: "not_found", message: "成員資格已變更" } },
              { status: 404 },
            );
          return Response.json({
            organizationName: "測試組織",
            isOwner,
            canLeave: !isOwner,
            members: requests.length
              ? []
              : [{ memberId, self: false, canRemove: isOwner, canReceiveOwnership: isOwner }],
          });
        }
        if (r.method === "DELETE") {
          requests.push(r);
          return outcome === "revoked"
            ? Response.json(
                { error: { code: "not_found", message: "成員資格已變更" } },
                { status: 404 },
              )
            : new Response(null, { status: 204 });
        }
        return next(r);
      },
    );
    try {
      assert.equal(document.querySelectorAll('[role="listitem"]').length, 1);
      const remove = [...document.querySelectorAll("button")].find((b) => b.textContent === "移除");
      if (!isOwner) {
        assert.equal(remove, undefined);
        assert.equal(requests.length, 0);
        return;
      }
      assert.ok(remove);
      await act(async () => {
        pressButton(remove);
        await flush();
      });
      assert.equal(requests.length, 0);
      const dialog = document.querySelector('[role="alertdialog"]');
      assert.ok(dialog?.textContent?.includes(memberId));
      const confirm = [...dialog!.querySelectorAll("button")].find(
        (b) => b.textContent === "移除成員",
      );
      assert.ok(confirm);
      await act(async () => {
        pressButton(confirm);
        await flush();
      });
      assert.equal(requests.length, 1);
      assert.equal(
        new URL(requests[0].url).pathname,
        `/api/v1/organizations/org1/members/${memberId}`,
      );
      assert.ok(requests[0].headers.get("Idempotency-Key"));
      assert.ok(rosters.length >= 2);
      assert.equal(document.querySelectorAll('[role="listitem"]').length, 0);
      if (outcome === "revoked") assert.match(document.body.textContent!, /成員資格已變更/);
    } finally {
      await f.dispose();
    }
  });
}
