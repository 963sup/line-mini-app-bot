"""Filter an organization repository's direct collaborators using the signed-in workspace."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, repository, member, outside = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"owner",
        getProfile:async()=>({displayName:"Owner"})};""")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    assert page.goto(f"{base}/miniapp/repositories?id={repository}").ok
    page.get_by_role("button", name="管理協作者").click()
    expect(page.get_by_text(member, exact=True)).to_be_visible()
    page.get_by_role("combobox", name="顯示範圍").select_option("outside")
    expect(page.get_by_text(outside, exact=True)).to_be_visible()
    expect(page.get_by_text(member, exact=True)).to_have_count(0)
    browser.close()
