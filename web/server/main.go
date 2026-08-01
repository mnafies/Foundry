package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/status"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/workplan"
)

type dashboard struct {
	GeneratedAt time.Time                 `json:"generated_at"`
	Root        string                    `json:"root"`
	Runtime     runtime.ValidationReport  `json:"runtime"`
	Status      *status.Status            `json:"status,omitempty"`
	Context     string                    `json:"context,omitempty"`
	Memory      map[string][]memory.Entry `json:"memory"`
	Goals       []goal.Goal               `json:"goals"`
	Tasks       []task.Task               `json:"tasks"`
	Agents      []agent.Agent             `json:"agents"`
	Runs        []run.Run                 `json:"runs"`
	Deliveries  []delivery.Delivery       `json:"deliveries"`
	Errors      []string                  `json:"errors,omitempty"`
}

func main() {
	root, err := projectRoot()
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "root": root})
	})
	mux.HandleFunc("/api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		data := buildDashboard(r.Context(), root)
		code := http.StatusOK
		if data.Status == nil {
			code = http.StatusServiceUnavailable
		}
		writeJSON(w, code, data)
	})
	mux.HandleFunc("/api/actions/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		action := strings.TrimPrefix(r.URL.Path, "/api/actions/")
		if action == "" {
			writeError(w, http.StatusNotFound, "missing action")
			return
		}
		result, err := runAction(r.Context(), root, action, r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": result})
	})

	mux.Handle("/", spaFileServer(os.DirFS(staticDir())))

	addr := ":" + env("PORT", "8080")
	server := &http.Server{
		Addr:              addr,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("foundry web listening on http://0.0.0.0%s for %s", addr, root)
	log.Fatal(server.ListenAndServe())
}

func buildDashboard(ctx context.Context, root string) dashboard {
	report := runtime.ValidateRuntime(root)
	data := dashboard{
		GeneratedAt: time.Now().UTC(),
		Root:        root,
		Runtime:     report,
		Memory:      map[string][]memory.Entry{},
		Goals:       []goal.Goal{},
		Tasks:       []task.Task{},
		Agents:      []agent.Agent{},
		Runs:        []run.Run{},
		Deliveries:  []delivery.Delivery{},
	}

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		data.Errors = append(data.Errors, err.Error())
		return data
	}

	statusCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	s := status.Build(statusCtx, rt, report, status.Options{
		Providers:    disabledProviderChecks(),
		Orchestrator: disabledToolCheck{name: "ORCH"},
	})
	data.Status = &s
	data.Context = rt.Context

	if entries, err := rt.Memory.LoadAll(); err == nil {
		for category, list := range entries {
			data.Memory[string(category)] = list
		}
	} else {
		data.Errors = append(data.Errors, "memory: "+err.Error())
	}

	loadGoals(root, &data)
	loadTasks(root, &data)
	loadAgents(root, &data)
	loadRuns(root, &data)
	loadDeliveries(root, &data)

	return data
}

func loadGoals(root string, data *dashboard) {
	service := goal.NewService(root, goal.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		data.Errors = append(data.Errors, "goals: "+err.Error())
		return
	}
	if !initialized {
		return
	}
	goals, err := service.List(goal.Filter{})
	if err != nil {
		data.Errors = append(data.Errors, "goals: "+err.Error())
		return
	}
	data.Goals = goals
}

func loadTasks(root string, data *dashboard) {
	service := task.NewService(root, task.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		data.Errors = append(data.Errors, "tasks: "+err.Error())
		return
	}
	if !initialized {
		return
	}
	tasks, err := service.List(task.Filter{})
	if err != nil {
		data.Errors = append(data.Errors, "tasks: "+err.Error())
		return
	}
	data.Tasks = tasks
}

func loadAgents(root string, data *dashboard) {
	service := organization.NewService(root, organization.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		data.Errors = append(data.Errors, "organization: "+err.Error())
		return
	}
	if !initialized {
		return
	}
	snapshot, err := service.Load()
	if err != nil {
		data.Errors = append(data.Errors, "organization: "+err.Error())
		return
	}
	data.Agents = snapshot.Agents
}

