package fakes

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	billingv1 "atunse-contracts/atunse/billing/v1"
	billingv1connect "atunse-contracts/atunse/billing/v1/billingv1connect"
	corev1 "atunse-contracts/atunse/core/v1"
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

type fakePurchase struct {
	orgID    string
	view     *billingv1.PaymentView
	credited bool
}

type fakeGift struct {
	orgID string
	view  *billingv1.GiftView
}

type fakeCreditRequest struct {
	orgID string
	view  *billingv1.CreditRequest
	code  string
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
	purchaseKeys    map[string]*billingv1.CreatePackPurchaseResponse
	purchases       map[string]*fakePurchase
	giftKeys        map[string]*billingv1.CreateGiftResponse
	gifts           map[string]*fakeGift
	creditReqKeys   map[string]*billingv1.CreateCreditRequestResponse
	creditRequests  map[string]*fakeCreditRequest
	promoGrants     map[string]*billingv1.GrantPromoCreditsResponse
	promoBudgets    map[string]int64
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
		purchaseKeys:    make(map[string]*billingv1.CreatePackPurchaseResponse),
		purchases:       make(map[string]*fakePurchase),
		giftKeys:        make(map[string]*billingv1.CreateGiftResponse),
		gifts:           make(map[string]*fakeGift),
		creditReqKeys:   make(map[string]*billingv1.CreateCreditRequestResponse),
		creditRequests:  make(map[string]*fakeCreditRequest),
		promoGrants:     make(map[string]*billingv1.GrantPromoCreditsResponse),
		promoBudgets:    make(map[string]int64),
	}, nil
}

// SetPromoBudget configures the remaining promo-credit budget for a promo_id
// in minor units. Promos without a configured budget are unlimited in the
// fake; real Billing enforces a staff-set budget per campaign.
func (f *BillingFake) SetPromoBudget(promoID string, remainingMinor int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.promoBudgets[promoID] = remainingMinor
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

// fakePacks is the static catalog the fake serves.
func fakePacks() []*billingv1.Pack {
	return []*billingv1.Pack{
		{
			PackId: "pack-starter", Name: "Starter",
			Credit:    &corev1.Money{MinorUnits: 100000, CurrencyCode: "NGN"},
			Bonus:     &corev1.Money{MinorUnits: 0, CurrencyCode: "NGN"},
			Price:     &corev1.Money{MinorUnits: 100000, CurrencyCode: "NGN"},
			SortOrder: 1,
		},
		{
			PackId: "pack-standard", Name: "Standard",
			Credit:    &corev1.Money{MinorUnits: 500000, CurrencyCode: "NGN"},
			Bonus:     &corev1.Money{MinorUnits: 50000, CurrencyCode: "NGN"},
			Price:     &corev1.Money{MinorUnits: 450000, CurrencyCode: "NGN"},
			SortOrder: 2,
		},
	}
}

func fakePack(packID string) *billingv1.Pack {
	for _, p := range fakePacks() {
		if p.GetPackId() == packID {
			return p
		}
	}
	return nil
}

func (f *BillingFake) ListPacks(ctx context.Context, request *billingv1.ListPacksRequest) (*billingv1.ListPacksResponse, error) {
	if _, err := requireScope(ctx, "billing.pack:read"); err != nil {
		return nil, err
	}
	return &billingv1.ListPacksResponse{Packs: fakePacks()}, nil
}

// newPurchase builds a pending PaymentView for a checkout.
func (f *BillingFake) newPurchase(orgID, seed string, amount *corev1.Money) *fakePurchase {
	paymentID := deterministicUUID("payment", seed)
	return &fakePurchase{
		orgID: orgID,
		view: &billingv1.PaymentView{
			PaymentId:   &corev1.PaymentId{Value: paymentID},
			Status:      billingv1.PaymentStatus_PAYMENT_STATUS_PENDING,
			CheckoutUrl: "https://pay.example.test/checkout/" + paymentID,
			Amount:      cloneMoney(amount),
			Currency:    amount.GetCurrencyCode(),
			CreatedAt:   timestamppb.Now(),
		},
	}
}

func (f *BillingFake) CreatePackPurchase(ctx context.Context, request *billingv1.CreatePackPurchaseRequest) (*billingv1.CreatePackPurchaseResponse, error) {
	claims, err := requireScope(ctx, "billing.purchase:create")
	if err != nil {
		return nil, err
	}
	if request.GetPackId() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("pack_id and idempotency_key are required"))
	}
	pack := fakePack(request.GetPackId())
	if pack == nil {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("pack not found"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "pack-purchase", request.GetIdempotencyKey())
	if previous, ok := f.purchaseKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.CreatePackPurchaseResponse), nil
	}
	purchase := f.newPurchase(claims.GetOrgId().GetValue(), key, pack.GetPrice())
	f.purchases[idempotencyKey(claims.GetOrgId().GetValue(), "purchase", purchase.view.GetPaymentId().GetValue())] = purchase
	response := &billingv1.CreatePackPurchaseResponse{
		Payment: proto.Clone(purchase.view).(*billingv1.PaymentView),
		OrgId:   proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.purchaseKeys[key] = proto.Clone(response).(*billingv1.CreatePackPurchaseResponse)
	return response, nil
}

