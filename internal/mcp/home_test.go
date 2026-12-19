package mcptransport_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"podhod/server/internal/httpapi"
	mcptransport "podhod/server/internal/mcp"
	"podhod/server/internal/service"
)

func TestHomeCalendarMCPAndMobileRead(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	svc := service.New(repo)
	owner := "owner-a"
	client := connect(t, svc, identity{owner: owner, scopes: []string{mcptransport.ScopeScheduleRead, mcptransport.ScopeScheduleWrite}})
	other := connect(t, svc, identity{owner: "owner-b", scopes: []string{mcptransport.ScopeScheduleRead}})
	requestID := func(i int) string { return fmt.Sprintf("90000000-0000-4000-8000-%012d", i) }
	read := map[string]any{"week_start": weekStart, "timezone": "Europe/Moscow"}
	check := func(name string, args map[string]any, code string) service.TrainingWeek {
		t.Helper()
		r := callTool(t, client, name, args)
		out := decodeResult[weekResponse](t, r)
		if r.IsError != (code != "") || code != "" && (out.Error == nil || out.Error.Code != code) {
			t.Fatalf("%s expected %q: %+v", name, code, r)
		}
		return out.Week
	}
	if w := check("get_home_training_week", read, ""); w.Revision != 0 || len(w.Workouts) != 0 || repo.writeCount() != 0 {
		t.Fatal("read created a home week")
	}
	gym := check("replace_training_week", weekWrite(requestID(1)), "")
	home := service.ScheduledWorkout{ID: workoutID, PlannedDate: weekStart, Title: "Дома", Exercises: testPlans()}
	create := map[string]any{"week_start": weekStart, "timezone": "Europe/Moscow", "request_id": requestID(2), "expected_revision": 0, "workout": home}
	if !callTool(t, other, "create_home_workout", create).IsError {
		t.Fatal("read-only token wrote a plan")
	}
	first := check("create_home_workout", create, "")
	if first.Revision != 1 || !reflect.DeepEqual(first, check("create_home_workout", create, "")) || repo.writeCount() != 2 {
		t.Fatal("create retry")
	}
	if got := decodeResult[weekResponse](t, callTool(t, other, "get_home_training_week", read)).Week; got.Revision != 0 || len(got.Workouts) != 0 {
		t.Fatal("cross-account read")
	}
	home.Title = "Разминка"
	update := map[string]any{"week_start": weekStart, "workout_id": workoutID, "workout": home, "request_id": requestID(3), "expected_revision": 1}
	if got := check("update_home_workout", update, ""); got.Workouts[0].Title != home.Title {
		t.Fatal("title not updated")
	}
	update["request_id"] = requestID(4)
	check("update_home_workout", update, "revision_conflict")
	update["expected_revision"] = 2
	update["workout_id"] = requestID(99)
	check("update_home_workout", update, "not_found")
	update["workout_id"] = workoutID
	home.PlannedDate = "2026-10-28"
	update["workout"] = home
	check("update_home_workout", update, "invalid_request")
	home.PlannedDate = weekStart
	home.Context = &service.WorkoutPlanContext{Variant: "A", LoadType: "regular", Difficulty: "easy"}
	update["workout"] = home
	check("update_home_workout", update, "invalid_request")
	rest := map[string]any{"week_start": weekStart, "workout_id": workoutID, "exercise_id": exerciseID, "between_sets_seconds": 601, "after_exercise_seconds": 30, "expected_revision": 2, "request_id": requestID(5)}
	check("update_home_exercise_rest", rest, "invalid_request")
	rest["between_sets_seconds"] = 42
	check("update_home_exercise_rest", rest, "")
	second := service.ScheduledWorkout{ID: requestID(80), Title: "Другое", PlannedDate: weekStart, Exercises: testPlans()}
	create["workout"], create["expected_revision"], create["request_id"] = second, 3, requestID(6)
	check("create_home_workout", create, "day_occupied")
	second.PlannedDate = "2026-10-27"
	create["workout"] = second
	check("create_home_workout", create, "")
	move := map[string]any{"week_start": weekStart, "workout_id": workoutID, "to_date": "2026-10-27", "expected_revision": 4, "request_id": requestID(7)}
	check("move_home_workout", move, "day_occupied")
	for _, date := range []string{"2026-10-25", "2026-11-02"} {
		move["to_date"] = date
		check("move_home_workout", move, "invalid_request")
		move["expected_revision"] = 1
		check("move_scheduled_workout", move, "invalid_request")
		move["expected_revision"] = 4
	}
	move["to_date"] = "2026-11-01"
	moved := check("move_home_workout", move, "")
	if moved.Revision != 5 || moved.Workouts[0].PlannedDate != "2026-11-01" || moved.Workouts[0].Exercises[0].RestSeconds != 42 || !reflect.DeepEqual(moved.Workouts[1], second) {
		t.Fatalf("move: %+v", moved)
	}
	if !reflect.DeepEqual(gym, check("get_training_week", read, "")) {
		t.Fatal("home move changed gym")
	}
	// Simulate 1.7.20 replacing only its known gym week.
	legacy := weekWrite(requestID(8))
	legacy["expected_revision"] = 1
	legacy["workouts"] = []service.ScheduledWorkout{}
	check("replace_training_week", legacy, "")
	if !reflect.DeepEqual(moved, check("get_home_training_week", read, "")) {
		t.Fatal("old client erased home")
	}
	for _, tc := range []struct {
		owner, scope, method string
		status               int
		revision             int64
	}{
		{owner, "schedule:read", "GET", 200, 5}, {"owner-b", "schedule:read", "GET", 200, 0}, {owner, "workout:read", "GET", 403, 0}, {owner, "schedule:write", "PUT", 405, 0},
	} {
		verifier := func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
			return &auth.TokenInfo{UserID: tc.owner, Scopes: []string{tc.scope}, Expiration: time.Now().Add(time.Hour)}, nil
		}
		endpoint := auth.RequireBearerToken(verifier, nil)(httpapi.New(svc))
		req := httptest.NewRequest(tc.method, "/v1/home-weeks/"+weekStart, nil)
		req.Header.Set("Authorization", "Bearer test-connection")
		rec := httptest.NewRecorder()
		endpoint.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("mobile %s got %d want %d", tc.method, rec.Code, tc.status)
		}
		if rec.Code == 200 {
			var week service.TrainingWeek
			if err := json.Unmarshal(rec.Body.Bytes(), &week); err != nil || week.Revision != tc.revision || tc.revision > 0 && !reflect.DeepEqual(week, moved) {
				t.Fatalf("mobile week: %+v, %v", week, err)
			}
		}
	}
	remove := map[string]any{"week_start": weekStart, "workout_id": workoutID, "expected_revision": 5, "request_id": requestID(9)}
	remaining := check("delete_home_workout", remove, "")
	if len(remaining.Workouts) != 1 || remaining.Workouts[0].ID != second.ID {
		t.Fatal("wrong home booking removed")
	}
}

