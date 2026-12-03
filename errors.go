package kudisms

import "errors"

// The kinds of [Error], to match with errors.Is.
var (
	// ErrInvalidConfig is a missing API key, or a missing sender ID and caller
	// ID (InvalidConfigException in PHP).
	ErrInvalidConfig = errors.New("kudisms: invalid config")
	// ErrCouldNotSend is a message with nothing to send it from, or of a type
	// the package can't send (CouldNotSendNotification in PHP).
	ErrCouldNotSend = errors.New("kudisms: could not send notification")
	// ErrInitialization is a missing or rejected credential
	// (InitializationException in kudi-sms-php).
	ErrInitialization = errors.New("kudisms: configuration error")
	// ErrSMSSending is an SMS or OTP that KudiSMS refused
	// (SmsSendingException in kudi-sms-php).
	ErrSMSSending = errors.New("kudisms: unable to send sms")
	// ErrVoiceSending is a voice or text to speech call that KudiSMS refused
	// (VoiceSendingException in kudi-sms-php).
	ErrVoiceSending = errors.New("kudisms: unable to send voice message")
)

// Error is an error from the package or from KudiSMS, with the PHP package's
// message.
type Error struct {
	Kind    error
	Message string
}

func (e *Error) Error() string {
	return e.Message
}

// Is reports whether the error is of the given kind.
func (e *Error) Is(target error) bool {
	return target == e.Kind
}

// Permanent reports whether retrying a queued delivery can't help, because
// the configuration or the credentials are wrong.
func (e *Error) Permanent() bool {
	return e.Kind == ErrInvalidConfig || e.Kind == ErrCouldNotSend || e.Kind == ErrInitialization
}

func newError(kind error, message string) *Error {
	return &Error{Kind: kind, Message: message}
}

func prefixed(kind error, prefix, message string) *Error {
	if message == "" {
		return newError(kind, prefix+".")
	}

	return newError(kind, prefix+": "+message)
}

func initializationError(message string) *Error {
	return prefixed(ErrInitialization, "Configuration Error", message)
}

func smsSendingError(message string) *Error {
	return prefixed(ErrSMSSending, "Unable to send sms", message)
}

func voiceSendingError(message string) *Error {
	return prefixed(ErrVoiceSending, "Unable to send voice message", message)
}

func missingConfig() *Error {
	return newError(ErrInvalidConfig, "Missing config: You must set either the caller_id or sender_id.")
}

func missingToken() *Error {
	return newError(ErrInvalidConfig, "Missing config: The api_key is required to send a KudiSMS Notification.")
}

func missingFrom() *Error {
	return newError(ErrCouldNotSend, "Notification was not sent. Missing `from` number.")
}

func invalidMessage() *Error {
	return newError(ErrCouldNotSend, "SendMessage only accepts a kudisms.SMSMessage, VoiceMessage, TTSMessage or string.")
}
