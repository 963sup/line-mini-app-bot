"""Read a public repository overview in Chromium with an anonymous browser."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, repository_id, organization_id = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(
        executable_path=shutil.which("chromium"), args=["--no-sandbox"]
    )
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.route(
        "**/*",
        lambda route: route.continue_()
        if route.request.url.startswith(base + "/")
        else route.abort(),
    )
    assert page.goto(f"{base}/repository-overview?id={repository_id}").ok
    expect(page.get_by_role("heading", name="Visibility test")).to_be_visible()
    expect(page.get_by_text("new-slug", exact=True)).to_be_visible()
    expect(page.get_by_text("Public label", exact=True)).to_be_visible()
    page.get_by_role("link", name="議題", exact=True).click()
    page.get_by_role("link", name="Test issue", exact=True).click()
    expect(page.get_by_role("heading", name="Test issue", exact=True)).to_be_visible()
    assert page.goto(f"{base}/o/{organization_id}/old-slug/issues/1").ok
    expect(page.get_by_role("heading", name="Test issue", exact=True)).to_be_visible()
    assert page.url == f"{base}/o/{organization_id}/new-slug/issues/1"
    page.get_by_role("button", name="比較版本", exact=True).click()
    expect(page.get_by_text("變更前：not_planned", exact=True)).to_be_visible()
    expect(page.get_by_text("變更後：open", exact=True)).to_be_visible()
    assert page.context.cookies() == []
    browser.close()
