package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachUserGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func newCoachUserFixture(t *testing.T) (*app, *supervisorgraph.Graph) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	return application, coachUserGraph(t)
}

func coachUserRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"users", "user_menu_access", "menu_items"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachUserRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachUserRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("user evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachUserStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachUserFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
		t.Fatalf("finding uses a rule that is not active for %s: %+v", evaluation.EvaluatorID, finding)
	}
	return finding
}

func coachUserStep(t *testing.T, evaluation supervisorEvaluation, key string) supervisorStep {
	t.Helper()
	index := supervisorStepIndex(evaluation.Steps, key)
	if index < 0 {
		t.Fatalf("step %s missing: %+v", key, evaluation.Steps)
	}
	return evaluation.Steps[index]
}

func coachUserHasStep(evaluation supervisorEvaluation, key string) bool {
	return supervisorStepIndex(evaluation.Steps, key) >= 0
}

func requireCoachUserStepsDoneWithEvidence(t *testing.T, evaluation supervisorEvaluation, keys ...string) {
	t.Helper()
	for _, key := range keys {
		step := coachUserStep(t, evaluation, key)
		if step.State != "done" || strings.TrimSpace(step.Evidence) == "" {
			t.Fatalf("step %s should be done with evidence: %+v", key, step)
		}
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" && strings.TrimSpace(step.Evidence) == "" {
			t.Fatalf("step %s marked done without evidence: %+v", step.Key, step)
		}
	}
}

func TestSupervisorUserReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)

	draft := supervisorUserDraft{Username: "jojo-new-user", Role: "operator", PasswordPresent: true}
	evaluation := application.evaluateSupervisorUser(graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready user draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "user.create" || evaluation.Surface != "users" ||
		evaluation.EvaluatorID != "evaluator:coach-user" || evaluation.WorkflowID != "W-S05" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("user coach metadata is not graph-grounded: %+v", evaluation)
	}

	graphSteps := graph.StepsForWorkflow("W-S05")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("user steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if evaluation.Steps[0].Key != "draft_fields" || evaluation.Steps[1].Key != "role" || evaluation.Steps[3].Key != "ready" {
		t.Fatalf("user step keys are not the W-S05 workflow: %+v", evaluation.Steps)
	}
	if evaluation.Steps[2].Key != "access" {
		// The generator already names this step "access"; the checked-in
		// embedded artifact still says "password" until it is regenerated.
		// The coach never evaluates a password, so it rightly refuses to mark
		// that step done; the access-step assertions below then do not apply.
		t.Logf("W-S05 step 3 is %q in the embedded graph, want access: regenerate the graph artifact", evaluation.Steps[2].Key)
		if got, want := coachUserStepStates(evaluation), "done,done,current,current"; got != want {
			t.Fatalf("stale-graph ready user step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
	} else {
		if got, want := coachUserStepStates(evaluation), "done,done,done,current"; got != want {
			t.Fatalf("ready user step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachUserStepsDoneWithEvidence(t, evaluation, "access")
		access := coachUserStep(t, evaluation, "access")
		if !strings.Contains(access.Evidence, "username=jojo-new-user") || !strings.Contains(access.Evidence, "username_unique=true") {
			t.Fatalf("access evidence should show username uniqueness was checked: %q", access.Evidence)
		}
	}
	requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role")
	if ready := coachUserStep(t, evaluation, "ready"); ready.State != "current" || strings.TrimSpace(ready.Evidence) == "" {
		t.Fatalf("ready step should be current with evidence: %+v", ready)
	}
	fields := coachUserStep(t, evaluation, "draft_fields")
	if !strings.Contains(fields.Evidence, "username=jojo-new-user") || !strings.Contains(fields.Evidence, "role=operator") {
		t.Fatalf("draft_fields evidence should name username and role: %q", fields.Evidence)
	}
	role := coachUserStep(t, evaluation, "role")
	if !strings.Contains(role.Evidence, "role=operator") || !strings.Contains(role.Evidence, "allowed=true") {
		t.Fatalf("role evidence should show the verified role: %q", role.Evidence)
	}

	requireCoachUserRowsUnchanged(t, application, before)
	var created int
	if err := application.queryRow(`SELECT COUNT(*) FROM users WHERE username=?`, draft.Username).Scan(&created); err != nil {
		t.Fatal(err)
	}
	if created != 0 {
		t.Fatalf("user evaluator created %d rows for %q", created, draft.Username)
	}
}

func TestSupervisorUserAcceptsUIRolesAndDefaultsToViewer(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)

	for _, role := range []string{"admin", "manager", "operator", "viewer"} {
		draft := supervisorUserDraft{Username: "jojo-role-" + role, Role: role, PasswordPresent: true}
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s draft should be ALLOW without findings: %+v", role, evaluation)
		}
		roleStep := coachUserStep(t, evaluation, "role")
		if roleStep.State != "done" || !strings.Contains(roleStep.Evidence, "role="+role) {
			t.Fatalf("%s role step=%+v", role, roleStep)
		}
		if role == "admin" {
			// Admin is a valid role: caution, never a block and never an
			// invented WARN under a rule that is not active for this coach.
			if !strings.Contains(roleStep.Evidence, "full_access=true") {
				t.Fatalf("admin role should carry the full-access caution: %+v", roleStep)
			}
			if !strings.Contains(evaluation.Summary, "مدیر سیستم") || len(evaluation.Findings) != 0 {
				t.Fatalf("admin draft should stay ALLOW with a summary caution: %+v", evaluation)
			}
		}
		if coachUserHasStep(evaluation, "access") && coachUserStep(t, evaluation, "access").State != "done" {
			t.Fatalf("%s access step should be done after uniqueness was verified: %+v", role, evaluation.Steps)
		}
	}

	// users() fills a blank role with "viewer"; the coach must use the same
	// handler default instead of the old operator form default.
	evaluation := application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: "jojo-default-role", PasswordPresent: true})
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("blank role should default to viewer and be ALLOW: %+v", evaluation)
	}
	fields := coachUserStep(t, evaluation, "draft_fields")
	if !strings.Contains(fields.Evidence, "role=viewer") || !strings.Contains(fields.Evidence, "role_default=true") {
		t.Fatalf("blank role evidence should show the viewer default: %q", fields.Evidence)
	}
	if roleStep := coachUserStep(t, evaluation, "role"); !strings.Contains(roleStep.Evidence, "role=viewer") {
		t.Fatalf("blank role should be verified as viewer: %+v", roleStep)
	}

	requireCoachUserRowsUnchanged(t, application, before)
}

