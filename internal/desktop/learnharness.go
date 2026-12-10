package desktop

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"gos/internal/storage"
)

var exerciseID = regexp.MustCompile(`^[a-f0-9]{64}$`)

var exerciseClient = &http.Client{
	Timeout:   3 * time.Second,
	Transport: &http.Transport{}, // Do not use proxy environment variables.
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type exerciseLink struct {
	port  string
	token string
}

type Exercise struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	Statement   string `json:"statement"`
	StarterCode string `json:"starterCode"`
	Closed      bool   `json:"closed"`
}

type ExerciseDraft struct {
	Exercise
	Code     string `json:"code"`
	Baseline string `json:"baseline"`
	Thinking string `json:"thinking"`
}

type exerciseAttempt struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Thinking string `json:"thinking"`
}

type exerciseRecord struct {
	ExerciseDraft
	Pending           *exerciseAttempt `json:"pending,omitempty"`
	PendingConnection string           `json:"pendingConnection,omitempty"`
}

func (a *App) QueueLearnHarness(args []string) {
	if len(args) != 3 || args[0] != "--learnharness" || !exerciseID.MatchString(args[2]) {
		return
	}
	port, err := strconv.Atoi(args[1])
	if err != nil || port < 1 || port > 65535 {
		return
	}
	a.mu.Lock()
	a.exerciseLaunch = exerciseLink{port: strconv.Itoa(port), token: args[2]}
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		wruntime.WindowUnminimise(ctx)
		wruntime.Show(ctx)
		wruntime.EventsEmit(ctx, "learnharness:open")
	}
}

func (l exerciseLink) request(method string, input []byte, output any) error {
	if l.token == "" {
		return errors.New("open the exercise again from LearnHarness to reconnect")
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+l.port+"/exercise", bytes.NewReader(input))
	if err != nil {
		return errors.New("invalid LearnHarness connection")
	}
	req.Header.Set("Authorization", "Bearer "+l.token)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := exerciseClient.Do(req)
	if err != nil {
		return errors.New("LearnHarness is not responding; your draft is saved")
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 512*1024))
	if res.StatusCode != http.StatusOK {
		var body struct{ Error string }
		if decoder.Decode(&body) == nil && body.Error != "" {
			return errors.New(body.Error)
		}
		return errors.New("LearnHarness did not accept the request")
	}
	return decoder.Decode(output)
}

func (a *App) TakeLearnHarness() (*ExerciseDraft, error) {
	a.mu.Lock()
	link := a.exerciseLaunch
	a.exerciseLaunch = exerciseLink{}
	a.mu.Unlock()
	if link.token == "" {
		return nil, nil
	}
	if !a.GetSettings().LearnHarness {
		return nil, errors.New("enable LearnHarness integration in Go's Settings, then reopen the exercise")
	}
	var ex Exercise
	if err := link.request(http.MethodGet, nil, &ex); err != nil {
		return nil, err
	}
	if !exerciseID.MatchString(ex.ID) || (ex.Mode != "lesson" && ex.Mode != "practice") || ex.Statement == "" {
		return nil, errors.New("invalid LearnHarness exercise")
	}
	a.exerciseMu.Lock()
	defer a.exerciseMu.Unlock()
	var record exerciseRecord
	ok, err := storage.ReadJSON(a.exercisePath(ex.ID), &record)
	if err != nil {
		return nil, err
	}
	if !ok {
		record.Code, record.Baseline = ex.StarterCode, ex.StarterCode
	}
	record.Exercise = ex
	if err := storage.WriteJSON(a.exercisePath(ex.ID), record); err != nil {
		return nil, err
	}
	a.exerciseLinks[ex.ID] = link
	return &record.ExerciseDraft, nil
}

func (a *App) exercisePath(id string) string { return filepath.Join(a.exerciseDir, id+".json") }

func (a *App) readExercise(id string) (exerciseRecord, error) {
	var record exerciseRecord
	if !exerciseID.MatchString(id) {
		return record, errors.New("invalid exercise ID")
	}
	ok, err := storage.ReadJSON(a.exercisePath(id), &record)
	if err == nil && !ok {
		err = errors.New("exercise not found")
	}
	return record, err
}

