"""Exercise the exported Team form and the external group ID submitted by Attendance."""
import shutil
import sys
from datetime import date, timedelta
from uuid import UUID

from playwright.sync_api import expect, sync_playwright

base, actor, org, group, repo_group = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,isInClient:()=>false,
        getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Tester"})};""")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    page.goto(base + "/miniapp?menu=account")
    expect(page.get_by_role("heading",name="個人設定")).to_be_visible()
    page.get_by_role("link", name="探索", exact=True).click()
    expect(page.get_by_role("search")).to_be_visible()
    expect(page.get_by_role("button", name="搜尋", exact=True)).to_be_enabled()
    page.get_by_role("textbox", name="儲存庫名稱").fill("不存在的儲存庫")
    with page.expect_response(lambda r: "/api/v1/explore?" in r.url) as search:
        page.get_by_role("button", name="搜尋", exact=True).click()
    assert search.value.status == 200, search.value.text()
    expect(page.get_by_text("找不到結果。", exact=True)).to_be_visible()
    page.goto(base + "/miniapp?menu=teams")
    page.goto(base + "/miniapp?organization=" + org)
    page.get_by_role("tab", name="團隊", exact=True).click()
    teams_url = f"{base}/api/v1/organizations/{org}/teams"
    create = page.get_by_role("form", name="建立團隊", exact=True)
    create.get_by_label("團隊名稱", exact=True).fill("Browser team")
    create.get_by_label("初始維護者的平台使用者 ID", exact=True).fill(actor)
    with page.expect_response(lambda r: r.request.method == "GET" and r.url == teams_url) as refreshed:
        with page.expect_response(lambda r: r.request.method == "POST" and r.url == teams_url) as created:
            create.get_by_role("button", name="建立團隊", exact=True).click()
    assert created.value.status == 200, created.value.text()
    team_id = created.value.json()["teamId"]
    assert str(UUID(team_id)) == team_id
    assert "groupId" not in created.value.request.post_data_json
    assert refreshed.value.ok and any(t["teamId"] == team_id for t in refreshed.value.json()["teams"])
    bind = page.get_by_role("form", name="更新聊天室連結", exact=True)
    bind.get_by_label("要變更連結的團隊 ID", exact=True).fill(team_id)
    bind.get_by_label("要連結或解除的 LINE 群組 ID", exact=True).fill(group)
    with page.expect_response(lambda r: r.request.method == "GET" and r.url == teams_url) as refreshed:
        with page.expect_response(lambda r: r.request.method == "PUT" and r.url == f"{base}/api/v1/teams/{team_id}/line-binding") as linked:
            bind.get_by_role("button", name="更新聊天室連結", exact=True).click()
    assert linked.value.status == 204, linked.value.text()
    assert refreshed.value.ok and any(t["teamId"] == team_id for t in refreshed.value.json()["teams"])
    page.locator('input[name="lookupTeam"]').fill(team_id)
    with page.expect_response(lambda response: response.request.method == "GET" and response.url.endswith("/teams/" + team_id + "/line-binding")) as binding:
        page.get_by_role("button", name="查詢團隊連結").click()
    assert binding.value.status == 200, binding.value.text()
    assert binding.value.json()["groupId"] == group
    expect(page.get_by_text("Browser team", exact=True)).to_be_visible()
    page.get_by_text("Browser team", exact=True).click()
    page.get_by_label("Browser team團隊功能").get_by_role("tab", name="成員", exact=True).click()
    target = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
    page.get_by_label("成員的平台使用者 ID").fill(target)
    def save_member():
        with page.expect_response(lambda r: r.request.method=="PUT" and r.url.endswith("/members/"+target)) as changed:
            page.get_by_role("button", name="儲存成員資格").click()
        assert changed.value.status == 204, changed.value.text()
    save_member()
    row = page.locator("details[open] ul > li").filter(has_text=target+"（成員）")
    expect(row).to_be_visible()
    row.get_by_role("button", name="選取成員").click()
    page.locator('select[name="role"]').select_option("removed")
    save_member()
    expect(row).to_have_count(0)
    with page.expect_response(lambda response: response.url.endswith("/groups")) as catalog:
        page.goto(base + "/miniapp/missing-punch")
    assert any(item["groupId"] == group for item in catalog.value.json()["items"])
    page.locator("#correction-group").select_option(group)
    yesterday = (date.today() - timedelta(days=1)).isoformat()
    page.locator("#correction-start").fill(yesterday + "T09:00")
    page.locator("#correction-end").fill(yesterday + "T18:00")
    page.locator("#correction-reason").fill("Browser attendance regression")
    page.get_by_role("checkbox", name="我已確認上下班及休息時間。未填休息時間表示沒有休息。").check()
    with page.expect_response(lambda r: r.request.method == "POST" and r.url.endswith("/corrections")) as correction:
        page.locator("#submit-correction").click()
    assert correction.value.request.post_data_json["groupId"] == group
    assert correction.value.status == 202, correction.value.text()
    page.goto(base + "/miniapp?menu=group-setup&group=" + repo_group)
    expect(page.get_by_text("目前沒有你可開啟的本群組儲存庫。", exact=True)).to_be_visible()
    page.get_by_text("建立新儲存庫", exact=True).click()
    page.get_by_label("儲存庫名稱").fill("Browser repository")
    page.get_by_label("網址名稱").fill("browser-repository")
    with page.expect_response(lambda r: r.request.method == "PUT" and "/repositories/" in r.url) as created:
        page.get_by_role("button", name="建立儲存庫", exact=True).click()
    assert created.value.status == 204, created.value.text()
    assert created.value.request.post_data_json["slug"] == "browser-repository"
    expect(page.locator('input[name="groupId"]')).to_have_value(repo_group)
    def change_link():
        with page.expect_response(lambda r: r.request.method == "PUT" and r.url.endswith("/line-binding")) as change:
            page.get_by_role("button", name="更新儲存庫聊天室").click()
        assert change.value.status == 204, change.value.text()
    repo_id = created.value.url.split("/")[-1]
    resolved = page.request.get(base + f"/api/v1/owners/user/{actor}/repositories/browser-repository")
    assert resolved.status == 200 and resolved.json()["id"] == repo_id, resolved.text()
    page.goto(base + "/miniapp?menu=group-setup&group=" + repo_group)
    page.get_by_text("申請或核准跨人員連結",exact=True).click()
    page.locator('select[name="kind"]').select_option("repository")
    page.get_by_label("資源 ID",exact=True).fill(repo_id)
    with page.expect_response(lambda r: "/binding-requests/" in r.url) as submitted:
        page.get_by_role("button",name="提出連結申請").click()
    assert submitted.value.status==204, submitted.value.text()
    code=submitted.value.url.split("/")[-1]
    page.locator('select[name="approvalAction"]').select_option("approve")
    page.get_by_label("申請編號",exact=True).fill(code)
    with page.expect_response(lambda r: r.url.endswith(code)) as consent:
        page.get_by_role("button",name="以聊天室設定人核准").click()
    assert consent.value.status==204,consent.value.text()
    page.goto(base + "/miniapp/repositories?id=" + repo_id + "&setupGroup=" + repo_group)
    page.locator('input[name="approval"]').fill(code)
    change_link()
    with page.expect_response(lambda r: r.request.method == "GET" and r.url.endswith("/line-binding")) as lookup:
        page.get_by_role("button", name="查詢儲存庫連結").click()
    assert lookup.value.json()["groupId"] == repo_group
    page.goto(base + "/miniapp?menu=group-setup&group=" + repo_group)
    expect(page.get_by_text("本群組團隊：Team", exact=True)).to_be_visible()
    page.get_by_role("link", name="開啟本群組儲存庫").click()
    page.locator('select[name="action"]').select_option("unlink")
    change_link()
    browser.close()
