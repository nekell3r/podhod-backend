package mcptransport_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	mcptransport "podhod/server/internal/mcp"
	"podhod/server/internal/service"
)

func completedWorkout(daysAgo int) service.WorkoutSession {
	w := activeState().Session
	w.ID = fmt.Sprintf("36000000-0000-4000-8000-%012d", daysAgo)
	w.StartedAt = w.StartedAt.AddDate(0, 0, -daysAgo)
	end := w.StartedAt.Add(time.Hour)
	w.FinishedAt = &end
	w.Timing = nil
	return w
}

func TestMCPCompareCycleAcrossAllHistory(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	svc := service.New(repo)
	owner := "owner-a"
	block := func(daysAgo int, variant, cycle string) service.WorkoutSession {
		w := completedWorkout(daysAgo)
		w.StructureVersion = 1
		w.Context = &service.WorkoutPlanContext{Variant: variant, LoadType: "regular", Difficulty: "easy", Cycle: &service.CycleWeekReference{CycleID: cycle, WeekID: exerciseID, WeekNumber: 1}}
		return w
	}
	current := block(0, "A", sessionID)
	current.Context.Cycle.WeekNumber = 2
	current.Weekday = 3
	current.Exercises[0].Exercise.Cue = "PRIVATE"
	current.Exercises[0].Sets[0].Weight = "62,5"
	current.Exercises[1].IsSkipped = true
	rir := 0
	current.Exercises[0].Sets[0].RepsInReserve = &rir
	current.Timing = &service.WorkoutTiming{Version: 1, TrackedFrom: current.StartedAt, Intervals: []service.WorkoutTimingInterval{{
		ID: sessionID, Kind: "exercise", ExerciseID: &current.Exercises[0].ID, StartedAt: current.StartedAt, EndedAt: current.FinishedAt,
	}}}
	prior := block(8, "A", sessionID)
	prior.Title = "Другая фаза"
	oldRIR := 2
	prior.Exercises[0].Sets[0].RepsInReserve = &oldRIR
	prior.Timing = &service.WorkoutTiming{Version: 1, TrackedFrom: prior.StartedAt, Intervals: []service.WorkoutTimingInterval{}}
	overlap := block(1, "A", sessionID)
	overlap.FinishedAt = current.FinishedAt
	repo.history[owner] = []service.WorkoutSession{prior, block(4, "A", workoutID), block(2, "B", sessionID), current, overlap}
	for i := 9; i <= 110; i++ {
		repo.history[owner] = append(repo.history[owner], block(i, "A", sessionID))
	}
	scopes := []string{mcptransport.ScopeWorkoutRead, mcptransport.ScopeScheduleRead}
	client := connect(t, svc, identity{owner: owner, scopes: scopes})
	result := callTool(t, client, "compare_workouts", map[string]any{})
	out := decodeResult[struct{ Comparison service.WorkoutComparison }](t, result).Comparison
	if result.IsError || out.Status != "compared" || out.Previous.ID != prior.ID || out.Location != "gym" || out.Variant != "A" || out.ExcludedEarlier != 2 || out.Prior.Sessions != 103 || out.Prior.MeanVolumeKg != 600 {
		t.Fatalf("history: %+v", result)
	}
	if out.Delta.VolumeKg != 25 || *out.Delta.MinRIR != -2 || out.Current.Performance.SkippedSets != 1 || *out.Current.Performance.ExerciseSeconds != 3600 || out.Delta.ExerciseSeconds != nil || *out.Delta.DurationSeconds != 0 {
		t.Fatalf("metrics %+v", out.Delta)
	}
	if len(out.Exercises) != 1 || *out.Exercises[0].Delta.MaxWeightKg != 2.5 || out.Exercises[0].Prior.Sessions != 103 {
		t.Fatalf("cards %+v", out.Exercises)
	}
	raw, _ := json.Marshal(result.StructuredContent)
	for _, secret := range []string{"PRIVATE", "intervals", "repsInReserve", "targetReps", "70000000-", overlap.ID} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("leaked %q", secret)
		}
	}
	for _, scope := range scopes {
		denied := connect(t, svc, identity{owner: owner, scopes: []string{scope}})
		if !callTool(t, denied, "compare_workouts", map[string]any{}).IsError {
			t.Fatalf("accepted %s alone", scope)
		}
	}
	other := connect(t, svc, identity{owner: "owner-b", scopes: scopes})
	if !callTool(t, other, "compare_workouts", map[string]any{"session_id": current.ID}).IsError {
		t.Fatal("cross-account id accepted")
	}
	if got := decodeResult[struct{ Comparison service.WorkoutComparison }](t, callTool(t, other, "compare_workouts", map[string]any{})).Comparison; got.Status != "no_history" || got.Current != nil {
		t.Fatal("cross-account history")
	}
	if repo.writeCount() != 0 {
		t.Fatal("comparison wrote data")
	}
}

