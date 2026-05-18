package copilot

import "devtools-wails/internal/model"

func SignedOutState() model.CopilotState {
	return model.CopilotState{Status: model.CopilotSignedOut}
}
