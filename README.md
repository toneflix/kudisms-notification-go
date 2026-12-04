# KudiSMS Notifications for Laravel Go

A [Laravel Go](https://laravel.com/go) notification channel for [KudiSMS](https://kudisms.net), with SMS, corporate SMS, voice and text to speech messages. It's the Go port of [toneflix/kudisms-notification](https://github.com/toneflix/kudisms-notification), and it bundles the port of the [kudi-sms-php](https://github.com/toneflix/kudi-sms-php) client it uses.

## Requirements

- Go 1.27 or newer
- `go.laravel.com` v0.2

## Installation

```shell
go get github.com/toneflix/kudisms-notification-go
```

Add the package to `bootstrap/app.go`. It registers the KudiSMS notification channels:

```go
import kudisms "github.com/toneflix/kudisms-notification-go"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{kudisms.New()},
	}
}
```

Then add your KudiSMS details to `.env`:

```dotenv
KUDISMS_GATEWAY= # optional
KUDISMS_API_KEY=ZYX # always required
KUDISMS_SENDER_ID=ABCD # always required for SMS
KUDISMS_CALLER_ID=ABCD # optional when the sender ID is set
KUDISMS_TEST_NUMBERS=23423423423,12312312312 # optional, numbers for your own tests
```

To set them in code instead, pass a function to `New`:

```go
kudisms.New(func(cfg *kudisms.Config) {
	cfg.SenderID = "TONEFLIX"
})
```

## Usage

Add a KudiSMS message to your notification's `Channels`:

```go
func (n AccountApproved) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			kudisms.SMSMessage{Message: fmt.Sprintf("Your %s account was approved!", user.Service)},
		},
	}, nil
}
```

Use a `kudisms.VoiceMessage` for a voice call, or a `kudisms.TTSMessage` for a text to speech call:

```go
kudisms.VoiceMessage{URL: "https://download.samplelib.com/mp3/sample-3s.mp3"}
kudisms.TTSMessage{Message: fmt.Sprintf("Hello %s, how are you today?", user.Name)}
```

The channel sends to the notifiable's `KudiSMSNumber`, or its `SMSNumber` when it has no KudiSMS number. An empty number skips KudiSMS for that notifiable:

```go
func (u User) KudiSMSNumber() string {
	return u.PhoneNumber
}
```

Then send or queue the notification as usual:

```go
err := notification.Queue(r, notifications.AccountApproved{}, &user)
```

To notify a number that isn't one of your models, use `notification.Routes` with the channel names `"kudisms"`, `"kudisms-voice"` and `"kudisms-tts"`.

### Message fields

| Message | Fields |
| --- | --- |
| `SMSMessage` | `Message`, `SenderID`, `Corporate` |
| `VoiceMessage` | `URL`, `CallerID` |
| `TTSMessage` | `Message`, `CallerID` |

### Sending without a notification

`kudisms.From(ctx)` returns the configured client, the counterpart of the PHP `KudiNotification` facade. Its `SMS` and `Voice` methods return the bundled kudi-sms-php senders:

```go
kudi, err := kudisms.From(r)
if err != nil {
	return web.Fail(err)
}

kudi.SendMessage(r, "Hello!", "2348030000000")

sender, err := kudi.SMS("", "")
sender.Corporate().SendBulk(r, []string{"2348030000000", "2348040000000"}, "Hello all!")
sender.SendOTP(r, "2348030000000", "123456", "APPCODE", "TEMPLATECODE")

voice, err := kudi.Voice("", "")
voice.TTS(r, "2348030000000", "Hello!")
```

You can also build the senders yourself with `kudisms.NewSMSSender(senderID, apiKey)` and `kudisms.NewVoiceSender(callerID, apiKey)`.

| PHP | Go |
| --- | --- |
| `KudiSmsChannel::class` in `via()` | a `kudisms` message in `Channels` |
| `toKudiSms($notifiable)` | `Messages` |
| `routeNotificationForKudiSms()` | `KudiSMSNumber()` |
| `KudiSmsMessage`, `KudiSmsVoiceMessage`, `KudiSmsTTSMessage` | `SMSMessage`, `VoiceMessage`, `TTSMessage` |
| `senderId()`, `callerId()`, `url()`, `corporate()` | the `SenderID`, `CallerID`, `URL` and `Corporate` fields |
| `KudiNotification` facade | `kudisms.From(ctx)` |
| `SmsSender::sendBulk` / `sendOtp` | `SendBulk` / `SendOTP` |
| `VoiceSender::tts` | `TTS` |
| `InvalidConfigException` | `ErrInvalidConfig` |
| `CouldNotSendNotification` | `ErrCouldNotSend` |
| `InitializationException` | `ErrInitialization` |
| `SmsSendingException` / `VoiceSendingException` | `ErrSMSSending` / `ErrVoiceSending` |

Every error the package returns is a `*kudisms.Error` with the PHP package's message. Match its kind with `errors.Is`.

### Differences from the PHP package

- A notification can't return a plain string for KudiSMS, because Laravel Go finds the channel by the message's type. Use `kudisms.SMSMessage`. `KudiNotification.SendMessage` still accepts a string.
- Each message type has its own channel, so on-demand routes name each one.
- The channel doesn't fall back to a `phone_number` or `phone` field, and a notifiable with an empty number is skipped instead of failing with `CouldNotSendNotification`. A notifiable with neither `KudiSMSNumber` nor `SMSNumber` panics, as Laravel Go does for its own channels.
- An empty message fails when the notification is sent or queued, before anything reaches KudiSMS.
- A failed send doesn't dispatch a `NotificationFailed` event. The error goes back to the code that sent the notification, or fails the queued job. Configuration and credential errors aren't retried.
- The request is a URL encoded form rather than multipart, and the credentials are no longer repeated in the query string.
- `KUDISMS_GATEWAY` reaches the client through the package config. The PHP client read it straight from the environment, and sent an empty gateway when it was unset. Here an unset gateway is left out.
- A KudiSMS server error is the HTTP client's error, with the response.
- `Corporate` and `Gateway` return a copy of the sender, so the original keeps its endpoint.
- The senders don't read `.env` themselves. Pass the sender ID and API key, or use `kudisms.From`.
- An SMS with its own sender ID is sent even when no default sender ID is configured.

## Testing

```shell
go test ./...
```

The tests fake KudiSMS with `go.laravel.com/httpclienttest`, so they don't need an API key or network access.

## License

MIT. See [LICENSE.md](LICENSE.md).
