import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "db"))
from membership_dry_run import compare, plan


class MigrationTests(unittest.TestCase):
    def setUp(self):
        self.snapshot = {
            "channel": "demo", "kind": "organization",
            "id": "11111111-1111-4111-8111-111111111111",
            "updateTime": "2026-01-01T00:00:00Z",
            "resource": {"ownerUserId": "owner", "memberUserIds": ["member", "member"]},
            "relationships": [], "ownerState": None, "derivedTeamQualifications": [],
        }

    def test_reproducible_and_exact(self):
        result = plan(self.snapshot)
        self.assertEqual(result, plan(self.snapshot))
        self.assertEqual(len(result["relationships"]), 2)
        self.assertEqual(result["ownerState"]["ownerUserId"], "owner")
        self.assertEqual(result["ownerState"]["membershipOwnerVersion"], 0)

    def test_conflicts_stop(self):
        for field, value in [("relationships", [{}]), ("ownerState", {}),
                             ("derivedTeamQualifications", [{}])]:
            with self.subTest(field=field), self.assertRaises(ValueError):
                plan(dict(self.snapshot, **{field: value}))

    def test_comparison_requires_complete_identical_decisions(self):
        case = {"actor": "former", "resource": "team", "action": "getGroup", "state": "rejoined"}
        denied, allowed = dict(case, allowed=False), dict(case, allowed=True)
        self.assertEqual(compare([case], [denied], [denied]), {"matchingDecisions": 1})
        for after in ([], [allowed], [denied, denied]):
            with self.assertRaises(ValueError):
                compare([case], [denied], after)

    def test_unmapped_organization_manager_stops(self):
        self.snapshot["resource"]["managerUserIds"] = ["manager"]
        with self.assertRaises(ValueError):
            plan(self.snapshot)


if __name__ == "__main__":
    unittest.main()
