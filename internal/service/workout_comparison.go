package service

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// WorkoutComparison contains only summaries, never session snapshots or personal notes.
type WorkoutComparison struct {
	ExcludedEarlier int                  `json:"excludedEarlier"`
	Status          string               `json:"status"`
	Location        string               `json:"location,omitempty"`
	Variant         string               `json:"variant,omitempty"`
	Current         *SessionSummary      `json:"current,omitempty"`
	Previous        *SessionSummary      `json:"previous,omitempty"`
	Delta           *Performance         `json:"delta,omitempty"`
	Prior           *PriorPerformance    `json:"priorHistory,omitempty"`
	Exercises       []ExerciseComparison `json:"exercises,omitempty"`
}

type SessionSummary struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	StartedAt   time.Time   `json:"startedAt"`
	Performance Performance `json:"performance"`
}

type Performance struct {
	CompletedSets   int      `json:"completedSets"`
	TotalSets       int      `json:"totalSets"`
	SkippedSets     int      `json:"skippedSets"`
	Reps            int      `json:"reps"`
	VolumeKg        float64  `json:"volumeKg"`
	MaxWeightKg     *float64 `json:"maxWeightKg,omitempty"`
	AssessedSets    int      `json:"assessedSets"`
	MinRIR          *int     `json:"minRIR,omitempty"`
	DurationSeconds *float64 `json:"durationSeconds,omitempty"`
	ExerciseSeconds *float64 `json:"exerciseSeconds,omitempty"`
	RestSeconds     *float64 `json:"restSeconds,omitempty"`
	OtherSeconds    *float64 `json:"otherSeconds,omitempty"`
}

type ExerciseComparison struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Current  *Performance      `json:"current,omitempty"`
	Previous *Performance      `json:"previous,omitempty"`
	Delta    *Performance      `json:"delta,omitempty"`
	Prior    *PriorPerformance `json:"priorHistory,omitempty"`
}

type PriorPerformance struct {
	Sessions            int      `json:"sessions"`
	MeanCompletedSets   float64  `json:"meanCompletedSets"`
	MeanReps            float64  `json:"meanReps"`
	MeanVolumeKg        float64  `json:"meanVolumeKg"`
	BestVolumeKg        float64  `json:"bestVolumeKg"`
	MaxWeightKg         *float64 `json:"maxWeightKg,omitempty"`
	MeanDurationSeconds *float64 `json:"meanDurationSeconds,omitempty"`
	AssessedSets        int      `json:"assessedSets"`
	MinRIR              *int     `json:"minRIR,omitempty"`
}

func (p *PriorPerformance) include(m Performance) {
	p.Sessions++
	n := float64(p.Sessions)
	p.MeanCompletedSets += (float64(m.CompletedSets) - p.MeanCompletedSets) / n
	p.MeanReps += (float64(m.Reps) - p.MeanReps) / n
	p.MeanVolumeKg += (m.VolumeKg - p.MeanVolumeKg) / n
	p.BestVolumeKg = max(p.BestVolumeKg, m.VolumeKg)
	if m.MaxWeightKg != nil && (p.MaxWeightKg == nil || *m.MaxWeightKg > *p.MaxWeightKg) {
		p.MaxWeightKg = m.MaxWeightKg
	}
	if m.DurationSeconds != nil {
		if p.MeanDurationSeconds == nil {
			p.MeanDurationSeconds = new(float64)
		}
		*p.MeanDurationSeconds += (*m.DurationSeconds - *p.MeanDurationSeconds) / n
	}
	p.AssessedSets += m.AssessedSets
	if m.MinRIR != nil && (p.MinRIR == nil || *m.MinRIR < *p.MinRIR) {
		p.MinRIR = m.MinRIR
	}
}

func metricDelta(current, previous *float64) *float64 {
	if current == nil || previous == nil {
		return nil
	}
	delta := *current - *previous
	return &delta
}

