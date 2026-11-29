"""Plan one legacy resource from a trusted, consistent offline JSON export."""
import datetime
import json
import sys
import uuid


def users(resource, key):
    values = resource.get(key, [])
    if not isinstance(values, list) or any(not isinstance(v, str) or not v.strip() for v in values):
        raise ValueError(f"invalid {key}")
    return set(values)


def plan(source):
    kind = source["kind"]
    resource = source["resource"]
    resource_id = source["id"]
    channel = source["channel"]
    revision = source["updateTime"]
    if not channel or str(uuid.UUID(resource_id)) != resource_id or not datetime.datetime.fromisoformat(revision).tzinfo:
        raise ValueError("invalid resource identity or updateTime")
    if kind not in ("organization", "enterprise") or resource.get("membershipMode", "") not in ("", "legacy"):
        raise ValueError("requires a legacy organization or enterprise")
    if resource.get("disabled", False) is not False:
        raise ValueError("review disabled resource separately")
    if source["relationships"] != [] or source["derivedTeamQualifications"] != [] or source["ownerState"] is not None:
        raise ValueError("existing relationship, generation history or owner state requires individual reconciliation")
    owner = resource.get("ownerUserId", "")
    if not isinstance(owner, str) or owner != owner.strip():
        raise ValueError("invalid ownerUserId")
    owners = users(resource, "ownerUserIds")
    managers = users(resource, "managerUserIds")
    members = users(resource, "memberUserIds")
    version = resource.get("membershipOwnerVersion", 0)
    if type(version) is not int or version < 0:
        raise ValueError("invalid owner version")
    owner_state = None
    if kind == "organization":
        if not owner or owners or managers:
            raise ValueError("missing owner or unmapped organization governance fields")
        roles = {user: "member" for user in members | {owner}}
        owner_state = {"ownerUserId": owner, "membershipOwnerVersion": version}
        before = {user: ("owner" if user == owner else "member") for user in roles}
    else:
        if owner:
            owners.add(owner)
        if not owners or members:
            raise ValueError("missing enterprise owner or unmapped direct members")
        roles = {user: "manager" for user in managers}
        roles.update({user: "owner" for user in owners})
        before = dict(roles)
    rows = [{"resourceType": kind, "resourceId": resource_id, "userId": user, "role": role,
             "status": "active", "version": 1, "generation": 1} for user, role in sorted(roles.items())]
    after = {row["userId"]: row["role"] for row in rows}
    if owner_state:
        after[owner_state["ownerUserId"]] = "owner"
    if after != before:
        raise ValueError("direct qualification comparison failed")
    return {"channel": channel, "kind": kind, "id": resource_id, "expectedUpdateTime": revision,
            "expectedMode": resource.get("membershipMode", ""), "directRolesBefore": before,
            "directRolesAfter": after, "relationships": rows, "ownerState": owner_state}


def decisions(rows):
    result = {}
    for row in rows:
        key = tuple(row[field] for field in ("actor", "resource", "action", "state"))
        if any(not isinstance(v, str) or not v for v in key) or key in result:
            raise ValueError("invalid or duplicate decision identity")
        if type(row["allowed"]) is not bool:
            raise ValueError("missing boolean decision")
        result[key] = row["allowed"]
    if not result:
        raise ValueError("empty acceptance matrix")
    return result


def compare(expected, before, after):
    keys = set(decisions([dict(case, allowed=False) for case in expected]))
    old, new = decisions(before), decisions(after)
    if keys != old.keys() or keys != new.keys():
        raise ValueError("incomplete or unexpected acceptance cases")
    changes = [list(key) + [old[key], new[key]] for key in sorted(keys) if old[key] != new[key]]
    if changes:
        raise ValueError("decision differences: " + json.dumps(changes, ensure_ascii=False))
    return {"matchingDecisions": len(keys)}


if __name__ == "__main__":
    try:
        data = json.load(sys.stdin)
        if sys.argv[1:] == ["--compare"]:
            result = compare(data["cases"], data["before"], data["after"])
        elif len(sys.argv) == 1:
            result = plan(data)
        else:
            raise ValueError("usage: membership_dry_run.py [--compare] < snapshot.json")
        print(json.dumps(result, ensure_ascii=False, sort_keys=True, indent=2))
    except (ValueError, TypeError, KeyError) as error:
        sys.exit(f"Stopped: {error}")
