package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestChelleReturnListsOnlyOpenExitsForSelectedWarper(t *testing.T) {
	fixture := newOperationalFixture(t)
	application := fixture.app
	seedYarnInbound(t, fixture, fixture.yarnAID, 100)
	seedWarperExit(t, fixture, "نخ A", 80)
	var otherWarper, otherBeam int64
	if err := application.queryRow(`INSERT INTO chellepich (name_chellepich) VALUES ('چله‌پیچ ب') RETURNING id_chellepich`).Scan(&otherWarper); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT id_kod_navard FROM kod_navard WHERE kod_kod_navard='نورد-۲'`).Scan(&otherBeam); err != nil {
		t.Fatal(err)
	}
	seedBeamExit(t, application, otherBeam, otherWarper, "ارسال به چله‌پیچ ب")
	const description = "ارسال با بار صبح"
	firstExit := seedBeamExit(t, application, fixture.beamID, fixture.warperID, description)

	type option struct {
		ExitID      int64 `json:"exit_id"`
		BeamID      int64 `json:"beam_id"`
		Beam        string
		Date        string
		Description string
	}
	getOptions := func(warperID, entryID int64) []option {
		t.Helper()
		path := fmt.Sprintf("/api/chelle/returnable-beams?pich_id=%d&chelle_id=%d", warperID, entryID)
		response := callOperationalJSON(t, application.chelleReturnableBeams, http.MethodGet, path, nil)
		requireStatus(t, response, http.StatusOK)
		var options []option
		if err := json.Unmarshal(response.Body.Bytes(), &options); err != nil {
			t.Fatal(err)
		}
		return options
	}
	if options := getOptions(fixture.warperID, 0); len(options) != 1 || options[0] != (option{firstExit, fixture.beamID, "نورد-۱", jalaliToday(), description}) {
		t.Fatalf("expected only the chosen warper's dispatch with details: %+v", options)
	}
	if options := getOptions(otherWarper, 0); len(options) != 1 || options[0].BeamID != otherBeam {
		t.Fatalf("wrong options for other warper: %+v", options)
	}
	save := func(id, beamID, exitID int64, number string, weight float64, status int) {
		t.Helper()
		response := callOperationalJSON(t, application.chelle, http.MethodPost, "/api/chelle", map[string]any{
			"id": id, "shom_chelle": number, "nakh_id": fixture.yarnAID, "weight": weight,
			"pich_id": fixture.warperID, "mosh_id": fixture.ownerID, "hambaft": "HB-1",
			"kod_navard_id": beamID, "beam_exit_id": exitID,
		})
		requireStatus(t, response, status)
	}
	save(0, otherBeam, firstExit, "CH-WRONG", 10, http.StatusConflict)
	save(0, fixture.beamID, firstExit, "CH-RETURN", 10, http.StatusOK)
	if options := getOptions(fixture.warperID, 0); len(options) != 0 {
		t.Fatalf("returned beam still offered: %+v", options)
	}
	save(0, fixture.beamID, firstExit, "CH-DUPLICATE-RETURN", 10, http.StatusConflict)
	secondExit := seedBeamExit(t, application, fixture.beamID, fixture.warperID, "ارسال دوباره")
	save(0, fixture.beamID, firstExit, "CH-STALE-CHOICE", 10, http.StatusConflict)
	var entryID int64
	if err := application.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle='CH-RETURN'`).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if options := getOptions(fixture.warperID, entryID); len(options) != 0 {
		t.Fatalf("a newer dispatch was offered for an older entry: %+v", options)
	}
	save(entryID, fixture.beamID, 0, "CH-RETURN", 12, http.StatusOK)
	if options := getOptions(fixture.warperID, 0); len(options) != 1 || options[0].ExitID != secondExit {
		t.Fatalf("editing an existing entry closed the newer dispatch: %+v", options)
	}
}
