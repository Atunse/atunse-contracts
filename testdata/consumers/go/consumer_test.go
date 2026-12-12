package consumer

import (
	"testing"

	corev1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/core/v1"
	eventsv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/events/v1"
)

func TestGeneratedContractTypesAreConsumable(t *testing.T) {
	event := &eventsv1.AuditEvent{
		SchemaVersion: 1,
		EventId:       &corev1.EventId{Value: "a61f5c13-e9df-4e8d-a5e7-8808862fb922"},
		OrgId:         &corev1.OrgId{Value: "ef913cb1-23a5-43d6-a93d-23775122a891"},
	}
	if event.GetSchemaVersion() != 1 || event.GetOrgId().GetValue() == "" {
		t.Fatal("generated event type did not preserve required contract fields")
	}
}
