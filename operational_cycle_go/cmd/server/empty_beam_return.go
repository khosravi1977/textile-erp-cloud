package main

import "database/sql"

const emptyBeamReturnMatch = `c.codnavard_chelle=e.kod_navard
	AND c.pich_chelle=e.chellepich_name
	AND COALESCE(c.tarikh_chelle,'')>=COALESCE(e.tarikh_empty_beam_out,'')
	AND (e.chelle_id_at_exit IS NULL OR c.id_chelle>e.chelle_id_at_exit)`

const emptyBeamPendingMatch = `NOT EXISTS (SELECT 1 FROM chelle c WHERE ` + emptyBeamReturnMatch + `)`

func (a *app) lockEmptyBeamTx(tx *sql.Tx, beam string) error {
	if a.dialect != "postgres" {
		return nil
	}
	_, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1))`, beam)
	return err
}
