package kudisms_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/toneflix/kudisms-notification-go"
	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"
)

const (
	phone = "2348030000000"
	audio = "https://download.samplelib.com/mp3/sample-3s.mp3"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"KUDISMS_API_KEY":      "api-key",
			"KUDISMS_SENDER_ID":    "TONEFLIX",
			"KUDISMS_CALLER_ID":    "",
			"KUDISMS_GATEWAY":      "2",
			"KUDISMS_TEST_NUMBERS": "2348030000000, 2348040000000",
		}),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{kudisms.New()},
	}, with...)
}

func sent() httpclienttest.Response {
	return httpclienttest.JSON(map[string]any{"status": "success", "error_code": "000", "msg": "Sent"})
}

type User struct {
	Name  string
	Phone string
}

func (u *User) KudiSMSNumber() string {
	return u.Phone
}

type SMSUser struct {
	Phone string
}

func (u *SMSUser) SMSNumber() string {
	return u.Phone
}

type Plain struct{}

type Notify struct {
	Message any
}

func (n Notify) Messages(any) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.Message}}, nil
}

func TestThePackageReadsTheEnvironment(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	cfg := kudisms.ConfigFrom(ctx)
	if cfg.APIKey != "api-key" || cfg.SenderID != "TONEFLIX" || cfg.CallerID != "TONEFLIX" || cfg.Gateway != "2" {
		t.Fatalf("unexpected config %+v", cfg)
	}

	if !slices.Equal(cfg.TestNumbers, []string{"2348030000000", "2348040000000"}) {
		t.Fatalf("unexpected test numbers %q", cfg.TestNumbers)
	}

	kudi, err := kudisms.From(ctx)
	if err != nil || kudi.Gateway != "2" || kudi.CallerID != "TONEFLIX" {
		t.Fatalf("unexpected client %+v, %v", kudi, err)
	}
}

func TestAnApplicationCanChangeTheConfigInCode(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{kudisms.New(func(cfg *kudisms.Config) { cfg.SenderID = "FROMCODE" })},
	})

	if id := kudisms.ConfigFrom(client.Context()).SenderID; id != "FROMCODE" {
		t.Fatalf("expected the sender ID from code, got %q", id)
	}
}

func TestAMissingKeyOrSenderIsAnInvalidConfigError(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"KUDISMS_API_KEY": ""}))

	_, err := kudisms.From(client.Context())
	if !errors.Is(err, kudisms.ErrInvalidConfig) || err.Error() != "Missing config: The api_key is required to send a KudiSMS Notification." {
		t.Fatalf("unexpected error %v", err)
	}

	_, err = kudisms.NewKudiNotification("", "api-key", "")
	if !errors.Is(err, kudisms.ErrInvalidConfig) || err.Error() != "Missing config: You must set either the caller_id or sender_id." {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestAnSMSNeedsASenderID(t *testing.T) {
	kudi, err := kudisms.NewKudiNotification("", "api-key", "CALLER")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := kudi.SMS("", ""); !errors.Is(err, kudisms.ErrCouldNotSend) {
		t.Fatalf("expected ErrCouldNotSend, got %v", err)
	}

	if _, err := kudi.SMS("OTHER", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := kudi.Voice("", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := kudisms.NewSMSSender("", "key"); err == nil || err.Error() != "Configuration Error: Sender ID is missing." {
		t.Fatalf("unexpected error %v", err)
	}

	if _, err := kudisms.NewVoiceSender("CALLER", ""); !errors.Is(err, kudisms.ErrInitialization) {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestAUserReceivesAnSMS(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/sms", sent())

	err := notification.Send(client.Context(), Notify{kudisms.SMSMessage{Message: "Hello John!"}}, any(&User{Name: "John", Phone: phone}))
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()

		return req.URL == "https://my.kudisms.net/api/sms" &&
			data["token"] == "api-key" &&
			data["senderID"] == "TONEFLIX" &&
			data["recipients"] == phone &&
			data["gateway"] == "2" &&
			data["message"] == "Hello John!"
	})
}

func TestAUserReceivesACorporateSMS(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/corporate", sent())

	message := kudisms.SMSMessage{Message: "Corporate hello", SenderID: "CORP", Corporate: true}
	if err := notification.Send(client.Context(), Notify{message}, any(&User{Phone: phone})); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["senderID"] == "CORP" && req.Data()["message"] == "Corporate hello"
	})
}

func TestAUserReceivesAVoiceCall(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/voice", sent())

	if err := notification.Send(client.Context(), Notify{kudisms.VoiceMessage{URL: audio}}, any(&User{Phone: phone})); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		_, hasMessage := data["message"]

		return data["callerID"] == "TONEFLIX" && data["audio"] == audio && !hasMessage
	})
}

