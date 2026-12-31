package provider

// EPayV2 (天一 TY 新接口) support for the easypay provider, enabled per
// instance with signMode=rsa. The protocol logic is ported from the store's
// Xboard EPayV2 plugin (Plugin.php): RSA SHA256WithRSA signing over a
// key-sorted "k=v&k=v" string with unencoded values, redirect checkout at
// {apiBase}/api/pay/submit, and a strict 15-field callback whitelist.
// See ~/workspace/xingyu-relay/epayv2-design.md for the design rationale.

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

const (
	signModeMD5 = "md5"
	signModeRSA = "rsa"
	signTypeRSA = "RSA"
)

// epayV2NotifyAllowedParams is the exact V2 callback field set. Unknown
// fields are rejected so a signed checkout URL can never be replayed as a
// forged success notification (same class as issue #7881 for MD5 mode).
var epayV2NotifyAllowedParams = map[string]bool{
	"pid":          true,
	"trade_no":     true,
	"out_trade_no": true,
	"api_trade_no": true,
	"type":         true,
	"trade_status": true,
	"addtime":      true,
	"endtime":      true,
	"name":         true,
	"money":        true,
	"param":        true,
	"buyer":        true,
	"timestamp":    true,
	"sign":         true,
	"sign_type":    true,
}

var (
	epayV2TradeNoPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	epayV2MoneyPattern      = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	epayV2TypePattern       = regexp.MustCompile(`^[a-z]+$`)
	epayV2OutTradeNoPattern = regexp.MustCompile(`^sub2_\d{8}[A-Za-z0-9]{8}(-\d+)?$`)
)

// signMode returns the instance signing mode; empty means md5 so existing
// instances keep their current behavior.
func (e *EasyPay) signMode() string {
	mode := strings.ToLower(strings.TrimSpace(e.config["signMode"]))
	if mode == "" {
		return signModeMD5
	}
	return mode
}

func (e *EasyPay) isRSAMode() bool { return e.signMode() == signModeRSA }

// buildEPayV2SignString ports Plugin.php buildSignString: drop
// sign/sign_type/empty values, sort keys, join "k=v" with "&", values
// unencoded.
func buildEPayV2SignString(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return strings.Join(parts, "&")
}

// epayV2SignParams ports Plugin.php sign: SHA256WithRSA (PKCS1v15) over the
// sign string, base64-encoded.
func epayV2SignParams(params map[string]string, priv *rsa.PrivateKey) (string, error) {
	digest := sha256.Sum256([]byte(buildEPayV2SignString(params)))
	signature, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("epayv2 sign: %w", err)
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

// normalizeRSAKeyPEM ports Plugin.php normalizeKey: a bare base64 body gets
// PEM armor with 64-char lines; existing PEM passes through unchanged.
func normalizeRSAKeyPEM(key string, private bool) string {
	key = strings.TrimSpace(key)
	if strings.Contains(key, "-----BEGIN") {
		return key
	}
	body := strings.Join(strings.Fields(key), "")
	label := "PUBLIC KEY"
	if private {
		label = "PRIVATE KEY"
	}
	var buf strings.Builder
	_, _ = buf.WriteString("-----BEGIN " + label + "-----\n")
	for len(body) > 64 {
		_, _ = buf.WriteString(body[:64] + "\n")
		body = body[64:]
	}
	_, _ = buf.WriteString(body + "\n-----END " + label + "-----\n")
	return buf.String()
}

func parseRSAPrivateKey(key string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(normalizeRSAKeyPEM(key, true)))
	if block == nil {
		return nil, fmt.Errorf("epayv2 private key is not valid PEM/base64")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		priv, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("epayv2 private key is not RSA")
		}
		return priv, nil
	}
	priv, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("epayv2 private key parse failed")
	}
	return priv, nil
}

func parseRSAPublicKey(key string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(normalizeRSAKeyPEM(key, false)))
	if block == nil {
		return nil, fmt.Errorf("epayv2 platform public key is not valid PEM/base64")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		// Some gateways hand out PKCS1 public keys; accept those too.
		if pub, pkcs1Err := x509.ParsePKCS1PublicKey(block.Bytes); pkcs1Err == nil {
			return pub, nil
		}
		return nil, fmt.Errorf("epayv2 platform public key parse failed")
	}
	pub, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("epayv2 platform public key is not RSA")
	}
	return pub, nil
}

// stripEPayV2OutTradeNoSuffix removes the per-attempt "-{unix}{rand4}"
// suffix added at checkout, restoring the sub2_ order id. Only a trailing
// "-"+digits segment is stripped; sub2_ ids themselves contain no "-".
func stripEPayV2OutTradeNoSuffix(outTradeNo string) string {
	if idx := strings.LastIndex(outTradeNo, "-"); idx > 0 {
		suffix := outTradeNo[idx+1:]
		if suffix != "" && strings.Trim(suffix, "0123456789") == "" {
			return outTradeNo[:idx]
		}
	}
	return outTradeNo
}