func (m Performance) since(old Performance) *Performance {
	d := &Performance{
		CompletedSets:   m.CompletedSets - old.CompletedSets,
		TotalSets:       m.TotalSets - old.TotalSets,
		SkippedSets:     m.SkippedSets - old.SkippedSets,
		Reps:            m.Reps - old.Reps,
		VolumeKg:        m.VolumeKg - old.VolumeKg,
		MaxWeightKg:     metricDelta(m.MaxWeightKg, old.MaxWeightKg),
		AssessedSets:    m.AssessedSets - old.AssessedSets,
		DurationSeconds: metricDelta(m.DurationSeconds, old.DurationSeconds),
		ExerciseSeconds: metricDelta(m.ExerciseSeconds, old.ExerciseSeconds),
		RestSeconds:     metricDelta(m.RestSeconds, old.RestSeconds),
		OtherSeconds:    metricDelta(m.OtherSeconds, old.OtherSeconds),
	}
	if m.MinRIR != nil && old.MinRIR != nil && *m.MinRIR < 5 && *old.MinRIR < 5 {
		delta := *m.MinRIR - *old.MinRIR
		d.MinRIR = &delta
	}
	return d
}

func (m *Performance) record(set LoggedSet, skipped bool) {
	m.TotalSets++
	if !set.IsCompleted {
		if skipped {
			m.SkippedSets++
		}
		return
	}
	reps, err := strconv.Atoi(strings.TrimSpace(set.Reps))
	if err != nil || reps < 1 || reps > 9999 {
		return
	}
	weight, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(set.Weight), ",", "."), 64)
	if err != nil || math.IsNaN(weight) || weight < 0 || weight > 2000 {
		return
	}
	m.CompletedSets++
	m.Reps += reps
	m.VolumeKg += float64(reps) * weight
	if m.MaxWeightKg == nil || weight > *m.MaxWeightKg {
		m.MaxWeightKg = &weight
	}
	if rir := set.RepsInReserve; rir != nil && *rir >= 0 && *rir <= 5 {
		m.AssessedSets++
		if m.MinRIR == nil || *rir < *m.MinRIR {
			m.MinRIR = rir
		}
	}
}

type exerciseAliases map[string]string

func (aliases exerciseAliases) canonical(id string) string {
	id = strings.ToLower(id)
	if target, ok := aliases[id]; ok {
		return target
	}
	return id
}

type workoutSummary struct {
	session   SessionSummary
	exercises map[string]*Performance
}

func (aliases exerciseAliases) summarize(session WorkoutSession) workoutSummary {
	result := workoutSummary{session: SessionSummary{ID: session.ID, Title: session.Title, StartedAt: session.StartedAt}, exercises: map[string]*Performance{}}
	totals := &result.session.Performance
	duration := session.FinishedAt.Sub(session.StartedAt).Seconds()
	totals.DurationSeconds = &duration
	cards := map[string]*Performance{}
	for _, card := range session.Exercises {
		id := aliases.canonical(card.Exercise.ID)
		if result.exercises[id] == nil {
			result.exercises[id] = &Performance{}
		}
		stats := result.exercises[id]
		cards[strings.ToLower(card.ID)] = stats
		for _, set := range card.Sets {
			totals.record(set, card.IsSkipped)
			stats.record(set, card.IsSkipped)
		}
	}
	if session.Timing == nil || validateWorkoutTiming(session) != nil {
		return result
	}
	tracked := time.Duration(0)
	for _, interval := range session.Timing.Intervals {
		tracked += interval.EndedAt.Sub(interval.StartedAt)
	}
	if session.FinishedAt.Sub(session.StartedAt)-tracked > time.Millisecond {
		return result
	}
	totals.ExerciseSeconds, totals.RestSeconds, totals.OtherSeconds = new(float64), new(float64), new(float64)
	for _, stats := range result.exercises {
		stats.ExerciseSeconds, stats.RestSeconds = new(float64), new(float64)
	}
	for _, interval := range session.Timing.Intervals {
		seconds := interval.EndedAt.Sub(interval.StartedAt).Seconds()
		switch interval.Kind {
		case "exercise":
			*totals.ExerciseSeconds += seconds
			*cards[strings.ToLower(*interval.ExerciseID)].ExerciseSeconds += seconds
		case "rest":
			*totals.RestSeconds += seconds
			*cards[strings.ToLower(*interval.ExerciseID)].RestSeconds += seconds
		case "other":
			*totals.OtherSeconds += seconds
		}
	}
	return result
}

