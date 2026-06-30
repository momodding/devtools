package ai

import (
	"context"

	"devtools-wails/internal/model"
)

type ProviderUsageResult struct {
	Plan        string
	Windows     []model.AIQuotaWindow
	FetchedAt   int64
	SpendUSD    float64
	HasSpendUSD bool
}

type PKCEProviderStrategy interface {
	ID() model.AIProviderID
	Config() ProviderConfig
	FetchUsage(context.Context, OAuthToken) (ProviderUsageResult, error)
}

type codexPKCEStrategy struct{}

type claudePKCEStrategy struct{}

func NewPKCEProviderStrategy(id model.AIProviderID) (PKCEProviderStrategy, bool) {
	switch id {
	case model.AIProviderCodex:
		return codexPKCEStrategy{}, true
	case model.AIProviderClaude:
		return claudePKCEStrategy{}, true
	default:
		return nil, false
	}
}

func (codexPKCEStrategy) ID() model.AIProviderID { return model.AIProviderCodex }

func (codexPKCEStrategy) Config() ProviderConfig { return CodexConfig }

func (codexPKCEStrategy) FetchUsage(ctx context.Context, token OAuthToken) (ProviderUsageResult, error) {
	result, err := FetchCodexUsage(ctx, token)
	if err != nil {
		return ProviderUsageResult{}, err
	}
	return ProviderUsageResult{Plan: result.Plan, Windows: result.Windows, FetchedAt: result.FetchedAt}, nil
}

func (claudePKCEStrategy) ID() model.AIProviderID { return model.AIProviderClaude }

func (claudePKCEStrategy) Config() ProviderConfig { return ClaudeConfig }

func (claudePKCEStrategy) FetchUsage(ctx context.Context, token OAuthToken) (ProviderUsageResult, error) {
	result, err := FetchClaudeUsage(ctx, token)
	if err != nil {
		return ProviderUsageResult{}, err
	}
	return ProviderUsageResult{Plan: result.Plan, Windows: result.Windows, FetchedAt: result.FetchedAt}, nil
}
