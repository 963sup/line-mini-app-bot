import { AppFrame } from "../shell/AppFrame";
import { GeolocationTest } from "../diagnostics/geolocation-test/GeolocationTest";
export default function GeolocationTestPage() {
  return (
    <AppFrame title="定位測試" workflow="geolocation-test">
      <GeolocationTest />
    </AppFrame>
  );
}