func programTitle(title string) string {
	title = strings.TrimSpace(title)
	switch title {
	case "Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье":
		return ""
	}
	return title
}

func (s WorkoutSession) block() (cycle, variant, load string) {
	if s.Context == nil {
		return "", "", "regular"
	}
	if s.Context.Cycle != nil {
		cycle = strings.ToLower(s.Context.Cycle.CycleID)
	}
	return cycle, s.Context.Variant, s.Context.LoadType
}

func samePlanContext(a, b *WorkoutPlanContext) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Variant != b.Variant || a.LoadType != b.LoadType || a.Difficulty != b.Difficulty {
		return false
	}
	if a.Cycle == nil || b.Cycle == nil {
		return a.Cycle == b.Cycle
	}
	return strings.EqualFold(a.Cycle.CycleID, b.Cycle.CycleID) && strings.EqualFold(a.Cycle.WeekID, b.Cycle.WeekID) && a.Cycle.WeekNumber == b.Cycle.WeekNumber
}

func (aliases exerciseAliases) exerciseIDs(s WorkoutSession) []string {
	ids := make([]string, 0, len(s.Exercises))
	for _, card := range s.Exercises {
		ids = append(ids, aliases.canonical(card.Exercise.ID))
	}
	slices.Sort(ids)
	return ids
}

func (aliases exerciseAliases) matchingCards(plan *ScheduledWorkout, session WorkoutSession) []string {
	if !samePlanContext(plan.Context, session.Context) || strings.TrimSpace(plan.Title) != programTitle(session.Title) {
		return nil
	}
	recorded := aliases.exerciseIDs(session)
	var ids []string
	for _, card := range plan.Exercises {
		if !slices.Contains(recorded, aliases.canonical(card.Exercise.ID)) {
			return nil
		}
		ids = append(ids, strings.ToLower(card.ID))
	}
	slices.Sort(ids)
	return ids
}

// A calendar move keeps the booking ID. Resolve each relevant Monday only once.
func (s *Service) comparisonPlan(ctx context.Context, owner string, cache map[string]TrainingWeek, session WorkoutSession) (*ScheduledWorkout, error) {
	if session.ScheduledWorkoutID == nil || session.PlannedDate == nil {
		return nil, nil
	}
	date, err := time.Parse(time.DateOnly, *session.PlannedDate)
	if err != nil {
		return nil, nil
	}
	start := date.AddDate(0, 0, -(int(date.Weekday())+6)%7).Format(time.DateOnly)
	week, ok := cache[start]
	if !ok {
		week, err = s.GetWeek(ctx, owner, start, "UTC")
		if err != nil {
			return nil, err
		}
		cache[start] = week
	}
	for i := range week.Workouts {
		if strings.EqualFold(week.Workouts[i].ID, *session.ScheduledWorkoutID) {
			return &week.Workouts[i], nil
		}
	}
	return nil, nil
}

func (s *Service) sameWorkoutBlock(ctx context.Context, owner string, weeks map[string]TrainingWeek, aliases exerciseAliases, current, session WorkoutSession) (bool, error) {
	cycle, variant, load := current.block()
	oldCycle, oldVariant, oldLoad := session.block()
	if cycle != oldCycle || variant != oldVariant {
		return false, nil
	}
	if variant == "" {
		title := programTitle(current.Title)
		if title != programTitle(session.Title) {
			return false, nil
		}
		plan, err := s.comparisonPlan(ctx, owner, weeks, current)
		if err != nil {
			return false, err
		}
		var oldPlan *ScheduledWorkout
		if plan != nil {
			oldPlan, err = s.comparisonPlan(ctx, owner, weeks, session)
			if err != nil {
				return false, err
			}
		}
		if oldPlan != nil {
			cards := aliases.matchingCards(plan, current)
			if len(cards) == 0 || !slices.Equal(cards, aliases.matchingCards(oldPlan, session)) {
				return false, nil
			}
		} else if title == "" || load != oldLoad || !slices.Equal(aliases.exerciseIDs(current), aliases.exerciseIDs(session)) {
			return false, nil
		}
	}

	return true, nil
}

