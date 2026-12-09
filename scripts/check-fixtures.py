import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

from google.protobuf.json_format import Parse


ROOT = Path(__file__).resolve().parents[1]
BUF = os.environ.get("BUF", "buf")
sys.path.insert(0, str(ROOT / "gen" / "python"))

from atunse.cases.v1 import types_pb2 as cases_pb2
from atunse.core.v1 import types_pb2 as core_pb2
from atunse.events.v1 import events_pb2

FIXTURES = {
    "audit-event.json": "atunse.events.v1.AuditEvent",
    "case-event.json": "atunse.events.v1.CaseEvent",
    "money.json": "atunse.core.v1.Money",
}
MESSAGE_TYPES = {
    "atunse.events.v1.AuditEvent": events_pb2.AuditEvent,
    "atunse.events.v1.CaseEvent": events_pb2.CaseEvent,
    "atunse.core.v1.Money": core_pb2.Money,
}


def main() -> None:
    buf_version = subprocess.run(
        [BUF, "--version"],
        cwd=ROOT,
        check=True,
        capture_output=True,
        text=True,
    ).stdout.strip()
    if not buf_version.startswith("1.76.0"):
        raise RuntimeError(f"Expected Buf 1.76.0, found {buf_version}")

    with tempfile.TemporaryDirectory(prefix="atunse-contract-fixtures-") as temp_dir:
        for fixture_name, message_type in FIXTURES.items():
            fixture = ROOT / "testdata" / fixture_name
            output = Path(temp_dir) / f"{fixture.stem}.binpb"
            message = Parse(fixture.read_text(encoding="utf-8"), MESSAGE_TYPES[message_type]())
            subprocess.run(
                [
                    BUF,
                    "convert",
                    ".",
                    f"--type={message_type}",
                    f"--from={fixture}#format=json",
                    f"--to={output}#format=binpb",
                ],
                cwd=ROOT,
                check=True,
            )

            if fixture_name == "money.json":
                if message.currency_code != message.currency_code.upper() or not re.fullmatch(
                    r"[A-Z]{3}", message.currency_code
                ):
                    raise ValueError(f"{fixture_name} must use a three-letter uppercase currency code")
            elif message.schema_version != 1 or not message.org_id.value:
                raise ValueError(f"{fixture_name} must set schema_version=1 and org_id")

    sensitive_fields = (
        (core_pb2.Error, "safe_message"),
        (core_pb2.PageRequest, "page_token"),
        (cases_pb2.EvidenceRef, "summary"),
        (cases_pb2.EvidenceRef, "locator"),
        (cases_pb2.EvidenceRef, "source"),
        (cases_pb2.PlanAction, "parameters"),
        (cases_pb2.ApprovalBinding, "actor_id"),
        (cases_pb2.Grant, "scopes"),
        (events_pb2.ToolCallStarted, "input_summary"),
        (events_pb2.ToolCallFinished, "output_summary"),
        (events_pb2.AuditEvent, "actor_id"),
        (events_pb2.AuditEvent, "outcome"),
        (events_pb2.AuditEvent, "details"),
    )
    for message_type, field_name in sensitive_fields:
        field = message_type.DESCRIPTOR.fields_by_name[field_name]
        if not field.GetOptions().Extensions[core_pb2.sensitive]:
            raise ValueError(f"{message_type.__name__}.{field_name} must be marked sensitive")

    print(f"Validated {len(FIXTURES)} Protobuf JSON fixtures.")


if __name__ == "__main__":
    main()
