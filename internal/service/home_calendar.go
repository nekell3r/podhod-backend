package service

import (
	"context"
	"strings"
)

type CreateHomeWorkoutRequest struct {
	ExpectedRevision int64
	RequestID        string
	Timezone         string
	Workout          ScheduledWorkout
}

type UpdateHomeWorkoutRequest struct {
	ExpectedRevision int64
	RequestID        string
	WorkoutID        string
	Workout          ScheduledWorkout
}

type DeleteHomeWorkoutRequest struct {
	ExpectedRevision int64
	RequestID        string
	WorkoutID        string
}

func validateHomeWeekKey(start, zone string) error {
	monday, err := validateWeek(start, zone)
	if err != nil {
		return err
	}
	if zone == "" || zone == "Local" || monday.Year() < 1900 || monday.AddDate(0, 0, 6).Year() > 9999 {
		return invalid("use an explicit timezone and a week within 1900–9999")
	}
	return nil
}

func validateHomeWeek(week TrainingWeek, start string) error {
	if week.WeekStart != start || week.Workouts == nil || week.Timezone == "" || week.Timezone == "Local" {
		return invalid("invalid home week")
	}
	for _, workout := range week.Workouts {
		if workout.Context != nil {
			return invalid("home workouts cannot have a gym plan context")
		}
	}
	if err := validateWeekStructure(week); err != nil {
		return err
	}
	return validateScheduledWorkouts(week)
}

func (s *Service) GetHomeWeek(ctx context.Context, owner, start, zone string) (TrainingWeek, error) {
	if err := validateHomeWeekKey(start, zone); err != nil {
		return TrainingWeek{}, err
	}
	week := TrainingWeek{WeekStart: start, Timezone: zone, Workouts: []ScheduledWorkout{}}
	if err := s.read(ctx, owner, "home-week/"+start, &week); err != nil {
		return TrainingWeek{}, err
	}
	return week, invalidStoredStructure(validateHomeWeek(week, start))
}

func (s *Service) changeHomeWeek(ctx context.Context, start string, edit resourceChange[TrainingWeek]) (TrainingWeek, error) {
	if err := validateHomeWeekKey(start, "UTC"); err != nil {
		return TrainingWeek{}, err
	}
	edit.Key = "home-week/" + start
	edit.Initial = TrainingWeek{WeekStart: start, Timezone: "UTC", Workouts: []ScheduledWorkout{}}
	apply := edit.Transform
	edit.Transform = func(week *TrainingWeek) error {
		if err := invalidStoredStructure(validateHomeWeek(*week, start)); err != nil {
			return err
		}
		if err := apply(week); err != nil {
			return err
		}
		for _, workout := range week.Workouts {
			if len(workout.Supersets) > 0 {
				week.StructureVersion = 1
			}
		}
		return validateHomeWeek(*week, start)
	}
	return change(ctx, s, edit)
}

func (s *Service) CreateHomeWorkout(ctx context.Context, owner, start string, input CreateHomeWorkoutRequest) (TrainingWeek, error) {
	return s.changeHomeWeek(ctx, start, resourceChange[TrainingWeek]{
		Owner: owner, RequestID: input.RequestID, ExpectedRevision: input.ExpectedRevision, Request: input,
		Transform: func(week *TrainingWeek) error {
			if week.Revision != 0 && week.Timezone != input.Timezone {
				return invalid("use the stored home week timezone")
			}
			week.Timezone = input.Timezone
			week.Workouts = append(week.Workouts, input.Workout)
			return nil
		},
	})
}

func (s *Service) UpdateHomeWorkout(ctx context.Context, owner, start string, input UpdateHomeWorkoutRequest) (TrainingWeek, error) {
	return s.changeHomeWeek(ctx, start, resourceChange[TrainingWeek]{
		Owner: owner, RequestID: input.RequestID, ExpectedRevision: input.ExpectedRevision, Request: input,
		Transform: func(week *TrainingWeek) error {
			for i, old := range week.Workouts {
				if strings.EqualFold(old.ID, input.WorkoutID) {
					if !strings.EqualFold(old.ID, input.Workout.ID) || old.PlannedDate != input.Workout.PlannedDate {
						return invalid("preserve id and date; use move_home_workout to reschedule")
					}
					week.Workouts[i] = input.Workout
					return nil
				}
			}
			return &Error{Code: "not_found", Message: "home workout not found"}
		},
	})
}

func (s *Service) DeleteHomeWorkout(ctx context.Context, owner, start string, input DeleteHomeWorkoutRequest) (TrainingWeek, error) {
	return s.changeHomeWeek(ctx, start, resourceChange[TrainingWeek]{
		Owner: owner, RequestID: input.RequestID, ExpectedRevision: input.ExpectedRevision, Request: input,
		Transform: func(week *TrainingWeek) error {
			for i, old := range week.Workouts {
				if strings.EqualFold(old.ID, input.WorkoutID) {
					week.Workouts = append(week.Workouts[:i], week.Workouts[i+1:]...)
					return nil
				}
			}
			return &Error{Code: "not_found", Message: "home workout not found"}
		},
	})
}

func (s *Service) MoveHomeWorkout(ctx context.Context, owner, start string, input MoveWorkoutRequest) (TrainingWeek, error) {
	return s.changeHomeWeek(ctx, start, resourceChange[TrainingWeek]{
		Owner: owner, RequestID: input.RequestID, ExpectedRevision: input.ExpectedRevision, Request: input,
		Transform: func(week *TrainingWeek) error { return week.moveWorkout(start, input) },
	})
}

func (s *Service) SetHomeRest(ctx context.Context, owner, start string, input ScheduledRestRequest) (TrainingWeek, error) {
	return s.changeHomeWeek(ctx, start, resourceChange[TrainingWeek]{
		Owner: owner, RequestID: input.RequestID, ExpectedRevision: input.ExpectedRevision, Request: input,
		Transform: func(week *TrainingWeek) error { return week.setScheduledRest(input) },
	})
}
