package main

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func newCoachChelleFixture(t *testing.T) (*app, *http.ServeMux, string, supervisorChelleDraft, string, string, string) {
	t.Helper()
	application, mux, token := newSupervisorSalonTestApp(t)
	nakhName := "نخ تار جوجو-چله"
	warperName := "چله‌پیچ جوجو-چله"
	moshName := "مشتری جوجو-چله"
	beamCode := "N-JOJO-CHELLE"
	ham := "هم‌بافت تار جوجو-چله"
	nakhID := insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", nakhName)
	pichID := insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", warperName)
	moshID := insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", moshName)
	beamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", beamCode)
	if _, err := application.exec(`INSERT INTO empty_beam_out
		(tarikh_empty_beam_out,kod_navard,chellepich_name,description,chelle_id_at_exit)
		VALUES ('1405/10/01',?,?, 'fixture',0)`, beamCode, warperName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_khor
		(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
		VALUES ('1405/10/01',?,?,?, ?,?, 'warper')`, ham, -100.0, warperName, nakhName, moshName); err != nil {
		t.Fatal(err)
	}
	draft := supervisorChelleDraft{
		ShomChelle: "CH-JOJO-COACH-1", NakhID: nakhID, Weight: 40,
		PichID: pichID, MoshID: moshID, Hambaft: ham, KodNavardID: beamID,
	}
	return application, mux, token, draft, nakhName, warperName, moshName
}

func evaluateCoachChelle(t *testing.T, application *app, draft supervisorChelleDraft) supervisorEvaluation {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return application.evaluateSupervisorChelle(graph, draft)
}

func coachChelleRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"chelle", "empty_beam_out", "nakh_khor", "nakh_salon", "salon", "production_waste", "offline_weft_reservations", "chelle_formul"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireChelleRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachChelleRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("chelle evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

// insertCoachChelleRow stores the chelle row the draft currently represents, so
// edit tests can evaluate against a real target the handler would UPDATE.
func insertCoachChelleRow(t *testing.T, application *app, draft supervisorChelleDraft, weight float64) int64 {
	t.Helper()
	var nakh, pich, mosh, beam string
	if err := application.queryRow(`SELECT name_nakh_name FROM nakh_name WHERE id_nakh_name=?`, draft.NakhID).Scan(&nakh); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT name_chellepich FROM chellepich WHERE id_chellepich=?`, draft.PichID).Scan(&pich); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT name_mosh FROM mosh_name WHERE id_mosh_name=?`, draft.MoshID).Scan(&mosh); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT kod_kod_navard FROM kod_navard WHERE id_kod_navard=?`, draft.KodNavardID).Scan(&beam); err != nil {
		t.Fatal(err)
	}
	result, err := application.exec(`INSERT INTO chelle
		(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle)
		VALUES ('1405/10/01',?,?,?,?,?,?,?,'')`,
		draft.ShomChelle, nakh, weight, pich, mosh, draft.Hambaft, beam)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachChelleRowSnapshot reads every field the chelle handler writes so edit
// tests can prove the evaluator left the target untouched.
func coachChelleRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, shom, nakh, pich, mosh, hambaft, beam, machine string
	var weight float64
	err := application.queryRow(`SELECT COALESCE(tarikh_chelle,''),COALESCE(shom_chelle,''),COALESCE(nakh_chelle,''),
		COALESCE(w_chelle,0),COALESCE(pich_chelle,''),COALESCE(mosh_chelle,''),COALESCE(hambaft_chelle,''),
		COALESCE(codnavard_chelle,''),COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, id).
		Scan(&tarikh, &shom, &nakh, &weight, &pich, &mosh, &hambaft, &beam, &machine)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%s|%.3f|%s|%s|%s|%s|%s", tarikh, shom, nakh, weight, pich, mosh, hambaft, beam, machine)
}

func coachChelleStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, len(evaluation.Steps))
	for i, step := range evaluation.Steps {
		states[i] = step.State
	}
	return strings.Join(states, ",")
}

func TestSupervisorChelleIsReadOnlyGraphGrounded(t *testing.T) {
	application, mux, token, draft, _, _, _ := newCoachChelleFixture(t)
	before := []int{rowCount(t, application, "chelle"), rowCount(t, application, "empty_beam_out"), rowCount(t, application, "nakh_khor")}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.GraphVersion != "0.12.0" || evaluation.EvaluatorID != "evaluator:coach-chel" ||
		evaluation.WorkflowID != "W-B02" || evaluation.Mode != "coach-readonly" ||
		evaluation.RuleSetVersion != "jojo-coach-0.1.0" {
		t.Fatalf("graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 || evaluation.Steps[3].Key != "ready" || evaluation.Steps[3].State != "current" {
		t.Fatalf("unexpected graph steps: %+v", evaluation.Steps)
	}
	after := []int{rowCount(t, application, "chelle"), rowCount(t, application, "empty_beam_out"), rowCount(t, application, "nakh_khor")}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func TestSupervisorChelleGuidesOpenBeamYarnBalanceAndDuplicates(t *testing.T) {
	application, mux, token, draft, _, warperName, moshName := newCoachChelleFixture(t)
	if _, err := application.exec(`DELETE FROM empty_beam_out`); err != nil {
		t.Fatal(err)
	}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-001"); !ok || finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" {
		t.Fatalf("missing open-beam guidance: %+v", evaluation.Findings)
	}
	if _, err := application.exec(`INSERT INTO empty_beam_out (tarikh_empty_beam_out,kod_navard,chellepich_name,chelle_id_at_exit) VALUES ('1405/10/01','N-JOJO-CHELLE',?,0)`, warperName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`UPDATE nakh_khor SET w_vor_nakh_khor=-20 WHERE moshname_nakh_khor=? AND owner_mosh_nakh_khor=?`, warperName, moshName); err != nil {
		t.Fatal(err)
	}
	record, evaluation = postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-002"); !ok || finding.Numbers["available"] != 20 || finding.Numbers["requested"] != 40 {
		t.Fatalf("missing yarn balance guidance: %+v", evaluation.Findings)
	}
	if _, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,machin_chelle,w_chelle) VALUES (?,?, '', 1)`, draft.ShomChelle, draft.Hambaft); err != nil {
		t.Fatal(err)
	}
	record, evaluation = postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-003"); !ok || finding.ReasonCode != "DUPLICATE_CHELLE" {
		t.Fatalf("missing duplicate guidance: %+v", evaluation.Findings)
	}
}

func TestSupervisorChelleEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	rowID := insertCoachChelleRow(t, application, draft, 40)
	before := coachChelleRowCounts(t, application)
	beforeRow := coachChelleRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		weight float64
		mutate func(*supervisorChelleDraft)
	}{
		{name: "id with lower weight", weight: 30, mutate: func(d *supervisorChelleDraft) { d.ID = rowID }},
		{name: "editing_id fallback", weight: 30, mutate: func(d *supervisorChelleDraft) { d.EditingID = rowID }},
		{name: "both", weight: 30, mutate: func(d *supervisorChelleDraft) { d.ID, d.EditingID = rowID, rowID }},
		{name: "id wins over a different editing_id", weight: 30, mutate: func(d *supervisorChelleDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
		{name: "higher weight", weight: 55, mutate: func(d *supervisorChelleDraft) { d.EditingID = rowID }},
		{name: "unchanged weight", weight: 40, mutate: func(d *supervisorChelleDraft) { d.EditingID = rowID }},
	} {
		edit := draft
		edit.Weight = tc.weight
		tc.mutate(&edit)
		evaluation := evaluateCoachChelle(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing chelle edit should be ALLOW without findings: %+v", tc.name, evaluation.Findings)
		}
		if evaluation.Operation != "production_chelle.update" || evaluation.Surface != "chelle" ||
			evaluation.EvaluatorID != "evaluator:coach-chel" || evaluation.WorkflowID != "W-B02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: chelle edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachChelleStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "old_weight=40.000") ||
			!strings.Contains(evidence, "old_shom="+draft.ShomChelle) {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and old row: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "open_beam_exit=linked") {
			t.Fatalf("%s: an unchanged beam/warper edit should reuse the linked exit: %q", tc.name, evidence)
		}
		for _, rule := range []string{"PILOT-EDIT-001", "E-002", "G-002", "B-001", "B-002", "B-003"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
	}

	requireChelleRowsUnchanged(t, application, before)
	if afterRow := coachChelleRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("chelle evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorChelleEditGuidesMissingRecord(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	before := coachChelleRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorChelleDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorChelleDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorChelleDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorChelleDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorChelleDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachChelle(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_chelle.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "chelle" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachChelleStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing edit target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is E-002, not the old blanket PILOT-EDIT-001.
	emptyEdit := supervisorChelleDraft{EditingID: 7}
	evaluation := evaluateCoachChelle(t, application, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		!hasCoachRule(evaluation, "E-002") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	if finding, ok := coachFindingByRule(evaluation, "E-002"); !ok || finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("empty editing draft guidance=%+v", evaluation.Findings)
	}

	requireChelleRowsUnchanged(t, application, before)
}

func TestSupervisorChelleEditUsesCreateFieldRules(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	rowID := insertCoachChelleRow(t, application, draft, 40)
	before := coachChelleRowCounts(t, application)
	beforeRow := coachChelleRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name      string
		reason    string
		field     string
		isMissing bool
		mutate    func(*supervisorChelleDraft)
	}{
		{name: "missing chelle number", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.ShomChelle = "   " }},
		{name: "missing yarn", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.NakhID = 0 }},
		{name: "missing weight", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.Weight = 0 }},
		{name: "negative weight", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.Weight = -5 }},
		{name: "nan weight", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.Weight = math.NaN() }},
		{name: "missing warper", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.PichID = 0 }},
		{name: "missing owner", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.MoshID = 0 }},
		{name: "missing hambaft", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.Hambaft = "   " }},
		{name: "missing beam", reason: "DRAFT_INCOMPLETE", field: "form", isMissing: true,
			mutate: func(d *supervisorChelleDraft) { d.KodNavardID = 0 }},
		{name: "unknown yarn", reason: "DRAFT_INCOMPLETE",
			mutate: func(d *supervisorChelleDraft) { d.NakhID = 900001 }},
		{name: "unknown warper", reason: "DRAFT_INCOMPLETE",
			mutate: func(d *supervisorChelleDraft) { d.PichID = 900002 }},
		{name: "unknown owner", reason: "DRAFT_INCOMPLETE",
			mutate: func(d *supervisorChelleDraft) { d.MoshID = 900003 }},
		{name: "unknown beam", reason: "DRAFT_INCOMPLETE",
			mutate: func(d *supervisorChelleDraft) { d.KodNavardID = 900004 }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachChelle(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_chelle.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: invalid edit field should be one plain guide: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if tc.isMissing {
			if finding.NextAction == nil || finding.NextAction.Tab != "chelle" || finding.NextAction.Field != tc.field {
				t.Fatalf("%s: missing edit field next action=%+v", tc.name, finding.NextAction)
			}
		} else if finding.NextAction != nil {
			t.Fatalf("%s: invalid lookup should not point at a missing form field: %+v", tc.name, finding.NextAction)
		}
		if states := coachChelleStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: invalid edit field step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
	}

	requireChelleRowsUnchanged(t, application, before)
	if afterRow := coachChelleRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("chelle evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorChelleEditExcludesOwnRowFromDuplicateCheck(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	rowID := insertCoachChelleRow(t, application, draft, 40)

	// Keeping the row's own number is not a duplicate: the handler excludes
	// id_chelle = the edited row.
	edit := draft
	edit.EditingID = rowID
	evaluation := evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-003") {
		t.Fatalf("own chelle number must not be a duplicate: %+v", evaluation.Findings)
	}

	// Another row with a case-variant of the same number is a duplicate.
	if _, err := application.exec(`INSERT INTO chelle (shom_chelle) VALUES (?)`, strings.ToLower(draft.ShomChelle)); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_chelle.update" {
		t.Fatalf("duplicate edit number status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "B-003")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_CHELLE" ||
		finding.NextAction == nil || finding.NextAction.Field != "shom_chelle" {
		t.Fatalf("duplicate edit number guidance=%+v", evaluation.Findings)
	}
	if states := coachChelleStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("duplicate edit step states=%s: %+v", states, evaluation.Steps)
	}

	// A different unique number is accepted again.
	edit.ShomChelle = draft.ShomChelle + "-EDIT"
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-003") {
		t.Fatalf("unique edited chelle number should be allowed: %+v", evaluation.Findings)
	}

	before := coachChelleRowCounts(t, application)
	requireChelleRowsUnchanged(t, application, before)
}

