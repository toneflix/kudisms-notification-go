package kudisms

import (
	"context"
	"fmt"

	"go.laravel.com/notification"
	"go.laravel.com/sms"
)

// SMSMessage is an SMS, sent from the configured sender ID unless SenderID
// names another.
type SMSMessage struct {
	Message   string `json:"message"`
	SenderID  string `json:"sender_id,omitempty"`
	Corporate bool   `json:"corporate,omitempty"`
}

// Validate rejects an empty message before it is sent or queued.
func (m SMSMessage) Validate() error {
	return notEmpty(m.Message)
}

// VoiceMessage is a voice call that plays the publicly available audio file
// at URL.
type VoiceMessage struct {
	URL      string `json:"url"`
	CallerID string `json:"caller_id,omitempty"`
}

// Validate rejects a call without an audio file before it is sent or queued.
func (m VoiceMessage) Validate() error {
	return notEmpty(m.URL)
}

// TTSMessage is a text to speech call that reads Message out.
type TTSMessage struct {
	Message  string `json:"message"`
	CallerID string `json:"caller_id,omitempty"`
}

// Validate rejects an empty message before it is sent or queued.
func (m TTSMessage) Validate() error {
	return notEmpty(m.Message)
}

func notEmpty(value string) error {
	if value == "" {
		return smsSendingError("Cannot send Empty Message.")
	}

	return nil
}

// Notifiable receives KudiSMS messages at a phone number. A notifiable
// without it receives them at its sms.Notifiable number.
type Notifiable interface {
	KudiSMSNumber() string
}

// The notification channels, one for each message type. The package
// registers all three.
var (
	SMSChannel   = notification.NewChannel("kudisms", numberOf, send[SMSMessage])
	VoiceChannel = notification.NewChannel("kudisms-voice", numberOf, send[VoiceMessage])
	TTSChannel   = notification.NewChannel("kudisms-tts", numberOf, send[TTSMessage])
)

// numberOf returns the notifiable's KudiSMS number, else its SMS number.
func numberOf(notifiable any) string {
	if n, ok := notifiable.(Notifiable); ok {
		if number := n.KudiSMSNumber(); number != "" {
			return number
		}
	}

	if n, ok := notifiable.(sms.Notifiable); ok {
		return n.SMSNumber()
	}

	if _, ok := notifiable.(Notifiable); ok {
		return ""
	}

	panic(fmt.Sprintf("kudisms: %T can't receive KudiSMS messages: implement kudisms.Notifiable or sms.Notifiable", notifiable))
}

func send[M any](ctx context.Context, to string, message M) error {
	kudi, err := From(ctx)
	if err != nil {
		return err
	}

	_, err = kudi.SendMessage(ctx, message, to)

	return err
}
