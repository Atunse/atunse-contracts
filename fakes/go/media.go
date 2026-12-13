package fakes

import (
	"context"
	"fmt"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	corev1 "atunse-contracts/atunse/core/v1"
	mediav1 "atunse-contracts/atunse/media/v1"
	mediav1connect "atunse-contracts/atunse/media/v1/mediav1connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ mediav1connect.MediaServiceHandler = (*MediaFake)(nil)

type fakeUpload struct {
	orgID     string
	media     *mediav1.MediaObject
	uploadURL string
	expiresAt *timestamppb.Timestamp
	confirmed bool
}

type MediaFake struct {
	mu          sync.Mutex
	uploads     map[string]*fakeUpload
	media       map[string]*mediav1.MediaObject
	issueKeys   map[string]*mediav1.IssueUploadResponse
	confirmKeys map[string]*mediav1.ConfirmUploadResponse
	deleteKeys  map[string]*mediav1.DeleteMediaResponse
}

func NewMediaFake() *MediaFake {
	return &MediaFake{
		uploads:     make(map[string]*fakeUpload),
		media:       make(map[string]*mediav1.MediaObject),
		issueKeys:   make(map[string]*mediav1.IssueUploadResponse),
		confirmKeys: make(map[string]*mediav1.ConfirmUploadResponse),
		deleteKeys:  make(map[string]*mediav1.DeleteMediaResponse),
	}
}

func (f *MediaFake) IssueUpload(ctx context.Context, request *mediav1.IssueUploadRequest) (*mediav1.IssueUploadResponse, error) {
	claims, err := requireScope(ctx, "media.upload:create")
	if err != nil {
		return nil, err
	}
	if request.GetPurpose() == "" || request.GetDeclaredContentType() == "" || request.GetDeclaredSizeBytes() == 0 || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("purpose, content type, size and idempotency key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "issue-upload", request.GetIdempotencyKey())
	if previous, ok := f.issueKeys[key]; ok {
		return proto.Clone(previous).(*mediav1.IssueUploadResponse), nil
	}
	uploadID := deterministicUUID("upload", key)
	mediaID := deterministicUUID("media", key)
	expiresAt := timestamppb.New(time.Now().Add(10 * time.Minute))
	uploadURL := "https://upload.invalid/" + uploadID
	record := &mediav1.MediaObject{
		MediaId:     &corev1.MediaId{Value: mediaID},
		OrgId:       proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
		ContentType: request.GetDeclaredContentType(),
		SizeBytes:   request.GetDeclaredSizeBytes(),
		State:       mediav1.MediaState_MEDIA_STATE_PENDING,
		CreatedAt:   timestamppb.Now(),
	}
	f.uploads[uploadID] = &fakeUpload{
		orgID:     claims.GetOrgId().GetValue(),
		media:     record,
		uploadURL: uploadURL,
		expiresAt: expiresAt,
	}
	f.media[idempotencyKey(claims.GetOrgId().GetValue(), "media", mediaID)] = record
	response := &mediav1.IssueUploadResponse{
		UploadId:        &corev1.UploadId{Value: uploadID},
		UploadUrl:       uploadURL,
		ExpiresAt:       expiresAt,
		RequiredHeaders: map[string]string{"Content-Type": request.GetDeclaredContentType()},
	}
	f.issueKeys[key] = proto.Clone(response).(*mediav1.IssueUploadResponse)
	return response, nil
}

func (f *MediaFake) ConfirmUpload(ctx context.Context, request *mediav1.ConfirmUploadRequest) (*mediav1.ConfirmUploadResponse, error) {
	claims, err := requireScope(ctx, "media.upload:confirm")
	if err != nil {
		return nil, err
	}
	if request.GetUploadId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("upload_id and idempotency_key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "confirm-upload", request.GetIdempotencyKey())
	if previous, ok := f.confirmKeys[key]; ok {
		return proto.Clone(previous).(*mediav1.ConfirmUploadResponse), nil
	}
	upload, exists := f.uploads[request.GetUploadId().GetValue()]
	if !exists || upload.orgID != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("upload not found"))
	}
	if upload.expiresAt == nil || !upload.expiresAt.AsTime().After(time.Now()) {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("upload slot has expired"))
	}
	if upload.confirmed {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("upload has already been confirmed with another idempotency key"))
	}
	upload.confirmed = true
	upload.media.State = mediav1.MediaState_MEDIA_STATE_QUARANTINED
	response := &mediav1.ConfirmUploadResponse{Media: proto.Clone(upload.media).(*mediav1.MediaObject)}
	f.confirmKeys[key] = proto.Clone(response).(*mediav1.ConfirmUploadResponse)
	return response, nil
}

func (f *MediaFake) GetDownloadUrl(ctx context.Context, request *mediav1.GetDownloadUrlRequest) (*mediav1.GetDownloadUrlResponse, error) {
	claims, err := requireScope(ctx, "media.read")
	if err != nil {
		return nil, err
	}
	if request.GetMediaId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("media_id is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	media := f.media[idempotencyKey(claims.GetOrgId().GetValue(), "media", request.GetMediaId().GetValue())]
	if media == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("media not found"))
	}
	if media.GetState() != mediav1.MediaState_MEDIA_STATE_READY {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("media is not ready for download"))
	}
	expires := timestamppb.New(time.Now().Add(2 * time.Minute))
	return &mediav1.GetDownloadUrlResponse{
		DownloadUrl: "https://download.invalid/" + media.GetMediaId().GetValue(),
		ExpiresAt:   expires,
	}, nil
}

func (f *MediaFake) DeleteMedia(ctx context.Context, request *mediav1.DeleteMediaRequest) (*mediav1.DeleteMediaResponse, error) {
	claims, err := requireScope(ctx, "media.delete")
	if err != nil {
		return nil, err
	}
	if request.GetMediaId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("media_id and idempotency_key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "delete-media", request.GetIdempotencyKey())
	if previous, ok := f.deleteKeys[key]; ok {
		return proto.Clone(previous).(*mediav1.DeleteMediaResponse), nil
	}
	media := f.media[idempotencyKey(claims.GetOrgId().GetValue(), "media", request.GetMediaId().GetValue())]
	if media == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("media not found"))
	}
	media.State = mediav1.MediaState_MEDIA_STATE_DELETED
	response := &mediav1.DeleteMediaResponse{State: media.GetState()}
	f.deleteKeys[key] = proto.Clone(response).(*mediav1.DeleteMediaResponse)
	return response, nil
}

func (f *MediaFake) MarkReady(orgID, mediaID string) error {
	if orgID == "" || mediaID == "" {
		return fmt.Errorf("organization and media identifiers are required")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	media := f.media[idempotencyKey(orgID, "media", mediaID)]
	if media == nil {
		return fmt.Errorf("media not found")
	}
	if media.GetState() != mediav1.MediaState_MEDIA_STATE_QUARANTINED {
		return fmt.Errorf("only quarantined media can be marked ready")
	}
	media.State = mediav1.MediaState_MEDIA_STATE_READY
	return nil
}
