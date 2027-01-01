import unittest

from integration import distribute


class DistributionTest(unittest.TestCase):
    def test_new_and_slow(self):
        names = ["slow", "fast", "new", "medium"]
        groups = distribute(names, {"fast": 1, "medium": 2, "slow": 6}, 2)
        self.assertEqual(groups, [["slow"], ["medium", "new", "fast"]])

    def test_equal_weights_without_history(self):
        self.assertEqual(distribute(["d", "b", "c", "a"], {}, 2), [["a", "c"], ["b", "d"]])

    def test_fail_closed(self):
        with self.assertRaises(ValueError):
            distribute(["a", "a"], {}, 2)
        with self.assertRaises(ValueError):
            distribute([], {}, 2)
