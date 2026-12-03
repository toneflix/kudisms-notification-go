package kudisms

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
)

const baseURL = "https://my.kudisms.net/api/"

// configurationErrors are the KudiSMS error codes for bad credentials or a
// bad sender.
var configurationErrors = []int{100, 101, 103, 105}

// credentials are what every KudiSMS request carries.
type credentials struct {
	senderID string
	apiKey   string
	gateway  string
}

func newCredentials(senderID, apiKey string) (credentials, error) {
	if senderID == "" {
		return credentials{}, initializationError("Sender ID is missing.")
	}

	if apiKey == "" {
		return credentials{}, initializationError("No access token/Api key provided.")
	}

	return credentials{senderID: senderID, apiKey: apiKey}, nil
}

// params builds the form fields for a request, adding message unless
// options are given.
func (c credentials) params(recipients, message string, options url.Values, voice bool) (url.Values, error) {
	sender := "senderID"
	if voice {
		sender = "callerID"
	}

	params := url.Values{
		"token":      {c.apiKey},
		sender:       {c.senderID},
		"recipients": {recipients},
	}

	if c.gateway != "" {
		params.Set("gateway", c.gateway)
	}

	if len(options) > 0 {
		for key, values := range options {
			params[key] = values
		}

		return params, nil
	}

	if message == "" {
		return nil, smsSendingError("Cannot send Empty Message.")
	}

	params.Set("message", message)

	return params, nil
}

// SMSSender sends SMS and OTP messages through KudiSMS, the port of
// kudi-sms-php's SmsSender.
type SMSSender struct {
	credentials
	endpoint string
}

// NewSMSSender returns a sender for the given sender ID and API key. It
// returns an error matching [ErrInitialization] when either is empty.
func NewSMSSender(senderID, apiKey string) (*SMSSender, error) {
	creds, err := newCredentials(senderID, apiKey)
	if err != nil {
		return nil, err
	}

	return &SMSSender{credentials: creds, endpoint: "sms"}, nil
}

// Gateway returns a copy of the sender that sends through the given KudiSMS
// gateway. Left empty, KudiSMS picks its default.
func (s *SMSSender) Gateway(gateway string) *SMSSender {
	sender := *s
	sender.gateway = gateway

	return &sender
}

// Corporate returns a copy of the sender that sends through the corporate
// endpoint.
func (s *SMSSender) Corporate() *SMSSender {
	sender := *s
	sender.endpoint = "corporate"

	return &sender
}

// Send sends an SMS to a single recipient and reports whether KudiSMS
// accepted it.
func (s *SMSSender) Send(ctx context.Context, recipient, message string) (bool, error) {
	return s.SendBulk(ctx, []string{recipient}, message)
}

// SendBulk sends an SMS to several recipients and reports whether KudiSMS
// accepted it.
func (s *SMSSender) SendBulk(ctx context.Context, recipients []string, message string) (bool, error) {
	params, err := s.params(strings.Join(recipients, ","), message, nil, false)
	if err != nil {
		return false, err
	}

	return post(ctx, s.endpoint, params, smsSendingError)
}

// SendOTP sends an OTP from one of your KudiSMS app templates and reports
// whether KudiSMS accepted it.
func (s *SMSSender) SendOTP(ctx context.Context, recipient, otp, appNameCode, templateCode string) (bool, error) {
	params, err := s.params(recipient, "", url.Values{
		"otp":          {otp},
		"appnamecode":  {appNameCode},
		"templatecode": {templateCode},
	}, false)
	if err != nil {
		return false, err
	}

	return post(ctx, "otp", params, smsSendingError)
}

// VoiceSender places voice and text to speech calls through KudiSMS, the
// port of kudi-sms-php's VoiceSender.
type VoiceSender struct {
	credentials
}

// NewVoiceSender returns a sender for the given caller ID and API key. It
// returns an error matching [ErrInitialization] when either is empty.
func NewVoiceSender(callerID, apiKey string) (*VoiceSender, error) {
	creds, err := newCredentials(callerID, apiKey)
	if err != nil {
		return nil, err
	}

	return &VoiceSender{credentials: creds}, nil
}

// Gateway returns a copy of the sender that sends through the given KudiSMS
// gateway. Left empty, KudiSMS picks its default.
func (v *VoiceSender) Gateway(gateway string) *VoiceSender {
	sender := *v
	sender.gateway = gateway

	return &sender
}

// Send calls a number, plays the audio file at audioURL, and reports whether
// KudiSMS accepted the call.
func (v *VoiceSender) Send(ctx context.Context, to, audioURL string) (bool, error) {
	params, err := v.params(to, "", url.Values{"audio": {audioURL}}, true)
	if err != nil {
		return false, err
	}

	return post(ctx, "voice", params, voiceSendingError)
}

// TTS calls a number, reads message out, and reports whether KudiSMS
// accepted the call.
func (v *VoiceSender) TTS(ctx context.Context, to, message string) (bool, error) {
	params, err := v.params(to, message, nil, true)
	if err != nil {
		return false, err
	}

	return post(ctx, "texttospeech", params, voiceSendingError)
}

// answer is the JSON that KudiSMS answers with.
type answer struct {
	Status    string `json:"status"`
	ErrorCode any    `json:"error_code"`
	Msg       string `json:"msg"`
	Message   string `json:"message"`
}

func (a answer) code() (int, bool) {
	switch code := a.ErrorCode.(type) {
	case float64:
		return int(code), true
	case string:
		n, err := strconv.Atoi(code)
		return n, err == nil
	}

	return 0, false
}

func (a answer) text() string {
	if a.Msg != "" {
		return a.Msg
	}

	return a.Message
}

// post sends the form to an endpoint and reads KudiSMS's answer, as
// kudi-sms-php does.
func post(ctx context.Context, endpoint string, params url.Values, failed func(string) *Error) (bool, error) {
	res, err := httpclient.Form(params).AcceptJSON().Post(ctx, baseURL+endpoint)
	if err != nil {
		return false, err
	}

	if res.ServerError() {
		return false, res.EnsureSuccessful()
	}

	var data answer
	_ = json.Unmarshal(res.Body, &data)

	if res.ClientError() {
		if res.Status == 401 {
			return false, initializationError(data.text())
		}

		return false, failed(data.text())
	}

	switch data.Status {
	case "error":
		if code, _ := data.code(); slices.Contains(configurationErrors, code) {
			return false, initializationError(data.Msg)
		}

		return false, failed(data.text())
	case "success":
		code, ok := data.code()

		return ok && code == 0, nil
	}

	return false, nil
}
