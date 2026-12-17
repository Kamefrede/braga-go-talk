"""Checks the scoring half of ai.sh against hand-written reviewer outputs.

Run: python3 -m unittest test_score.py
"""

import unittest
from pathlib import Path

import score

SAMPLES = Path(__file__).resolve().parent / "samples"


class ScoreTest(unittest.TestCase):
    def test_perfect_review_catches_everything(self):
        findings = score.parse_findings((SAMPLES / "perfect.txt").read_text())
        result = score.score("large", findings)
        self.assertEqual(result["caught"], 9)
        self.assertEqual(result["total"], 9)
        self.assertEqual(result["missed"], [])
        self.assertEqual(result["false_positives"], [])
        self.assertEqual(result["duplicates"], 0)

    def test_flawed_review_has_one_miss_and_one_false_positive(self):
        findings = score.parse_findings((SAMPLES / "flawed.txt").read_text())
        result = score.score("large", findings)
        self.assertEqual(result["caught"], 8)
        self.assertEqual([m["key"] for m in result["missed"]], ["raw_event"])
        self.assertEqual(
            [(f["file"], f["line"], f["key"]) for f in result["false_positives"]],
            [("payments/payouts.go", 86, "pending_review")],
        )
        self.assertEqual(result["duplicates"], 1)

    def test_constant_reported_at_its_definition_counts(self):
        result = score.score("large", [{"file": "payments/payouts.go", "line": 11, "key": "keyPayoutID"}])
        self.assertEqual(result["caught_keys"], ["payoutID"])

    def test_pi_jsonl_sums_usage_and_scores_final_text(self):
        record = score.pi_record("large", SAMPLES / "flawed.jsonl", "42.5")
        self.assertEqual(record["tokens"]["input"], 14500)
        self.assertEqual(record["tokens"]["output"], 1200)
        self.assertEqual(record["tokens"]["cache_read"], 11800)
        self.assertAlmostEqual(record["cost_usd"], 0.0149)
        self.assertEqual(record["seconds"], 42.5)
        self.assertIsNone(record["error"])
        self.assertEqual(record["caught"], 8)
        self.assertEqual(len(record["false_positives"]), 1)

    def test_no_findings_scores_zero_without_false_positives(self):
        result = score.score("small", score.parse_findings("no findings"))
        self.assertEqual(result["caught"], 0)
        self.assertEqual(result["false_positives"], [])


if __name__ == "__main__":
    unittest.main()