func TestSupervisorChelleEditBeamAndWarperRulesMirrorHandler(t *testing.T) {
	application, _, _, draft, _, warperName, _ := newCoachChelleFixture(t)
	rowID := insertCoachChelleRow(t, application, draft, 40)
	beforeRow := coachChelleRowSnapshot(t, application, rowID)

	var exitID int64
	if err := application.queryRow(`SELECT id_empty_beam_out FROM empty_beam_out LIMIT 1`).Scan(&exitID); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := application.queryRow(`SELECT COUNT(*) FROM empty_beam_out e WHERE e.chellepich_name=? AND e.kod_navard=? AND `+emptyBeamPendingMatch,
		warperName, "N-JOJO-CHELLE").Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("the saved chelle row should already have returned the only exit, pending=%d", pending)
	}

	// Editing the number/weight of the same beam and warper does not re-run the
	// open-exit check in saveChelleReturn(), so the already linked exit is kept.
	sameLink := draft
	sameLink.EditingID = rowID
	sameLink.ShomChelle = draft.ShomChelle + "-EDIT"
	evaluation := evaluateCoachChelle(t, application, sameLink)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-001") {
		t.Fatalf("unchanged beam/warper edit must not require another open exit: %+v", evaluation.Findings)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "open_beam_exit=linked") {
		t.Fatalf("unchanged beam/warper edit evidence=%q", evidence)
	}

	// Sending an explicit exit id makes the handler re-run its returnable-exit
	// query, which no longer finds this already returned exit.
	explicit := sameLink
	explicit.BeamExitID = exitID
	evaluation = evaluateCoachChelle(t, application, explicit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_chelle.update" {
		t.Fatalf("explicit exit recheck status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "B-001")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "OPEN_BEAM_MISSING" ||
		finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" {
		t.Fatalf("explicit exit recheck guidance=%+v", evaluation.Findings)
	}
	if states := coachChelleStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("explicit exit recheck step states=%s: %+v", states, evaluation.Steps)
	}

	// A different beam needs a pending open exit for the same warper.
	newBeamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", "N-JOJO-CHELLE-2")
	changedBeam := draft
	changedBeam.EditingID = rowID
	changedBeam.KodNavardID = newBeamID
	evaluation = evaluateCoachChelle(t, application, changedBeam)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "B-001") {
		t.Fatalf("changed beam without an open exit should guide: %+v", evaluation.Findings)
	}

	// A different warper also needs an open exit for the new warper.
	newWarperName := "چله‌پیچ جوجو-چله-۲"
	newWarperID := insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", newWarperName)
	changedWarper := draft
	changedWarper.EditingID = rowID
	changedWarper.PichID = newWarperID
	evaluation = evaluateCoachChelle(t, application, changedWarper)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "B-001") {
		t.Fatalf("changed warper without an open exit should guide: %+v", evaluation.Findings)
	}

	// A wrong explicit exit id is also rejected by the handler query.
	wrongExit := changedBeam
	wrongExit.BeamExitID = 999999
	evaluation = evaluateCoachChelle(t, application, wrongExit)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "B-001") {
		t.Fatalf("wrong explicit exit should guide: %+v", evaluation.Findings)
	}

	// With a pending exit for the new beam the handler accepts the change: the
	// edited row's own date/id satisfy the returnable-exit conditions.
	if _, err := application.exec(`INSERT INTO empty_beam_out (tarikh_empty_beam_out,kod_navard,chellepich_name,chelle_id_at_exit) VALUES ('1405/10/01',?,?,0)`,
		"N-JOJO-CHELLE-2", warperName); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachChelle(t, application, changedBeam)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("changed beam with a pending exit should be allowed: %+v", evaluation.Findings)
	}
	if states := coachChelleStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("changed beam allowed step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "open_beam_exit=true") || !strings.Contains(evidence, "exit_id=") {
		t.Fatalf("changed beam allowed evidence=%q", evidence)
	}
	before := coachChelleRowCounts(t, application)
	requireChelleRowsUnchanged(t, application, before)
	if afterRow := coachChelleRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("chelle evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorChelleEditYarnBalanceExcludesOwnRow(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	rowID := insertCoachChelleRow(t, application, draft, 40)
	other := draft
	other.ShomChelle = "CH-JOJO-COACH-OTHER"
	insertCoachChelleRow(t, application, other, 80)
	before := coachChelleRowCounts(t, application)
	beforeRow := coachChelleRowSnapshot(t, application, rowID)

	edit := draft
	edit.EditingID = rowID
	edit.Weight = 30
	evaluation := evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_chelle.update" {
		t.Fatalf("yarn shortage edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "B-002")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "YARN_BALANCE_SHORTAGE" ||
		finding.Numbers["sent"] != 100 || finding.Numbers["returned"] != 80 ||
		finding.Numbers["available"] != 20 || finding.Numbers["requested"] != 30 {
		t.Fatalf("yarn shortage edit guidance=%+v", evaluation.Findings)
	}
	if states := coachChelleStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("yarn shortage edit step states=%s: %+v", states, evaluation.Steps)
	}

	// The edited row's own 40 kg is excluded and the other row's 80 kg is
	// counted, so 20 kg fits exactly.
	edit.Weight = 20
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-002") {
		t.Fatalf("yarn balance should exclude the edited row and count the other: %+v", evaluation.Findings)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "returned=80.000") ||
		!strings.Contains(evidence, "sent=100.000") || !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) {
		t.Fatalf("yarn balance evidence should show the excluding edit id: %q", evidence)
	}

	// One gram over the balance is rejected again.
	edit.Weight = 20.01
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "B-002") {
		t.Fatalf("yarn balance should reject over-request: %+v", evaluation.Findings)
	}

	// Changing the hambaft bucket makes the sent yarn zero for the new bucket.
	edit = draft
	edit.EditingID = rowID
	edit.Hambaft = "هم‌بافت دیگر جوجو"
	evaluation = evaluateCoachChelle(t, application, edit)
	if finding, ok := coachFindingByRule(evaluation, "B-002"); !ok || finding.ReasonCode != "YARN_NOT_SENT" {
		t.Fatalf("new hambaft without sent yarn should guide YARN_NOT_SENT: %+v", evaluation.Findings)
	}

	requireChelleRowsUnchanged(t, application, before)
	if afterRow := coachChelleRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("chelle evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorChelleEditMirrorsWeightReductionGuard(t *testing.T) {
	application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
	rowID := insertCoachChelleRow(t, application, draft, 40)
	// 35 kg of recorded warp waste leaves 5 kg of reducible warp balance.
	if _, err := application.exec(`INSERT INTO production_waste
		(waste_date,machine,shom_chelle,waste_type,weight,reason,chelle_id_waste)
		VALUES ('1405/10/01','',?,'tar',35,'مصرف تار موجود',?)`, draft.ShomChelle, rowID); err != nil {
		t.Fatal(err)
	}
	before := coachChelleRowCounts(t, application)
	beforeRow := coachChelleRowSnapshot(t, application, rowID)

	edit := draft
	edit.EditingID = rowID
	edit.Weight = 10
	evaluation := evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_chelle.update" {
		t.Fatalf("weight reduction shortage edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "B-002")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WARP_STOCK_SHORTAGE" ||
		finding.Numbers["old_weight"] != 40 || finding.Numbers["weight"] != 10 ||
		finding.Numbers["reduction"] != 30 || finding.Numbers["available"] != 5 ||
		finding.Numbers["warp_balance"] != 5 || finding.Numbers["warp_waste"] != 35 {
		t.Fatalf("weight reduction shortage guidance=%+v", evaluation.Findings)
	}
	if finding.NextAction == nil || finding.NextAction.Field != "weight" {
		t.Fatalf("weight reduction shortage next action=%+v", finding.NextAction)
	}
	if states := coachChelleStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("weight reduction shortage step states=%s: %+v", states, evaluation.Steps)
	}

	// Reducing exactly to the consumed amount is allowed (same epsilon as the
	// handler's 409 guard).
	edit.Weight = 35
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-002") {
		t.Fatalf("reduction exactly to consumed warp should be allowed: %+v", evaluation.Findings)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "warp_balance=5.000") ||
		!strings.Contains(evidence, "reduction=5.000") {
		t.Fatalf("allowed reduction evidence=%q", evidence)
	}

	// Just past the boundary is rejected again.
	edit.Weight = 34.999
	evaluation = evaluateCoachChelle(t, application, edit)
	if finding, ok := coachFindingByRule(evaluation, "B-002"); !ok || finding.ReasonCode != "WARP_STOCK_SHORTAGE" {
		t.Fatalf("reduction past the consumed balance should guide: %+v", evaluation.Findings)
	}

	// Increasing the weight is not part of the handler's reduction guard.
	edit.Weight = 45
	evaluation = evaluateCoachChelle(t, application, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "B-002") {
		t.Fatalf("weight increase must not hit the reduction guard: %+v", evaluation.Findings)
	}

	requireChelleRowsUnchanged(t, application, before)
	if afterRow := coachChelleRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("chelle evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorChelleEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database edit lookup", func(t *testing.T) {
		application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
		rowID := insertCoachChelleRow(t, application, draft, 40)
		edit := draft
		edit.ID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachChelle(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_chelle.update" {
			t.Fatalf("closed database edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", evaluation.Findings)
		}
		if states := coachChelleStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("edit row table missing", func(t *testing.T) {
		application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
		rowID := insertCoachChelleRow(t, application, draft, 40)
		edit := draft
		edit.EditingID = rowID
		if _, err := application.exec(`DROP TABLE chelle`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachChelle(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_chelle.update" {
			t.Fatalf("missing chelle table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing chelle table edit guidance=%+v", evaluation.Findings)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("missing chelle table edit marked a step done: %+v", evaluation.Steps)
			}
		}
	})

	t.Run("open beam facts missing", func(t *testing.T) {
		application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
		rowID := insertCoachChelleRow(t, application, draft, 40)
		edit := draft
		edit.EditingID = rowID
		edit.BeamExitID = 7
		if _, err := application.exec(`DROP TABLE empty_beam_out`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachChelle(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_chelle.update" {
			t.Fatalf("missing empty beam table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing empty beam table edit guidance=%+v", evaluation.Findings)
		}
		if states := coachChelleStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("missing empty beam table edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("yarn facts missing", func(t *testing.T) {
		application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
		rowID := insertCoachChelleRow(t, application, draft, 40)
		edit := draft
		edit.EditingID = rowID
		if _, err := application.exec(`DROP TABLE nakh_khor`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachChelle(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_chelle.update" {
			t.Fatalf("missing yarn out table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing yarn out table edit guidance=%+v", evaluation.Findings)
		}
		if states := coachChelleStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing yarn out table edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("stock facts missing", func(t *testing.T) {
		application, _, _, draft, _, _, _ := newCoachChelleFixture(t)
		rowID := insertCoachChelleRow(t, application, draft, 40)
		edit := draft
		edit.EditingID = rowID
		edit.Weight = 30
		if _, err := application.exec(`DROP TABLE production_waste`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachChelle(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_chelle.update" {
			t.Fatalf("missing waste table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing waste table edit guidance=%+v", evaluation.Findings)
		}
		if states := coachChelleStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing waste table edit step states=%s: %+v", states, evaluation.Steps)
		}
	})
}