func TestHomeSupersetsAndRequestIdentity(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	client := connect(t, service.New(repo), identity{owner: "owner", scopes: []string{mcptransport.ScopeScheduleRead, mcptransport.ScopeScheduleWrite}})
	cards := append(testPlans(), testPlans()[0])
	cards[1].ID = sessionID
	workout := service.ScheduledWorkout{
		ID: workoutID, Title: "Дома", PlannedDate: weekStart, Exercises: cards,
		Supersets: []service.PlannedSuperset{{ID: exerciseID, ExerciseIDs: []string{cards[0].ID, cards[1].ID}, RestSeconds: 20}},
	}
	create := map[string]any{"week_start": weekStart, "timezone": "UTC", "request_id": sessionID, "expected_revision": 0, "workout": workout}
	result := callTool(t, client, "create_home_workout", create)
	out := decodeResult[struct {
		Week   service.TrainingWeek
		Status string `json:"delivery_status"`
	}](t, result)
	if result.IsError || out.Week.StructureVersion != 1 || out.Status != "pending_sync" {
		t.Fatalf("home superset %+v", result)
	}
	workout.Supersets = nil
	update := map[string]any{"week_start": weekStart, "workout_id": workoutID, "workout": workout, "expected_revision": 1, "request_id": sessionID}
	reused := callTool(t, client, "update_home_workout", update)
	if !reused.IsError || decodeResult[weekResponse](t, reused).Error.Code != "idempotency_conflict" {
		t.Fatal("requestID reused across commands")
	}
	update["request_id"] = exerciseID
	edited := decodeResult[weekResponse](t, callTool(t, client, "update_home_workout", update)).Week
	if edited.Revision != 2 || edited.StructureVersion != 1 || len(edited.Workouts[0].Supersets) != 0 {
		t.Fatal("lost sticky marker")
	}
}
