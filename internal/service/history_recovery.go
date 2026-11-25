package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

type HistoryRecoveryRecord struct {
	Session WorkoutSession `json:"session"`
	Version string         `json:"version"`
}

type HistoryRecoveryWrite struct {
	RequestID       string         `json:"requestID"`
	ExpectedVersion string         `json:"expectedVersion"`
	Session         WorkoutSession `json:"session"`
}

func (s *Service) GetHistoryRecovery(ctx context.Context, owner, sessionID string) (HistoryRecoveryRecord, error) {
	if strings.TrimSpace(owner) == "" {
		return HistoryRecoveryRecord{}, &Error{Code: "unauthorized", Message: "authenticated owner is required"}
	}
	if !validUUID(sessionID) {
		return HistoryRecoveryRecord{}, invalid("sessionID must be a UUID")
	}
	record, err := s.repository.GetHistoryRecovery(ctx, owner, strings.ToLower(sessionID))
	if err != nil {
		return HistoryRecoveryRecord{}, err
	}
	if err := invalidStoredStructure(validateSessionStructure(record.Session)); err != nil {
		return HistoryRecoveryRecord{}, err
	}
	return record, nil
}

func (s *Service) RecoverHistory(
	ctx context.Context,
	owner, sessionID string,
	input HistoryRecoveryWrite,
) (HistoryRecoveryRecord, error) {
	if strings.TrimSpace(owner) == "" {
		return HistoryRecoveryRecord{}, &Error{Code: "unauthorized", Message: "authenticated owner is required"}
	}
	if !strings.EqualFold(sessionID, input.Session.ID) || !validUUID(input.RequestID) {
		return HistoryRecoveryRecord{}, invalid("invalid recovery request or session identity")
	}
	version, err := hex.DecodeString(input.ExpectedVersion)
	if err != nil || len(version) != sha256.Size {
		return HistoryRecoveryRecord{}, invalid("expectedVersion must be the version returned by the recovery endpoint")
	}
	if err := validateSession(input.Session, true); err != nil {
		return HistoryRecoveryRecord{}, err
	}
	input.ExpectedVersion = strings.ToLower(input.ExpectedVersion)
	return s.repository.RecoverHistory(ctx, owner, input)
}
