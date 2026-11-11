package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func savedTemplatesFixture() SavedTrainingTemplatesDocument {
	return SavedTrainingTemplatesDocument{Version: 1, Templates: []SavedTrainingTemplate{
		{ID: structureFixtureID(70), Name: "Основной", Days: cycleDocumentFixture().Plan.Weeks[0].Days, StructureVersion: 1},
		{ID: structureFixtureID(71), Name: "Лёгкий", Days: emptyTemplate().Days},
	}}
}

func TestSavedTemplatesRoundTripAndRequestIsolation(t *testing.T) {
	t.Parallel()
	repo := &storedDocumentFixture{}
	s := New(repo)
	input := SavedTrainingTemplatesWrite{RequestID: structureFixtureID(100), Document: savedTemplatesFixture()}
	result, err := s.ReplaceSavedTemplates(t.Context(), "owner", input)
	if err != nil {
		t.Fatal(err)
	}
	result.Document.Templates[0].Days[0].Exercises[0].SetCount = 10
	stored, err := s.GetSavedTemplates(t.Context(), "owner")
	if err != nil || len(stored.Document.Templates) != 2 || stored.Document.Templates[0].Days[0].Exercises[0].SetCount != 2 {
		t.Fatal("snapshot was not preserved", err)
	}
	if input.Document.Templates[0].Days[0].Exercises[0].SetCount != 2 {
		t.Fatal("result aliases request")
	}
}

func TestSavedTemplatesRejectInvalidDocuments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(*SavedTrainingTemplatesDocument)
	}{
		{name: "future version", edit: func(d *SavedTrainingTemplatesDocument) { d.Version = 2 }},
		{name: "nil collection", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates = nil }},
		{name: "duplicate uuid", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[1].ID = d.Templates[0].ID }},
		{name: "blank name", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].Name = "  " }},
		{name: "long name", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].Name = strings.Repeat("я", 81) }},
		{name: "missing weekday", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].Days = d.Templates[0].Days[:6] }},
		{name: "duplicate weekday", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].Days[1].Weekday = 1 }},
		{name: "invalid sets", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].Days[0].Exercises[0].SetCount = 13 }},
		{name: "missing structure marker", edit: func(d *SavedTrainingTemplatesDocument) { d.Templates[0].StructureVersion = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			document := savedTemplatesFixture()
			tc.edit(&document)
			if _, err := New(&storedDocumentFixture{}).ReplaceSavedTemplates(t.Context(), "owner", SavedTrainingTemplatesWrite{
				RequestID: structureFixtureID(100), Document: document,
			}); err == nil {
				t.Fatal("invalid document accepted")
			}
		})
	}
}

func TestCreatineSingleDailyMarkAndExplicitUndo(t *testing.T) {
	t.Parallel()
	repo := &storedDocumentFixture{}
	s := New(repo)
	now := time.Date(2026, 11, 11, 9, 30, 0, 0, time.UTC)
	input := CreatineDayWrite{RequestID: structureFixtureID(100),
		Document: CreatineDayDocument{Version: 1, Date: "2026-11-11", TakenAt: &now}}
	result, err := s.ReplaceCreatine(t.Context(), "owner", "2026-11-11", input)
	if err != nil || result.Document.TakenAt == nil {
		t.Fatal("mark not saved", err)
	}
	input.RequestID = structureFixtureID(101)
	input.ExpectedRevision = result.Revision
	input.Document.TakenAt = nil
	result, err = s.ReplaceCreatine(t.Context(), "owner", "2026-11-11", input)
	if err != nil || result.Document.TakenAt != nil {
		t.Fatal("undo not saved", err)
	}
	data, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(data), `"takenAt":null`) {
		t.Fatal("explicit undo missing from response", err)
	}
	input.Document.Date = "2026-11-12"
	if _, err := s.ReplaceCreatine(t.Context(), "owner", "2026-11-11", input); err == nil {
		t.Fatal("foreign day accepted")
	}
	if _, err := s.GetCreatine(t.Context(), "owner", "2026-02-30"); err == nil {
		t.Fatal("invalid date accepted")
	}
}

func TestNewResourcesPreserveFutureStoredDocuments(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"templates", "creatine"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			payload := []byte(`{"revision":8,"document":{"version":2,"privateField":"keep"}}`)
			repo := &storedDocumentFixture{resource: Resource{Revision: 8, Payload: payload}}
			s := New(repo)
			var err error
			if kind == "templates" {
				_, err = s.ReplaceSavedTemplates(t.Context(), "owner", SavedTrainingTemplatesWrite{
					RequestID: structureFixtureID(100), ExpectedRevision: 8, Document: savedTemplatesFixture(),
				})
			} else {
				_, err = s.ReplaceCreatine(t.Context(), "owner", "2026-11-11", CreatineDayWrite{
					RequestID: structureFixtureID(100), ExpectedRevision: 8,
					Document: CreatineDayDocument{Version: 1, Date: "2026-11-11"},
				})
			}
			if err == nil || string(repo.resource.Payload) != string(payload) {
				t.Fatal("future data overwritten", err)
			}
		})
	}
}
