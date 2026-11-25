//go:build integration

package storage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"podhod/server/internal/httpapi"
	"podhod/server/internal/service"
)

func TestHistoryRecoveryPreservesBothCopiesAndRejectsStaleWrites(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s, repo := databaseServiceAndStore(t)
	original := activeSession()
	finishedAt := original.StartedAt.Add(time.Minute)
	original.FinishedAt = &finishedAt
	if _, err := s.AppendHistory(ctx, "owner", service.HistoryWrite{RequestID: requestID(20), Session: original}); err != nil {
		t.Fatal(err)
	}
	path := "/v1/history/" + original.ID + "/recovery"
	verified := func(_ context.Context, token string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		owner := "owner"
		scopes := []string{"workout:read", "workout:write"}
		if token == "reader" {
			scopes = []string{"workout:read"}
		}
		if token == "other" {
			owner = "other"
		}
		return &sdkauth.TokenInfo{UserID: owner, Scopes: scopes, Expiration: time.Now().Add(time.Minute)}, nil
	}
	handler := sdkauth.RequireBearerToken(verified, nil)(httpapi.New(s))
	send := func(method, token string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, bytes.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	response := send(http.MethodGet, "reader", nil)
	var baseline service.HistoryRecoveryRecord
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &baseline) != nil {
		t.Fatalf("failed to read server copy: %d %s", response.Code, response.Body.String())
	}
	change := service.HistoryRecoveryWrite{RequestID: requestID(21), ExpectedVersion: baseline.Version, Session: baseline.Session}
	change.Session.Title = "Восстановлено с телефона"
	change.Session.Exercises[0].Sets[0].Weight = "65"
	body, err := json.Marshal(change)
	if err != nil {
		t.Fatal(err)
	}
	if response := send(http.MethodPut, "reader", body); response.Code != http.StatusForbidden {
		t.Fatalf("read scope can recover history: %d", response.Code)
	}
	if response := send(http.MethodPut, "other", body); response.Code != http.StatusNotFound {
		t.Fatalf("foreign owner can recover history: %d", response.Code)
	}
	if response := send(http.MethodPut, "owner", body); response.Code != http.StatusOK {
		t.Fatalf("failed to recover workout: %d %s", response.Code, response.Body.String())
	}
	key := "history-recovery/" + original.ID + "/" + change.RequestID
	backup, err := repo.Get(ctx, "owner", key)
	var savedOriginal service.WorkoutSession
	if err != nil || backup.Revision != 1 || json.Unmarshal(backup.Payload, &savedOriginal) != nil {
		t.Fatalf("missing recovery backup: %+v %v", backup, err)
	}
	if !reflect.DeepEqual(savedOriginal, original) {
		t.Fatal("previous server copy changed in backup")
	}
	current, err := s.GetHistoryRecovery(ctx, "owner", original.ID)
	if err != nil || current.Version == baseline.Version || !reflect.DeepEqual(current.Session, change.Session) {
		t.Fatalf("recovery did not install exact workout: %+v %v", current, err)
	}
	next := service.HistoryRecoveryWrite{RequestID: requestID(22), ExpectedVersion: current.Version, Session: current.Session}
	next.Session.Title = "Новая подтверждённая версия"
	if _, err := s.RecoverHistory(ctx, "owner", original.ID, next); err != nil {
		t.Fatal(err)
	}
	replay, err := s.RecoverHistory(ctx, "owner", original.ID, change)
	if err != nil || !reflect.DeepEqual(replay, current) {
		t.Fatalf("retry lost the original receipt: %+v %v", replay, err)
	}
	change.RequestID = requestID(23)
	_, err = s.RecoverHistory(ctx, "owner", original.ID, change)
	var conflict *service.Error
	if !errors.As(err, &conflict) || conflict.Code != "revision_conflict" {
		t.Fatalf("stale recovery was accepted: %v", err)
	}
	history, err := s.ListHistory(ctx, "owner")
	if err != nil || len(history) != 1 || !reflect.DeepEqual(history[0], next.Session) {
		t.Fatalf("stale retry changed visible history: %+v %v", history, err)
	}
}
