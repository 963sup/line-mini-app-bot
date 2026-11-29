"""Initialize a synthetic Membership workspace in a local Firestore emulator."""
import hashlib
import json
import os
import re
import urllib.error
import urllib.request


def key(*parts):
    return hashlib.sha256(json.dumps(parts, separators=(",", ":")).encode()).hexdigest()


def fixtures():
    user = "U" + "1" * 32
    enterprise = "10000000-0000-4000-8000-000000000001"
    organization = "10000000-0000-4000-8000-000000000002"
    team = "10000000-0000-4000-8000-000000000003"
    group = "C" + "1" * 32
    records = {
        f"enterprises/{enterprise}": dict(name="Development enterprise", createdBy=user),
        f"organizations/{organization}": dict(name="Development organization", enterpriseId=enterprise, createdBy=user),
        f"teamLineGroups/{group}": dict(teamId=team, name="Development team", lineEventAt="2026-01-01T00:00:00Z", lineEventId="development-join", lineDisconnected=False),
        f"teams/{team}": dict(groupId=group, name="Development team", status="ACTIVE", initialMaintainerUserId=user, managementScope="organization", managementId=organization),
        "resourceMembershipStates/" + key("organization", organization): dict(ownerUserId=user, membershipOwnerVersion=1),
    }
    for kind, rid, role in (("enterprise", enterprise, "owner"), ("organization", organization, "member"), ("team", team, "maintainer")):
        record = dict(resourceType=kind, resourceId=rid, userId=user, role=role, status="active", generation=1, version=1)
        if kind == "team":
            record.update(parentKind="organization", parentId=organization, parentGeneration=1)
        records["memberships/" + key(kind, rid, user)] = record
    return records


def main():
    host = os.environ.get("FIRESTORE_EMULATOR_HOST", "")
    if not re.fullmatch(r"127\.0\.0\.1:[0-9]{1,5}", host):
        raise SystemExit("Set FIRESTORE_EMULATOR_HOST to 127.0.0.1:<port>.")
    database = "projects/demo-membership/databases/(default)"
    base = f"http://{host}/v1/{database}/documents"
    writes = []
    for path, record in fixtures().items():
        path = "channels/development/" + path
        fields = {}
        for name, value in record.items():
            if name == "lineEventAt":
                fields[name] = {"timestampValue": value}
            elif isinstance(value, bool):
                fields[name] = {"booleanValue": value}
            elif isinstance(value, int):
                fields[name] = {"integerValue": str(value)}
            else:
                fields[name] = {"stringValue": value}
        try:
            with urllib.request.urlopen(base + "/" + path) as response:
                existing = json.load(response)
            if existing["fields"] != fields:
                raise SystemExit(f"Existing fixture differs at {path}. No writes submitted.")
            writes.append({"verify": existing["name"], "currentDocument": {"updateTime": existing["updateTime"]}})
        except urllib.error.HTTPError as error:
            if error.code != 404:
                raise
            writes.append({"update": {"name": database + "/documents/" + path, "fields": fields}, "currentDocument": {"exists": False}})
    request = urllib.request.Request(base + ":commit", json.dumps({"writes": writes}).encode(), {"Content-Type": "application/json"})
    with urllib.request.urlopen(request) as response:
        print(f"Validated {len(json.load(response)['writeResults'])} development fixtures.")


if __name__ == "__main__":
    main()
