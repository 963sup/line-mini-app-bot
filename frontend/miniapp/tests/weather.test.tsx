import assert from "node:assert/strict";
import { test } from "node:test";
import React, { act } from "react";
import { WeatherQuery } from "../src/business/weather/WeatherQuery";
import { fixture, flush, position } from "./workflow_fixture";

test("weather uses location on demand, shows the CWA period and clears stale results on retry", async () => {
  const f = await fixture(<WeatherQuery />, "", async (r, next) => {
    if (!r.url.endsWith("/weather/forecasts")) return next(r);
    assert.equal(r.method, "POST");
    assert.equal(r.headers.get("X-CSRF-Token"), "c".repeat(43));
    assert.deepEqual(await r.json(), { latitude: 25, longitude: 121 });
    return Response.json({
      region: "臺北市",
      description: "多雲，降雨機率 20%。",
      nearby: true,
      start: "2026-12-03T06:00:00+08:00",
      end: "2026-12-03T18:00:00+08:00",
    });
  });
  try {
    assert.equal(f.watchers.length, 0);
    await f.click("weather-query");
    assert.equal(f.node<HTMLButtonElement>("weather-query").disabled, true);
    await act(async () => {
      f.watchers[0].ok(position);
      await flush();
    });
    assert.match(document.body.textContent!, /臺北市 · 鄰近縣市預報/);
    assert.match(document.body.textContent!, /2026-12-03 06:00:00/);
    assert.match(document.body.textContent!, /多雲，降雨機率 20%/);
    assert.ok(f.watchers[0].cleared);
    await f.click("weather-query");
    await act(async () => {
      f.watchers[1].fail!({ code: 1 } as GeolocationPositionError);
      await flush();
    });
    assert.match(document.body.textContent!, /未取得定位權限/);
    assert.doesNotMatch(document.body.textContent!, /臺北市/);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/weather/forecasts")).length, 1);
    await f.click("logout");
    assert.equal(f.node<HTMLButtonElement>("weather-query").disabled, true);
  } finally {
    await f.dispose();
  }
});
