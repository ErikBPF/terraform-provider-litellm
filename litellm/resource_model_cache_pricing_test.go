package litellm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestResourceLiteLLMModelCreateSendsCacheReadPricing(t *testing.T) {
	var payload map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == endpointModelNew {
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			_ = json.NewEncoder(w).Encode(payload)
			return
		}
		_ = json.NewEncoder(w).Encode(s04WrappedModelResponse(payload, r.URL.Query().Get("modelId")))
	}))
	defer srv.Close()

	d := schema.TestResourceDataRaw(t, resourceLiteLLMModel().Schema, map[string]interface{}{
		"model_name":          "cached-model",
		"custom_llm_provider": "openai",
		"base_model":          "cached-model",
		"cache_read_input_cost_per_million_tokens": 0.6,
	})
	if err := resourceLiteLLMModelCreate(d, NewClient(srv.URL, "test-key", true)); err != nil {
		t.Fatalf("create model: %v", err)
	}

	if got := payload["litellm_params"].(map[string]interface{})["cache_read_input_token_cost"]; got != 0.0000006 {
		t.Errorf("runtime cache rate: got %v", got)
	}
	modelInfo := payload["model_info"].(map[string]interface{})
	if got := modelInfo["cache_read_input_token_cost"]; got != 0.0000006 {
		t.Fatalf("cache read cost: want 0.0000006, got %v", got)
	}
	if got := d.Get("cache_read_input_cost_per_million_tokens"); got != 0.6 {
		t.Fatalf("cache read state: want 0.6, got %v", got)
	}
}

func TestReadRuntimePricing(t *testing.T) {
	for _, tc := range []struct {
		name             string
		params           map[string]interface{}
		cache, character float64
	}{
		{"missing", map[string]interface{}{}, 0, 0},
		{"runtime", map[string]interface{}{"cache_read_input_token_cost": 0.00000026, "input_cost_per_character": 0.000016}, 0.26, 0.000016},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(s04WrappedModelResponse(map[string]interface{}{
					"model_name": "test", "litellm_params": tc.params, "model_info": map[string]interface{}{},
				}, "id"))
			}))
			defer srv.Close()
			d := schema.TestResourceDataRaw(t, resourceLiteLLMModel().Schema, map[string]interface{}{
				"model_name": "test", "base_model": "test", "custom_llm_provider": "openai",
				"cache_read_input_cost_per_million_tokens": 0.006, "input_cost_per_character": 0.00001,
			})
			d.SetId("id")
			if err := resourceLiteLLMModelRead(d, NewClient(srv.URL, "test-key", false)); err != nil {
				t.Fatal(err)
			}
			for name, want := range map[string]float64{"cache_read_input_cost_per_million_tokens": tc.cache, "input_cost_per_character": tc.character} {
				if got := d.Get(name); got != want {
					t.Errorf("%s: got %v want %v", name, got, want)
				}
			}
		})
	}
}