// createEPayV2RedirectPayment builds the {apiBase}/api/pay/submit checkout
// URL. RSA mode always redirects (popup), regardless of paymentMode.
// name carries the order id, mirroring the store plugin, so no free-text
// subject ever enters the sign string.
func (e *EasyPay) createEPayV2RedirectPayment(req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if e.rsaPrivateKey == nil {
		return nil, fmt.Errorf("epayv2 private key not configured")
	}
	if !epayV2MoneyPattern.MatchString(strings.TrimSpace(req.Amount)) {
		return nil, fmt.Errorf("epayv2 invalid amount: %s", req.Amount)
	}
	notifyURL, returnURL := e.resolveURLs(req)
	suffix, err := epayV2AttemptSuffix()
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"pid":          e.config["pid"],
		"type":         e.upstreamPaymentType(req.PaymentType),
		"out_trade_no": req.OrderID + "-" + suffix,
		"notify_url":   notifyURL,
		"return_url":   returnURL,
		"name":         req.OrderID,
		"money":        strings.TrimSpace(req.Amount),
		"timestamp":    strconv.FormatInt(time.Now().Unix(), 10),
	}
	sign, err := epayV2SignParams(params, e.rsaPrivateKey)
	if err != nil {
		return nil, err
	}
	params["sign"] = sign
	params["sign_type"] = signTypeRSA

	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	payURL := e.apiBase() + "/api/pay/submit?" + q.Encode()
	return &payment.CreatePaymentResponse{PayURL: payURL}, nil
}

// epayV2AttemptSuffix returns "{unix}{4 random digits}", making each
// checkout attempt's out_trade_no unique (the gateway rejects reusing an
// out_trade_no with changed parameters).
func epayV2AttemptSuffix() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return "", fmt.Errorf("epayv2 suffix: %w", err)
	}
	return fmt.Sprintf("%d%04d", time.Now().Unix(), n.Int64()+1000), nil
}

// verifyEPayV2Notification ports Plugin.php notify(): strict whitelist and
// injection checks first, then platform-public-key verification.
func (e *EasyPay) verifyEPayV2Notification(rawBody string) (*payment.PaymentNotification, error) {
	if e.rsaPlatformPublicKey == nil {
		return nil, fmt.Errorf("epayv2 platform public key not configured")
	}
	values, err := url.ParseQuery(rawBody)
	if err != nil {
		return nil, fmt.Errorf("parse notify: %w", err)
	}
	params := make(map[string]string, len(values))
	for k, list := range values {
		if !epayV2NotifyAllowedParams[k] {
			return nil, fmt.Errorf("unexpected notify param: %s", k)
		}
		if len(list) != 1 {
			return nil, fmt.Errorf("duplicate notify param: %s", k)
		}
		v := list[0]
		if v == "" {
			// Empty fields are excluded from the sign string upstream;
			// drop them so required-field checks see them as missing.
			continue
		}
		// Values enter the sign string unencoded; delimiter characters
		// would let one value forge extra fields. sign is base64 (may
		// contain "=" padding) and is not part of the sign string.
		if k != "sign" && strings.ContainsAny(v, "&=\r\n") {
			return nil, fmt.Errorf("invalid notify param value: %s", k)
		}
		params[k] = v
	}
	for _, required := range []string{"sign", "out_trade_no", "trade_no", "pid", "trade_status", "money"} {
		if params[required] == "" {
			return nil, fmt.Errorf("missing notify param: %s", required)
		}
	}
	if expected := strings.TrimSpace(e.config["pid"]); params["pid"] != expected {
		return nil, fmt.Errorf("epayv2 pid mismatch: expected %s, got %s", expected, params["pid"])
	}
	if params["trade_status"] != tradeStatusSuccess {
		return nil, fmt.Errorf("epayv2 trade_status not success: %s", params["trade_status"])
	}
	if signType := params["sign_type"]; signType != "" && signType != signTypeRSA {
		return nil, fmt.Errorf("epayv2 sign_type not RSA: %s", signType)
	}
	if !epayV2TradeNoPattern.MatchString(params["trade_no"]) {
		return nil, fmt.Errorf("epayv2 invalid trade_no")
	}
	if !epayV2OutTradeNoPattern.MatchString(params["out_trade_no"]) {
		return nil, fmt.Errorf("epayv2 invalid out_trade_no")
	}
	if t := params["type"]; t != "" && !epayV2TypePattern.MatchString(t) {
		return nil, fmt.Errorf("epayv2 invalid type")
	}
	if !epayV2MoneyPattern.MatchString(params["money"]) {
		return nil, fmt.Errorf("epayv2 invalid money")
	}
	signature, err := base64.StdEncoding.DecodeString(params["sign"])
	if err != nil {
		return nil, fmt.Errorf("epayv2 sign is not base64")
	}
	digest := sha256.Sum256([]byte(buildEPayV2SignString(params)))
	if err := rsa.VerifyPKCS1v15(e.rsaPlatformPublicKey, crypto.SHA256, digest[:], signature); err != nil {
		return nil, fmt.Errorf("epayv2 invalid signature")
	}
	amount, err := strconv.ParseFloat(params["money"], 64)
	if err != nil {
		return nil, fmt.Errorf("epayv2 invalid money")
	}
	metadata := e.MerchantIdentityMetadata()
	if metadata == nil {
		metadata = map[string]string{}
	}
	metadata["sign_mode"] = signModeRSA
	return &payment.PaymentNotification{
		TradeNo:  params["trade_no"],
		OrderID:  stripEPayV2OutTradeNoSuffix(params["out_trade_no"]),
		Amount:   amount,
		Status:   payment.ProviderStatusSuccess,
		RawData:  rawBody,
		Metadata: metadata,
	}, nil
}