func (a *App) ReadExercise(id string) (ExerciseDraft, error) {
	a.exerciseMu.Lock()
	defer a.exerciseMu.Unlock()
	record, err := a.readExercise(id)
	return record.ExerciseDraft, err
}

func (a *App) SaveExercise(id, code string) error {
	a.exerciseMu.Lock()
	defer a.exerciseMu.Unlock()
	record, err := a.readExercise(id)
	if err != nil {
		return err
	}
	record.Code = code
	return storage.WriteJSON(a.exercisePath(id), record)
}

func (a *App) DiscardExercise(id string) (ExerciseDraft, error) {
	a.exerciseMu.Lock()
	defer a.exerciseMu.Unlock()
	record, err := a.readExercise(id)
	if err != nil {
		return ExerciseDraft{}, err
	}
	record.Code, record.Thinking = record.Baseline, ""
	return record.ExerciseDraft, storage.WriteJSON(a.exercisePath(id), record)
}

func (a *App) SubmitExercise(id, code, thinking string) (string, error) {
	if !a.GetSettings().LearnHarness {
		return "", errors.New("LearnHarness integration is disabled in Settings")
	}
	if !exerciseID.MatchString(id) || strings.TrimSpace(code) == "" || len(code) > 65536 || len(thinking) > 8192 {
		return "", errors.New("enter some code and keep the submission within the size limit")
	}
	a.exerciseMu.Lock()
	record, err := a.readExercise(id)
	link := a.exerciseLinks[id]
	if err == nil && link.token == "" {
		err = errors.New("open the exercise again from LearnHarness to reconnect")
	}
	if err == nil && record.Closed && record.Pending == nil {
		err = errors.New("this exercise no longer accepts deliveries")
	}
	digest := sha256.Sum256([]byte(link.token))
	connection := hex.EncodeToString(digest[:])
	if err == nil && record.Pending != nil && record.PendingConnection != connection {
		err = errors.New("previous delivery was not confirmed before LearnHarness restarted; check its transcript")
	}
	if err == nil && record.Pending == nil {
		var random [16]byte
		_, _ = rand.Read(random[:]) // crypto/rand.Read fills the buffer or terminates the process.
		record.Pending = &exerciseAttempt{ID: hex.EncodeToString(random[:]), Code: code, Thinking: thinking}
		record.PendingConnection = connection
		record.Code, record.Thinking = code, thinking
		err = storage.WriteJSON(a.exercisePath(id), record)
	}
	a.exerciseMu.Unlock()
	if err != nil {
		return "", err
	}
	attempt := *record.Pending
	body, err := json.Marshal(attempt)
	if err != nil {
		return "", err
	}
	for deadline := time.Now().Add(16 * time.Second); time.Now().Before(deadline); time.Sleep(350 * time.Millisecond) {
		if !a.GetSettings().LearnHarness {
			return "", errors.New("integration disabled; the delivery status is pending")
		}
		var response struct{ Status string }
		if err := link.request(http.MethodPost, body, &response); err != nil {
			return "", err
		}
		switch response.Status {
		case "saved", "refused", "uncertain":
			return a.finishExercise(id, attempt, response.Status)
		case "waiting", "processing":
		default:
			return "", errors.New("invalid delivery status")
		}
	}
	return "", errors.New("LearnHarness has not confirmed delivery; retry to check the same attempt")
}

func (a *App) finishExercise(id string, attempt exerciseAttempt, status string) (string, error) {
	a.exerciseMu.Lock()
	defer a.exerciseMu.Unlock()
	record, err := a.readExercise(id)
	if err != nil || record.Pending == nil || record.Pending.ID != attempt.ID {
		return status, err
	}
	if status == "saved" {
		record.Baseline = attempt.Code
		record.Closed = record.Mode == "lesson"
	}
	if status == "uncertain" {
		record.Closed = true
	}
	record.Pending = nil
	record.PendingConnection = ""
	return status, storage.WriteJSON(a.exercisePath(id), record)
}
