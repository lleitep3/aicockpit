package transcription

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

var fixtureTime = time.Date(2026, 12, 16, 12, 34, 56, 0, time.UTC)

func TestSignReferenceVector(t *testing.T) {
	session := sign(credentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", SessionToken: "a+b/= test"}, fixtureTime)
	const want = "626a5fec14cf3586282529fcd114434ad8e6ac6be7dc709ad850a9632d1c7573"
	u, err := url.Parse(session.URL)
	if err != nil || u.Query().Get("X-Amz-Signature") != want {
		t.Fatal("SigV4 reference mismatch")
	}
	if u.Scheme != "wss" || u.Host != "transcribestreaming.sa-east-1.amazonaws.com:8443" || u.Path != streamPath || u.Query().Get("language-code") != "pt-BR" || u.Query().Get("sample-rate") != "16000" || !session.ExpiresAt.Equal(fixtureTime.Add(time.Minute)) {
		t.Fatal("unexpected signed scope")
	}
	if strings.Contains(session.URL, "EXAMPLEKEY") || !strings.Contains(u.RawQuery, "a%2Bb%2F%253D%20test") {
		t.Fatal("secret or encoding failure")
	}
	if strings.Contains(sign(credentials{AccessKeyID: "x", SecretAccessKey: "y"}, fixtureTime).URL, "Security-Token") {
		t.Fatal("unexpected session token")
	}
}

func TestIssueFailsClosed(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "ambient")
	t.Setenv("AWS_PROFILE", "prod")
	const valid = `{"AccessKeyId":"dev","SecretAccessKey":"test","SessionToken":"token"}`
	for _, tc := range []struct {
		name, profile, account, creds, identity, want string
		credentialError, stsError                     bool
	}{
		{name: "missing config", profile: "default", want: "Configure COCKPIT"},
		{name: "prod profile", profile: "partilhar-prod", account: "111111111111", want: "perfil AWS DEV"},
		{name: "missing CLI", profile: "default", account: "111111111111", credentialError: true, want: "indisponíveis"},
		{name: "invalid credentials", profile: "default", account: "111111111111", creds: "{}", want: "credenciais válidas"},
		{name: "bad JSON", profile: "default", account: "111111111111", creds: "{", want: "credenciais válidas"},
		{name: "STS error", profile: "default", account: "111111111111", creds: valid, stsError: true, want: "STS"},
		{name: "wrong account", profile: "default", account: "111111111111", creds: valid, identity: `{"Account":"222222222222"}`, want: "não corresponde"},
		{name: "bad identity", profile: "default", account: "111111111111", creds: valid, identity: "{", want: "não corresponde"},
		{name: "expires soon", profile: "default", account: "111111111111", creds: `{"AccessKeyId":"dev","SecretAccessKey":"test","Expiration":"2026-12-16T12:35:00Z"}`, identity: `{"Account":"111111111111"}`, want: "expirar"},
		{name: "valid", profile: "default", account: "111111111111", creds: valid, identity: `{"Account":"111111111111"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			issuer := &Issuer{profile: tc.profile, account: tc.account, now: func() time.Time { return fixtureTime }, run: func(ctx context.Context, args, env []string) ([]byte, error) {
				calls++
				if strings.Contains(strings.Join(env, "\n"), "AWS_PROFILE=prod") || strings.Contains(strings.Join(env, "\n"), "AWS_ACCESS_KEY_ID=ambient") {
					t.Fatal("ambient credentials inherited")
				}
				if args[0] == "configure" {
					if !strings.Contains(strings.Join(args, " "), "--profile "+tc.profile) {
						t.Fatal("profile missing")
					}
					if tc.credentialError {
						return nil, errors.New("hidden error")
					}
					return []byte(tc.creds), nil
				}
				if !strings.Contains(strings.Join(env, "\n"), "AWS_ACCESS_KEY_ID=dev") {
					t.Fatal("STS credential mismatch")
				}
				if tc.stsError {
					return nil, errors.New("hidden error")
				}
				return []byte(tc.identity), nil
			}}
			session, err := issuer.Issue(context.Background())
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || session.URL != "" {
					t.Fatalf("expected safe failure: %v", err)
				}
			} else {
				if err != nil || session.URL == "" || calls != 2 {
					t.Fatalf("unexpected failure: %v", err)
				}
				if _, err = issuer.Issue(context.Background()); err == nil || !strings.Contains(err.Error(), "Aguarde") {
					t.Fatal("rate limit missing")
				}
			}
		})
	}
}

func TestNewIssuerFromEnv(t *testing.T) {
	t.Setenv("COCKPIT_TRANSCRIBE_DEV_ACCOUNT_ID", "111111111111")
	t.Setenv("COCKPIT_TRANSCRIBE_AWS_PROFILE", " dev ")
	issuer := NewIssuerFromEnv()
	if issuer.profile != "dev" || issuer.account != "111111111111" || issuer.run == nil {
		t.Fatal("configuration not read")
	}
	t.Setenv("COCKPIT_TRANSCRIBE_AWS_PROFILE", "")
	if NewIssuerFromEnv().profile != "default" {
		t.Fatal("default profile missing")
	}
}
