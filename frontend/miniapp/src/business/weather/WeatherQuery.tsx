import React, { useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { PagePanel } from "@/shared/PagePanel";
import { Status } from "@/shared/Status";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { locate } from "@/shared/location/position";
import { displayTime } from "@/shared/time/time";
import { Button } from "@/shared/ui/button";

export function WeatherQuery() {
  const { user, request } = useSession();
  const { run } = useLatestRequest();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [forecast, setForecast] = useState<components["schemas"]["WeatherForecast"]>();

  function query() {
    if (busy || !user) return;
    setBusy(true);
    setNotice("正在定位並查詢預報……");
    setForecast(undefined);
    void run(
      async (signal) => {
        const { latitude, longitude } = await locate(signal);
        return request(
          (client, s) =>
            client.POST("/api/v1/weather/forecasts", {
              signal: s,
              body: { latitude, longitude },
            }),
          { signal },
        );
      },
      (value) => {
        setForecast(value);
        setNotice("");
        setBusy(false);
      },
      (err) => {
        setNotice(errorMessage(err));
        setBusy(false);
      },
    );
  }

  return (
    <PagePanel
      heading="天氣查詢"
      description="使用目前位置查詢中央氣象署的縣市預報。位置僅供本次比對。"
    >
      <Button id="weather-query" className="self-start" disabled={!user || busy} onClick={query}>
        使用目前位置查詢
      </Button>
      <Status>{user ? notice : "請先登入以查詢天氣。"}</Status>
      <div aria-live="polite">
        {forecast && (
          <section className="space-y-2">
            <h3 className="font-semibold">
              {forecast.region} · {forecast.nearby ? "鄰近縣市預報" : "縣市預報"}
            </h3>
            <p className="text-sm text-muted-foreground">
              臺灣時間 <time dateTime={forecast.start}>{displayTime(forecast.start)}</time> 至{" "}
              <time dateTime={forecast.end}>{displayTime(forecast.end)}</time>
            </p>
            <p>{forecast.description}</p>
          </section>
        )}
      </div>
    </PagePanel>
  );
}
