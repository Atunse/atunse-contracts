package fakes

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	billingv1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/billing/v1"
	billingv1connect "github.com/jamesadewara/atunse-contracts/gen/go/atunse/billing/v1/billingv1connect"
	corev1 "github.com/jamesadewara/atunse-contracts/gen/go/atunse/core/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ billingv1connect.BillingServiceHandler = (*BillingFake)(nil)

type fakeHold struct {
	orgID  string
	amount *corev1.Money
	state  billingv1.HoldState
}

type fakeWallet struct {
	available *corev1.Money
	held      *corev1.Money
}

type BillingFake struct {
	mu              sync.Mutex
	quoteAmount     *corev1.Money
	startingBalance *corev1.Money
	wallets         map[string]*fakeWallet
	quotes          map[string]*billingv1.QuoteResponse
	holds           map[string]*fakeHold
	payments        map[string]*corev1.Money
	refunded        map[string]*corev1.Money
	createHoldKeys  map[string]*billingv1.CreateHoldResponse
	captureKeys     map[string]*billingv1.CaptureHoldResponse
	releaseKeys     map[string]*billingv1.ReleaseHoldResponse
	refundKeys      map[string]*billingv1.RefundPaymentResponse
}

func NewBillingFake(quoteAmount, startingBalance *corev1.Money) (*BillingFake, error) {
	if err := validateMoney(quoteAmount); err != nil {
		return nil, err
	}
	if err := validateMoney(startingBalance); err != nil {
		return nil, err
	}
	if quoteAmount.GetCurrencyCode() != startingBalance.GetCurrencyCode() {
		return nil, fmt.Errorf("quote and starting balance currencies must match")
	}
	return &BillingFake{
		quoteAmount:     cloneMoney(quoteAmount),
		startingBalance: cloneMoney(startingBalance),
		wallets:         make(map[string]*fakeWallet),
		quotes:          make(map[string]*billingv1.QuoteResponse),
		holds:           make(map[string]*fakeHold),
		payments:        make(map[string]*corev1.Money),
		refunded:        make(map[string]*corev1.Money),
		createHoldKeys:  make(map[string]*billingv1.CreateHoldResponse),
		captureKeys:     make(map[string]*billingv1.CaptureHoldResponse),
		releaseKeys:     make(map[string]*billingv1.ReleaseHoldResponse),
		refundKeys:      make(map[string]*billingv1.RefundPaymentResponse),
	}, nil
}

func (f *BillingFake) Quote(ctx context.Context, request *billingv1.QuoteRequest) (*billingv1.QuoteResponse, error) {
	claims, err := requireScope(ctx, "billing.quote:read")
	if err != nil {
		return nil, err
	}
	if request.GetCaseId().GetValue() == "" || request.GetProblemClass() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("case_id and problem_class are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	seed := claims.GetOrgId().GetValue() + ":" + request.GetCaseId().GetValue() + ":" + request.GetProblemClass()
	quoteID := deterministicUUID("quote", seed)
	if previous, ok := f.quotes[quoteID]; ok {
		return proto.Clone(previous).(*billingv1.QuoteResponse), nil
	}
	response := &billingv1.QuoteResponse{
		QuoteId:   &corev1.QuoteId{Value: quoteID},
		Amount:    cloneMoney(f.quoteAmount),
		ExpiresAt: timestamppb.New(time.Now().Add(10 * time.Minute)),
		OrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.quotes[quoteID] = proto.Clone(response).(*billingv1.QuoteResponse)
	return response, nil
}

func (f *BillingFake) CreateHold(ctx context.Context, request *billingv1.CreateHoldRequest) (*billingv1.CreateHoldResponse, error) {
	claims, err := requireScope(ctx, "billing.hold:create")
	if err != nil {
		return nil, err
	}
	if request.GetQuoteId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("quote_id and idempotency_key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "create-hold", request.GetIdempotencyKey())
	if previous, ok := f.createHoldKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.CreateHoldResponse), nil
	}
	quote, exists := f.quotes[request.GetQuoteId().GetValue()]
	if !exists || quote.GetOrgId().GetValue() != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("quote not found"))
	}
	if !quote.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("quote has expired"))
	}
	wallet := f.wallet(claims.GetOrgId().GetValue())
	if wallet.available.GetCurrencyCode() != quote.GetAmount().GetCurrencyCode() || wallet.available.GetMinorUnits() < quote.GetAmount().GetMinorUnits() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("available balance is insufficient"))
	}
	holdID := deterministicUUID("hold", key)
	wallet.available.MinorUnits -= quote.GetAmount().GetMinorUnits()
	wallet.held.MinorUnits += quote.GetAmount().GetMinorUnits()
	f.holds[holdID] = &fakeHold{
		orgID:  claims.GetOrgId().GetValue(),
		amount: cloneMoney(quote.GetAmount()),
		state:  billingv1.HoldState_HOLD_STATE_ACTIVE,
	}
	response := &billingv1.CreateHoldResponse{
		HoldId:    &corev1.HoldId{Value: holdID},
		Amount:    cloneMoney(quote.GetAmount()),
		State:     billingv1.HoldState_HOLD_STATE_ACTIVE,
		ExpiresAt: quote.GetExpiresAt(),
		OrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.createHoldKeys[key] = proto.Clone(response).(*billingv1.CreateHoldResponse)
	return response, nil
}

