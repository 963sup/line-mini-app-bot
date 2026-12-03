"""Change repository visibility with explicit confirmation in Chromium."""
from collections import deque
from urllib.parse import urlsplit
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, repository_id, enterprise_id, organization_id, full_name = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(
        executable_path=shutil.which("chromium"), args=["--no-sandbox"]
    )
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"fixture",
        getProfile:async()=>({displayName:"Fixture"})};""")
    page.route(
        "**/*",
        lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort(),
    )
    assert page.goto(f"{base}/miniapp/repositories?id={repository_id}").ok
    page.get_by_role("button", name="讀取可見性設定").click()
    for option, label in [("public", "公開"), ("private", "私人")]:
        page.get_by_role("combobox", name="可見性", exact=True).select_option(option)
        page.get_by_role("button", name="變更可見性", exact=True).click()
        dialog = page.get_by_role("alertdialog")
        expect(dialog).to_contain_text(label)
        dialog.get_by_role("button", name="確認變更", exact=True).click()
        expect(page.get_by_text(f"目前為「{label}」。")).to_be_visible()
        if option == "public":
            explore = browser.new_page(ignore_https_errors=True)
            events = deque(maxlen=40)
            explore.on("pageerror", lambda error: events.append(f"pageerror: {str(error)[:300]}"))
            explore.on("console", lambda msg: events.append(f"console {msg.type}: {msg.text[:300]}"))
            explore.on("requestfailed", lambda req: events.append(f"failed {urlsplit(req.url).path}: {req.failure}"))
            explore.on("response", lambda res: events.append(f"HTTP {res.status} {urlsplit(res.url).path}")
                       if "/api/" in res.url else None)
            explore.add_init_script("""
// Capture values at the actual browser events; the fixture uses synthetic accounts.
for (const type of ["input", "click", "submit"]) {
  document.addEventListener(type, (event) => {
    const form = event.target.closest("form[role=search]");
    if (form) console.info("search", type, form.querySelector("input").value);
  }, true);
}
""")
            explore.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
                isInClient:()=>false,getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Fixture"})};""")
            explore.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
            assert explore.goto(f"{base}/miniapp/explore").ok
            search = explore.get_by_role("search")
            search.get_by_role("textbox").fill("Visibility test")
            try:
                with explore.expect_response(lambda response: urlsplit(response.url).path == "/api/v1/explore") as response:
                    search.get_by_role("button", name="搜尋").click()
            except Exception:
                state = explore.evaluate("""() => {
                  const form = document.querySelector('form[role=search]');
                  return {
                    url: location.pathname + location.search,
                    input: form?.querySelector('input')?.value,
                    buttonDisabled: form?.querySelector('button')?.disabled,
                    status: Array.from(document.querySelectorAll('[role=status]'), el => el.textContent.slice(0, 250))
                  };
                }""")
                print("Explore form:", state, "Browser events:", list(events), file=sys.stderr)
                raise
            assert response.value.ok, (response.value.status, response.value.text())
            assert any(item["id"] == repository_id for item in response.value.json()["items"]), response.value.text()
            result = explore.get_by_role("link", name="Visibility test", exact=True)
            result.click()
            expect(explore).to_have_url(f"{base}/repository-overview?id={repository_id}")
            explore.go_back()
            expect(search.get_by_role("textbox")).to_have_value("Visibility test")
            expect(result).to_be_visible()
            explore.close()
    page.get_by_label("封存原因").fill("現場工作已完結")
    page.get_by_label(f"輸入完整名稱 {full_name} 以確認").fill(full_name)
    page.get_by_role("button", name="封存儲存庫", exact=True).click()
    expect(page.get_by_text("已封存", exact=True)).to_be_visible()
    page.get_by_label(f"輸入完整名稱 {full_name} 以確認").fill(full_name)
    page.get_by_role("button", name="解除封存", exact=True).click()
    expect(page.get_by_role("button", name="封存儲存庫", exact=True)).to_be_visible()
    assert page.goto(f"{base}/miniapp?enterprise={enterprise_id}").ok
    page.get_by_role("tab", name="企業管理").click()
    page.get_by_label("組織 ID", exact=True).fill(organization_id)
    page.get_by_role("button", name="讀取組織關聯").click()
    page.get_by_role("button", name="確認加入組織").click()
    expect(page.get_by_text("已加入組織。", exact=True)).to_be_visible()
    page.get_by_role("button", name="確認解除企業關聯").click()
    expect(page.get_by_text("已解除企業關聯。", exact=True)).to_be_visible()
    browser.close()
