package service

import (
	"context"
	"time"
)

type CreatineDayDocument struct {
	Version int        `json:"version"`
	Date    string     `json:"date"`
	TakenAt *time.Time `json:"takenAt"`
}

type CreatineDayRecord struct {
	Revision int64               `json:"revision"`
	Document CreatineDayDocument `json:"document"`
}

type CreatineDayWrite struct {
	ExpectedRevision int64               `json:"expectedRevision"`
	RequestID        string              `json:"requestID"`
	Document         CreatineDayDocument `json:"document"`
}

func (s *Service) GetCreatine(ctx context.Context, owner, date string) (CreatineDayRecord, error) {
	record := CreatineDayRecord{Document: CreatineDayDocument{Version: 1, Date: date}}
	if err := record.Document.validate(date); err != nil {
		return record, err
	}
	if err := s.read(ctx, owner, "creatine/"+date, &record); err != nil {
		return CreatineDayRecord{}, err
	}
	return record, invalidStoredStructure(record.Document.validate(date))
}

func (s *Service) ReplaceCreatine(
	ctx context.Context,
	owner, date string,
	input CreatineDayWrite,
) (CreatineDayRecord, error) {
	if err := input.Document.validate(date); err != nil {
		return CreatineDayRecord{}, err
	}
	return change(ctx, s, resourceChange[CreatineDayRecord]{
		Owner: owner, Key: "creatine/" + date, RequestID: input.RequestID,
		ExpectedRevision: input.ExpectedRevision, Request: input,
		Initial: CreatineDayRecord{Document: CreatineDayDocument{Version: 1, Date: date}},
		Transform: func(value *CreatineDayRecord) error {
			if err := invalidStoredStructure(value.Document.validate(date)); err != nil {
				return err
			}
			value.Document = input.Document
			return nil
		},
	})
}

func (document CreatineDayDocument) validate(date string) error {
	if document.Version > 1 {
		return &Error{Code: "upgrade_required", Message: "update the app to preserve creatine records"}
	}
	if document.Version != 1 || document.Date != date {
		return invalid("creatine record requires version 1 and the requested date")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return invalid("date must be YYYY-MM-DD")
	}
	return nil
}