func loadRuns(root string, data *dashboard) {
	service := run.NewService(root, run.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		data.Errors = append(data.Errors, "runs: "+err.Error())
		return
	}
	if !initialized {
		return
	}
	runs, err := service.List(run.ListFilter{})
	if err != nil {
		data.Errors = append(data.Errors, "runs: "+err.Error())
		return
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].CreatedAt.After(runs[j].CreatedAt) })
	data.Runs = runs
}

func loadDeliveries(root string, data *dashboard) {
	service := delivery.NewService(root, delivery.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		data.Errors = append(data.Errors, "deliveries: "+err.Error())
		return
	}
	if !initialized {
		return
	}
	deliveries, err := service.List(delivery.ListFilter{})
	if err != nil {
		data.Errors = append(data.Errors, "deliveries: "+err.Error())
		return
	}
	sort.SliceStable(deliveries, func(i, j int) bool {
		return deliveries[i].CreatedAt.After(deliveries[j].CreatedAt)
	})
	data.Deliveries = deliveries
}

type actionRequest struct {
	Reference string `json:"reference"`

	Title       string `json:"title"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	Goal        string `json:"goal"`
	Type        string `json:"type"`
	Department  string `json:"department"`
	Labels      string `json:"labels"`

	Agent       string `json:"agent"`
	Agents      string `json:"agents"`
	Reviewer    string `json:"reviewer"`
	CompletedBy string `json:"completed_by"`

	Summary  string `json:"summary"`
	Reason   string `json:"reason"`
	Evidence string `json:"evidence"`
	Accept   bool   `json:"accept"`
	Approve  bool   `json:"approve"`
	Force    bool   `json:"force"`
	Replace  bool   `json:"replace"`
	All      bool   `json:"all"`

	SuccessCriteria    string `json:"success_criteria"`
	AcceptanceCriteria string `json:"acceptance_criteria"`

	Name             string `json:"name"`
	Role             string `json:"role"`
	Provider         string `json:"provider"`
	Mission          string `json:"mission"`
	ReportsTo        string `json:"reports_to"`
	ReassignTo       string `json:"reassign_to"`
	DefaultProvider  string `json:"default_provider"`
	WithCTO          bool   `json:"with_cto"`
	Inactive         bool   `json:"inactive"`
	AllowUnavailable bool   `json:"allow_unavailable"`
	MaxAgents        int    `json:"max_agents"`

	Sprint int `json:"sprint"`

	Plan              string `json:"plan"`
	Strategy          string `json:"strategy"`
	IncludeUnassigned bool   `json:"include_unassigned"`
	IncludeBlocked    bool   `json:"include_blocked"`
	RequireOrch       bool   `json:"require_orch"`

	BaseBranch     string `json:"base_branch"`
	TargetBranch   string `json:"target_branch"`
	Message        string `json:"message"`
	TimeoutMinutes int    `json:"timeout_minutes"`
	NoWorktree     bool   `json:"no_worktree"`
	ExpectChanges  bool   `json:"expect_changes"`
	AllowNoChanges bool   `json:"allow_no_changes"`
	DeleteBranch   bool   `json:"delete_branch"`

	RefreshEvidence bool   `json:"refresh_evidence"`
	AdoptExisting   bool   `json:"adopt_existing"`
	RecordTest      string `json:"record_test"`
	RecordCheck     string `json:"record_check"`
	CleanupWorktree bool   `json:"cleanup_worktree"`

	Category string `json:"category"`
	Content  string `json:"content"`
	Source   string `json:"source"`
}

func runAction(ctx context.Context, root, action string, bodyReader io.Reader) (any, error) {
	var req actionRequest
	if err := json.NewDecoder(bodyReader).Decode(&req); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	switch action {
	case "memory.add":
		rt, err := runtime.Open(root, runtime.LoadOptions{})
		if err != nil {
			return nil, err
		}
		category, err := memory.ParseCategory(req.Category)
		if err != nil {
			return nil, err
		}
		return rt.Memory.Add(category, memory.Input{
			Title: req.Title, Content: req.Content, Tags: list(req.Labels), Source: req.Source,
		})

	case "goal.create":
		return goal.NewService(root, goal.Options{}).Create(goal.CreateOptions{
			Title: req.Title, Slug: req.Slug, Description: req.Description, Priority: req.Priority,
			Milestone: req.Plan, Sprint: req.Sprint, SuccessCriteria: list(req.SuccessCriteria), Labels: list(req.Labels),
		})
	case "goal.update":
		return goal.NewService(root, goal.Options{}).Update(req.Reference, goal.UpdateOptions{
			Title: strPtr(req.Title), Description: strPtr(req.Description), Priority: strPtr(req.Priority),
			Status: strPtr(req.Status), AddSuccessCriteria: list(req.SuccessCriteria), AddLabels: list(req.Labels),
		})
	case "goal.close":
		return goal.NewService(root, goal.Options{}).Close(req.Reference, goal.CloseOptions{
			Status: goal.Status(req.Status), Reason: req.Reason, Force: req.Force,
		}, unfinishedTasks(root))

	case "task.create":
		return task.NewService(root, task.Options{}).Create(task.CreateOptions{
			Title: req.Title, Slug: req.Slug, Goal: req.Goal, Description: req.Description, Type: req.Type,
			Status: req.Status, Priority: req.Priority, Department: req.Department, Assignees: list(req.Agents),
			AcceptanceCriteria: list(req.AcceptanceCriteria), Reviewer: req.Reviewer, Labels: list(req.Labels),
			Provider: req.Provider,
		})
	case "task.update":
		return task.NewService(root, task.Options{}).Update(req.Reference, task.UpdateOptions{
			Title: strPtr(req.Title), Description: strPtr(req.Description), Type: strPtr(req.Type),
			Priority: strPtr(req.Priority), Status: strPtr(req.Status), Department: strPtr(req.Department),
			AddAcceptanceCriteria: list(req.AcceptanceCriteria), AddLabels: list(req.Labels), Reviewer: strPtr(req.Reviewer),
			Provider: strPtr(req.Provider),
		})
	case "task.assign":
		return task.NewService(root, task.Options{}).Assign(req.Reference, task.AssignOptions{
			Agents: list(firstNonEmpty(req.Agents, req.Agent)), Replace: req.Replace, Reviewer: req.Reviewer,
		})
	case "task.unassign":
		return task.NewService(root, task.Options{}).Unassign(req.Reference, task.UnassignOptions{
			Agent: req.Agent, All: req.All, Force: req.Force,
		})
	case "task.start":
		return task.NewService(root, task.Options{}).Start(req.Reference, task.StartOptions{Agent: req.Agent, Force: req.Force})
	case "task.block":
		return task.NewService(root, task.Options{}).Block(req.Reference, task.BlockOptions{Reason: req.Reason})
	case "task.unblock":
		return task.NewService(root, task.Options{}).Unblock(req.Reference, task.UnblockOptions{Status: task.Status(req.Status)})
	case "task.complete":
		return task.NewService(root, task.Options{}).Complete(req.Reference, task.CompleteOptions{
			Summary: req.Summary, Evidence: list(req.Evidence), CompletedBy: req.CompletedBy, Accept: req.Accept, Force: req.Force,
		})
	case "task.cancel":
		return task.NewService(root, task.Options{}).Cancel(req.Reference, task.CancelOptions{Reason: req.Reason, Force: req.Force})
	case "task.review.request":
		return task.NewService(root, task.Options{}).RequestReview(req.Reference)
	case "task.review.approve":
		return task.NewService(root, task.Options{}).ApproveReview(req.Reference, task.ApproveReviewOptions{Reviewer: req.Reviewer, Summary: req.Summary})
	case "task.review.reject":
		return task.NewService(root, task.Options{}).RejectReview(req.Reference, task.RejectReviewOptions{Reviewer: req.Reviewer, Reason: req.Reason})

	case "organization.init":
		return organization.NewService(root, organization.Options{}).Init(ctx, organization.InitOptions{
			Name: req.Name, Mission: req.Mission, DefaultProvider: req.DefaultProvider, MaxAgents: req.MaxAgents,
			WithCTO: req.WithCTO, CTOProvider: req.Provider, Force: req.Force,
		})
	case "organization.hire":
		return organization.NewService(root, organization.Options{}).Hire(ctx, organization.HireOptions{
			Role: req.Role, Name: req.Name, Slug: req.Slug, Provider: req.Provider, Department: req.Department,
			ReportsTo: req.ReportsTo, Mission: req.Mission, Capabilities: list(req.SuccessCriteria),
			Responsibilities: list(req.AcceptanceCriteria), AllowUnavailable: req.AllowUnavailable, Inactive: req.Inactive,
		})
	case "organization.update":
		return organization.NewService(root, organization.Options{}).Update(ctx, req.Reference, organization.UpdateOptions{
			Name: strPtr(req.Name), Provider: strPtr(req.Provider), Department: strPtr(req.Department),
			ReportsTo: strPtr(req.ReportsTo), Mission: strPtr(req.Mission), Status: strPtr(req.Status),
			AddCapabilities: list(req.SuccessCriteria), AddResponsibilities: list(req.AcceptanceCriteria),
			AllowUnavailable: req.AllowUnavailable,
		})
	case "organization.terminate":
		return organization.NewService(root, organization.Options{}).Terminate(ctx, req.Reference, organization.TerminateOptions{
			Reason: req.Reason, ReassignTo: req.ReassignTo, Force: req.Force,
		})

	case "plan.create":
		includeUnassigned := req.IncludeUnassigned
		includeBlocked := req.IncludeBlocked
		return workplan.NewService(root, workplan.Options{}).Create(ctx, workplan.CreateOptions{
			Goal: req.Goal, Name: req.Name, Strategy: req.Strategy, IncludeUnassigned: &includeUnassigned,
			IncludeBlocked: &includeBlocked, RequireOrch: req.RequireOrch,
		})

	case "run.prepare":
		return run.NewService(root, run.Options{}).Prepare(ctx, req.Reference, run.PrepareOptions{
			Plan: req.Plan, Agent: req.Agent, Provider: req.Provider, BaseBranch: req.BaseBranch,
			Timeout: minutes(req.TimeoutMinutes), NoWorktree: req.NoWorktree, ExpectChanges: req.ExpectChanges,
			AllowNoChanges: req.AllowNoChanges,
		})
	case "run.start":
		return run.NewService(root, run.Options{}).Start(ctx, req.Reference, run.StartOptions{
			Approve: req.Approve, Foreground: true, Timeout: minutes(req.TimeoutMinutes),
		})
	case "run.cleanup":
		return run.NewService(root, run.Options{}).Cleanup(ctx, req.Reference, run.CleanupOptions{
			Approve: req.Approve, DeleteBranch: req.DeleteBranch, Force: req.Force,
		})

	case "delivery.prepare":
		return delivery.NewService(root, delivery.Options{}).Prepare(ctx, req.Reference, delivery.PrepareOptions{
			TargetBranch: req.TargetBranch, Reviewer: req.Reviewer, RefreshEvidence: req.RefreshEvidence,
			AdoptExisting: req.AdoptExisting,
		})
	case "delivery.submit":
		return delivery.NewService(root, delivery.Options{}).Submit(ctx, req.Reference, delivery.SubmitOptions{
			Approve: req.Approve, Summary: req.Summary, Reviewer: req.Reviewer,
		})
	case "delivery.approve":
		return delivery.NewService(root, delivery.Options{}).Approve(ctx, req.Reference, delivery.ApproveOptions{
			Reviewer: req.Reviewer, Summary: req.Summary, Approve: req.Approve,
		})
	case "delivery.reject":
		return delivery.NewService(root, delivery.Options{}).Reject(ctx, req.Reference, delivery.RejectOptions{
			Reviewer: req.Reviewer, Summary: firstNonEmpty(req.Summary, req.Reason), Approve: req.Approve,
		})
	case "delivery.integrate":
		return delivery.NewService(root, delivery.Options{}).Integrate(ctx, req.Reference, delivery.IntegrateOptions{
			Approve: req.Approve, Strategy: req.Strategy, Message: req.Message, TargetBranch: req.TargetBranch,
		})
	case "delivery.verify":
		return delivery.NewService(root, delivery.Options{}).Verify(ctx, req.Reference, delivery.VerifyOptions{
			RefreshEvidence: req.RefreshEvidence, RecordTest: req.RecordTest, RecordCheck: req.RecordCheck, Approve: req.Approve,
		})
	case "delivery.complete":
		return delivery.NewService(root, delivery.Options{}).Complete(ctx, req.Reference, delivery.CompleteOptions{
			Approve: req.Approve, Accept: req.Accept, CompletedBy: req.CompletedBy, Summary: req.Summary, Evidence: list(req.Evidence),
		})
	case "delivery.cleanup":
		return delivery.NewService(root, delivery.Options{}).Cleanup(ctx, req.Reference, delivery.CleanupOptions{
			Approve: req.Approve, DeleteBranch: req.DeleteBranch, Force: req.Force,
		})
	case "delivery.abort":
		return delivery.NewService(root, delivery.Options{}).Abort(ctx, req.Reference, delivery.AbortOptions{
			Approve: req.Approve, Reason: req.Reason, CleanupWorktree: req.CleanupWorktree,
		})
	default:
		return nil, fmt.Errorf("unknown action %q", action)
	}
}

func unfinishedTasks(root string) func(goalID string) (int, error) {
	return func(goalID string) (int, error) {
		tasks, err := task.NewService(root, task.Options{}).List(task.Filter{Goal: goalID})
		if err != nil {
			return 0, err
		}
		count := 0
		for _, t := range tasks {
			if t.Status != task.StatusCompleted && t.Status != task.StatusCancelled && t.Status != task.StatusArchived {
				count++
			}
		}
		return count, nil
	}
}

func strPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func list(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == '\n'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func minutes(value int) time.Duration {
	if value <= 0 {
		return 0
	}
	return time.Duration(value) * time.Minute
}

func spaFileServer(static fs.FS) http.Handler {
	files := http.FileServer(http.FS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			files.ServeHTTP(w, r)
			return
		}
		path := filepath.Clean(r.URL.Path)
		if _, err := fs.Stat(static, path[1:]); err == nil {
			files.ServeHTTP(w, r)
			return
		}
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
}

func projectRoot() (string, error) {
	root := env("FOUNDRY_ROOT", "")
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		root = wd
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("FOUNDRY_ROOT must be a directory: %s", abs)
	}
	return abs, nil
}

func writeJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, map[string]any{"ok": false, "error": message})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func staticDir() string {
	return env("FOUNDRY_WEB_STATIC", "web/static")
}

type disabledToolCheck struct {
	name string
}

func (d disabledToolCheck) Name() string                    { return d.name }
func (d disabledToolCheck) Category() doctor.Category       { return doctor.CategoryProviders }
func (d disabledToolCheck) Requirement() doctor.Requirement { return doctor.Optional }
func (d disabledToolCheck) Check(context.Context) doctor.Result {
	return doctor.Result{Name: d.name, Found: false, Err: errors.New("disabled in web dashboard")}
}

func disabledProviderChecks() []doctor.Checker {
	return []doctor.Checker{
		disabledToolCheck{name: "Claude Code"},
		disabledToolCheck{name: "Codex"},
		disabledToolCheck{name: "Gemini"},
	}
}
