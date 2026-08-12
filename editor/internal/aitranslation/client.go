// Package aitranslation sends text generation requests to the supported AI APIs.
package aitranslation

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

const (
	requestTimeout  = 2 * time.Minute
	maxResponseSize = 1 << 20
)

// Options selects one provider, model, and optional reasoning level.
type Options struct {
	Provider string
	APIKey   string
	Model    string
	Thinking string
}

// Client is ready to use with its zero value. Transport can be replaced by
// tests without changing the provider URLs.
type Client struct {
	Transport http.RoundTripper
	// OnUsage receives only numeric usage and local model configuration, never
	// the request, API key, or generated text. It runs once for each 2xx response,
	// including responses whose final text could not be used.
	OnUsage func(Usage)
}

var providerTransport = func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	return transport
}()

// ValidateThinking checks the provider and the reasoning level without using a
// credential. An empty level leaves the choice to the model.
func ValidateThinking(provider, thinking string) error {
	if DefaultModel(provider) == "" {
		return errors.New("OpenAI, Gemini, Claude 중 번역 서비스 한 곳을 선택해 주세요")
	}
	switch thinking {
	case "", "low", "medium", "high":
		return nil
	default:
		return errors.New("지원하지 않는 추론 수준입니다")
	}
}

// ValidateOptions checks the request configuration locally.
func ValidateOptions(opts Options) error {
	_, err := resolveOptions(opts)
	return err
}

func resolveOptions(opts Options) (Options, error) {
	if err := ValidateThinking(opts.Provider, opts.Thinking); err != nil {
		return Options{}, err
	}
	model, err := ResolveModel(opts.Provider, opts.Model)
	if err != nil {
		return Options{}, err
	}
	key := strings.TrimSpace(opts.APIKey)
	if key == "" {
		return Options{}, errors.New("선택한 번역 서비스의 API 키를 입력해 주세요")
	}
	if len(key) > 512 {
		return Options{}, errors.New("API 키는 512자 이하여야 합니다")
	}
	if strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return Options{}, errors.New("API 키에 공백이나 제어 문자가 포함되어 있습니다")
	}
	opts.APIKey, opts.Model = key, model
	return opts, nil
}

// Generate sends a text-only prompt and returns the provider's final answer.
func (client Client) Generate(ctx context.Context, opts Options, instruction, input string) (string, error) {
	opts, err := resolveOptions(opts)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(input) == "" {
		return "", errors.New("AI에 보낼 텍스트가 비어 있습니다")
	}
	if strings.Contains(instruction, opts.APIKey) || strings.Contains(input, opts.APIKey) {
		return "", errors.New("보낼 텍스트에 API 키가 포함되어 있어 요청을 중단했습니다")
	}

	wire := newProviderRequest(opts, instruction, input)
	payload, err := json.Marshal(wire.body)
	if err != nil {
		return "", errors.New("AI 요청을 만들지 못했습니다")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wire.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("AI 요청을 만들지 못했습니다")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for header, value := range wire.headers {
		req.Header.Set(header, value)
	}

	transport := client.Transport
	if transport == nil {
		transport = providerTransport
	}
	httpClient := http.Client{
		Transport: transport,
		Timeout:   requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			// A redirected request could send an API key to a different host.
			return http.ErrUseLastResponse
		},
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return "", fmt.Errorf("%s 응답 대기 시간이 초과되었습니다", wire.name)
		case errors.Is(err, context.Canceled):
			return "", fmt.Errorf("%s 요청이 취소되었습니다", wire.name)
		default:
			return "", fmt.Errorf("%s API에 연결하지 못했습니다", wire.name)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", providerStatusError(wire.name, resp.StatusCode)
	}
	usage := Usage{Provider: opts.Provider, Model: opts.Model, Thinking: opts.Thinking}
	if client.OnUsage != nil {
		defer func() { client.OnUsage(usage) }()
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return "", fmt.Errorf("%s 응답을 읽지 못했습니다", wire.name)
	}
	if len(body) > maxResponseSize {
		return "", fmt.Errorf("%s 응답이 너무 큽니다", wire.name)
	}
	if client.OnUsage != nil {
		usage = usageForResponse(opts, body, time.Now())
	}
	answer, err := wire.parse(body)
	if err != nil {
		return "", fmt.Errorf("%s: %w", wire.name, err)
	}
	if answer = strings.TrimSpace(answer); answer == "" {
		return "", fmt.Errorf("%s 응답에 결과 텍스트가 없습니다", wire.name)
	}
	if strings.Contains(answer, opts.APIKey) {
		return "", errors.New("응답에 API 키가 포함되어 있어 결과를 표시하지 않았습니다")
	}
	return answer, nil
}

func providerStatusError(provider string, status int) error {
	message := ""
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		message = "API 키와 모델 접근 권한을 확인해 주세요"
	case status == http.StatusNotFound:
		message = "요청한 모델을 사용할 수 없습니다"
	case status == http.StatusTooManyRequests:
		message = "API 사용량 한도와 결제 설정을 확인해 주세요"
	case status >= 500:
		message = "서비스가 일시적으로 응답하지 않습니다. 잠시 뒤 다시 시도해 주세요"
	}
	if message != "" {
		return fmt.Errorf("%s API 오류 (HTTP %d). %s", provider, status, message)
	}
	// The provider may echo request data in its own error text.
	return fmt.Errorf("%s API 요청에 실패했습니다 (HTTP %d)", provider, status)
}