func (f *BillingFake) CaptureHold(ctx context.Context, request *billingv1.CaptureHoldRequest) (*billingv1.CaptureHoldResponse, error) {
	claims, err := requireScope(ctx, "billing.hold:capture")
	if err != nil {
		return nil, err
	}
	if request.GetHoldId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("hold_id and idempotency_key are required"))
	}
	if err := validateMoney(request.GetActualAmount()); err != nil {
		return nil, newError(connect.CodeInvalidArgument, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "capture-hold", request.GetIdempotencyKey())
	if previous, ok := f.captureKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.CaptureHoldResponse), nil
	}
	hold, exists := f.holds[request.GetHoldId().GetValue()]
	if !exists || hold.orgID != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("hold not found"))
	}
	if hold.state != billingv1.HoldState_HOLD_STATE_ACTIVE {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("hold is not active"))
	}
	actual := request.GetActualAmount()
	if actual.GetCurrencyCode() != hold.amount.GetCurrencyCode() || actual.GetMinorUnits() > hold.amount.GetMinorUnits() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("capture amount exceeds or differs from the held amount currency"))
	}
	wallet := f.wallet(claims.GetOrgId().GetValue())
	wallet.held.MinorUnits -= hold.amount.GetMinorUnits()
	wallet.available.MinorUnits += hold.amount.GetMinorUnits() - actual.GetMinorUnits()
	hold.amount = cloneMoney(actual)
	hold.state = billingv1.HoldState_HOLD_STATE_CAPTURED
	response := &billingv1.CaptureHoldResponse{
		HoldId: &corev1.HoldId{Value: request.GetHoldId().GetValue()},
		Amount: cloneMoney(actual),
		State:  hold.state,
		OrgId:  proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.captureKeys[key] = proto.Clone(response).(*billingv1.CaptureHoldResponse)
	return response, nil
}

func (f *BillingFake) ReleaseHold(ctx context.Context, request *billingv1.ReleaseHoldRequest) (*billingv1.ReleaseHoldResponse, error) {
	claims, err := requireScope(ctx, "billing.hold:release")
	if err != nil {
		return nil, err
	}
	if request.GetHoldId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("hold_id and idempotency_key are required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "release-hold", request.GetIdempotencyKey())
	if previous, ok := f.releaseKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.ReleaseHoldResponse), nil
	}
	hold, exists := f.holds[request.GetHoldId().GetValue()]
	if !exists || hold.orgID != claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("hold not found"))
	}
	if hold.state != billingv1.HoldState_HOLD_STATE_ACTIVE {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("hold is not active"))
	}
	wallet := f.wallet(claims.GetOrgId().GetValue())
	wallet.held.MinorUnits -= hold.amount.GetMinorUnits()
	wallet.available.MinorUnits += hold.amount.GetMinorUnits()
	hold.state = billingv1.HoldState_HOLD_STATE_RELEASED
	response := &billingv1.ReleaseHoldResponse{
		HoldId: &corev1.HoldId{Value: request.GetHoldId().GetValue()},
		Amount: cloneMoney(hold.amount),
		State:  hold.state,
		OrgId:  proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.releaseKeys[key] = proto.Clone(response).(*billingv1.ReleaseHoldResponse)
	return response, nil
}

