package controller

import (
	"slices"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// The public catalog has a deliberately small contract. Internal discovery
// diagnostics and administrator configuration remain available to the backend.
type clientModelCatalogRecord struct {
	dto.OpenAIModels
	Name             string   `json:"name"`
	ContextWindow    *int64   `json:"contextWindow"`
	MaxTokens        *int64   `json:"maxTokens"`
	Input            []string `json:"input"`
	ReasoningEfforts any      `json:"reasoningEfforts"`
}

type clientModelCatalogResponse struct {
	Object  string                     `json:"object"`
	Success bool                       `json:"success"`
	Data    []clientModelCatalogRecord `json:"data"`
}

func buildClientModelCatalog(models []openAIModelWithCapabilities) clientModelCatalogResponse {
	items := make([]clientModelCatalogRecord, len(models))
	for i := range models {
		item := &models[i]
		items[i] = clientModelCatalogRecord{
			OpenAIModels: item.OpenAIModels,
			Name:         item.Name, ContextWindow: item.ContextWindow, MaxTokens: item.MaxTokens,
			Input: item.Input, ReasoningEfforts: item.ReasoningEfforts,
		}
	}
	return clientModelCatalogResponse{Object: "list", Success: true, Data: items}
}

// Client effort names are a closed vocabulary. Parameter values are the strings
// actually accepted by the gateway; only the explicit off entry may be null.
func validReasoningEffortMapping(level string, parameter *string) bool {
	if !slices.Contains([]string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}, level) {
		return false
	}
	if parameter == nil {
		return level == "off"
	}
	return *parameter != "" && len(*parameter) <= 64 && strings.TrimSpace(*parameter) == *parameter &&
		strings.IndexFunc(*parameter, unicode.IsControl) < 0
}

func parseReasoningEffortMappings(raw any) map[string]*string {
	input, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	result := make(map[string]*string)
	for level, value := range input {
		var parameter *string
		if value != nil {
			text, ok := value.(string)
			if !ok {
				continue
			}
			parameter = &text
		}
		if validReasoningEffortMapping(level, parameter) {
			result[level] = parameter
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// A level is advertised only when every route agrees on its parameter value.
// The result never mutates either input because upstream snapshots are cached.
func intersectReasoningEffortMappings(left, right map[string]*string) map[string]*string {
	if left == nil || right == nil {
		return nil
	}
	result := make(map[string]*string)
	for level, parameter := range left {
		other, exists := right[level]
		if exists && ((parameter == nil && other == nil) ||
			(parameter != nil && other != nil && *parameter == *other)) {
			result[level] = parameter
		}
	}
	return result
}

// These fields are aliases of the final, permission-scoped capability values.
// Unknowns remain null; they must not become invented limits or false support.
func applyClientModelDiscoveryFields(item *openAIModelWithCapabilities) {
	item.Name = item.DisplayName
	if item.Name == "" {
		item.Name = item.Id
	}
	item.ContextWindow = item.ContextLength
	item.MaxTokens = item.MaxOutputTokens
	item.Input = item.InputModalities
	item.ReasoningEfforts = nil
	if item.ReasoningEffort.Supported == nil {
		return
	}
	if !*item.ReasoningEffort.Supported {
		item.ReasoningEfforts = false
		return
	}
	mappings := item.ReasoningEffort.Mappings
	if mappings == nil {
		mappings = make(map[string]*string)
		for _, level := range item.ReasoningEffort.Levels {
			// A legacy level list proves identical parameter values only. Off
			// requires an explicit mapping and a separately agreed disable flow.
			if level != "off" && validReasoningEffortMapping(level, &level) {
				mappings[level] = &level
			}
		}
	}
	if item.reportedReasoningMappings != nil {
		mappings = intersectReasoningEffortMappings(mappings, item.reportedReasoningMappings)
	}
	if len(mappings) > 0 {
		item.ReasoningEfforts = mappings
	}
}
