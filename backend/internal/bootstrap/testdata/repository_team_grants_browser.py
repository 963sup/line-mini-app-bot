"""Save and reload a direct team grant from the repository workspace."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, repository_id, team_id = sys.argv[1:]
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
    page.get_by_role("combobox", name="團隊", exact=True).select_option(team_id)
    page.get_by_role("combobox", name="角色", exact=True).select_option("write")
    page.get_by_role("button", name="套用團隊直接授權").click()
    expect(page.locator('select[name="teamId"] option:checked')).to_have_text(f"{team_id} · write")
    assert page.reload().ok
    expect(page.get_by_role("combobox", name="角色", exact=True)).to_have_value("write")
    browser.close()
