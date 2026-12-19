package mcptransport

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"podhod/server/internal/service"
)

type comparisonInput struct {
	SessionID string `json:"session_id,omitempty" jsonschema:"Completed session UUID. Omit for latest matching location."`
	Location  string `json:"location,omitempty" jsonschema:"Optional gym or home filter. Omit for latest across both."`
}

type comparisonResult struct {
	Comparison *service.WorkoutComparison `json:"comparison,omitempty"`
	Error      *toolError                 `json:"error,omitempty"`
}

func (h *handler) compareWorkouts(ctx context.Context, req *sdkmcp.CallToolRequest, input comparisonInput) (*sdkmcp.CallToolResult, comparisonResult, error) {
	owner, denied := authorizeTool(req, ScopeWorkoutRead, h.resourceMetadataURL)
	if denied != nil {
		return denied, comparisonResult{}, nil
	}
	if _, denied = authorizeTool(req, ScopeScheduleRead, h.resourceMetadataURL); denied != nil {
		return denied, comparisonResult{}, nil
	}
	comparison, err := h.service.CompareWorkouts(ctx, owner, input.SessionID, input.Location)
	if err != nil {
		result, detail := serviceFailure(ctx, "compare_workouts", err)
		return result, comparisonResult{Error: detail}, nil
	}
	return nil, comparisonResult{Comparison: &comparison}, nil
}