func TestAUserReceivesATextToSpeechCall(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/texttospeech", sent())

	message := kudisms.TTSMessage{Message: "Hello from KudiSMS", CallerID: "CALLER"}
	if err := notification.Send(client.Context(), Notify{message}, any(&User{Phone: phone})); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["callerID"] == "CALLER" && req.Data()["message"] == "Hello from KudiSMS"
	})
}

func TestTheSMSNumberIsTheFallbackRoute(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/sms", sent())

	if err := notification.Send(client.Context(), Notify{kudisms.SMSMessage{Message: "Hi"}}, any(&SMSUser{Phone: "2348050000000"})); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["recipients"] == "2348050000000"
	})
}

func TestAUserWithoutANumberIsSkipped(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client)

	if err := notification.Send(client.Context(), Notify{kudisms.SMSMessage{Message: "Hi"}}, any(&User{Name: "Jane"})); err != nil {
		t.Fatal(err)
	}

	fake.AssertNothingSent()
}

func TestANotifiableWithoutARouteCantReceiveMessages(t *testing.T) {
	client := newApp(t)

	defer func() {
		if recovered := recover(); recovered == nil || !strings.Contains(recovered.(string), "kudisms.Notifiable") {
			t.Fatalf("expected a panic naming kudisms.Notifiable, got %v", recovered)
		}
	}()

	_ = notification.Send(client.Context(), Notify{kudisms.SMSMessage{Message: "Hi"}}, any(&Plain{}))
}

func TestAnEmptyMessageFailsBeforeSending(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client)

	err := notification.Send(client.Context(), Notify{kudisms.SMSMessage{}}, any(&User{Phone: phone}))
	if err == nil || !strings.Contains(err.Error(), "Unable to send sms: Cannot send Empty Message.") {
		t.Fatalf("unexpected error %v", err)
	}

	fake.AssertNothingSent()
}

func TestTheNotificationFakeRecordsTheMessage(t *testing.T) {
	client := newApp(t)
	notifications := notificationtest.New(client)
	user := &User{Phone: phone}

	if err := notification.Send(client.Context(), Notify{kudisms.SMSMessage{Message: "Hi", Corporate: true}}, any(user)); err != nil {
		t.Fatal(err)
	}

	notifications.AssertSentTo(user, func(sent notificationtest.Sent[Notify]) bool {
		message, ok := sent.Message[kudisms.SMSMessage]()

		return ok && message.Corporate
	})
}

