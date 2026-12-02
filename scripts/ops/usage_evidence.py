"""Read aggregate Cloud Monitoring usage, without reading individual requests or logs."""
import argparse
import json
import subprocess
from pathlib import Path
from datetime import datetime, timedelta, timezone
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen


def summarize(project, token, window, metric, scope, align, operation):
    query = dict(window, filter=f'metric.type="{metric}"' + scope, **{
        "aggregation.alignmentPeriod": "300s", "aggregation.perSeriesAligner": align})
    count, result = 0, None
    while True:
        url = f"https://monitoring.googleapis.com/v3/projects/{project}/timeSeries?" + urlencode(query)
        request = Request(url, headers={"Authorization": "Bearer " + token, "x-goog-user-project": project})
        with urlopen(request, timeout=20) as response:
            page = json.load(response)
        if page.get("executionErrors"):
            raise ValueError("Monitoring returned partial data")
        for series in page.get("timeSeries", []):
            for point in series.get("points", []):
                value = point["value"]
                number = int(value["int64Value"]) if "int64Value" in value else value["doubleValue"]
                result = number if result is None else operation(result, number)
                count += 1
        if not page.get("nextPageToken"):
            return {"points": count, "value": result}
        query["pageToken"] = page["nextPageToken"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for field in ("project", "region", "service", "queue"):
        parser.add_argument("--" + field, required=True)
    args = parser.parse_args()
    gcloud = Path(__file__).resolve().parents[1] / "tooling/gcloud.sh"
    token = subprocess.check_output([gcloud, "auth", "print-access-token"], text=True).strip()
    end = datetime.now(timezone.utc) - timedelta(minutes=5)
    window = {"interval.startTime": (end - timedelta(days=1)).isoformat(), "interval.endTime": end.isoformat()}
    run = f' AND resource.labels.service_name="{args.service}" AND resource.labels.location="{args.region}"'
    queue = f' AND resource.labels.queue_id="{args.queue}" AND resource.labels.location="{args.region}"'
    add = lambda a, b: a + b
    metrics = [
        ("requests", "run.googleapis.com/request_count", run, "ALIGN_SUM", add),
        ("5xx", "run.googleapis.com/request_count", run + ' AND metric.labels.response_code_class="5xx"', "ALIGN_SUM", add),
        ("max_5min_series_p95_ms", "run.googleapis.com/request_latencies", run, "ALIGN_PERCENTILE_95", max),
        ("billable_instance_seconds", "run.googleapis.com/container/billable_instance_time", run, "ALIGN_SUM", add),
        ("project_document_reads", "firestore.googleapis.com/document/read_count", "", "ALIGN_SUM", add),
        ("project_document_writes", "firestore.googleapis.com/document/write_count", "", "ALIGN_SUM", add),
        ("queue_attempts", "cloudtasks.googleapis.com/queue/task_attempt_count", queue, "ALIGN_SUM", add),
        ("peak_queue_depth", "cloudtasks.googleapis.com/queue/depth", queue, "ALIGN_MAX", max),
    ]
    print(json.dumps(dict(window, project=args.project, region=args.region, service=args.service, queue=args.queue)))
    failed = False
    for name, metric, scope, align, op in metrics:
        try:
            print(name, json.dumps(summarize(args.project, token, window, metric, scope, align, op)))
        except HTTPError as error:
            print(name, "unavailable", error.code)
            failed = True
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
