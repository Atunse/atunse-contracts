package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	auditv1 "atunse-contracts/atunse/audit/v1"
	auditv1connect "atunse-contracts/atunse/audit/v1/auditv1connect"
	corev1 "atunse-contracts/atunse/core/v1"
	eventsv1 "atunse-contracts/atunse/events/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ auditv1connect.AuditServiceHandler = (*AuditFake)(nil)

type AuditFake struct {
	mu          sync.Mutex
	tenants     map[string]*auditTenantChain
	idempotency map[string]*auditv1.AppendEventResponse
}

type auditTenantChain struct {
	events []*eventsv1.AuditEvent
	hashes []string
}

func NewAuditFake() *AuditFake {
	return &AuditFake{
		tenants:     make(map[string]*auditTenantChain),
		idempotency: make(map[string]*auditv1.AppendEventResponse),
	}
}

func (f *AuditFake) AppendEvent(ctx context.Context, request *auditv1.AppendEventRequest) (*auditv1.AppendEventResponse, error) {
	claims, err := requireScope(ctx, "audit.event:append")
	if err != nil {
		return nil, err
	}
	if request.GetEvent() == nil || request.GetEvent().GetEventId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("event and event id are required"))
	}
	if err := required(request.GetIdempotencyKey(), "idempotency_key"); err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	orgID := claims.GetOrgId().GetValue()
	key := orgID + ":" + request.GetIdempotencyKey()
	if response, exists := f.idempotency[key]; exists {
		return proto.Clone(response).(*auditv1.AppendEventResponse), nil
	}

	draft := request.GetEvent()
	chain := f.tenants[orgID]
	if chain == nil {
		chain = &auditTenantChain{}
		f.tenants[orgID] = chain
	}
	occurredAt := timestamppb.Now()
	if draft.GetOccurredAt() != nil {
		occurredAt = proto.Clone(draft.GetOccurredAt()).(*timestamppb.Timestamp)
	}
	trace := &corev1.TraceContext{}
	if draft.GetTrace() != nil {
		trace = proto.Clone(draft.GetTrace()).(*corev1.TraceContext)
	}
	event := &eventsv1.AuditEvent{
		SchemaVersion: 1,
		EventId:       proto.Clone(draft.GetEventId()).(*corev1.EventId),
		OrgId:         proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
		OccurredAt:    occurredAt,
		ActorType:     draft.GetActorType(),
		ActorId:       draft.GetActorId(),
		Action:        draft.GetAction(),
		ResourceType:  draft.GetResourceType(),
		ResourceId:    draft.GetResourceId(),
		Outcome:       draft.GetOutcome(),
		Trace:         trace,
		Details:       cloneMap(draft.GetDetails()),
		Sequence:      int64(len(chain.events) + 1),
	}
	previous := ""
	if len(chain.hashes) > 0 {
		previous = chain.hashes[len(chain.hashes)-1]
	}
	hash, err := hashAuditEvent(previous, event)
	if err != nil {
		return nil, newError(connect.CodeInternal, err)
	}
	chain.events = append(chain.events, event)
	chain.hashes = append(chain.hashes, hash)
	response := &auditv1.AppendEventResponse{
		Event:     proto.Clone(event).(*eventsv1.AuditEvent),
		ChainHash: hash,
		Status:    auditv1.AppendEventStatus_APPEND_EVENT_STATUS_PERSISTED,
	}
	f.idempotency[key] = proto.Clone(response).(*auditv1.AppendEventResponse)
	return response, nil
}

