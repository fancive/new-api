package channel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTaskAPIRequestInheritsClientCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	requestContext, cancel := context.WithCancel(context.Background())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(requestContext)

	upstream, err := newTaskAPIRequest(c, "https://provider.example/tasks", nil)
	require.NoError(t, err)
	cancel()

	require.ErrorIs(t, upstream.Context().Err(), context.Canceled)
}

func TestProcessHeaderOverride_ChannelTestSkipsPassthroughRules(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Empty(t, headers)
}

func TestProcessHeaderOverride_ChannelTestSkipsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	_, ok := headers["x-upstream-trace"]
	require.False(t, ok)
}

func TestProcessHeaderOverride_NonTestKeepsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-upstream-trace"])
}

func TestProcessHeaderOverride_RuntimeOverrideIsFinalHeaderMap(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	info := &relaycommon.RelayInfo{
		IsChannelTest:             false,
		UseRuntimeHeadersOverride: true,
		RuntimeHeadersOverride: map[string]any{
			"x-static":  "runtime-value",
			"x-runtime": "runtime-only",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
				"X-Legacy": "legacy-only",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "runtime-value", headers["x-static"])
	require.Equal(t, "runtime-only", headers["x-runtime"])
	_, exists := headers["x-legacy"]
	require.False(t, exists)
}

func TestProcessHeaderOverride_PassthroughSkipsAcceptEncoding(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")
	ctx.Request.Header.Set("Accept-Encoding", "gzip")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-trace-id"])

	_, hasAcceptEncoding := headers["accept-encoding"]
	require.False(t, hasAcceptEncoding)
}

func TestProcessHeaderOverride_PassHeadersTemplateSetsRuntimeHeaders(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	ctx.Request.Header.Set("Originator", "Codex CLI")
	ctx.Request.Header.Set("Session_id", "sess-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		RequestHeaders: map[string]string{
			"Originator": "Codex CLI",
			"Session_id": "sess-123",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			ParamOverride: map[string]any{
				"operations": []any{
					map[string]any{
						"mode":  "pass_headers",
						"value": []any{"Originator", "Session_id", "X-Codex-Beta-Features"},
					},
				},
			},
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
			},
		},
	}

	_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"gpt-4.1"}`), info)
	require.NoError(t, err)
	require.True(t, info.UseRuntimeHeadersOverride)
	require.Equal(t, "Codex CLI", info.RuntimeHeadersOverride["originator"])
	require.Equal(t, "sess-123", info.RuntimeHeadersOverride["session_id"])
	_, exists := info.RuntimeHeadersOverride["x-codex-beta-features"]
	require.False(t, exists)
	require.Equal(t, "legacy-value", info.RuntimeHeadersOverride["x-static"])

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "Codex CLI", headers["originator"])
	require.Equal(t, "sess-123", headers["session_id"])
	_, exists = headers["x-codex-beta-features"]
	require.False(t, exists)

	upstreamReq := httptest.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	applyHeaderOverrideToRequest(upstreamReq, headers)
	require.Equal(t, "Codex CLI", upstreamReq.Header.Get("Originator"))
	require.Equal(t, "sess-123", upstreamReq.Header.Get("Session_id"))
	require.Empty(t, upstreamReq.Header.Get("X-Codex-Beta-Features"))
}

func TestProcessHeaderOverride_ClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		template      string
		clientHeaders map[string]string
		isChannelTest bool
		apiKey        string
		wantValue     string
		wantAbsent    bool
		wantErr       bool
	}{
		{
			name:          "non-empty client value wins over fallback",
			template:      "{client_header:X-Session|fallback-uuid}",
			clientHeaders: map[string]string{"X-Session": "client-session"},
			wantValue:     "client-session",
		},
		{
			name:          "blank client value falls back",
			template:      "{client_header:X-Session|fallback-uuid}",
			clientHeaders: map[string]string{"X-Session": "   "},
			wantValue:     "fallback-uuid",
		},
		{
			name:          "client value keeps surrounding whitespace verbatim",
			template:      "{client_header:X-Session|fallback-uuid}",
			clientHeaders: map[string]string{"X-Session": "  client-session  "},
			wantValue:     "  client-session  ",
		},
		{
			name:      "absent client header falls back",
			template:  "{client_header:X-Session|fallback-uuid}",
			wantValue: "fallback-uuid",
		},
		{
			name:       "placeholder without fallback stays absent",
			template:   "{client_header:X-Session}",
			wantAbsent: true,
		},
		{
			name:          "channel test ignores caller header and uses fallback",
			template:      "{client_header:X-Session|fallback-uuid}",
			clientHeaders: map[string]string{"X-Session": "client-session"},
			isChannelTest: true,
			wantValue:     "fallback-uuid",
		},
		{
			name:          "channel test without fallback stays absent",
			template:      "{client_header:X-Session}",
			clientHeaders: map[string]string{"X-Session": "client-session"},
			isChannelTest: true,
			wantAbsent:    true,
		},
		{
			name:       "empty fallback after pipe stays absent",
			template:   "{client_header:X-Session|}",
			wantAbsent: true,
		},
		{
			name:      "fallback interpolates api_key",
			template:  "{client_header:X-Auth|Bearer {api_key}}",
			apiKey:    "sk-channel",
			wantValue: "Bearer sk-channel",
		},
		{
			name:          "client value is verbatim and does not expand api_key",
			template:      "{client_header:X-Auth|Bearer {api_key}}",
			clientHeaders: map[string]string{"X-Auth": "Bearer {api_key}"},
			apiKey:        "sk-channel",
			wantValue:     "Bearer {api_key}",
		},
		{
			name:     "missing closing brace is rejected",
			template: "{client_header:X-Session",
			wantErr:  true,
		},
		{
			name:     "empty placeholder body is rejected",
			template: "{client_header:",
			wantErr:  true,
		},
		{
			name:          "channel test empty placeholder body is rejected",
			template:      "{client_header:",
			isChannelTest: true,
			wantErr:       true,
		},
		{
			name:     "empty name is rejected",
			template: "{client_header:|fallback}",
			wantErr:  true,
		},
		{
			name:     "trailing text after placeholder is rejected",
			template: "{client_header:X|fb} extra",
			wantErr:  true,
		},
		{
			name:     "extra closing brace is rejected",
			template: "{client_header:X|fb}}",
			wantErr:  true,
		},
		{
			name:     "nested template in fallback is rejected",
			template: "{client_header:X|{client_header:Y}}",
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			for key, value := range tc.clientHeaders {
				ctx.Request.Header.Set(key, value)
			}

			info := &relaycommon.RelayInfo{
				IsChannelTest: tc.isChannelTest,
				ChannelMeta: &relaycommon.ChannelMeta{
					ApiKey: tc.apiKey,
					HeadersOverride: map[string]any{
						"x-session": tc.template,
					},
				},
			}

			headers, err := processHeaderOverride(info, ctx)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tc.wantAbsent {
				_, ok := headers["x-session"]
				assert.False(t, ok)
				return
			}
			assert.Equal(t, tc.wantValue, headers["x-session"])
		})
	}
}
