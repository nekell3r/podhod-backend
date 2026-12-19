package mcptransport

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"podhod/server/internal/service"
)

type homeWeekResult struct {
	Week           *service.WeekView `json:"week,omitempty"`
	DeliveryStatus string            `json:"delivery_status,omitempty"`
	Notice         string            `json:"notice,omitempty"`
	Error          *toolError        `json:"error,omitempty"`
}

type homeTarget struct {
	WeekStart        string `json:"week_start" jsonschema:"ISO date of Monday."`
	WorkoutID        string `json:"workout_id" jsonschema:"Home workout UUID from get_home_training_week."`
	ExpectedRevision int64  `json:"expected_revision" jsonschema:"Current home week revision."`
	RequestID        string `json:"request_id" jsonschema:"UUID. Reuse only on identical retry."`
}

type createHomeInput struct {
	WeekStart        string                   `json:"week_start" jsonschema:"ISO date of Monday."`
	Timezone         string                   `json:"timezone" jsonschema:"Home week IANA timezone."`
	ExpectedRevision int64                    `json:"expected_revision" jsonschema:"Current home week revision, initially 0."`
	RequestID        string                   `json:"request_id" jsonschema:"UUID. Reuse only on identical retry."`
	Workout          service.ScheduledWorkout `json:"workout" jsonschema:"New UUID, plannedDate within week, title and exercises. Omit context."`
}

type updateHomeInput struct {
	homeTarget
	Workout service.ScheduledWorkout `json:"workout" jsonschema:"Full replacement. Keep id, plannedDate and retained exercise IDs. Omit context."`
}

func (h *handler) homeResult(ctx context.Context, tool string, week service.TrainingWeek, err error) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	if err == nil {
		var view service.WeekView
		view, err = h.service.WeekView(week)
		if err == nil {
			result := homeWeekResult{Week: &view}
			if tool != "get_home_training_week" {
				result.DeliveryStatus = "pending_sync"
				result.Notice = "Saved on server. The home plan requires a compatible iPhone and a successful sync of that week. Delivery is not confirmed."
			}
			return nil, result, nil
		}
	}
	result, detail := serviceFailure(ctx, tool, err)
	return result, homeWeekResult{Error: detail}, nil
}

func (h *handler) getHomeWeek(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input weekInput,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleRead, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.GetHomeWeek(ctx, owner, input.WeekStart, input.Timezone)
	return h.homeResult(ctx, "get_home_training_week", week, err)
}

func (h *handler) createHomeWorkout(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input createHomeInput,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleWrite, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.CreateHomeWorkout(ctx, owner, input.WeekStart, service.CreateHomeWorkoutRequest{
		ExpectedRevision: input.ExpectedRevision, RequestID: input.RequestID, Timezone: input.Timezone, Workout: input.Workout,
	})
	return h.homeResult(ctx, "create_home_workout", week, err)
}

func (h *handler) updateHomeWorkout(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input updateHomeInput,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleWrite, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.UpdateHomeWorkout(ctx, owner, input.WeekStart, service.UpdateHomeWorkoutRequest{
		ExpectedRevision: input.ExpectedRevision,
		RequestID:        input.RequestID,
		WorkoutID:        input.WorkoutID,
		Workout:          input.Workout,
	})
	return h.homeResult(ctx, "update_home_workout", week, err)
}

func (h *handler) moveHomeWorkout(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input moveWorkoutInput,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleWrite, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.MoveHomeWorkout(ctx, owner, input.WeekStart, service.MoveWorkoutRequest{
		ExpectedRevision: input.ExpectedRevision,
		RequestID:        input.RequestID,
		WorkoutID:        input.WorkoutID,
		PlannedDate:      input.ToDate,
	})
	return h.homeResult(ctx, "move_home_workout", week, err)
}

func (h *handler) setHomeRest(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input scheduledRestInput,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleWrite, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.SetHomeRest(ctx, owner, input.WeekStart, service.ScheduledRestRequest{
		ExpectedRevision: input.ExpectedRevision, RequestID: input.RequestID, WorkoutID: input.WorkoutID, ExerciseID: input.ExerciseID,
		RestSeconds: input.RestSeconds, RestAfterExerciseSeconds: input.RestAfterExerciseSeconds,
	})
	return h.homeResult(ctx, "update_home_exercise_rest", week, err)
}

func (h *handler) deleteHomeWorkout(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	input homeTarget,
) (*sdkmcp.CallToolResult, homeWeekResult, error) {
	owner, denied := authorizeTool(req, ScopeScheduleWrite, h.resourceMetadataURL)
	if denied != nil {
		return denied, homeWeekResult{}, nil
	}
	week, err := h.service.DeleteHomeWorkout(ctx, owner, input.WeekStart, service.DeleteHomeWorkoutRequest{
		ExpectedRevision: input.ExpectedRevision,
		RequestID:        input.RequestID,
		WorkoutID:        input.WorkoutID,
	})
	return h.homeResult(ctx, "delete_home_workout", week, err)
}
