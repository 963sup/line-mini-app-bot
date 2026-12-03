"""Recover an interrupted organization creation using its original command."""
import shutil
import sys
from playwright.sync_api import expect, sync_playwright

base = sys.argv[1]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Fixture"})};""")
    receipts = {}
    def route_request(route):
        if not route.request.url.startswith(base + "/"):
            route.abort()
        elif route.request.method == "POST" and route.request.url in [base + "/api/v1/organizations", base + "/api/v1/enterprises"]:
            response = route.fetch()
            assert response.ok, response.text()
            results = receipts.setdefault(route.request.url.rsplit("/", 1)[-1], [])
            results.append((route.request.post_data_json, response.json()))
            if len(results) == 1:
                route.abort()
            else:
                route.fulfill(response=response)
        else:
            route.continue_()
    page.route("**/*", route_request)
    assert page.goto(base + "/miniapp?section=organizations").ok
    page.get_by_label("新組織名稱").fill("Field team")
    page.get_by_role("button", name="確認建立組織").click()
    expect(page.get_by_role("alert")).to_be_visible()
    page.reload()
    expect(page.get_by_label("新組織名稱")).to_have_value("Field team")
    page.get_by_role("button", name="重試建立組織").click()
    expect(page.get_by_text("擁有者",exact=True).first).to_be_visible()
    organizations = receipts["organizations"]
    assert len(organizations) == 2 and organizations[0] == organizations[1]
    assert page.url.endswith("organization=" + organizations[0][1]["organizationId"])
    page.goto(base + "/miniapp?section=enterprises")
    page.get_by_role("link", name="建立企業", exact=True).last.click()
    page.get_by_label("企業名稱").fill("Operations HQ")
    page.get_by_role("button", name="建立企業", exact=True).click()
    page.get_by_role("button", name="重試原企業名稱").click()
    expect(page.get_by_role("heading", name="Operations HQ")).to_be_visible()
    expect(page.get_by_role("tab", name="旗下組織")).to_be_visible()
    enterprises = receipts["enterprises"]
    assert len(enterprises) == 2 and enterprises[0] == enterprises[1]
    assert page.url.endswith("enterprise=" + enterprises[0][1]["id"])
    browser.close()
