package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"podhod/server/internal/service"
)

func (p *Postgres) GetHistoryRecovery(ctx context.Context, owner, sessionID string) (service.HistoryRecoveryRecord, error) {
	return readHistoryRecovery(p.pool.QueryRow(ctx,
		"SELECT payload FROM workout_history WHERE owner=$1 AND session_id=$2",
		owner,
		sessionID,
	))
}

func (p *Postgres) RecoverHistory(
	ctx context.Context,
	owner string,
	input service.HistoryRecoveryWrite,
) (service.HistoryRecoveryRecord, error) {
	var result service.HistoryRecoveryRecord
	sessionID := strings.ToLower(input.Session.ID)
	requestID := strings.ToLower(input.RequestID)
	request, err := json.Marshal(input)
	if err != nil {
		return result, fmt.Errorf("encode history recovery request: %w", err)
	}
	key := "history-recovery/" + sessionID + "/" + requestID
	digest := sha256.Sum256(append([]byte("history-recovery/"), request...))
	hash := hex.EncodeToString(digest[:])
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("begin history recovery: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", owner); err != nil {
		return result, fmt.Errorf("lock owner for history recovery: %w", err)
	}
	var priorHash string
	var priorResult []byte
	err = tx.QueryRow(ctx,
		"SELECT request_hash,result FROM training_requests WHERE owner=$1 AND request_id=$2",
		owner,
		requestID,
	).Scan(&priorHash, &priorResult)
	if err == nil {
		if priorHash != hash {
			return result, &service.Error{Code: "idempotency_conflict", Message: "requestID was already used for another command"}
		}
		if err := json.Unmarshal(priorResult, &result); err != nil {
			return result, fmt.Errorf("decode history recovery receipt: %w", err)
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, fmt.Errorf("read history recovery receipt: %w", err)
	}
	current, err := readHistoryRecovery(tx.QueryRow(ctx,
		"SELECT payload FROM workout_history WHERE owner=$1 AND session_id=$2",
		owner,
		sessionID,
	))
	if err != nil {
		return result, err
	}
	if current.Version != input.ExpectedVersion {
		return result, &service.Error{Code: "revision_conflict", Message: "workout changed; review the current server copy"}
	}
	if current.Session.Location != input.Session.Location {
		return result, &service.Error{Code: "upgrade_required", Message: "workout location must be preserved"}
	}
	if current.Session.StructureVersion > input.Session.StructureVersion {
		return result, &service.Error{Code: "upgrade_required", Message: "update the app to preserve workout structure"}
	}
	// Copy the original JSONB verbatim, including fields this version of the server may not understand.
	if _, err := tx.Exec(ctx, `INSERT INTO training_resources(owner,resource_key,revision,payload)
 SELECT owner,$3,1,payload FROM workout_history WHERE owner=$1 AND session_id=$2`,
		owner,
		sessionID,
		key,
	); err != nil {
		return result, fmt.Errorf("back up server workout: %w", err)
	}
	payload, err := json.Marshal(input.Session)
	if err != nil {
		return result, fmt.Errorf("encode recovered workout: %w", err)
	}
	result, err = readHistoryRecovery(tx.QueryRow(ctx,
		"UPDATE workout_history SET payload=$3, finished_at=$4 WHERE owner=$1 AND session_id=$2 RETURNING payload",
		owner,
		sessionID,
		payload,
		input.Session.FinishedAt,
	))
	if err != nil {
		return result, err
	}
	receipt, err := json.Marshal(result)
	if err != nil {
		return result, fmt.Errorf("encode history recovery receipt: %w", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO training_requests(owner,request_id,request_hash,result) VALUES($1,$2,$3,$4)",
		owner,
		requestID,
		hash,
		receipt,
	); err != nil {
		return result, fmt.Errorf("write history recovery receipt: %w", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO training_audit(owner,resource_key,request_id,revision) VALUES($1,$2,$3,1)",
		owner,
		key,
		requestID,
	); err != nil {
		return result, fmt.Errorf("audit workout recovery: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("commit history recovery: %w", err)
	}
	return result, nil
}

func readHistoryRecovery(row pgx.Row) (service.HistoryRecoveryRecord, error) {
	var result service.HistoryRecoveryRecord
	var payload []byte
	if err := row.Scan(&payload); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, &service.Error{Code: "not_found", Message: "completed workout not found"}
		}
		return result, fmt.Errorf("read workout for history recovery: %w", err)
	}
	if err := json.Unmarshal(payload, &result.Session); err != nil {
		return result, fmt.Errorf("decode workout for history recovery: %w", err)
	}
	version := sha256.Sum256(payload)
	result.Version = hex.EncodeToString(version[:])
	return result, nil
}
