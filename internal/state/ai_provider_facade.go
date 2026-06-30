package state

import (
	"context"

	"devtools-wails/internal/ai"
	"devtools-wails/internal/model"
)

type oauthProviderFacade struct {
	strategy ai.PKCEProviderStrategy
}

func newOAuthProviderFacade(id model.AIProviderID) (oauthProviderFacade, bool) {
	strategy, ok := ai.NewPKCEProviderStrategy(id)
	if !ok {
		return oauthProviderFacade{}, false
	}
	return oauthProviderFacade{strategy: strategy}, true
}

func (f oauthProviderFacade) StartLogin() (ai.PKCEFlow, model.AIProviderLoginFlow, error) {
	flow, err := ai.NewPKCEFlow(f.strategy.Config())
	if err != nil {
		return ai.PKCEFlow{}, model.AIProviderLoginFlow{}, err
	}
	return flow, model.AIProviderLoginFlow{
		Method:       model.AIProviderLoginOAuth,
		StartURL:     flow.AuthorizeURL,
		CallbackHint: f.strategy.Config().CallbackHint,
		State:        flow.State,
	}, nil
}

func (f oauthProviderFacade) CompleteLogin(ctx context.Context, code string, flow ai.PKCEFlow) (ai.OAuthToken, error) {
	return ai.ExchangeCode(ctx, f.strategy.Config(), code, flow.Verifier, flow.State)
}

func (f oauthProviderFacade) Refresh(ctx context.Context, token ai.OAuthToken) (ai.OAuthToken, ai.ProviderUsageResult, error) {
	refreshedToken, err := ai.RefreshToken(ctx, f.strategy.Config(), token)
	if err != nil {
		return token, ai.ProviderUsageResult{}, err
	}
	usage, usageErr := f.strategy.FetchUsage(ctx, refreshedToken)
	return refreshedToken, usage, usageErr
}