func (f *BillingFake) GetPurchaseStatus(ctx context.Context, request *billingv1.GetPurchaseStatusRequest) (*billingv1.GetPurchaseStatusResponse, error) {
	claims, err := requireScope(ctx, "billing.purchase:read")
	if err != nil {
		return nil, err
	}
	if request.GetPaymentId().GetValue() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("payment_id is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	purchase, exists := f.purchases[idempotencyKey(claims.GetOrgId().GetValue(), "purchase", request.GetPaymentId().GetValue())]
	if !exists {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("payment not found"))
	}
	return &billingv1.GetPurchaseStatusResponse{
		Payment:  proto.Clone(purchase.view).(*billingv1.PaymentView),
		Credited: purchase.credited,
		OrgId:    proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}, nil
}

// CompletePurchase marks a purchase succeeded and its credits delivered —
// the fake's stand-in for a confirmed gateway webhook.
func (f *BillingFake) CompletePurchase(orgID, paymentID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	purchase, exists := f.purchases[idempotencyKey(orgID, "purchase", paymentID)]
	if !exists {
		return fmt.Errorf("payment %s not found for org %s", paymentID, orgID)
	}
	purchase.view.Status = billingv1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED
	purchase.credited = true
	return nil
}

func (f *BillingFake) CreateGift(ctx context.Context, request *billingv1.CreateGiftRequest) (*billingv1.CreateGiftResponse, error) {
	claims, err := requireScope(ctx, "billing.gift:create")
	if err != nil {
		return nil, err
	}
	if request.GetRecipientOrgId().GetValue() == "" || request.GetIdempotencyKey() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("recipient_org_id and idempotency_key are required"))
	}
	if err := validateMoney(request.GetAmount()); err != nil || request.GetAmount().GetMinorUnits() <= 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("amount must be positive money"))
	}
	if request.GetRecipientOrgId().GetValue() == claims.GetOrgId().GetValue() {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("cannot gift to your own organization"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(claims.GetOrgId().GetValue(), "gift", request.GetIdempotencyKey())
	if previous, ok := f.giftKeys[key]; ok {
		return proto.Clone(previous).(*billingv1.CreateGiftResponse), nil
	}
	giftID := deterministicUUID("gift", key)
	gift := &billingv1.GiftView{
		GiftId:         giftID,
		PayerOrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
		RecipientOrgId: request.GetRecipientOrgId(),
		Status:         "pending_payment",
		PayerLabel:     request.GetPayerLabel(),
		Note:           request.GetNote(),
		CreatedAt:      timestamppb.Now(),
	}
	f.gifts[idempotencyKey(claims.GetOrgId().GetValue(), "gift-view", giftID)] = &fakeGift{orgID: claims.GetOrgId().GetValue(), view: gift}
	purchase := f.newPurchase(claims.GetOrgId().GetValue(), "gift:"+key, request.GetAmount())
	f.purchases[idempotencyKey(claims.GetOrgId().GetValue(), "purchase", purchase.view.GetPaymentId().GetValue())] = purchase
	response := &billingv1.CreateGiftResponse{
		Gift:    proto.Clone(gift).(*billingv1.GiftView),
		Payment: proto.Clone(purchase.view).(*billingv1.PaymentView),
		OrgId:   proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	f.giftKeys[key] = proto.Clone(response).(*billingv1.CreateGiftResponse)
	return response, nil
}

func (f *BillingFake) CreateCreditRequest(ctx context.Context, request *billingv1.CreateCreditRequestRequest) (*billingv1.CreateCreditRequestResponse, error) {
	claims, err := requireScope(ctx, "billing.creditrequest:create")
	if err != nil {
		return nil, err
	}
	if len(request.GetAmountOptions()) == 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("at least one amount option is required"))
	}
	currency := request.GetCurrency()
	for _, amount := range request.GetAmountOptions() {
		if err := validateMoney(amount); err != nil || amount.GetMinorUnits() <= 0 {
			return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("amount options must be positive money"))
		}
		if currency == "" {
			currency = amount.GetCurrencyCode()
		} else if amount.GetCurrencyCode() != currency {
			return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("amount options must share one currency"))
		}
	}
	if currency == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("currency is required"))
	}
	expiresIn := request.GetExpiresIn().AsDuration()
	if expiresIn <= 0 {
		expiresIn = 7 * 24 * time.Hour
	}
	maxUses := request.GetMaxUses()
	if maxUses <= 0 {
		maxUses = 1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	seed := claims.GetOrgId().GetValue() + ":" + currency
	crID := deterministicUUID("credit-request", seed+":"+fmt.Sprint(len(f.creditRequests)))
	code := deterministicUUID("pay-code", seed+":"+crID)
	view := &billingv1.CreditRequest{
		CreditRequestId: crID,
		AmountOptions:   request.GetAmountOptions(),
		Currency:        currency,
		ExpiresAt:       timestamppb.New(time.Now().Add(expiresIn)),
		MaxUses:         maxUses,
		Uses:            0,
		Status:          "active",
		CreatedAt:       timestamppb.Now(),
	}
	f.creditRequests[idempotencyKey(claims.GetOrgId().GetValue(), "credit-request", crID)] = &fakeCreditRequest{
		orgID: claims.GetOrgId().GetValue(), view: view, code: code,
	}
	response := &billingv1.CreateCreditRequestResponse{
		CreditRequest: proto.Clone(view).(*billingv1.CreditRequest),
		Code:          code,
		OrgId:         proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}
	return response, nil
}