func TestMCPCompareHomeOnlySameTitleAndComposition(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	svc := service.New(repo)
	now, gym, changed, renamed, old := completedWorkout(0), completedWorkout(1), completedWorkout(2), completedWorkout(3), completedWorkout(4)
	now.Location, changed.Location, renamed.Location, old.Location = "home", "home", "home", "home"
	changed.Exercises = changed.Exercises[:1]
	renamed.Title = "Другая"
	old.Exercises[0].Sets[0].Weight = "0"
	old.Exercises[0].Sets[0].Reps = "9"
	cleared := -1
	old.Exercises[0].Sets[0].RepsInReserve = &cleared
	repo.history["a"] = []service.WorkoutSession{old, renamed, gym, changed, now}
	client := connect(t, svc, identity{owner: "a", scopes: []string{mcptransport.ScopeWorkoutRead, mcptransport.ScopeScheduleRead}})
	compare := func(args map[string]any) service.WorkoutComparison {
		t.Helper()
		r := callTool(t, client, "compare_workouts", args)
		if r.IsError {
			t.Fatalf("comparison: %+v", r)
		}
		return decodeResult[struct{ Comparison service.WorkoutComparison }](t, r).Comparison
	}
	got := compare(map[string]any{"location": "home"})
	if got.Status != "compared" || got.Previous.ID != old.ID || got.Prior.Sessions != 1 || got.Delta.Reps != 1 || got.Delta.MinRIR != nil || got.Previous.Performance.MinRIR != nil || *got.Previous.Performance.MaxWeightKg != 0 {
		t.Fatalf("wrong comparison %+v", got)
	}
	for _, args := range []map[string]any{{"session_id": old.ID}, {"location": "gym"}} {
		result := compare(args)
		if result.Status != "no_previous" || result.Previous != nil || result.Delta != nil || result.Prior != nil {
			t.Fatalf("false comparison: %+v", result)
		}
	}
}

func TestCompareUnmarkedGymUsesPlanCardIdentityAfterMove(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	svc := service.New(repo)
	now, old := completedWorkout(0), completedWorkout(7)
	currentStart, oldStart := weekStart, "2026-10-19"
	currentID, oldID := workoutID, exerciseID
	now.ScheduledWorkoutID, now.PlannedDate = &currentID, &currentStart
	old.ScheduledWorkoutID, old.PlannedDate = &oldID, &oldStart
	repo.history["a"] = []service.WorkoutSession{now, old}
	save := func(id, date, card, request string, rev int64) {
		plans := testPlans()
		plans[0].ID = card
		_, err := svc.ReplaceWeek(t.Context(), "a", date, service.WeekWrite{RequestID: request, ExpectedRevision: rev, Timezone: "UTC", Workouts: []service.ScheduledWorkout{{ID: id, Title: now.Title, PlannedDate: date, Exercises: plans}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	save(currentID, currentStart, exerciseID, now.ID, 0)
	save(oldID, oldStart, sessionID, old.ID, 0)
	if got, err := svc.CompareWorkouts(t.Context(), "a", "", ""); err != nil || got.Status != "no_previous" {
		t.Fatalf("mixed blocks: %+v, %v", got, err)
	}
	save(oldID, oldStart, exerciseID, workoutID, 1)
	if _, err := svc.MoveWorkout(t.Context(), "a", currentStart, service.MoveWorkoutRequest{RequestID: sessionID, ExpectedRevision: 1, WorkoutID: currentID, PlannedDate: "2026-10-28"}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.CompareWorkouts(t.Context(), "a", "", ""); err != nil || got.Status != "compared" {
		t.Fatalf("lost moved day: %+v, %v", got, err)
	}
}

func TestCompareCanonicalExerciseAndCensoredReserve(t *testing.T) {
	t.Parallel()
	repo := newMemoryRepository()
	svc := service.New(repo)
	current, old := completedWorkout(0), completedWorkout(8)
	current.Exercises[0].Exercise.ID = "00000000-0000-4000-8000-000000000003"
	old.Exercises[0].Exercise.ID = "A2C8D0E1-26FA-4B0E-8F31-000000000500"
	upper, known := 5, 1
	current.Exercises[0].Sets[0].RepsInReserve = &upper
	old.Exercises[0].Sets[0].RepsInReserve = &known
	old.Exercises[0], old.Exercises[1] = old.Exercises[1], old.Exercises[0]
	repo.history["a"] = []service.WorkoutSession{current, old}
	got, err := svc.CompareWorkouts(t.Context(), "a", "", "")
	if err != nil || got.Status != "compared" || got.Delta.MinRIR != nil || *got.Current.Performance.MinRIR != 5 ||
		len(got.Exercises) != 2 || got.Exercises[0].Previous == nil || got.Exercises[0].Delta.MinRIR != nil {
		t.Fatalf("aliases and RIR 5+: %+v %v", got, err)
	}
	current.Title, old.Title = "Понедельник", "Понедельник"
	repo.history["a"] = []service.WorkoutSession{current, old}
	if got, err := svc.CompareWorkouts(t.Context(), "a", "", ""); err != nil || got.Status != "no_previous" || got.ExcludedEarlier != 1 {
		t.Fatalf("weekday-only fallback: %+v %v", got, err)
	}
}
