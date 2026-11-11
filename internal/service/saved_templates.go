package service

import (
	"context"
	"strings"
	"unicode/utf8"
)

type SavedTrainingTemplate struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Days             []TrainingDay `json:"days"`
	StructureVersion int           `json:"structureVersion,omitempty"`
}

type SavedTrainingTemplatesDocument struct {
	Version   int                     `json:"version"`
	Templates []SavedTrainingTemplate `json:"templates"`
}

type SavedTrainingTemplatesRecord struct {
	Revision int64                          `json:"revision"`
	Document SavedTrainingTemplatesDocument `json:"document"`
}

type SavedTrainingTemplatesWrite struct {
	ExpectedRevision int64                          `json:"expectedRevision"`
	RequestID        string                         `json:"requestID"`
	Document         SavedTrainingTemplatesDocument `json:"document"`
}

func (s *Service) GetSavedTemplates(ctx context.Context, owner string) (SavedTrainingTemplatesRecord, error) {
	record := SavedTrainingTemplatesRecord{Document: SavedTrainingTemplatesDocument{
		Version: 1, Templates: []SavedTrainingTemplate{},
	}}
	if err := s.read(ctx, owner, "saved-templates", &record); err != nil {
		return SavedTrainingTemplatesRecord{}, err
	}
	return record, invalidStoredStructure(record.Document.validate())
}

func (s *Service) ReplaceSavedTemplates(
	ctx context.Context,
	owner string,
	input SavedTrainingTemplatesWrite,
) (SavedTrainingTemplatesRecord, error) {
	return change(ctx, s, resourceChange[SavedTrainingTemplatesRecord]{
		Owner: owner, Key: "saved-templates", RequestID: input.RequestID,
		ExpectedRevision: input.ExpectedRevision, Request: input,
		Initial: SavedTrainingTemplatesRecord{Document: SavedTrainingTemplatesDocument{
			Version: 1, Templates: []SavedTrainingTemplate{},
		}},
		Transform: func(value *SavedTrainingTemplatesRecord) error {
			if err := invalidStoredStructure(value.Document.validate()); err != nil {
				return err
			}
			if err := input.Document.validate(); err != nil {
				return err
			}
			value.Document = input.Document
			return nil
		},
	})
}

func (document SavedTrainingTemplatesDocument) validate() error {
	if document.Version > 1 {
		return &Error{Code: "upgrade_required", Message: "update the app to preserve saved templates"}
	}
	if document.Version != 1 || document.Templates == nil || len(document.Templates) > 20 {
		return invalid("saved templates require version 1 and up to twenty entries")
	}
	ids := map[string]bool{}
	for _, snapshot := range document.Templates {
		id := strings.ToLower(snapshot.ID)
		if !validUUID(id) || ids[id] {
			return invalid("saved template ids must be unique UUIDs")
		}
		ids[id] = true
		if strings.TrimSpace(snapshot.Name) == "" || utf8.RuneCountInString(snapshot.Name) > 80 {
			return invalid("saved template name must contain one to eighty characters")
		}
		if err := validateTemplateStructure(Template{
			Days: snapshot.Days, StructureVersion: snapshot.StructureVersion,
		}); err != nil {
			return err
		}
		if len(snapshot.Days) != 7 {
			return invalid("saved template must contain seven weekdays")
		}
		weekdays := map[int]bool{}
		for _, day := range snapshot.Days {
			if day.Weekday < 1 || day.Weekday > 7 || weekdays[day.Weekday] {
				return invalid("invalid or duplicate saved template weekday")
			}
			weekdays[day.Weekday] = true
			if err := validatePlans(day.Exercises); err != nil {
				return err
			}
		}
	}
	return nil
}
