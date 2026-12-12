import unittest

from atunse.core.v1.types_pb2 import Money
from atunse.events.v1.events_pb2 import AuditEvent


class GeneratedContractConsumerTest(unittest.TestCase):
    def test_imports_generated_messages(self):
        money = Money(minor_units=1250, currency_code="USD")
        event = AuditEvent(schema_version=1)

        self.assertEqual(money.minor_units, 1250)
        self.assertEqual(money.currency_code, "USD")
        self.assertEqual(event.schema_version, 1)


if __name__ == "__main__":
    unittest.main()
