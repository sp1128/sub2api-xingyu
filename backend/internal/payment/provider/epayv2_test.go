package provider

// EPayV2 (signMode=rsa) tests. The first five mirror the store plugin's
// EpayV2NotifyTest.php cases; the rest cover the design §7 checklist.
// All keys are generated in-test; no real credentials.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type epayV2Fixture struct {
	provider     *EasyPay
	merchantPriv *rsa.PrivateKey
	platformPriv *rsa.PrivateKey
}

func pemEncode(blockType string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

func newEPayV2Fixture(t *testing.T) *epayV2Fixture {
	t.Helper()
	merchantPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	platformPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	merchantDER, err := x509.MarshalPKCS8PrivateKey(merchantPriv)
	require.NoError(t, err)
	platformPubDER, err := x509.MarshalPKIXPublicKey(&platformPriv.PublicKey)
	require.NoError(t, err)
	provider, err := NewEasyPay("test", map[string]string{
		"signMode":          "rsa",
		"pid":               "1001",
		"apiBase":           "https://ty.waf0.cn",
		"notifyUrl":         "https://api.example.com/api/v1/payment/webhook/easypay",
		"returnUrl":         "https://api.example.com/payment/result",
		"privateKey":        pemEncode("PRIVATE KEY", merchantDER),
		"platformPublicKey": pemEncode("PUBLIC KEY", platformPubDER),
	})
	require.NoError(t, err)
	return &epayV2Fixture{provider: provider, merchantPriv: merchantPriv, platformPriv: platformPriv}
}

// signedCallback builds a platform-signed callback query string.
func (f *epayV2Fixture) signedCallback(t *testing.T, overrides map[string]string) string {
	t.Helper()
	params := map[string]string{
		"pid":          "1001",
		"trade_no":     "TY20261225000001",
		"out_trade_no": "sub2_20261225AbCd1234-17666328001234",
		"api_trade_no": "40001249985198893",
		"type":         "alipay",
		"trade_status": "TRADE_SUCCESS",
		"addtime":      "2026-12-25 10:00:00",
		"endtime":      "2026-12-25 10:01:00",
		"name":         "sub2_20261225AbCd1234",
		"money":        "10.00",
		"buyer":        "openid123",
		"timestamp":    "1766632800",
	}
	for k, v := range overrides {
		if v == "" {
			delete(params, k)
		} else {
			params[k] = v
		}
	}
	sign, err := epayV2SignParams(params, f.platformPriv)
	require.NoError(t, err)
	params["sign"] = sign
	if _, overridden := overrides["sign_type"]; !overridden {
		params["sign_type"] = "RSA"
	}
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	return q.Encode()
}

// PHP case 1: valid notification passes and strips the attempt suffix.
func TestEPayV2ValidNotificationStripsSuffix(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	n, err := f.provider.VerifyNotification(context.Background(), f.signedCallback(t, nil), nil)
	require.NoError(t, err)
	assert.Equal(t, "sub2_20261225AbCd1234", n.OrderID)
	assert.Equal(t, "TY20261225000001", n.TradeNo)
	assert.Equal(t, 10.00, n.Amount)
	assert.Equal(t, payment.ProviderStatusSuccess, n.Status)
	assert.Equal(t, "1001", n.Metadata["pid"])
	assert.Equal(t, "rsa", n.Metadata["sign_mode"])
}

// PHP case 2: tampered amount is rejected.
func TestEPayV2RejectsTamperedAmount(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	body := f.signedCallback(t, nil)
	values, err := url.ParseQuery(body)
	require.NoError(t, err)
	values.Set("money", "0.01")
	_, err = f.provider.VerifyNotification(context.Background(), values.Encode(), nil)
	assert.Error(t, err)
}

// PHP case 3: unknown field rejected even when correctly signed.
func TestEPayV2RejectsUnknownFieldEvenIfSigned(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	_, err := f.provider.VerifyNotification(context.Background(),
		f.signedCallback(t, map[string]string{"notify_url": "https://x/api"}), nil)
	assert.Error(t, err)
}

// PHP case 4: injection characters in name are rejected.
func TestEPayV2RejectsInjectionChars(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	_, err := f.provider.VerifyNotification(context.Background(),
		f.signedCallback(t, map[string]string{"name": "x&trade_no=FAKE"}), nil)
	assert.Error(t, err)
}

// PHP case 5: checkout URL carries an RSA signature the merchant public
// key verifies, money is the order amount, sign_type=RSA.
func TestEPayV2CreatePaymentBuildsSignedSubmitURL(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	resp, err := f.provider.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID:     "sub2_20261225AbCd1234",
		Amount:      "10.00",
		PaymentType: payment.TypeAlipay,
		Subject:     "ignored subject &=",
	})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(resp.PayURL, "https://ty.waf0.cn/api/pay/submit?"), resp.PayURL)
	parsed, err := url.Parse(resp.PayURL)
	require.NoError(t, err)
	q := parsed.Query()
	assert.Equal(t, "10.00", q.Get("money"))
	assert.Equal(t, "RSA", q.Get("sign_type"))
	assert.Equal(t, "alipay", q.Get("type"))
	assert.Equal(t, "sub2_20261225AbCd1234", q.Get("name"))
	assert.NotEmpty(t, q.Get("timestamp"))
	assert.Regexp(t, `^sub2_20261225AbCd1234-\d+$`, q.Get("out_trade_no"))

	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	signature, err := base64.StdEncoding.DecodeString(params["sign"])
	require.NoError(t, err)
	digest := sha256.Sum256([]byte(buildEPayV2SignString(params)))
	assert.NoError(t, rsa.VerifyPKCS1v15(&f.merchantPriv.PublicKey, crypto.SHA256, digest[:], signature))
}