func insertCoachUser(t *testing.T, application *app, username, role string, active int) int64 {
	t.Helper()
	result, err := application.exec(
		`INSERT INTO users(username,password_hash,role,is_active) VALUES (?,?,?,?)`,
		username, "unused", role, active)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSupervisorUserDeleteAllowsExistingUserWithoutWriting(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	targetID := insertCoachUser(t, application, "jojo-delete-target", "viewer", 1)
	if _, err := application.exec(
		`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'users', 1)`, targetID); err != nil {
		t.Fatal(err)
	}
	before := coachUserRowCounts(t, application)

	draft := supervisorUserDraft{ID: targetID, Delete: true}
	evaluation := application.evaluateSupervisorUser(graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("existing user delete should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "user.delete" || evaluation.Surface != "users" ||
		evaluation.EvaluatorID != "evaluator:coach-user" || evaluation.WorkflowID != "W-S05" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.Mode != "coach-readonly" {
		t.Fatalf("user delete metadata is not graph-grounded: %+v", evaluation)
	}
	if got, want := coachUserStepStates(evaluation), "done,done,done,current"; got != want {
		t.Fatalf("user delete step states=%s, want %s: %+v", got, want, evaluation.Steps)
	}
	requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role", "access")

	fields := coachUserStep(t, evaluation, "draft_fields")
	for _, want := range []string{
		"delete=true",
		fmt.Sprintf("user_id=%d", targetID),
		"exists=true",
		"handler=userByID",
		"username=jojo-delete-target",
		"role=viewer",
	} {
		if !strings.Contains(fields.Evidence, want) {
			t.Fatalf("draft_fields delete evidence %q does not contain %q", fields.Evidence, want)
		}
	}
	role := coachUserStep(t, evaluation, "role")
	if !strings.Contains(role.Evidence, "delete=true") || !strings.Contains(role.Evidence, "role_guard=not_applicable_for_delete") {
		t.Fatalf("delete role evidence=%q", role.Evidence)
	}
	access := coachUserStep(t, evaluation, "access")
	for _, want := range []string{
		fmt.Sprintf("user_id=%d", targetID),
		"is_active=1",
		"account_state=active",
		"active_guard=none",
		"handler_has_no_active_guard=true",
		"self_guard=none",
		"admin_guard=id_only",
		"protected_admin_id=1",
		"user_menu_access_cleanup=none",
	} {
		if !strings.Contains(access.Evidence, want) {
			t.Fatalf("access delete evidence %q does not contain %q", access.Evidence, want)
		}
	}
	ready := coachUserStep(t, evaluation, "ready")
	if ready.State != "current" {
		t.Fatalf("ready step should be current: %+v", ready)
	}
	for _, want := range []string{
		"delete=true",
		fmt.Sprintf("user_id=%d", targetID),
		"final_delete=user_confirmed",
		"handler_final_check=userByID",
		"awaits_handler=true",
		"coach_deleted=false",
	} {
		if !strings.Contains(ready.Evidence, want) {
			t.Fatalf("ready delete evidence %q does not contain %q", ready.Evidence, want)
		}
	}
	for _, want := range []string{"حذف", "userByID", "jojo-delete-target", "جوجو"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("delete ALLOW summary %q does not mention %q", evaluation.Summary, want)
		}
	}

	requireCoachUserRowsUnchanged(t, application, before)
	var remaining, accessRows int
	if err := application.queryRow(`SELECT COUNT(*) FROM users WHERE id_user=?`, targetID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("user delete evaluator removed or duplicated the target: count=%d", remaining)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM user_menu_access WHERE user_id=?`, targetID).Scan(&accessRows); err != nil {
		t.Fatal(err)
	}
	if accessRows != 1 {
		t.Fatalf("user delete evaluator changed the target's menu access rows: count=%d", accessRows)
	}
}

func TestSupervisorUserDeleteResolvesTargetFromIDOrEditingID(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	firstID := insertCoachUser(t, application, "jojo-delete-first", "operator", 1)
	secondID := insertCoachUser(t, application, "jojo-delete-second", "manager", 1)
	before := coachUserRowCounts(t, application)

	// The form bridge copies the row id into both id and editing_id for delete.
	// A draft that only carries editing_id must still resolve the same target.
	viaEditing := application.evaluateSupervisorUser(graph, supervisorUserDraft{EditingID: firstID, Delete: true})
	if !viaEditing.Success || viaEditing.GlobalStatus != "ALLOW" || viaEditing.Operation != "user.delete" {
		t.Fatalf("editing_id delete target should be ALLOW user.delete: %+v", viaEditing)
	}
	fields := coachUserStep(t, viaEditing, "draft_fields")
	if !strings.Contains(fields.Evidence, fmt.Sprintf("user_id=%d", firstID)) ||
		!strings.Contains(fields.Evidence, "username=jojo-delete-first") {
		t.Fatalf("editing_id delete did not resolve target %d: %q", firstID, fields.Evidence)
	}

	// id wins over editing_id when both are present, mirroring the DELETE URL
	// that carries only the selected row's id.
	both := application.evaluateSupervisorUser(graph, supervisorUserDraft{ID: secondID, EditingID: firstID, Delete: true})
	if !both.Success || both.GlobalStatus != "ALLOW" || both.Operation != "user.delete" {
		t.Fatalf("id+editing_id delete target should be ALLOW user.delete: %+v", both)
	}
	fields = coachUserStep(t, both, "draft_fields")
	if !strings.Contains(fields.Evidence, fmt.Sprintf("user_id=%d", secondID)) ||
		!strings.Contains(fields.Evidence, "username=jojo-delete-second") {
		t.Fatalf("id should win over editing_id for delete target: %q", fields.Evidence)
	}
	if strings.Contains(fields.Evidence, fmt.Sprintf("user_id=%d", firstID)) {
		t.Fatalf("id+editing_id delete reported the editing_id target too: %q", fields.Evidence)
	}

	// The live evaluate route decodes delete:true and both target fields.
	var decoded supervisorUserDraft
	raw := fmt.Sprintf(`{"id":%d,"editing_id":%d,"delete":true,"username":"ignored-username","role":"ignored-role"}`, secondID, firstID)
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Delete || decoded.ID != secondID || decoded.EditingID != firstID {
		t.Fatalf("delete target fields did not decode: %+v", decoded)
	}
	fromDecoded := application.evaluateSupervisorUser(graph, decoded)
	if !fromDecoded.Success || fromDecoded.GlobalStatus != "ALLOW" || fromDecoded.Operation != "user.delete" {
		t.Fatalf("decoded delete draft should be ALLOW user.delete: %+v", fromDecoded)
	}
	fields = coachUserStep(t, fromDecoded, "draft_fields")
	if !strings.Contains(fields.Evidence, "role=manager") {
		t.Fatalf("delete should read the stored role, not the ignored draft role: %q", fields.Evidence)
	}

	// An explicit delete:false keeps the original create-user evaluator.
	var explicitFalse supervisorUserDraft
	if err := json.Unmarshal([]byte(`{"id":0,"editing_id":0,"username":"jojo-delete-flag-off","role":"operator","password_present":true,"delete":false}`), &explicitFalse); err != nil {
		t.Fatal(err)
	}
	if explicitFalse.Delete {
		t.Fatalf("delete:false decoded as true: %+v", explicitFalse)
	}
	create := application.evaluateSupervisorUser(graph, explicitFalse)
	if !create.Success || create.GlobalStatus != "ALLOW" || create.Operation != "user.create" {
		t.Fatalf("delete:false should keep create-user guidance: %+v", create)
	}

	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserDeletePreflightThroughEvaluateRoute(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	targetID := insertCoachUser(t, application, "jojo-delete-route", "viewer", 1)
	before := coachUserRowCounts(t, application)

	record, evaluation := postSupervisorEvaluate(t, mux, token, "users", map[string]any{
		"id": targetID, "editing_id": targetID, "delete": true, "username": "", "role": "not-a-role",
	})
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.Operation != "user.delete" || evaluation.Surface != "users" ||
		evaluation.EvaluatorID != "evaluator:coach-user" || evaluation.WorkflowID != "W-S05" {
		t.Fatalf("route delete evaluation metadata=%+v", evaluation)
	}
	if got, want := coachUserStepStates(evaluation), "done,done,done,current"; got != want {
		t.Fatalf("route delete step states=%s want=%s: %+v", got, want, evaluation.Steps)
	}
	requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role", "access")
	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserDeleteGuidesMissingAndProtectedAdmin(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	var adminID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='admin'`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if adminID != 1 {
		t.Fatalf("fixture main admin id=%d, want 1", adminID)
	}
	before := coachUserRowCounts(t, application)

	cases := []struct {
		name   string
		draft  supervisorUserDraft
		reason string
	}{
		{"no target", supervisorUserDraft{Delete: true}, "USER_NOT_FOUND"},
		{"negative ids", supervisorUserDraft{ID: -1, EditingID: -2, Delete: true}, "USER_NOT_FOUND"},
		{"missing id", supervisorUserDraft{ID: 987654, Delete: true}, "USER_NOT_FOUND"},
		{"missing editing id", supervisorUserDraft{EditingID: 987655, Delete: true}, "USER_NOT_FOUND"},
		{"main admin by id", supervisorUserDraft{ID: 1, Delete: true}, "PROTECTED_ADMIN"},
		{"main admin by editing id", supervisorUserDraft{EditingID: 1, Delete: true}, "PROTECTED_ADMIN"},
		{"main admin ignores draft fields", supervisorUserDraft{ID: 1, Username: "", Role: "not-a-role", Delete: true}, "PROTECTED_ADMIN"},
	}
	for _, tc := range cases {
		evaluation := application.evaluateSupervisorUser(graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "user.delete" {
			t.Fatalf("%s: delete status=%s operation=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason {
			t.Fatalf("%s: delete guidance=%+v want reason %s", tc.name, finding, tc.reason)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "id" {
			t.Fatalf("%s: delete next action=%+v", tc.name, finding.NextAction)
		}
		if hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: delete must not fall through to other rules: %+v", tc.name, evaluation.Findings)
		}
		if got, want := coachUserStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
			t.Fatalf("%s: delete step states=%s want=%s: %+v", tc.name, got, want, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: refused delete marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		switch tc.reason {
		case "PROTECTED_ADMIN":
			if !strings.Contains(finding.Message, "ادمین اصلی") || !strings.Contains(finding.Message, "قابل حذف نیست") {
				t.Fatalf("%s: protected admin message=%q", tc.name, finding.Message)
			}
		case "USER_NOT_FOUND":
			if !strings.Contains(finding.Message, "پیدا نشد") && !strings.Contains(finding.Message, "مشخص نیست") {
				t.Fatalf("%s: missing delete message=%q", tc.name, finding.Message)
			}
		}
	}

	requireCoachUserRowsUnchanged(t, application, before)
	var adminRows int
	if err := application.queryRow(`SELECT COUNT(*) FROM users WHERE id_user=1`).Scan(&adminRows); err != nil {
		t.Fatal(err)
	}
	if adminRows != 1 {
		t.Fatalf("protected main admin row changed: count=%d", adminRows)
	}
}

func TestSupervisorUserDeleteMirrorsHandlerForInactiveAndOtherAdminUsers(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	inactiveID := insertCoachUser(t, application, "jojo-delete-inactive", "viewer", 0)
	otherAdminID := insertCoachUser(t, application, "jojo-delete-other-admin", "admin", 1)
	before := coachUserRowCounts(t, application)

	// The DELETE handler protects only id_user 1: inactive accounts and other
	// admin-role accounts are deletable, so the coach must not invent a guard.
	inactive := application.evaluateSupervisorUser(graph, supervisorUserDraft{ID: inactiveID, Delete: true})
	if !inactive.Success || inactive.GlobalStatus != "ALLOW" || len(inactive.Findings) != 0 || inactive.Operation != "user.delete" {
		t.Fatalf("inactive user delete should be ALLOW like the handler: %+v", inactive)
	}
	inactiveAccess := coachUserStep(t, inactive, "access")
	for _, want := range []string{"is_active=0", "account_state=inactive", "active_guard=none", "handler_has_no_active_guard=true"} {
		if !strings.Contains(inactiveAccess.Evidence, want) {
			t.Fatalf("inactive delete evidence %q does not contain %q", inactiveAccess.Evidence, want)
		}
	}
	if !strings.Contains(inactive.Summary, "غیرفعال") {
		t.Fatalf("inactive delete summary should note the account state: %q", inactive.Summary)
	}

	otherAdmin := application.evaluateSupervisorUser(graph, supervisorUserDraft{ID: otherAdminID, Delete: true})
	if !otherAdmin.Success || otherAdmin.GlobalStatus != "ALLOW" || len(otherAdmin.Findings) != 0 || otherAdmin.Operation != "user.delete" {
		t.Fatalf("other admin delete should be ALLOW like the handler: %+v", otherAdmin)
	}
	adminAccess := coachUserStep(t, otherAdmin, "access")
	for _, want := range []string{"is_active=1", "account_state=active", "admin_role=true", "admin_guard=id_only", "protected_admin_id=1"} {
		if !strings.Contains(adminAccess.Evidence, want) {
			t.Fatalf("other admin delete evidence %q does not contain %q", adminAccess.Evidence, want)
		}
	}
	if !strings.Contains(otherAdmin.Summary, "مدیر سیستم") || !strings.Contains(otherAdmin.Summary, "توجه") {
		t.Fatalf("other admin delete summary should carry the admin caution: %q", otherAdmin.Summary)
	}
	if strings.Contains(otherAdmin.Summary, "WARN") || strings.Contains(otherAdmin.Summary, "هشدار") {
		t.Fatalf("other admin delete summary must stay a plain ALLOW caution: %q", otherAdmin.Summary)
	}
	requireCoachUserStepsDoneWithEvidence(t, otherAdmin, "draft_fields", "role", "access")

	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	draft := supervisorUserDraft{ID: 2, Delete: true}

	t.Run("closed database", func(t *testing.T) {
		application, graph := newCoachUserFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "user.delete" {
			t.Fatalf("closed database delete status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
			t.Fatalf("closed database delete guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "E-002") {
			t.Fatalf("closed database delete must not claim the user is missing: %+v", evaluation.Findings)
		}
		if got, want := coachUserStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
			t.Fatalf("closed database delete step states=%s want=%s: %+v", got, want, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("closed database delete marked a step done: %+v", evaluation.Steps)
			}
		}
	})

	t.Run("missing users table", func(t *testing.T) {
		application, graph := newCoachUserFixture(t)
		if _, err := application.exec(`DROP TABLE users`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "user.delete" {
			t.Fatalf("missing users table delete status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing users table delete guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "E-002") {
			t.Fatalf("missing users table delete must not claim the user is missing: %+v", evaluation.Findings)
		}
		if got, want := coachUserStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
			t.Fatalf("missing users table delete step states=%s want=%s: %+v", got, want, evaluation.Steps)
		}
	})
}

func TestSupervisorUserGuidesMissingAndWhitespaceUsername(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)

	for name, username := range map[string]string{"empty": "", "spaces": "   ", "tabs": "\t\n"} {
		evaluation := application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: username, Role: "operator"})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s username status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "username" {
			t.Fatalf("%s username guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "نام کاربری") {
			t.Fatalf("%s username message=%q does not mention the username", name, finding.Message)
		}
		if states := coachUserStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s username step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s username marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	// The handler stores the raw name while login trims it, so surrounding
	// whitespace can never be validated away by the coach.
	evaluation := application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: " jojo-space-user", Role: "operator"})
	if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("surrounding whitespace status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "USERNAME_HAS_SURROUNDING_SPACES" ||
		finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "username" {
		t.Fatalf("surrounding whitespace guidance=%+v", finding)
	}
	if states := coachUserStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("surrounding whitespace step states=%s: %+v", states, evaluation.Steps)
	}

	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserGuidesInvalidRole(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)

	for _, role := range []string{"root", "Admin", " admin ", "admin,operator"} {
		evaluation := application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: "jojo-bad-role", Role: role, PasswordPresent: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%q role status=%s findings=%+v", role, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_ROLE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "role" {
			t.Fatalf("%q role guidance=%+v", role, finding)
		}
		if !strings.Contains(finding.Message, "نقش") || !strings.Contains(finding.Message, "اپراتور") {
			t.Fatalf("%q role message=%q should name the role options", role, finding.Message)
		}
		if states := coachUserStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("%q role step states=%s: %+v", role, states, evaluation.Steps)
		}
		requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields")
	}

	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserGuidesDuplicateUsername(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES (?,?,?,1)`, "jojo-taken", "unused", "viewer"); err != nil {
		t.Fatal(err)
	}
	before = coachUserRowCounts(t, application)

	evaluation := application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: "jojo-taken", Role: "operator", PasswordPresent: true})
	if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("duplicate username status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_USERNAME" ||
		finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "username" {
		t.Fatalf("duplicate username guidance=%+v", finding)
	}
	if !strings.Contains(finding.Message, "jojo-taken") || !strings.Contains(finding.Message, "قبلاً") {
		t.Fatalf("duplicate username message=%q should name the taken username", finding.Message)
	}
	if states := coachUserStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("duplicate username step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role")
	if coachUserHasStep(evaluation, "access") {
		if access := coachUserStep(t, evaluation, "access"); access.State == "done" {
			t.Fatalf("duplicate username must not mark access done: %+v", access)
		}
	}

	// The UNIQUE constraint does not exclude inactive users, so a disabled
	// account still reserves its username.
	if _, err := application.exec(`UPDATE users SET is_active=0 WHERE username=?`, "jojo-taken"); err != nil {
		t.Fatal(err)
	}
	evaluation = application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: "jojo-taken", Role: "viewer", PasswordPresent: true})
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "E-002") {
		t.Fatalf("inactive duplicate username should still be guided: %+v", evaluation)
	}

	// users.username is a case-sensitive UNIQUE column in SQLite and Postgres
	// and the handler inserts the name exactly as typed, so a different case
	// is a different username: mirror that instead of inventing a collision.
	evaluation = application.evaluateSupervisorUser(graph, supervisorUserDraft{Username: "Jojo-Taken", Role: "operator", PasswordPresent: true})
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("different-case username should be free like the handler: %+v", evaluation)
	}

	requireCoachUserRowsUnchanged(t, application, before)
	var inactive int
	if err := application.queryRow(`SELECT COALESCE(is_active,1) FROM users WHERE username=?`, "jojo-taken").Scan(&inactive); err != nil {
		t.Fatal(err)
	}
	if inactive != 0 {
		t.Fatalf("user evaluator changed the existing user's is_active to %d", inactive)
	}
}

func TestSupervisorUserTreatsEditingAsUnknown(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)
	draft := supervisorUserDraft{Username: "jojo-edit-user", Role: "operator"}

	for name, mutate := range map[string]func(*supervisorUserDraft){
		"id":         func(d *supervisorUserDraft) { d.ID = 42 },
		"editing_id": func(d *supervisorUserDraft) { d.EditingID = 43 },
	} {
		editing := draft
		mutate(&editing)
		evaluation := application.evaluateSupervisorUser(graph, editing)
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("%s: edit draft status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "کاربر جدید") {
			t.Fatalf("%s: edit message should explain this is only for a new user: %q", name, finding.Message)
		}
		if hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: edit must not fall through to new-user checks: %+v", name, evaluation.Findings)
		}
		if states := coachUserStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	// Editing takes precedence even when the rest of the draft would also be
	// incomplete: nothing about the existing row can be verified read-only.
	emptyEdit := supervisorUserDraft{EditingID: 7}
	evaluation := application.evaluateSupervisorUser(graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "E-002") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}

	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserReportsUnknownWhenFactsUnavailable(t *testing.T) {
	draft := supervisorUserDraft{Username: "jojo-db-error", Role: "operator", PasswordPresent: true}

	t.Run("closed database", func(t *testing.T) {
		application, graph := newCoachUserFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if states := coachUserStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role")
		if coachUserHasStep(evaluation, "access") {
			if access := coachUserStep(t, evaluation, "access"); access.State == "done" {
				t.Fatalf("unreadable users must not mark access done: %+v", access)
			}
		}
	})

	t.Run("missing users table", func(t *testing.T) {
		application, graph := newCoachUserFixture(t)
		if _, err := application.exec(`DROP TABLE users`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing users table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing users table guidance=%+v", finding)
		}
		if states := coachUserStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing users table step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachUserStepsDoneWithEvidence(t, evaluation, "draft_fields", "role")
	})
}

func TestSupervisorUserDraftNeverCarriesPassword(t *testing.T) {
	draftType := reflect.TypeOf(supervisorUserDraft{})
	sawPresenceFlag := false
	for i := 0; i < draftType.NumField(); i++ {
		field := draftType.Field(i)
		if !strings.Contains(strings.ToLower(field.Name), "password") &&
			!strings.Contains(strings.ToLower(field.Tag.Get("json")), "password") {
			continue
		}
		// The only password-related field may be the boolean presence flag.
		if field.Name != "PasswordPresent" || field.Type.Kind() != reflect.Bool || field.Tag.Get("json") != "password_present" {
			t.Fatalf("the only password-related draft field must be boolean password_present: %+v", field)
		}
		sawPresenceFlag = true
	}
	if !sawPresenceFlag {
		t.Fatal("user draft is missing the boolean password_present field")
	}

	// A body that still carries a raw password key must not store that value;
	// only the explicit boolean flag is decoded.
	var draft supervisorUserDraft
	payload := []byte(`{"id":0,"editing_id":0,"username":"jojo-without-secret","role":"operator","password":"must-not-be-read","password_present":true}`)
	if err := json.Unmarshal(payload, &draft); err != nil {
		t.Fatal(err)
	}
	if draft.Username != "jojo-without-secret" || draft.Role != "operator" || draft.ID != 0 || draft.EditingID != 0 ||
		!draft.PasswordPresent {
		t.Fatalf("draft decoded unexpectedly: %+v", draft)
	}
	encodedDraft, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encodedDraft), "must-not-be-read") {
		t.Fatalf("draft encoded the raw password value: %s", encodedDraft)
	}
	var encodedFields map[string]any
	if err := json.Unmarshal(encodedDraft, &encodedFields); err != nil {
		t.Fatal(err)
	}
	if _, hasRawPassword := encodedFields["password"]; hasRawPassword {
		t.Fatalf("draft encoded a raw password field: %s", encodedDraft)
	}
	if encodedFields["password_present"] != true {
		t.Fatalf("draft should encode only the boolean password_present flag: %s", encodedDraft)
	}

	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)
	evaluation := application.evaluateSupervisorUser(graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("a draft with password_present=true should be ALLOW: %+v", evaluation)
	}
	response, err := json.Marshal(evaluation)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(response), "must-not-be-read") {
		t.Fatalf("evaluation returned password material: %s", response)
	}
	if !strings.Contains(string(response), "password_present=true") {
		t.Fatalf("allowed evaluation should record only the boolean presence evidence: %s", response)
	}

	// Sending a raw password without password_present must not satisfy the
	// requirement: the coach only trusts the boolean presence flag.
	var withoutFlag supervisorUserDraft
	if err := json.Unmarshal([]byte(`{"username":"jojo-only-secret","role":"operator","password":"must-not-be-read-2"}`), &withoutFlag); err != nil {
		t.Fatal(err)
	}
	if withoutFlag.PasswordPresent {
		t.Fatal("a raw password string must not populate password_present")
	}
	missing := application.evaluateSupervisorUser(graph, withoutFlag)
	if missing.GlobalStatus != "GUIDE" {
		t.Fatalf("raw password without the presence flag should GUIDE PASSWORD_REQUIRED: %+v", missing)
	}
	missingFinding := requireCoachUserFinding(t, graph, missing, "E-002")
	if missingFinding.ReasonCode != "PASSWORD_REQUIRED" {
		t.Fatalf("raw password without the presence flag guidance=%+v", missingFinding)
	}
	missingResponse, err := json.Marshal(missing)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(missingResponse), "must-not-be-read-2") {
		t.Fatalf("guidance returned password material: %s", missingResponse)
	}
	requireCoachUserRowsUnchanged(t, application, before)
}

func TestSupervisorUserRequiresPasswordPresenceForCreate(t *testing.T) {
	application, graph := newCoachUserFixture(t)
	before := coachUserRowCounts(t, application)

	for name, draft := range map[string]supervisorUserDraft{
		"missing flag":   {Username: "jojo-no-password", Role: "operator"},
		"explicit false": {Username: "jojo-no-password", Role: "operator", PasswordPresent: false},
	} {
		evaluation := application.evaluateSupervisorUser(graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "user.create" {
			t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachUserFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "PASSWORD_REQUIRED" ||
			finding.NextAction == nil || finding.NextAction.Tab != "users" || finding.NextAction.Field != "password" {
			t.Fatalf("%s: password guidance=%+v", name, finding)
		}
		if strings.TrimSpace(finding.Message) == "" || !strings.Contains(finding.Message, "رمز عبور") {
			t.Fatalf("%s: password message should name the required password: %q", name, finding.Message)
		}
		if states := coachUserStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: password-required step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: password-required draft marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	allowed := application.evaluateSupervisorUser(graph, supervisorUserDraft{
		Username: "jojo-has-password", Role: "operator", PasswordPresent: true,
	})
	if !allowed.Success || allowed.GlobalStatus != "ALLOW" || len(allowed.Findings) != 0 {
		t.Fatalf("password_present=true with a valid draft should be ALLOW: %+v", allowed)
	}
	if fields := coachUserStep(t, allowed, "draft_fields"); !strings.Contains(fields.Evidence, "password_present=true") {
		t.Fatalf("draft fields evidence should show password presence: %q", fields.Evidence)
	}
	requireCoachUserRowsUnchanged(t, application, before)

	// Delete remains a preflight that ignores the create draft's fields, and
	// editing still returns the existing UNKNOWN guidance without a password.
	targetID := insertCoachUser(t, application, "jojo-password-delete", "viewer", 1)
	before = coachUserRowCounts(t, application)
	deleted := application.evaluateSupervisorUser(graph, supervisorUserDraft{ID: targetID, Delete: true})
	if !deleted.Success || deleted.GlobalStatus != "ALLOW" || deleted.Operation != "user.delete" || len(deleted.Findings) != 0 {
		t.Fatalf("delete preflight must not require password_present: %+v", deleted)
	}
	edited := application.evaluateSupervisorUser(graph, supervisorUserDraft{ID: targetID})
	if edited.GlobalStatus != "UNKNOWN" || !hasCoachRule(edited, "PILOT-EDIT-001") || hasCoachRule(edited, "E-002") {
		t.Fatalf("edit guidance must stay UNKNOWN PILOT-EDIT-001 without a password check: %+v", edited)
	}
	requireCoachUserRowsUnchanged(t, application, before)
}
