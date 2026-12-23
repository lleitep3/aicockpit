// Package transcription issues narrowly scoped Transcribe streaming URLs.
package transcription

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	Region              = "sa-east-1"
	Language            = "pt-BR"
	SampleRate          = 16000
	MaxRecordingSeconds = 180
	Endpoint            = "wss://transcribestreaming." + Region + ".amazonaws.com:8443"
	streamPath          = "/stream-transcription-websocket"
	algorithm           = "AWS4-HMAC-SHA256"
)

type Session struct {
	URL                 string    `json:"url"`
	Language            string    `json:"language"`
	SampleRate          int       `json:"sample_rate"`
	MaxRecordingSeconds int       `json:"max_recording_seconds"`
	ExpiresAt           time.Time `json:"expires_at"`
}

type credentials struct {
	AccessKeyID     string    `json:"AccessKeyId"`
	SecretAccessKey string    `json:"SecretAccessKey"`
	SessionToken    string    `json:"SessionToken"`
	Expiration      time.Time `json:"Expiration"`
}

type commandRunner func(context.Context, []string, []string) ([]byte, error)

type Issuer struct {
	profile string
	account string
	run     commandRunner
	now     func() time.Time
	mu      sync.Mutex
	last    time.Time
	busy    bool
}

var accountPattern = regexp.MustCompile("^[0-9]{12}$")
var profilePattern = regexp.MustCompile("^[a-zA-Z0-9_.@+-]{1,80}$")

// Missing configuration disables transcription instead of trusting ambient keys.
func NewIssuerFromEnv() *Issuer {
	profile := strings.TrimSpace(os.Getenv("COCKPIT_TRANSCRIBE_AWS_PROFILE"))
	if profile == "" {
		profile = "default"
	}
	return &Issuer{profile: profile, account: strings.TrimSpace(os.Getenv("COCKPIT_TRANSCRIBE_DEV_ACCOUNT_ID")), run: runAWS, now: time.Now}
}

func runAWS(ctx context.Context, args, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "aws", args...)
	cmd.Env = env
	// Do not forward output: export-credentials contains secrets.
	return cmd.Output()
}

func cleanEnvironment() []string {
	env := make([]string, 0, len(os.Environ())+8)
	for _, item := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(item), "AWS_") {
			env = append(env, item)
		}
	}
	return append(env, "AWS_PAGER=", "AWS_EC2_METADATA_DISABLED=true", "AWS_IGNORE_CONFIGURED_ENDPOINT_URLS=true")
}

// Issue checks the configured DEV account with the exact signing credentials.
func (i *Issuer) Issue(ctx context.Context) (Session, error) {
	if !accountPattern.MatchString(i.account) {
		return Session{}, errors.New("configure COCKPIT_TRANSCRIBE_DEV_ACCOUNT_ID com o ID da conta AWS DEV")
	}
	if !profilePattern.MatchString(i.profile) || strings.Contains(strings.ToLower(i.profile), "prod") {
		return Session{}, errors.New("configure um perfil AWS DEV válido em COCKPIT_TRANSCRIBE_AWS_PROFILE")
	}
	i.mu.Lock()
	now := i.now()
	if i.busy || (!i.last.IsZero() && now.Sub(i.last) < 2*time.Second) {
		i.mu.Unlock()
		return Session{}, errors.New("aguarde antes de iniciar outra gravação")
	}
	i.busy, i.last = true, now
	i.mu.Unlock()
	defer func() {
		i.mu.Lock()
		i.busy = false
		i.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	env := cleanEnvironment()
	data, err := i.run(ctx, []string{"configure", "export-credentials", "--profile", i.profile, "--format", "process", "--no-cli-auto-prompt"}, env)
	if err != nil {
		return Session{}, errors.New("credenciais AWS DEV indisponíveis; verifique o AWS CLI v2 e autentique o perfil configurado")
	}
	var creds credentials
	if json.Unmarshal(data, &creds) != nil || creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
		return Session{}, errors.New("o AWS CLI não retornou credenciais válidas")
	}
	stsEnv := append(append([]string(nil), env...),
		"AWS_CONFIG_FILE="+os.DevNull,
		"AWS_SHARED_CREDENTIALS_FILE="+os.DevNull,
		"AWS_ACCESS_KEY_ID="+creds.AccessKeyID,
		"AWS_SECRET_ACCESS_KEY="+creds.SecretAccessKey,
		"AWS_SESSION_TOKEN="+creds.SessionToken,
	)
	identity, err := i.run(ctx, []string{"sts", "get-caller-identity", "--region", Region, "--endpoint-url", "https://sts." + Region + ".amazonaws.com", "--output", "json", "--no-cli-pager", "--no-cli-auto-prompt"}, stsEnv)
	if err != nil {
		return Session{}, errors.New("não foi possível validar a identidade AWS DEV via STS")
	}
	var caller struct {
		Account string `json:"Account"`
	}
	if json.Unmarshal(identity, &caller) != nil || caller.Account != i.account {
		return Session{}, errors.New("a conta AWS do perfil não corresponde à conta DEV autorizada; transcrição bloqueada")
	}
	now = i.now().UTC()
	if !creds.Expiration.IsZero() && creds.Expiration.Before(now.Add(time.Duration(MaxRecordingSeconds+90)*time.Second)) {
		return Session{}, errors.New("a sessão AWS DEV está próxima de expirar; renove a autenticação")
	}
	return sign(creds, now), nil
}

func digest(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

func mac(key []byte, value string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(value))
	return h.Sum(nil)
}

func sign(creds credentials, now time.Time) Session {
	now = now.UTC()
	stamp, date := now.Format("20060102T150405Z"), now.Format("20060102")
	scope := date + "/" + Region + "/transcribe/aws4_request"
	host := strings.TrimPrefix(Endpoint, "wss://")
	query := url.Values{
		"X-Amz-Algorithm":     {algorithm},
		"X-Amz-Credential":    {creds.AccessKeyID + "/" + scope},
		"X-Amz-Date":          {stamp},
		"X-Amz-Expires":       {"60"},
		"X-Amz-SignedHeaders": {"host"},
		"language-code":       {Language},
		"media-encoding":      {"pcm"},
		"sample-rate":         {"16000"},
	}
	if creds.SessionToken != "" {
		query.Set("X-Amz-Security-Token", creds.SessionToken)
	}
	// AWS Transcribe requires RFC3986 spaces and double-encoded equals.
	canonicalQuery := strings.ReplaceAll(strings.ReplaceAll(query.Encode(), "+", "%20"), "%3D", "%253D")
	canonical := fmt.Sprintf("GET\n%s\n%s\nhost:%s\n\nhost\n%s", streamPath, canonicalQuery, host, digest(""))
	toSign := algorithm + "\n" + stamp + "\n" + scope + "\n" + digest(canonical)
	key := mac(mac(mac(mac([]byte("AWS4"+creds.SecretAccessKey), date), Region), "transcribe"), "aws4_request")
	signature := hex.EncodeToString(mac(key, toSign))
	return Session{URL: Endpoint + streamPath + "?" + canonicalQuery + "&X-Amz-Signature=" + signature, Language: Language, SampleRate: SampleRate, MaxRecordingSeconds: MaxRecordingSeconds, ExpiresAt: now.Add(time.Minute)}
}
