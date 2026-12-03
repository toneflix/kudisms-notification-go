// Package kudisms is a KudiSMS notification channel for Laravel Go, with
// SMS, voice and text to speech messages.
//
// It is the Go port of the toneflix/kudisms-notification PHP package and the
// kudi-sms-php client it uses. Install it with [New] in
// laravel.Options.Packages, set KUDISMS_API_KEY and KUDISMS_SENDER_ID, then
// add a message to a notification's Channels:
//
//	return notification.Messages{
//		Channels: []any{kudisms.SMSMessage{Message: "Your account was approved!"}},
//	}, nil
package kudisms

import (
	"context"
	"strings"

	laravel "go.laravel.com"
)

// Config is the package's settings.
type Config struct {
	// Gateway is the KudiSMS gateway. KUDISMS_GATEWAY sets it. Left empty,
	// KudiSMS picks its default.
	Gateway string
	// APIKey is always required. KUDISMS_API_KEY sets it.
	APIKey string
	// SenderID is required for SMS. KUDISMS_SENDER_ID sets it.
	SenderID string
	// CallerID is used for calls, and falls back to the sender ID.
	// KUDISMS_CALLER_ID sets it.
	CallerID string
	// TestNumbers are numbers for your own tests. KUDISMS_TEST_NUMBERS sets
	// them as a comma separated list.
	TestNumbers []string
}

// Package installs the KudiSMS configuration and notification channels.
type Package struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register installs the package in an application.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	senderID := env.String("KUDISMS_SENDER_ID", "")
	callerID := env.String("KUDISMS_CALLER_ID", "")

	if callerID == "" {
		callerID = senderID
	}

	p.cfg = Config{
		Gateway:     env.String("KUDISMS_GATEWAY", ""),
		APIKey:      env.String("KUDISMS_API_KEY", ""),
		SenderID:    senderID,
		CallerID:    callerID,
		TestNumbers: splitNumbers(env.String("KUDISMS_TEST_NUMBERS", "")),
	}

	for _, change := range p.configure {
		change(&p.cfg)
	}

	app.Services(p)
	app.NotificationChannels(SMSChannel, VoiceChannel, TTSChannel)

	return nil
}

// Config returns the package's settings.
func (p *Package) Config() Config {
	return p.cfg
}

// ConfigFrom returns the settings of the package that ctx's application
// installed. It panics when the application didn't install the package.
func ConfigFrom(ctx context.Context) Config {
	return laravel.ServicesOf[*Package](ctx).Config()
}

// From returns a [KudiNotification] client with the settings of the package
// that ctx's application installed, the Go counterpart of the PHP package's
// KudiNotification facade. It returns an error matching [ErrInvalidConfig]
// when the API key, or both the sender ID and the caller ID, are missing.
func From(ctx context.Context) (*KudiNotification, error) {
	cfg := ConfigFrom(ctx)

	kudi, err := NewKudiNotification(cfg.SenderID, cfg.APIKey, cfg.CallerID)
	if err != nil {
		return nil, err
	}

	kudi.Gateway = cfg.Gateway

	return kudi, nil
}

func splitNumbers(list string) []string {
	var numbers []string
	for number := range strings.SplitSeq(list, ",") {
		if number = strings.TrimSpace(number); number != "" {
			numbers = append(numbers, number)
		}
	}

	return numbers
}

// KudiNotification is the KudiSMS client the channels send with.
type KudiNotification struct {
	SenderID string
	CallerID string
	APIKey   string
	Gateway  string
}

// NewKudiNotification returns a client for the given sender ID, API key and
// caller ID. Pass an empty string for the one of the sender ID and caller ID
// you don't use. It returns an error matching [ErrInvalidConfig] when the API
// key is empty, or when both IDs are.
func NewKudiNotification(senderID, apiKey, callerID string) (*KudiNotification, error) {
	if apiKey == "" {
		return nil, missingToken()
	}

	if senderID == "" && callerID == "" {
		return nil, missingConfig()
	}

	return &KudiNotification{SenderID: senderID, CallerID: callerID, APIKey: apiKey}, nil
}

// SMS returns an SMS sender, from senderID or else the configured sender ID,
// and from apiKey or else the configured key. It returns an error matching
// [ErrCouldNotSend] when there is no sender ID.
func (k *KudiNotification) SMS(senderID, apiKey string) (*SMSSender, error) {
	senderID = first(senderID, k.SenderID)
	if senderID == "" {
		return nil, missingFrom()
	}

	sender, err := NewSMSSender(senderID, first(apiKey, k.APIKey))
	if err != nil {
		return nil, err
	}

	return sender.Gateway(k.Gateway), nil
}

// Voice returns a voice sender, from callerID, else the configured caller
// ID, else the sender ID. It returns an error matching [ErrCouldNotSend] when
// there is none.
func (k *KudiNotification) Voice(callerID, apiKey string) (*VoiceSender, error) {
	callerID = first(callerID, k.CallerID, k.SenderID)
	if callerID == "" {
		return nil, missingFrom()
	}

	sender, err := NewVoiceSender(callerID, first(apiKey, k.APIKey))
	if err != nil {
		return nil, err
	}

	return sender.Gateway(k.Gateway), nil
}

// SendMessage sends an [SMSMessage], [VoiceMessage], [TTSMessage] or string
// to a phone number, and reports whether KudiSMS accepted it. A string is
// sent as an SMS.
func (k *KudiNotification) SendMessage(ctx context.Context, message any, to string) (bool, error) {
	switch m := message.(type) {
	case string:
		return k.SendMessage(ctx, SMSMessage{Message: m}, to)
	case SMSMessage:
		sender, err := k.SMS(m.SenderID, "")
		if err != nil {
			return false, err
		}

		if m.Corporate {
			sender = sender.Corporate()
		}

		return sender.Send(ctx, to, m.Message)
	case VoiceMessage:
		sender, err := k.Voice(m.CallerID, "")
		if err != nil {
			return false, err
		}

		return sender.Send(ctx, to, m.URL)
	case TTSMessage:
		sender, err := k.Voice(m.CallerID, "")
		if err != nil {
			return false, err
		}

		return sender.TTS(ctx, to, m.Message)
	}

	return false, invalidMessage()
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}
