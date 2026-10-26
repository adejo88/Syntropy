package opay

import (
	"context"
	"net/http"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

func TestCallbackCanonicalAndHMAC(t *testing.T) {
	canon := CallbackCanonical(
		"49160", "NGN", "10023", false, "SUCCESS",
		"2022-05-07T06:20:46Z", "220507145660712931829", "220507145660712931829",
	)
	want := `{Amount:"49160",Currency:"NGN",Reference:"10023",Refunded:f,Status:"SUCCESS",Timestamp:"2022-05-07T06:20:46Z",Token:"220507145660712931829",TransactionID:"220507145660712931829"}`
	if canon != want {
		t.Fatalf("canon\n got %s\nwant %s", canon, want)
	}
	secret := "OPAYPRV16498196872570.13953388019021462"
	sig := hmacSHA3_512Hex(secret, []byte(canon))
	published := "9f605d69f04e94172875dc156537071cead060bbcaeaca94a7b8805af9f89611e2fdf6836713c9c90b028ca7e4470b1356e996975f2abc862315aaa9b7f2ae2d"
	if sig != published {
		t.Fatalf("sha3-512\n got %s\nwant %s", sig, published)
	}
}

func TestParseWebhookOfficialVector(t *testing.T) {
	body := []byte(`{"payload":{"amount":"49160","channel":"Web","country":"NG","currency":"NGN","displayedFailure":"","fee":"737","feeCurrency":"NGN","instrumentType":"BankCard","reference":"10023","refunded":false,"status":"SUCCESS","timestamp":"2022-05-07T06:20:46Z","token":"220507145660712931829","transactionId":"220507145660712931829","updated_at":"2022-05-07T07:20:46Z"},"sha512":"9f605d69f04e94172875dc156537071cead060bbcaeaca94a7b8805af9f89611e2fdf6836713c9c90b028ca7e4470b1356e996975f2abc862315aaa9b7f2ae2d","type":"transaction-status"}`)
	c := NewClient(false)
	evt, err := c.ParseWebhook(context.Background(), gateway.Credentials{
		SecretKey: "OPAYPRV16498196872570.13953388019021462",
	}, http.Header{}, body)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "paid" || evt.ProviderReference != "10023" || evt.AmountKobo != 49160 {
		t.Fatalf("%+v", evt)
	}
	_, err = c.ParseWebhook(context.Background(), gateway.Credentials{SecretKey: "wrong"}, http.Header{}, body)
	if err == nil {
		t.Fatal("wrong key must fail")
	}
}

func TestRefundedCallbackIsProcessedRefund(t *testing.T) {
	body := []byte(`{"payload":{"amount":"10000","currency":"NGN","reference":"syn_1","refunded":true,"status":"SUCCESS","transactionId":"tx-9"},"sha512":"ignored"}`)
	evt, err := NewClient(true).ParseWebhook(context.Background(), gateway.Credentials{}, http.Header{}, body)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "refund" || evt.Status != "processed" || evt.Currency != "NGN" || evt.EventID != "tx-9" || evt.AmountKobo != 10000 {
		t.Fatalf("%+v", evt)
	}
}

func TestMockInitializeDoesNotNeedPublicKey(t *testing.T) {
	c := NewClient(true)
	out, err := c.Initialize(context.Background(), gateway.Credentials{}, gateway.InitRequest{Reference: "syn_1", AmountKobo: 100})
	if err != nil {
		t.Fatal(err)
	}
	if out.CheckoutURL == "" {
		t.Fatal("empty mock url")
	}
}

func TestLiveInitializeRequiresPublicKey(t *testing.T) {
	c := NewClient(false)
	_, err := c.Initialize(context.Background(), gateway.Credentials{MerchantID: "1", SecretKey: "s"}, gateway.InitRequest{Reference: "x"})
	if err == nil {
		t.Fatal("expected missing public key")
	}
}
