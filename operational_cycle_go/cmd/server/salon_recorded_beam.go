package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

type salonRecordedBeam struct {
	machine, shom, hambaft string
	chelleID               int64
	tarPercent, podPercent float64
}

func (a *app) readSalonRecordedBeam(rollID int64) (salonRecordedBeam, error) {
	var beam salonRecordedBeam
	err := a.queryRow(`SELECT COALESCE(machin_salon,''), COALESCE(shom_chelle_salon,''), COALESCE(ham_chelle_salon,''),
		COALESCE(chelle_id_salon,0), COALESCE(tar_percent_salon,50), COALESCE(pod_percent_salon,50)
		FROM salon WHERE id_salon=?`, rollID).Scan(&beam.machine, &beam.shom, &beam.hambaft, &beam.chelleID, &beam.tarPercent, &beam.podPercent)
	return beam, err
}

func (beam salonRecordedBeam) matches(machine string, chelleID int64, shom, hambaft string) bool {
	return beam.belongsTo(machine, chelleID) && sameText(beam.shom, shom) && sameText(beam.hambaft, hambaft)
}

func (beam salonRecordedBeam) belongsTo(machine string, chelleID int64) bool {
	return normalizeStoredMachine(beam.machine) == machine && beam.chelleID == chelleID
}

func writeSalonRecordedBeamError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "طاقه مورد نظر دیگر در فهرست وجود ندارد")
		return
	}
	fail(w, http.StatusInternalServerError, "خواندن اطلاعات طاقه انجام نشد")
}

func (a *app) salonPodOptionsForRoll(w http.ResponseWriter, r *http.Request, machine string, chelleID int64) {
	machine = normalizeStoredMachine(machine)
	rollID, _ := strconv.ParseInt(r.URL.Query().Get("roll_id"), 10, 64)
	if rollID > 0 {
		beam, err := a.readSalonRecordedBeam(rollID)
		if err != nil {
			writeSalonRecordedBeamError(w, err)
			return
		}
		if chelleID > 0 && beam.belongsTo(machine, chelleID) {
			a.writeSalonPodOptions(w, machine, chelleID, beam.shom)
			return
		}
	}
	a.salonPodOptions(w, machine, chelleID)
}