func (result *WorkoutComparison) includePrior(session WorkoutSession, summary workoutSummary, aliases exerciseAliases) {
	if result.Prior == nil {
		result.Prior = &PriorPerformance{}
	}
	result.Prior.include(summary.session.Performance)
	if result.Previous == nil {
		result.Status = "compared"
		result.Previous = &summary.session
		result.Delta = result.Current.Performance.since(summary.session.Performance)

		seen := map[string]bool{}
		for _, exercise := range result.Exercises {
			seen[exercise.ID] = true
		}
		for _, card := range session.Exercises {
			key := aliases.canonical(card.Exercise.ID)
			if !seen[key] {
				seen[key] = true
				result.Exercises = append(result.Exercises, ExerciseComparison{ID: key, Name: card.Exercise.Name})
			}
		}
	}
	for i := range result.Exercises {
		item := &result.Exercises[i]
		stats := summary.exercises[item.ID]
		if stats == nil {
			continue
		}
		if result.Prior.Sessions == 1 {
			item.Previous = stats
			if item.Current != nil {
				item.Delta = item.Current.since(*stats)
			}
		}
		if stats.CompletedSets > 0 {
			if item.Prior == nil {
				item.Prior = &PriorPerformance{}
			}
			item.Prior.include(*stats)
		}
	}
}

func (s *Service) CompareWorkouts(ctx context.Context, owner, id, location string) (WorkoutComparison, error) {
	result := WorkoutComparison{Status: "no_history"}
	if id != "" && !validUUID(id) || location != "" && location != "home" && location != "gym" {
		return result, invalid("use a session UUID and location gym or home")
	}
	history, err := s.ListHistory(ctx, owner)
	if err != nil {
		return result, err
	}
	slices.SortStableFunc(history, func(a, b WorkoutSession) int { return b.StartedAt.Compare(a.StartedAt) })
	catalog, err := readExerciseCatalog()
	if err != nil {
		return result, err
	}
	aliases := exerciseAliases{}
	for _, a := range catalog.ExerciseIDAliases {
		aliases[strings.ToLower(a.ID)] = strings.ToLower(a.ExerciseID)
	}
	weeks := map[string]TrainingWeek{}
	var current WorkoutSession
	seen := map[string]bool{}
	for _, session := range history {
		if session.FinishedAt == nil || session.StartedAt.IsZero() || session.FinishedAt.Before(session.StartedAt) {
			continue
		}
		place := session.Location
		if place == "" {
			place = "gym"
		}
		if result.Current == nil {
			if location != "" && location != place || id != "" && !strings.EqualFold(id, session.ID) {
				continue
			}
			summary := aliases.summarize(session)
			if summary.session.Performance.CompletedSets == 0 {
				continue
			}
			current = session
			result.Current = &summary.session
			result.Status = "no_previous"
			result.Location = place
			_, result.Variant, _ = current.block()
			for _, card := range session.Exercises {
				key := aliases.canonical(card.Exercise.ID)
				if !seen[key] {
					seen[key] = true
					result.Exercises = append(result.Exercises, ExerciseComparison{ID: key, Name: card.Exercise.Name, Current: summary.exercises[key]})
				}
			}
			continue
		}
		if strings.EqualFold(current.ID, session.ID) || !session.StartedAt.Before(current.StartedAt) || session.FinishedAt.After(current.StartedAt) {
			continue
		}
		if place != result.Location {
			result.ExcludedEarlier++
			continue
		}
		matches, err := s.sameWorkoutBlock(ctx, owner, weeks, aliases, current, session)
		if err != nil {
			return result, err
		}
		if !matches {
			result.ExcludedEarlier++
			continue
		}
		summary := aliases.summarize(session)
		if summary.session.Performance.CompletedSets == 0 {
			continue
		}
		result.includePrior(session, summary, aliases)
	}
	if result.Current == nil && id != "" {
		return result, &Error{Code: "not_found", Message: "completed workout not found"}
	}
	return result, nil
}