func (f *BillingFake) ListCreditRequests(ctx context.Context, _ *billingv1.ListCreditRequestsRequest) (*billingv1.ListCreditRequestsResponse, error) {
	claims, err := requireScope(ctx, "billing.creditrequest:read")
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	response := &billingv1.ListCreditRequestsResponse{OrgId: proto.Clone(claims.GetOrgId()).(*corev1.OrgId)}
	for _, cr := range f.creditRequests {
		if cr.orgID == claims.GetOrgId().GetValue() {
			response.CreditRequests = append(response.CreditRequests, proto.Clone(cr.view).(*billingv1.CreditRequest))
		}
	}
	return response, nil
}

func (f *BillingFake) RevokeCreditRequest(ctx context.Context, request *billingv1.RevokeCreditRequestRequest) (*billingv1.RevokeCreditRequestResponse, error) {
	claims, err := requireScope(ctx, "billing.creditrequest:revoke")
	if err != nil {
		return nil, err
	}
	if request.GetCreditRequestId() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("credit_request_id is required"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cr, exists := f.creditRequests[idempotencyKey(claims.GetOrgId().GetValue(), "credit-request", request.GetCreditRequestId())]
	if !exists {
		return nil, newError(connect.CodeNotFound, fmt.Errorf("credit request not found"))
	}
	cr.view.Status = "revoked"
	return &billingv1.RevokeCreditRequestResponse{
		CreditRequest: proto.Clone(cr.view).(*billingv1.CreditRequest),
		OrgId:         proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}, nil
}

func (f *BillingFake) ListCreditHistory(ctx context.Context, request *billingv1.ListCreditHistoryRequest) (*billingv1.ListCreditHistoryResponse, error) {
	claims, err := requireScope(ctx, "billing.ledger:read")
	if err != nil {
		return nil, err
	}
	// The fake keeps no ledger; it reports an empty page.
	return &billingv1.ListCreditHistoryResponse{
		Page:  &corev1.PageInfo{},
		OrgId: proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}, nil
}

func (f *BillingFake) GetWalletSummary(ctx context.Context, _ *billingv1.GetWalletSummaryRequest) (*billingv1.GetWalletSummaryResponse, error) {
	claims, err := requireScope(ctx, "billing.wallet:read")
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	wallet := f.wallet(claims.GetOrgId().GetValue())
	return &billingv1.GetWalletSummaryResponse{
		Available: cloneMoney(wallet.available),
		Held:      cloneMoney(wallet.held),
		OrgId:     proto.Clone(claims.GetOrgId()).(*corev1.OrgId),
	}, nil
}

// GrantPromoCredits credits an expiring, non-giftable promo lot. It is
// idempotent on idempotency_key: a repeated call returns the original grant
// with already_granted=true and never double-credits. Promo credits are added
// to the wallet's available balance in the fake; the real service tracks them
// as a separate expiring lot kind that gift flows must reject.
func (f *BillingFake) GrantPromoCredits(ctx context.Context, request *billingv1.GrantPromoCreditsRequest) (*billingv1.GrantPromoCreditsResponse, error) {
	if _, err := requireServiceScope(ctx, "billing.promo:grant"); err != nil {
		return nil, err
	}
	if request.GetOrgId().GetValue() == "" || request.GetUserId().GetValue() == "" || request.GetPromoId() == "" ||
		request.GetIdempotencyKey() == "" || request.GetReason() == "" {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("org_id, user_id, promo_id, reason and idempotency_key are required"))
	}
	if err := validateMoney(request.GetAmount()); err != nil || request.GetAmount().GetMinorUnits() <= 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("amount must be positive money"))
	}
	if request.GetExpiresIn().AsDuration() <= 0 {
		return nil, newError(connect.CodeInvalidArgument, fmt.Errorf("expires_in must be positive for promo credits"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := idempotencyKey(request.GetOrgId().GetValue(), "promo-grant", request.GetIdempotencyKey())
	if previous, ok := f.promoGrants[key]; ok {
		clone := proto.Clone(previous).(*billingv1.GrantPromoCreditsResponse)
		clone.AlreadyGranted = true
		return clone, nil
	}
	budget, limited := f.promoBudgets[request.GetPromoId()]
	if limited && budget < request.GetAmount().GetMinorUnits() {
		return nil, newError(connect.CodeResourceExhausted, fmt.Errorf("promo budget exhausted for %s", request.GetPromoId()))
	}
	wallet := f.wallet(request.GetOrgId().GetValue())
	if wallet.available.GetCurrencyCode() != request.GetAmount().GetCurrencyCode() {
		return nil, newError(connect.CodeFailedPrecondition, fmt.Errorf("promo currency does not match wallet currency"))
	}
	wallet.available.MinorUnits += request.GetAmount().GetMinorUnits()
	if limited {
		f.promoBudgets[request.GetPromoId()] = budget - request.GetAmount().GetMinorUnits()
	}
	expiresAt := timestamppb.New(time.Now().Add(request.GetExpiresIn().AsDuration()))
	response := &billingv1.GrantPromoCreditsResponse{
		GrantId:        deterministicUUID("promo-grant", key),
		LedgerEntryId:  deterministicUUID("promo-ledger", key),
		AlreadyGranted: false,
		ExpiresAt:      expiresAt,
		OrgId:          proto.Clone(request.GetOrgId()).(*corev1.OrgId),
	}
	f.promoGrants[key] = proto.Clone(response).(*billingv1.GrantPromoCreditsResponse)
	return response, nil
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