func TestEPayV2SignString(t *testing.T) {
	t.Parallel()
	got := buildEPayV2SignString(map[string]string{
		"b": "2", "a": "x y+z", "sign": "s", "sign_type": "RSA", "empty": "",
	})
	assert.Equal(t, "a=x y+z&b=2", got)
}

func TestEPayV2KeyNormalizationBareBase64AndPKCS1(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	// Bare base64 PKCS1 private key.
	barePriv := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(priv))
	parsedPriv, err := parseRSAPrivateKey(barePriv)
	require.NoError(t, err)
	assert.True(t, priv.Equal(parsedPriv))
	// Bare base64 PKIX public key.
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	require.NoError(t, err)
	parsedPub, err := parseRSAPublicKey(base64.StdEncoding.EncodeToString(pubDER))
	require.NoError(t, err)
	assert.True(t, priv.PublicKey.Equal(parsedPub))
	// Garbage keys fail at parse time.
	_, err = parseRSAPrivateKey("not-a-key!!!")
	assert.Error(t, err)
	_, err = parseRSAPublicKey("not-a-key!!!")
	assert.Error(t, err)
}

func TestEPayV2ConfigValidation(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	base := map[string]string{}
	for k, v := range f.provider.config {
		base[k] = v
	}
	clone := func(mut func(map[string]string)) map[string]string {
		cfg := map[string]string{}
		for k, v := range base {
			cfg[k] = v
		}
		mut(cfg)
		return cfg
	}
	// rsa with pkey set is rejected (no mode mixing).
	_, err := NewEasyPay("t", clone(func(c map[string]string) { c["pkey"] = "secret" }))
	assert.Error(t, err)
	// rsa missing either key is rejected.
	_, err = NewEasyPay("t", clone(func(c map[string]string) { delete(c, "privateKey") }))
	assert.Error(t, err)
	_, err = NewEasyPay("t", clone(func(c map[string]string) { delete(c, "platformPublicKey") }))
	assert.Error(t, err)
	// rsa with an unparseable key fails at construction.
	_, err = NewEasyPay("t", clone(func(c map[string]string) { c["privateKey"] = "garbage" }))
	assert.Error(t, err)
	// Unknown signMode is rejected.
	_, err = NewEasyPay("t", clone(func(c map[string]string) { c["signMode"] = "hmac" }))
	assert.Error(t, err)
	// apiBase with the submit path pasted in is normalized.
	p, err := NewEasyPay("t", clone(func(c map[string]string) { c["apiBase"] = "https://ty.waf0.cn/api/pay/submit" }))
	require.NoError(t, err)
	assert.Equal(t, "https://ty.waf0.cn", p.apiBase())
	// MD5 mode carrying RSA keys is untouched legacy behavior.
	legacy, err := NewEasyPay("t", map[string]string{
		"pid": "1000", "pkey": "MERCHANT_SECRET_KEY",
		"apiBase": "https://pay.example.com", "notifyUrl": "https://s.example.com/n",
		"returnUrl": "https://s.example.com/r", "privateKey": "ignored",
	})
	require.NoError(t, err)
	assert.False(t, legacy.isRSAMode())
}

func TestEPayV2CallbackRejections(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	cases := map[string]map[string]string{
		"pid mismatch":       {"pid": "9999"},
		"status not success": {"trade_status": "TRADE_CLOSED"},
		"sign_type not RSA":  {"sign_type": "MD5"},
		"money bad format":   {"money": "10.005"},
		"money negative":     {"money": "-1.00"},
		"trade_no bad chars": {"trade_no": "TY 1"},
		"out_trade_no shape": {"out_trade_no": "ORDER123-17666328001234"},
		"type bad chars":     {"type": "alipay1"},
		"param injection":    {"param": "a&b"},
		"missing money":      {"money": ""},
		"missing trade_no":   {"trade_no": ""},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := f.provider.VerifyNotification(context.Background(), f.signedCallback(t, overrides), nil)
			assert.Error(t, err)
		})
	}
	// Duplicate parameter is rejected even with a valid signature present.
	body := f.signedCallback(t, nil) + "&money=10.00"
	_, err := f.provider.VerifyNotification(context.Background(), body, nil)
	assert.Error(t, err)
	// No attempt suffix also verifies.
	n, err := f.provider.VerifyNotification(context.Background(),
		f.signedCallback(t, map[string]string{"out_trade_no": "sub2_20261225AbCd1234"}), nil)
	require.NoError(t, err)
	assert.Equal(t, "sub2_20261225AbCd1234", n.OrderID)
}

func TestEPayV2UnsupportedOperations(t *testing.T) {
	t.Parallel()
	f := newEPayV2Fixture(t)
	_, err := f.provider.QueryOrder(context.Background(), "sub2_20261225AbCd1234")
	assert.ErrorContains(t, err, "unsupported")
	assert.ErrorIs(t, err, payment.ErrQueryOrderUnsupported)
	_, err = f.provider.Refund(context.Background(), payment.RefundRequest{OrderID: "sub2_20261225AbCd1234", Amount: "10.00"})
	assert.ErrorContains(t, err, "unsupported")
	assert.NoError(t, f.provider.ConfirmNotification(context.Background(),
		&payment.PaymentNotification{Status: payment.NotificationStatusSuccess}))
}
