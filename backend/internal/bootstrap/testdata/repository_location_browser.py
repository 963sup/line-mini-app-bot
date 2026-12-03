"""Open a renamed repository and its Issue through their authorized aliases."""
import shutil
import sys
from urllib.parse import quote

from playwright.sync_api import expect, sync_playwright


base, alias, canonical, title, repository_name = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(
        executable_path=shutil.which("chromium"), args=["--no-sandbox"]
    )
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"fixture",
        getProfile:async()=>({displayName:"Fixture"})};""")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    repository_alias = alias.rsplit("/issues/", 1)[0]
    repository_canonical = canonical.rsplit("/issues/", 1)[0]
    for address in (repository_alias, "/miniapp?liff.state=" + quote(repository_alias, safe="")):
        assert page.goto(base + address).ok
        expect(page.get_by_role("heading", name=repository_name, level=2, exact=True)).to_be_visible()
        expect(page).to_have_url(base + repository_canonical)
    assert page.reload().ok
    expect(page.get_by_role("heading", name=repository_name, level=2, exact=True)).to_be_visible()
    for address in (alias, "/miniapp?liff.state=" + quote(alias, safe="")):
        assert page.goto(base + address).ok
        expect(page.get_by_label("標題", exact=True)).to_have_value(title)
        expect(page).to_have_url(base + canonical)
    assert page.reload().ok
    expect(page.get_by_label("標題", exact=True)).to_have_value(title)
    browser.close()