func (f *AuditFake) ListEvents(ctx context.Context, request *auditv1.ListEventsRequest) (*auditv1.ListEventsResponse, error) {
	claims, err := requireScope(ctx, "audit.event:read")
	if err != nil {
		return nil, err
	}
	if request.GetAfterSequence() < 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("after_sequence must not be negative"))
	}
	if (request.GetResourceId() == "") != (request.GetResourceType() == "") {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("resource_type and resource_id must be set together"))
	}
	if request.GetAfterSequence() > 0 && request.GetResourceId() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("after_sequence requires resource_type and resource_id"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	var chain *auditTenantChain
	if tenant := f.tenants[claims.GetOrgId().GetValue()]; tenant != nil {
		chain = tenant
	}
	filtered := make([]*eventsv1.AuditEvent, 0)
	if chain != nil {
		filtered = make([]*eventsv1.AuditEvent, 0, len(chain.events))
	}
	if chain != nil {
		for _, event := range chain.events {
			if request.GetAction() != "" && event.GetAction() != request.GetAction() {
				continue
			}
			if request.GetResourceType() != "" && event.GetResourceType() != request.GetResourceType() {
				continue
			}
			if request.GetResourceId() != "" && event.GetResourceId() != request.GetResourceId() {
				continue
			}
			if request.GetResourceId() != "" && event.GetSequence() <= request.GetAfterSequence() {
				continue
			}
			if request.GetFromTime() != nil && event.GetOccurredAt().AsTime().Before(request.GetFromTime().AsTime()) {
				continue
			}
			if request.GetToTime() != nil && event.GetOccurredAt().AsTime().After(request.GetToTime().AsTime()) {
				continue
			}
			filtered = append(filtered, event)
		}
	}

	pageSize := int32(50)
	offset := 0
	if page := request.GetPage(); page != nil {
		if page.GetPageSize() < 0 || page.GetPageSize() > 100 {
			return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("page_size must be between 0 and 100"))
		}
		if page.GetPageSize() > 0 {
			pageSize = page.GetPageSize()
		}
		if page.GetPageToken() != "" {
			if request.GetResourceId() != "" {
				return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("page_token cannot be combined with resource cursor"))
			}
			offset, err = strconv.Atoi(page.GetPageToken())
			if err != nil || offset < 0 || offset > len(filtered) {
				return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("invalid page_token"))
			}
		}
	}

	end := offset + int(pageSize)
	if end > len(filtered) {
		end = len(filtered)
	}
	events := make([]*eventsv1.AuditEvent, 0, end-offset)
	for _, event := range filtered[offset:end] {
		events = append(events, proto.Clone(event).(*eventsv1.AuditEvent))
	}
	pageInfo := &corev1.PageInfo{HasMore: end < len(filtered)}
	if pageInfo.GetHasMore() && request.GetResourceId() == "" {
		pageInfo.NextPageToken = strconv.Itoa(end)
	}
	nextAfterSequence := request.GetAfterSequence()
	if request.GetResourceId() != "" && len(events) > 0 {
		nextAfterSequence = events[len(events)-1].GetSequence()
	}
	return &auditv1.ListEventsResponse{
		Events:            events,
		PageInfo:          pageInfo,
		NextAfterSequence: nextAfterSequence,
	}, nil
}

func (f *AuditFake) VerifyChain(ctx context.Context, request *auditv1.VerifyChainRequest) (*auditv1.VerifyChainResponse, error) {
	claims, err := requireScope(ctx, "audit.chain:verify")
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	chain := f.tenants[claims.GetOrgId().GetValue()]
	if chain == nil || len(chain.events) == 0 {
		return &auditv1.VerifyChainResponse{Valid: true, VerifiedAt: timestamppb.Now()}, nil
	}
	start, end := 0, len(chain.events)-1
	if request.GetFromEventId() != nil {
		start = findAuditEvent(chain.events, request.GetFromEventId().GetValue())
	}
	if request.GetThroughEventId() != nil {
		end = findAuditEvent(chain.events, request.GetThroughEventId().GetValue())
	}
	if start < 0 || end < 0 || end < start {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("requested event range was not found"))
	}
	previous := ""
	for index := 0; index <= end; index++ {
		actual, err := hashAuditEvent(previous, chain.events[index])
		if err != nil {
			return nil, newError(connect.CodeInternal, err)
		}
		if actual != chain.hashes[index] {
			return &auditv1.VerifyChainResponse{Valid: false, SafeMessage: "fake audit chain verification failed", VerifiedAt: timestamppb.Now()}, nil
		}
		previous = actual
	}
	var last *corev1.EventId
	if end >= 0 {
		last = proto.Clone(chain.events[end].GetEventId()).(*corev1.EventId)
	}
	return &auditv1.VerifyChainResponse{Valid: true, LastVerifiedEventId: last, VerifiedAt: timestamppb.Now()}, nil
}

func hashAuditEvent(previous string, event *eventsv1.AuditEvent) (string, error) {
	canonicalEvent := proto.Clone(event).(*eventsv1.AuditEvent)
	canonicalEvent.Sequence = 0
	payload, err := (proto.MarshalOptions{Deterministic: true}).Marshal(canonicalEvent)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(previous), payload...))
	return hex.EncodeToString(sum[:]), nil
}

func findAuditEvent(events []*eventsv1.AuditEvent, id string) int {
	for index, event := range events {
		if event.GetEventId().GetValue() == id {
			return index
		}
	}
	return -1
}

func cloneMap(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func idempotencyKey(orgID, scope, key string) string {
	return strings.Join([]string{orgID, scope, key}, ":")
}
