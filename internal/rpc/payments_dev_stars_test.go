package rpc

import (
	"context"
	"strings"
	"testing"

	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"go.uber.org/zap/zaptest"

	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
)

// devStarsPurchaseStub stands in for the Stars ledger in the dev checkout:
// it numbers the form and records the purchase.
type devStarsPurchaseStub struct {
	StarsService
	forms     int
	purchases []domain.StarsPurchaseRequest
}

func (s *devStarsPurchaseStub) IssuePurchaseForm(_ context.Context, form domain.StarsPurchaseForm) (domain.StarsPurchaseForm, error) {
	s.forms++
	form.FormID = int64(7000 + s.forms)
	return form, nil
}

func (s *devStarsPurchaseStub) Purchase(_ context.Context, req domain.StarsPurchaseRequest) (domain.StarsPurchaseResult, error) {
	s.purchases = append(s.purchases, req)
	return domain.StarsPurchaseResult{Balance: domain.StarsBalance{Balance: req.Stars}}, nil
}

// A server whose crypto payment service is wired but has no provider switched
// on (OperaGram's self-hosted default) still sells the built-in dev Stars
// packages: the Top Up / Gift Stars popups get options, the payment form points
// at the /payments/dev-stars hand-off page, and the credentials that page posts
// settle through payments.sendPaymentForm.
func TestDevStarsTopupCheckoutWhenCryptoOff(t *testing.T) {
	ctx := context.Background()
	userStore := memory.NewUserStore()
	buyer, err := userStore.Create(ctx, domain.User{AccessHash: 31, Phone: "15550003231", FirstName: "Buyer"})
	if err != nil {
		t.Fatalf("create buyer: %v", err)
	}
	stars := &devStarsPurchaseStub{}
	crypto := &fakeCryptoTopup{enabled: false}
	router := New(Config{PublicBaseURL: "https://links.example.test"}, Deps{
		Users:     appusers.NewService(userStore),
		Stars:     stars,
		CryptoPay: crypto,
	}, zaptest.NewLogger(t), clock.System)
	uctx := WithUserID(ctx, buyer.ID)

	topups, err := router.onPaymentsGetStarsTopupOptions(uctx)
	if err != nil || len(topups) == 0 {
		t.Fatalf("topup options = %+v, err %v", topups, err)
	}
	if topups[0] != (tg.StarsTopupOption{Stars: 1000, Currency: "USD", Amount: 99}) {
		t.Fatalf("first topup option = %+v", topups[0])
	}

	invoice := &tg.InputInvoiceStars{Purpose: &tg.InputStorePaymentStarsTopup{Stars: 1000, Currency: "USD", Amount: 99}}
	formClass, err := router.onPaymentsGetPaymentForm(uctx, &tg.PaymentsGetPaymentFormRequest{Invoice: invoice})
	if err != nil {
		t.Fatalf("getPaymentForm: %v", err)
	}
	form, ok := formClass.(*tg.PaymentsPaymentForm)
	if !ok {
		t.Fatalf("payment form type = %T, want *tg.PaymentsPaymentForm", formClass)
	}
	if !strings.Contains(form.URL, "https://links.example.test/payments/dev-stars?form_id=7001") {
		t.Fatalf("payment form URL = %q", form.URL)
	}
	if len(crypto.opened) != 0 {
		t.Fatalf("disabled crypto service opened %d checkouts", len(crypto.opened))
	}

	submit := &tg.PaymentsSendPaymentFormRequest{
		FormID:      form.FormID,
		Invoice:     invoice,
		Credentials: &tg.InputPaymentCredentials{Data: tg.DataJSON{Data: `{"type":"telesrv_dev","form_id":"7001"}`}},
	}
	resultClass, err := router.onPaymentsSendPaymentFormDispatch(uctx, submit)
	if err != nil {
		t.Fatalf("sendPaymentForm: %v", err)
	}
	if _, ok := resultClass.(*tg.PaymentsPaymentResult); !ok {
		t.Fatalf("result type = %T, want *tg.PaymentsPaymentResult", resultClass)
	}
	if len(stars.purchases) != 1 || stars.purchases[0].Stars != 1000 || stars.purchases[0].Kind != domain.StarsPurchaseTopup {
		t.Fatalf("purchases = %+v", stars.purchases)
	}

	// Credentials that the dev Stars page never hands out are still refused.
	submit.Credentials = &tg.InputPaymentCredentials{Data: tg.DataJSON{Data: `{"type":"telesrv_dev","form_id":"9999"}`}}
	if _, err := router.onPaymentsSendPaymentFormDispatch(uctx, submit); tgErrType(err) != "PAYMENT_CREDENTIALS_INVALID" {
		t.Fatalf("forged credentials: err = %v (type %s)", err, tgErrType(err))
	}
}