func (f *BillingFake) RegisterPayment(orgID string, paymentID *corev1.PaymentId, amount *corev1.Money) error {
	if orgID == "" || paymentID == nil || paymentID.GetValue() == "" {
		return fmt.Errorf("organization and payment identifiers are required")
	}
	if err := validateMoney(amount); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.payments[idempotencyKey(orgID, "payment", paymentID.GetValue())] = cloneMoney(amount)
	return nil
}

func (f *BillingFake) RefundPayment(ctx context.Context, request *billingv1.RefundPaymentRequest) (*billingv1.RefundPaymentResponse, error) {
	claims, err := requireScope(ctx, "billing.payment:refund")
	if err != nil {
		return nil, err
	}
	if request.GetPaymentId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("payment_id and idempotency_key are required"))
	}
	if err := validateMoney(request.GetAmount()); err != nil {
		return nil, newError(connect.CodeInvalidArgument, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "refund", request.GetIdempotencyKey())
	if previous, ok := f.refundKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.RefundPaymentResponse), nil
	}
	paymentKey := idempotencyKey(claims.GetOrgId().GetValue(), "payment", request.GetPaymentId().GetValue())
	payment, exists := f.payments[paymentKey]
	if !exists || payment.GetCurrencyCode() != request.GetAmount().GetCurrencyCode() {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("payment not found"))
	}
	refunded := f.refunded[paymentKey]
	if refunded == nil {
		refunded = &corev1.Money{CurrencyCode: payment.GetCurrencyCode()}
		f.refunded[paymentKey] = refunded
	}
	if request.GetAmount().GetMinorUnits() > payment.GetMinorUnits()-refunded.GetMinorUnits() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("refund amount exceeds remaining payment amount"))
	}
	refunded.MinorUnits += request.GetAmount().GetMinorUnits()
	response := &billingv1.RefundPaymentResponse{
		RefundId: deterministicUUID("refund", key),
		Amount:   cloneMoney(request.GetAmount()),
		OrgId:    proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.refundKeys[key] = proto.Clone(response).(*billingv1.RefundPaymentResponse)
	return response, nil
}

func (f *BillingFake) WalletBalance(ctx context.Context, _ *billingv1.WalletBalanceRequest) (*billingv1.WalletBalanceResponse, error) {
	claims, err := requireScope(ctx, "billing.wallet:read")
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	wallet := f.wallet(claims.GetOrgId().GetValue())
	return &billingv1.WalletBalanceResponse{
		Available: cloneMoney(wallet.available),
		Held:      cloneMoney(wallet.held),
		OrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}, nil
}

func (f *BillingFake) wallet(orgID string) *fakeWallet {
	wallet := f.wallets[orgID]
	if wallet == nil {
		wallet = &fakeWallet{
			available: cloneMoney(f.startingBalance),
			held:      &corev1.Money{CurrencyCode: f.startingBalance.GetCurrencyCode()},
		}
		f.wallets[orgID] = wallet
	}
	return wallet
}

func validateMoney(amount *corev1.Money) error {
	if amount == nil || amount.GetMinorUnits() < 0 || len(amount.GetCurrencyCode()) != 3 || strings.ToUpper(amount.GetCurrencyCode()) != amount.GetCurrencyCode() {
		return fmt.Errorf("money must have non-negative minor units and a three-letter uppercase currency code")
	}
	return nil
}

func cloneMoney(amount *corev1.Money) *corev1.Money {
	if amount == nil {
		return nil
	}
	return proto.Clone(amount).(*corev1.Money)
}
