"""Tests for tools/corpus.py. Run: python3 -m unittest discover -s tools"""
import unittest

import corpus

UNIT = """;; a unit heading

;; is_one(v) -> 1 if v is 1
(func $is_one (export "is_one") (param $v i32) (result i32)
  (i32.eq (local.get $v) (i32.const 1)))

(func $no_comment (result i32) (i32.const 0))

;; both(a, b) -> 1 if each is 1. See (parens) in a comment.
(func $both (param $a i32) (param $b i32) (result i32)
  (i32.and (call $is_one (local.get $a)) (call $is_one (local.get $b))))
"""


def entry(name, spec, params="(param $c i32) (result i32)", func=None):
    head = "(func $%s %s" % (name, params)
    return {"name": name, "unit": "010-x.wat", "gate": 10, "spec": spec, "header": head,
            "func": func or head + "\n  (i32.const 0))", "calls": []}


class ExtractTest(unittest.TestCase):
    def test_entries_pair_comment_header_and_body(self):
        got = corpus.entries("040-u.wat", UNIT)
        self.assertEqual([e["name"] for e in got], ["is_one", "both"])
        one, both = got
        self.assertEqual(one["spec"], ";; is_one(v) -> 1 if v is 1")
        self.assertEqual(one["header"], '(func $is_one (export "is_one") (param $v i32) (result i32)')
        self.assertTrue(one["func"].endswith("(i32.const 1)))"))
        self.assertEqual((one["gate"], one["unit"], one["calls"]), (40, "040-u.wat", []))
        self.assertEqual(both["calls"], ["is_one"])


class NearestTest(unittest.TestCase):
    def test_picks_the_closest_and_never_the_task_itself(self):
        task = entry("is_digit", ";; is_digit(c) -> 1 for the characters '0' to '9'")
        pool = [task,
                entry("is_upper", ";; is_upper(c) -> 1 for the characters 'A' to 'Z'"),
                entry("alloc", ";; alloc(n) -> address of n bytes of heap")]
        self.assertEqual(corpus.nearest(task, pool)["name"], "is_upper")

    def test_respects_the_size_limit(self):
        task = entry("is_digit", ";; is_digit(c) -> 1 for digits")
        big = entry("is_big", ";; is_big(c) -> 1 for digits", func="(func $is_big " + "x" * 500)
        small = entry("alloc", ";; alloc(n) -> bytes")
        self.assertEqual(corpus.nearest(task, [big, small], limit=200)["name"], "alloc")
        self.assertIsNone(corpus.nearest(task, [big], limit=200))


class SeedTest(unittest.TestCase):
    def test_the_calibration_tasks_are_in_the_corpus(self):
        names = {e["name"] for e in corpus.seed_entries()}
        self.assertLessEqual({"is_digit", "is_delim", "all_digits", "print_uint"}, names)


if __name__ == "__main__":
    unittest.main()
