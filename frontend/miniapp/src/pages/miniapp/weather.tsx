import { WeatherQuery } from "@/business/weather/WeatherQuery";
import { Shell } from "@/shell/Shell";

export default function WeatherPage() {
  return (
    <Shell title="天氣查詢" workflow="weather">
      <WeatherQuery />
    </Shell>
  );
}