func TestTheClientSendsStringsBulkSMSAndOTPs(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).
		Respond("my.kudisms.net/api/sms", sent()).
		Respond("my.kudisms.net/api/otp", sent())
	ctx := client.Context()

	kudi, err := kudisms.From(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := kudi.SendMessage(ctx, "Plain hello", phone); !ok || err != nil {
		t.Fatalf("string: %v, %v", ok, err)
	}

	if _, err := kudi.SendMessage(ctx, 42, phone); !errors.Is(err, kudisms.ErrCouldNotSend) {
		t.Fatalf("expected ErrCouldNotSend, got %v", err)
	}

	sms, err := kudi.SMS("", "")
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := sms.SendBulk(ctx, []string{phone, "2348040000000"}, "Hi all"); !ok || err != nil {
		t.Fatalf("bulk: %v, %v", ok, err)
	}

	if ok, err := sms.SendOTP(ctx, phone, "123456", "TonEfLiX", "1111"); !ok || err != nil {
		t.Fatalf("otp: %v, %v", ok, err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["message"] == "Plain hello"
	})
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["recipients"] == phone+",2348040000000"
	})
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		_, hasMessage := data["message"]

		return strings.HasSuffix(req.URL, "/otp") &&
			data["otp"] == "123456" &&
			data["appnamecode"] == "TonEfLiX" &&
			data["templatecode"] == "1111" &&
			!hasMessage
	})
}

func TestAnUnknownAnswerIsNotSent(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).Respond("my.kudisms.net/api/sms", httpclienttest.JSON(map[string]any{"status": "queued"}))
	ctx := client.Context()

	kudi, _ := kudisms.From(ctx)
	sms, _ := kudi.SMS("", "")

	if ok, err := sms.Send(ctx, phone, "Hi"); ok || err != nil {
		t.Fatalf("expected false without an error, got %v, %v", ok, err)
	}
}

func TestKudiSMSErrorsBecomePackageErrors(t *testing.T) {
	client := newApp(t)
	httpclienttest.New(client).
		Respond("my.kudisms.net/api/sms", httpclienttest.JSON(map[string]any{"status": "error", "error_code": "101", "msg": "Invalid token"})).
		Respond("my.kudisms.net/api/corporate", httpclienttest.JSON(map[string]any{"status": "error", "error_code": 109, "msg": "The sender ID does not exist."})).
		Respond("my.kudisms.net/api/otp", httpclienttest.JSON(map[string]any{"message": "Unauthenticated"}).WithStatus(401)).
		Respond("my.kudisms.net/api/voice", httpclienttest.JSON(map[string]any{"msg": "No voice access"}).WithStatus(422)).
		Respond("my.kudisms.net/api/texttospeech", httpclienttest.Status(500))
	ctx := client.Context()

	kudi, _ := kudisms.From(ctx)
	sms, _ := kudi.SMS("", "")
	voice, _ := kudi.Voice("", "")

	cases := []struct {
		name    string
		send    func() (bool, error)
		kind    error
		message string
	}{
		{"invalid token", func() (bool, error) { return sms.Send(ctx, phone, "Hi") }, kudisms.ErrInitialization, "Configuration Error: Invalid token"},
		{"refused", func() (bool, error) { return sms.Corporate().Send(ctx, phone, "Hi") }, kudisms.ErrSMSSending, "Unable to send sms: The sender ID does not exist."},
		{"unauthorized", func() (bool, error) { return sms.SendOTP(ctx, phone, "1", "a", "b") }, kudisms.ErrInitialization, "Configuration Error: Unauthenticated"},
		{"no access", func() (bool, error) { return voice.Send(ctx, phone, audio) }, kudisms.ErrVoiceSending, "Unable to send voice message: No voice access"},
	}

	for _, c := range cases {
		if _, err := c.send(); !errors.Is(err, c.kind) || err.Error() != c.message {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
	}

	if _, err := voice.TTS(ctx, phone, "Hi"); err == nil || errors.Is(err, kudisms.ErrVoiceSending) {
		t.Fatalf("expected an HTTP error, got %v", err)
	}
}

func TestAMessageSurvivesTheQueue(t *testing.T) {
	client := newApp(t)
	fake := httpclienttest.New(client).Respond("my.kudisms.net/api/voice", sent())

	message := kudisms.VoiceMessage{URL: audio, CallerID: "CALLER"}
	if err := notification.Queue(client.Context(), Notify{message}, any(&User{Phone: phone})); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["callerID"] == "CALLER" && req.Data()["audio"] == audio
	})
}
