package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBasicLookupCanRenameAndSafelyDelete(t *testing.T) {
	db, err := sql.Open("sqlite", "file:basic-lookup-crud-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}

	callKind := func(kind, method, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api/basic/"+kind, bytes.NewBufferString(body))
		response := httptest.NewRecorder()
		application.basic(response, request)
		return response
	}
	call := func(method, body string) *httptest.ResponseRecorder {
		return callKind("customers", method, body)
	}
	lookup := func(response *httptest.ResponseRecorder) []lookupItem {
		t.Helper()
		var items []lookupItem
		if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
			t.Fatalf("decode customer lookup: %v; body=%s", err, response.Body.String())
		}
		return items
	}
	findID := func(items []lookupItem, name string) int64 {
		t.Helper()
		for _, item := range items {
			if item.Name == name {
				return item.ID
			}
		}
		t.Fatalf("customer %q was not found in %#v", name, items)
		return 0
	}

	created := call(http.MethodPost, "{\"name\":\"روسری+250_راه راه\"}")
	if created.Code != http.StatusOK {
		t.Fatalf("create customer failed: %d %s", created.Code, created.Body.String())
	}
	customerID := findID(lookup(created), "روسری+250_راه راه")
	if _, err := application.exec(`INSERT INTO nakh_vor (moshname_nakh_vor,nakh_name_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor) VALUES ('روسری+250_راه راه','نخ تست','HB-1',10)`); err != nil {
		t.Fatal(err)
	}

	renamed := call(http.MethodPut, "{\"id\":"+strconv.FormatInt(customerID, 10)+",\"name\":\"روسری راه‌راه ۲۵۰\"}")
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename customer failed: %d %s", renamed.Code, renamed.Body.String())
	}
	if got := findID(lookup(renamed), "روسری راه‌راه ۲۵۰"); got != customerID {
		t.Fatalf("rename changed customer id: got %d, want %d", got, customerID)
	}
	var historicalCustomer string
	if err := application.queryRow(`SELECT moshname_nakh_vor FROM nakh_vor WHERE hambaft_nakh_vor='HB-1'`).Scan(&historicalCustomer); err != nil || historicalCustomer != "روسری راه‌راه ۲۵۰" {
		t.Fatalf("rename did not preserve historical customer resolution: got %q err=%v", historicalCustomer, err)
	}
	sharedName := "نام مشترک مشتری و چله‌پیچ"
	if _, err := application.exec("INSERT INTO mosh_name (name_mosh) VALUES (?)", sharedName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec("INSERT INTO chellepich (name_chellepich) VALUES (?)", sharedName); err != nil {
		t.Fatal(err)
	}
	var sharedCustomerID, sharedWarperID int64
	if err := application.queryRow("SELECT id_mosh_name FROM mosh_name WHERE name_mosh=?", sharedName).Scan(&sharedCustomerID); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow("SELECT id_chellepich FROM chellepich WHERE name_chellepich=?", sharedName).Scan(&sharedWarperID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_khor (moshname_nakh_khor,owner_mosh_nakh_khor,nakh_name_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,destination_type_nakh_khor) VALUES (?, 'مالک', 'نخ تست', 'HB-2', -1, 'warper'), (?, 'مالک', 'نخ تست', 'HB-2', -1, 'other')`, sharedName, sharedName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec("INSERT INTO v_kh_moto (person) VALUES (?)", "اپراتور قدیم"); err != nil {
		t.Fatal(err)
	}
	var operatorID int64
	if _, err := application.exec("INSERT INTO operator_name (name_operator) VALUES (?)", "اپراتور قدیم"); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow("SELECT id_operator FROM operator_name WHERE name_operator=?", "اپراتور قدیم").Scan(&operatorID); err != nil {
		t.Fatal(err)
	}
	operatorRename := callKind("operators", http.MethodPut, "{\"id\":"+strconv.FormatInt(operatorID, 10)+",\"name\":\"اپراتور جدید\"}")
	if operatorRename.Code != http.StatusOK {
		t.Fatalf("operator rename failed: %d %s", operatorRename.Code, operatorRename.Body.String())
	}
	var renamedOperator string
	if err := application.queryRow("SELECT person FROM v_kh_moto").Scan(&renamedOperator); err != nil || renamedOperator != "اپراتور جدید" {
		t.Fatalf("operator rename did not update miscellaneous movement history: got %q err=%v", renamedOperator, err)
	}
	customerRename := call(http.MethodPut, "{\"id\":"+strconv.FormatInt(sharedCustomerID, 10)+",\"name\":\"مشتری تازه\"}")
	if customerRename.Code != http.StatusOK {
		t.Fatalf("customer rename failed: %d %s", customerRename.Code, customerRename.Body.String())
	}
	var otherDestination, warperDestination string
	if err := application.queryRow("SELECT moshname_nakh_khor FROM nakh_khor WHERE destination_type_nakh_khor='other'").Scan(&otherDestination); err != nil || otherDestination != "مشتری تازه" {
		t.Fatalf("customer rename did not update customer destination: got %q err=%v", otherDestination, err)
	}
	if err := application.queryRow("SELECT moshname_nakh_khor FROM nakh_khor WHERE destination_type_nakh_khor='warper'").Scan(&warperDestination); err != nil || warperDestination != sharedName {
		t.Fatalf("customer rename changed a same-named warper destination: got %q err=%v", warperDestination, err)
	}
	warperRename := callKind("warpers", http.MethodPut, "{\"id\":"+strconv.FormatInt(sharedWarperID, 10)+",\"name\":\"چله‌پیچ تازه\"}")
	if warperRename.Code != http.StatusOK {
		t.Fatalf("warper rename failed: %d %s", warperRename.Code, warperRename.Body.String())
	}
	if err := application.queryRow("SELECT moshname_nakh_khor FROM nakh_khor WHERE destination_type_nakh_khor='warper'").Scan(&warperDestination); err != nil || warperDestination != "چله‌پیچ تازه" {
		t.Fatalf("warper rename did not update warper destination: got %q err=%v", warperDestination, err)
	}
	if err := application.queryRow("SELECT moshname_nakh_khor FROM nakh_khor WHERE destination_type_nakh_khor='other'").Scan(&otherDestination); err != nil || otherDestination != "مشتری تازه" {
		t.Fatalf("warper rename changed customer destination: got %q err=%v", otherDestination, err)
	}

	second := call(http.MethodPost, "{\"name\":\"مشتری دوم\"}")
	if second.Code != http.StatusOK {
		t.Fatalf("create second customer failed: %d %s", second.Code, second.Body.String())
	}
	secondID := findID(lookup(second), "مشتری دوم")
	duplicate := call(http.MethodPut, "{\"id\":"+strconv.FormatInt(customerID, 10)+",\"name\":\"مشتری دوم\"}")
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate rename should be rejected, got %d %s", duplicate.Code, duplicate.Body.String())
	}

	if _, err := application.exec("CREATE TABLE basic_customer_reference (customer_id INTEGER NOT NULL REFERENCES mosh_name(id_mosh_name))"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec("INSERT INTO basic_customer_reference (customer_id) VALUES (?)", secondID); err != nil {
		t.Fatal(err)
	}
	blockedDelete := call(http.MethodDelete, "{\"id\":"+strconv.FormatInt(secondID, 10)+"}")
	if blockedDelete.Code != http.StatusOK {
		t.Fatalf("referenced customer should be safely archived, got %d %s", blockedDelete.Code, blockedDelete.Body.String())
	}
	var preserved int
	if err := application.queryRow("SELECT COUNT(*) FROM mosh_name WHERE id_mosh_name=?", secondID).Scan(&preserved); err != nil || preserved != 1 {
		t.Fatalf("archived referenced customer was not preserved: count=%d err=%v", preserved, err)
	}
	var references int
	if err := application.queryRow("SELECT COUNT(*) FROM basic_customer_reference WHERE customer_id=?", secondID).Scan(&references); err != nil || references != 1 {
		t.Fatalf("reference to archived customer was lost: count=%d err=%v", references, err)
	}
	for _, item := range lookup(blockedDelete) {
		if item.ID == secondID {
			t.Fatalf("archived customer remains selectable: %#v", item)
		}
	}

	deleted := call(http.MethodDelete, "{\"id\":"+strconv.FormatInt(customerID, 10)+"}")
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete unused customer failed: %d %s", deleted.Code, deleted.Body.String())
	}
	for _, item := range lookup(deleted) {
		if item.ID == customerID {
			t.Fatalf("archived customer remains in lookup: %#v", item)
		}
	}
	if err := application.queryRow("SELECT COUNT(*) FROM mosh_name WHERE id_mosh_name=? AND is_active=0", customerID).Scan(&preserved); err != nil || preserved != 1 {
		t.Fatalf("archived customer data was not retained: count=%d err=%v", preserved, err)
	}
	restored := call(http.MethodPost, "{\"name\":\"روسری راه‌راه ۲۵۰\"}")
	if restored.Code != http.StatusOK || findID(lookup(restored), "روسری راه‌راه ۲۵۰") != customerID {
		t.Fatalf("adding an archived name should restore its existing entry: %d %s", restored.Code, restored.Body.String())
	}

	if _, err := application.exec("INSERT INTO service_type (name_service_type) VALUES (?)", "سرویس تست"); err != nil {
		t.Fatal(err)
	}
	var serviceTypeID int64
	if err := application.queryRow("SELECT id_service_type FROM service_type WHERE name_service_type=?", "سرویس تست").Scan(&serviceTypeID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec("INSERT INTO machinery_service (service_type_id) VALUES (?)", serviceTypeID); err != nil {
		t.Fatal(err)
	}
	serviceRequest := httptest.NewRequest(http.MethodDelete, "/api/basic/serviceTypes", bytes.NewBufferString("{\"id\":"+strconv.FormatInt(serviceTypeID, 10)+"}"))
	serviceResponse := httptest.NewRecorder()
	application.basic(serviceResponse, serviceRequest)
	if serviceResponse.Code != http.StatusOK {
		t.Fatalf("referenced service type should be archived without losing history, got %d %s", serviceResponse.Code, serviceResponse.Body.String())
	}
	var preservedServiceType string
	if err := application.queryRow("SELECT st.name_service_type FROM machinery_service ms LEFT JOIN service_type st ON st.id_service_type=ms.service_type_id WHERE ms.service_type_id=?", serviceTypeID).Scan(&preservedServiceType); err != nil || preservedServiceType != "سرویس تست" {
		t.Fatalf("service history lost its type after archive: got %q err=%v", preservedServiceType, err)
	}
}

func TestMobileLoadingSessionTransfersValidatedTaghe(t *testing.T) {
	db, err := sql.Open("sqlite", "file:mobile-loading-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon) VALUES (101,25.5,7.2,'1','پارچه تست','P','T','C-1')`); err != nil {
		t.Fatal(err)
	}
	sessionRequest := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	sessionResponse := httptest.NewRecorder()
	if err := application.createSession(sessionResponse, sessionRequest, sessionInfo{UserID: 1, CompanyID: 1, Username: "admin", Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	cookies := sessionResponse.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("operational session cookie was not created")
	}
	authCookie := cookies[0]
	createRequest := httptest.NewRequest(http.MethodPost, "/api/out-invoice/mobile-sessions", bytes.NewBufferString(`{"invoice_no":"INV-1","customer":"مشتری","kala":"پارچه تست"}`))
	createRequest.AddCookie(authCookie)
	createResponse := httptest.NewRecorder()
	application.createLoadingSession(createResponse, createRequest)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("create session failed: %d %s", createResponse.Code, createResponse.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil || created.Token == "" {
		t.Fatalf("invalid session response: %v %s", err, createResponse.Body.String())
	}
	previewRequest := httptest.NewRequest(http.MethodPost, "/api/loading/"+created.Token+"/scan", bytes.NewBufferString(`{"code":"101"}`))
	previewRequest.AddCookie(authCookie)
	previewResponse := httptest.NewRecorder()
	application.loadingMobile(previewResponse, previewRequest)
	if previewResponse.Code != http.StatusOK {
		t.Fatalf("preview taghe failed: %d %s", previewResponse.Code, previewResponse.Body.String())
	}
	var preview struct {
		Item record `json:"item"`
	}
	if err := json.Unmarshal(previewResponse.Body.Bytes(), &preview); err != nil || preview.Item["id"] == nil {
		t.Fatalf("invalid preview response: %v %s", err, previewResponse.Body.String())
	}
	beforeConfirmRequest := httptest.NewRequest(http.MethodGet, "/api/loading/"+created.Token, nil)
	beforeConfirmRequest.AddCookie(authCookie)
	beforeConfirmResponse := httptest.NewRecorder()
	application.loadingMobile(beforeConfirmResponse, beforeConfirmRequest)
	var beforeConfirm struct {
		Totals struct {
			Count int `json:"count"`
		} `json:"totals"`
	}
	if err := json.Unmarshal(beforeConfirmResponse.Body.Bytes(), &beforeConfirm); err != nil || beforeConfirm.Totals.Count != 0 {
		t.Fatalf("preview registered taghe before confirmation: %v %s", err, beforeConfirmResponse.Body.String())
	}
	addRequest := httptest.NewRequest(http.MethodPost, "/api/loading/"+created.Token+"/confirm", bytes.NewBufferString(`{"code":"101"}`))
	addRequest.AddCookie(authCookie)
	addResponse := httptest.NewRecorder()
	application.loadingMobile(addResponse, addRequest)
	if addResponse.Code != http.StatusOK {
		t.Fatalf("add taghe failed: %d %s", addResponse.Code, addResponse.Body.String())
	}
	statusRequest := httptest.NewRequest(http.MethodGet, "/api/loading/"+created.Token, nil)
	statusRequest.AddCookie(authCookie)
	statusResponse := httptest.NewRecorder()
	application.loadingMobile(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("read session failed: %d %s", statusResponse.Code, statusResponse.Body.String())
	}
	var status struct {
		Totals struct {
			Count int `json:"count"`
		} `json:"totals"`
		Items []record `json:"items"`
	}
	if err := json.Unmarshal(statusResponse.Body.Bytes(), &status); err != nil || status.Totals.Count != 1 || len(status.Items) != 1 {
		t.Fatalf("unexpected mobile session payload: %v %s", err, statusResponse.Body.String())
	}
}

func TestOutInvoiceSaveValidatesAndPersists(t *testing.T) {
	db, err := sql.Open("sqlite", "file:out-invoice-save-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,kala_salon) VALUES (101,25.5,7.2,'1','پارچه تست')`); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/out-invoice", bytes.NewBufferString(`{
		"invoice_no":" INV-100 ","sanad_no":" 000123 ","customer":" مشتری تست ","kala":" پارچه تست ","items":["101","101"]
	}`))
	response := httptest.NewRecorder()
	application.outInvoice(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("save invoice failed: %d %s", response.Code, response.Body.String())
	}
	var saved struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &saved); err != nil || !saved.Success {
		t.Fatalf("unexpected save response: %v %s", err, response.Body.String())
	}
	var count int
	var customer, sanad string
	if err := application.queryRow(`SELECT COUNT(*), MIN(mosh_f_khor), MIN(shomare_sanad) FROM f_khor WHERE shom_f_khor=?`, "INV-100").Scan(&count, &customer, &sanad); err != nil {
		t.Fatal(err)
	}
	if count != 1 || customer != "مشتری تست" || sanad != "000123" {
		t.Fatalf("invoice was not normalized and saved correctly: count=%d customer=%q sanad=%q", count, customer, sanad)
	}

	conflictRequest := httptest.NewRequest(http.MethodPost, "/api/out-invoice", bytes.NewBufferString(`{
		"invoice_no":"INV-101","sanad_no":"000124","customer":"مشتری دوم","kala":"پارچه تست","items":["101"]
	}`))
	conflictResponse := httptest.NewRecorder()
	application.outInvoice(conflictResponse, conflictRequest)
	if conflictResponse.Code != http.StatusConflict {
		t.Fatalf("sold taghe must be rejected: %d %s", conflictResponse.Code, conflictResponse.Body.String())
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM f_khor`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("conflicting save changed invoice rows: count=%d err=%v", count, err)
	}
}

func TestEmptyBeamOutRejectsDuplicateUntilReturn(t *testing.T) {
	db, err := sql.Open("sqlite", "file:empty-beam-out-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	post := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/empty-beam-out", bytes.NewBufferString(`{"beam":"A1","warper":"W-1"}`))
		response := httptest.NewRecorder()
		application.emptyBeamOut(response, request)
		return response
	}
	list := func() []struct{ Status string } {
		t.Helper()
		response := httptest.NewRecorder()
		application.emptyBeamOut(response, httptest.NewRequest(http.MethodGet, "/api/empty-beam-out", nil))
		var rows []struct{ Status string }
		if err := json.Unmarshal(response.Body.Bytes(), &rows); response.Code != http.StatusOK || err != nil {
			t.Fatalf("read exits: %d %s", response.Code, response.Body.String())
		}
		return rows
	}
	if _, err := application.exec(`INSERT INTO chelle(tarikh_chelle,shom_chelle,pich_chelle,codnavard_chelle,machin_chelle) VALUES(?,?,?,?,?)`, jalaliToday(), "CH-ON-3", "W-1", "A1", "3"); err != nil {
		t.Fatal(err)
	}
	if response := post(); response.Code != http.StatusOK {
		t.Fatalf("beam from machine 3 without a replacement could not exit: %d %s", response.Code, response.Body.String())
	}
	if rows := list(); len(rows) != 1 || rows[0].Status != "نزد چله‌پیچ" {
		t.Fatalf("existing same-day beam entry incorrectly closed the exit: %+v", rows)
	}
	if response := post(); response.Code != http.StatusConflict {
		t.Fatalf("duplicate unresolved empty beam exit was allowed: %d %s", response.Code, response.Body.String())
	}
	if _, err := application.exec(`INSERT INTO chelle(tarikh_chelle,shom_chelle,pich_chelle,codnavard_chelle) VALUES(?,?,?,?)`, jalaliToday(), "CH-1", "W-1", "A1"); err != nil {
		t.Fatal(err)
	}
	if rows := list(); len(rows) != 1 || rows[0].Status != "برگشته" {
		t.Fatalf("new same-day beam entry did not close the exit: %+v", rows)
	}
	if response := post(); response.Code != http.StatusOK {
		t.Fatalf("returned beam could not exit again: %d %s", response.Code, response.Body.String())
	}
	if rows := list(); len(rows) != 2 || rows[0].Status != "نزد چله‌پیچ" || rows[1].Status != "برگشته" {
		t.Fatalf("reused a previous beam entry as the new return: %+v", rows)
	}
}

func TestOperationalSessionUsesOpaqueServerSideToken(t *testing.T) {
	application := &app{sessions: map[string]sessionInfo{}}
	request := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	response := httptest.NewRecorder()
	if err := application.createSession(response, request, sessionInfo{UserID: 8, CompanyID: 4, Username: "tester", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) == 0 || len(cookies[0].Value) < 64 {
		t.Fatal("opaque session token was not created")
	}
	check := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	check.AddCookie(cookies[0])
	verified, ok := application.currentSession(check)
	if !ok || verified.CompanyID != 4 || verified.Username != "tester" {
		t.Fatalf("server-side session could not be read: %#v", verified)
	}
	tampered := *cookies[0]
	tampered.Value += "00"
	tamperedRequest := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	tamperedRequest.AddCookie(&tampered)
	if _, ok := application.currentSession(tamperedRequest); ok {
		t.Fatal("tampered session token must be rejected")
	}
}

func TestPortalManagerRespectsAssignedMenus(t *testing.T) {
	db, err := sql.Open("sqlite", "file:portal-menu-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES(5,'reports',1),(5,'database',0)`); err != nil {
		t.Fatal(err)
	}
	if allowed, err := application.userHasMenuAccess(5, "manager", "reports"); err != nil || !allowed {
		t.Fatalf("assigned report menu denied: allowed=%v err=%v", allowed, err)
	}
	if allowed, err := application.userHasMenuAccess(5, "manager", "database"); err != nil || allowed {
		t.Fatalf("unassigned restricted menu allowed: allowed=%v err=%v", allowed, err)
	}
}

func TestAdvisorMenuIsSeededAndReadOnlyUsersCanOpenIt(t *testing.T) {
	db, err := sql.Open("sqlite", "file:advisor-menu-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	var name string
	var restricted int
	if err := application.queryRow(`SELECT menu_name, is_restricted FROM menu_items WHERE menu_key='advisor'`).Scan(&name, &restricted); err != nil {
		t.Fatal(err)
	}
	if name != "تحلیل و مشاور هوشمند" || restricted != 0 {
		t.Fatalf("unexpected advisor menu: name=%q restricted=%d", name, restricted)
	}
	if allowed, err := application.userHasMenuAccess(99, "viewer", "advisor"); err != nil || !allowed {
		t.Fatalf("advisor must be available as read-only analysis: allowed=%v err=%v", allowed, err)
	}
}

func TestMiscMovementMenuIsSeeded(t *testing.T) {
	db, err := sql.Open("sqlite", "file:misc-movement-menu-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	var name string
	var restricted int
	if err := application.queryRow(`SELECT menu_name, is_restricted FROM menu_items WHERE menu_key='v-kh-moto'`).Scan(&name, &restricted); err != nil {
		t.Fatal(err)
	}
	if name != "ورودی/خروجی متفرقه" || restricted != 0 {
		t.Fatalf("unexpected misc movement menu: name=%q restricted=%d", name, restricted)
	}
	if allowed, err := application.userHasMenuAccess(99, "manager", "v-kh-moto"); err != nil || !allowed {
		t.Fatalf("misc movement must be available to managers: allowed=%v err=%v", allowed, err)
	}
}

func TestAdvisorPayloadUsesOperationalManagementData(t *testing.T) {
	db, err := sql.Open("sqlite", "file:advisor-payload-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/advisor", nil)
	response := httptest.NewRecorder()
	application.managementReport(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("advisor payload failed: %d %s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"today", "month", "machines", "stock", "notifications", "data_quality"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("advisor payload is missing %q: %#v", key, payload)
		}
	}
}

func TestPortalSessionMenusComeOnlyFromCentralAccess(t *testing.T) {
	db, err := sql.Open("sqlite", "file:portal-central-menu-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}

	allowed := portalMenuKeySet([]string{"dashboard", "reports", "users"})
	menus := application.portalMenus(allowed)
	if len(menus) != 2 {
		t.Fatalf("expected only centrally assigned menus, got %#v", menus)
	}
	for _, menu := range menus {
		if menu["menu_key"] == "users" {
			t.Fatal("portal session exposed duplicate user management")
		}
	}

	sessionRequest := httptest.NewRequest(http.MethodPost, "/api/portal/session", nil)
	sessionResponse := httptest.NewRecorder()
	if err := application.createSession(sessionResponse, sessionRequest, sessionInfo{
		UserID: 1, CompanyID: 1, Username: "portal-manager", Role: "manager", Portal: true, MenuKeys: allowed,
	}); err != nil {
		t.Fatal(err)
	}
	cookies := sessionResponse.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("portal session cookie was not created")
	}

	okRequest := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	okRequest.AddCookie(cookies[0])
	okResponse := httptest.NewRecorder()
	application.requireMenu("dashboard", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})(okResponse, okRequest)
	if okResponse.Code != http.StatusNoContent {
		t.Fatalf("centrally assigned menu was denied: %d %s", okResponse.Code, okResponse.Body.String())
	}

	deniedRequest := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	deniedRequest.AddCookie(cookies[0])
	deniedResponse := httptest.NewRecorder()
	application.requireMenu("users", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})(deniedResponse, deniedRequest)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("portal user management must be denied, got %d: %s", deniedResponse.Code, deniedResponse.Body.String())
	}
}

func TestMachineNumberNormalizationRepairsLegacyDecimals(t *testing.T) {
	db, err := sql.Open("sqlite", "file:machine-normalization-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`INSERT INTO chelle(shom_chelle,machin_chelle) VALUES('CH-7','7.0')`,
		`INSERT INTO gere(shom_chelle_gere,machin_gere) VALUES('CH-7','7.0')`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon) VALUES('7.0','P-7',10)`,
		`INSERT INTO salon(id_salon,machin_salon,shom_chelle_salon) VALUES(1,'7.0','CH-7')`,
		`INSERT INTO production_waste(machine,shom_chelle,waste_type,weight,reason) VALUES('7.0','CH-7','pod',1,'test')`,
		`INSERT INTO machine_formul(machine,tar_percent,pod_percent) VALUES('7',60,40)`,
		`INSERT INTO machine_formul(machine,tar_percent,pod_percent) VALUES('7.0',62,38)`,
	}
	for _, statement := range statements {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := application.normalizeMachineNumbers(); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ table, column string }{
		{"chelle", "machin_chelle"}, {"gere", "machin_gere"},
		{"nakh_salon", "shom_machin_nakh_salon"}, {"salon", "machin_salon"},
		{"production_waste", "machine"},
	} {
		var value string
		if err := application.queryRow(`SELECT ` + check.column + ` FROM ` + check.table + ` LIMIT 1`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if value != "7" {
			t.Fatalf("%s.%s was not normalized: %q", check.table, check.column, value)
		}
	}
	var formulaCount int
	var tarPercent, podPercent float64
	if err := application.queryRow(`SELECT COUNT(*),MAX(tar_percent),MAX(pod_percent) FROM machine_formul WHERE machine='7'`).Scan(&formulaCount, &tarPercent, &podPercent); err != nil {
		t.Fatal(err)
	}
	if formulaCount != 1 || tarPercent != 62 || podPercent != 38 {
		t.Fatalf("latest duplicate formula was not preserved: count=%d tar=%v pod=%v", formulaCount, tarPercent, podPercent)
	}
	var archived int
	if err := application.queryRow(`SELECT COUNT(*) FROM machine_formul_archive WHERE canonical_machine='7'`).Scan(&archived); err != nil || archived != 1 {
		t.Fatalf("duplicate formula was not archived: count=%d err=%v", archived, err)
	}
}

func TestNakhSalonCreateAndEditAcceptLegacyMachineDecimal(t *testing.T) {
	db, err := sql.Open("sqlite", "file:nakh-salon-machine-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO mosh_name(name_mosh) VALUES('PAREGOL')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_name(name_nakh_name) VALUES('YARN-7')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,hambaft_chelle,mosh_chelle,nakh_chelle) VALUES(1,'CH-7','7.0','HB-7','PAREGOL','YARN-7')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_vor(w_vor_nakh_vor,moshname_nakh_vor,hambaft_nakh_vor,nakh_name_nakh_vor) VALUES(100,'PAREGOL','HB-7','YARN-7')`); err != nil {
		t.Fatal(err)
	}
	post := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/nakh-salon", bytes.NewBufferString(body))
		response := httptest.NewRecorder()
		application.nakhSalon(response, request)
		return response
	}
	created := post(`{"machine":"7","ham_nakh":"HB-7","weight":20,"chelle_id":1,"mosh_name":"PAREGOL","nakh_name":"YARN-7","vor_khor":"vorud"}`)
	if created.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", created.Code, created.Body.String())
	}
	updated := post(`{"id":1,"machine":"7.0","ham_nakh":"HB-7","weight":25,"chelle_id":1,"mosh_name":"PAREGOL","nakh_name":"YARN-7","vor_khor":"vorud"}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("edit failed: %d %s", updated.Code, updated.Body.String())
	}
	var machine string
	var weight float64
	if err := application.queryRow(`SELECT shom_machin_nakh_salon,w_nakh_salon FROM nakh_salon WHERE id_nakh_salon=1`).Scan(&machine, &weight); err != nil {
		t.Fatal(err)
	}
	if machine != "7" || weight != 25 {
		t.Fatalf("edited yarn entry was not canonical: machine=%q weight=%v", machine, weight)
	}
}

func TestSalonDefaultsReturnsTwoLatestDistinctPodHambafts(t *testing.T) {
	db, err := sql.Open("sqlite", "file:salon-pod-options-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	for _, hambaft := range []string{"HB-OLD", "HB-CURRENT", "HB-CURRENT", "HB-NEW"} {
		if _, err := application.exec(`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,vor_khor_nakh_salon) VALUES('8.0',?,10,'vorud')`, hambaft); err != nil {
			t.Fatal(err)
		}
	}
	items := application.recentMachinePodHambafts("8", 2)
	if len(items) != 2 || items[0] != "HB-NEW" || items[1] != "HB-CURRENT" {
		t.Fatalf("unexpected pod hambaft options: %#v", items)
	}
}

func TestSalonPodOptionsLimitsResultsToTwoLatestHambafts(t *testing.T) {
	db, err := sql.Open("sqlite", "file:salon-pod-options-handler-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle) VALUES(1,'CH-8','8')`); err != nil {
		t.Fatal(err)
	}
	for _, hambaft := range []string{"HB-OLD", "HB-CURRENT", "HB-NEW"} {
		if _, err := application.exec(`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon) VALUES('8',?,10,'CH-8',1)`, hambaft); err != nil {
			t.Fatal(err)
		}
	}
	response := httptest.NewRecorder()
	application.salonPodOptions(response, "8", 1)
	if response.Code != http.StatusOK {
		t.Fatalf("pod options failed: %d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Items []struct {
			Hambaft string `json:"hambaft"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 2 || payload.Items[0].Hambaft != "HB-NEW" || payload.Items[1].Hambaft != "HB-CURRENT" {
		t.Fatalf("unexpected pod options response: %#v", payload.Items)
	}
}

func TestSalonPodOptionsAllowsPreviousOfTwoRecentChelles(t *testing.T) {
	db, err := sql.Open("sqlite", "file:salon-previous-chelle-pod-options-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := application.exec(`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle) VALUES
		(1,'CH-PREVIOUS',''),(2,'CH-CURRENT','8')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO gere(id_gere,tarikh_gere,shom_chelle_gere,machin_gere,chelle_id_gere) VALUES
		(1,'1405/05/01','CH-PREVIOUS','8.0',1),(2,'1405/05/02','CH-CURRENT','8',2)`); err != nil {
		t.Fatal(err)
	}
	for _, hambaft := range []string{"HB-OLD", "HB-CURRENT", "HB-NEW"} {
		if _, err := application.exec(`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon) VALUES('8.0',?,10,'CH-PREVIOUS',1)`, hambaft); err != nil {
			t.Fatal(err)
		}
	}
	responseChannel := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		response := httptest.NewRecorder()
		application.salonPodOptions(response, "8", 1)
		responseChannel <- response
	}()
	var response *httptest.ResponseRecorder
	select {
	case response = <-responseChannel:
	case <-time.After(2 * time.Second):
		// Let a broken implementation unwind so the test can report the deadlock
		// instead of leaving the SQLite connection occupied indefinitely.
		db.SetMaxOpenConns(2)
		<-responseChannel
		t.Fatal("pod options deadlocked while resolving a previous chelle with one database connection")
	}
	if response.Code != http.StatusOK {
		t.Fatalf("previous chelle pod options failed: %d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Items []struct {
			Hambaft string `json:"hambaft"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 2 || payload.Items[0].Hambaft != "HB-NEW" || payload.Items[1].Hambaft != "HB-CURRENT" {
		t.Fatalf("unexpected previous chelle pod options: %#v", payload.Items)
	}
	id, _, shom, err := application.productionChelleInfo("8", 1, "CH-PREVIOUS")
	if err != nil || id != 1 || shom != "CH-PREVIOUS" {
		t.Fatalf("previous chelle was not accepted for production: id=%d shom=%q err=%v", id, shom, err)
	}
}

func TestExpensesSavePersistsTarikhAndPayAccount(t *testing.T) {
	db, err := sql.Open("sqlite", "file:expenses-pay-account-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO hazine (onvan_hazine) VALUES ('برق')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO operator_name (name_operator) VALUES ('جواد')`); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/expenses", bytes.NewBufferString(`{
		"hazine_id":1,"operator_id":1,"weaver_id":0,"mablagh":250000,"description":"صورت حساب برق","sanad_no":"S-1",
		"tarikh":"۱۴۰۵/۰۶/۱۰","pay_account":"bank-melli","pay_account_name":"بانک ملی"
	}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	application.expenses(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expense save failed: %d %s", response.Code, response.Body.String())
	}
	var tarikh, payAccount, payName string
	if err := application.queryRow(`SELECT tarikh_h_rozmare, pay_account, pay_account_name FROM h_rozmare WHERE shomare_sanad='S-1'`).Scan(&tarikh, &payAccount, &payName); err != nil {
		t.Fatal(err)
	}
	if tarikh != "1405/06/10" || payAccount != "bank-melli" || payName != "بانک ملی" {
		t.Fatalf("expense row wrong: tarikh=%q pay=%q name=%q", tarikh, payAccount, payName)
	}

	update := httptest.NewRequest(http.MethodPost, "/api/expenses", bytes.NewBufferString(`{
		"id":1,"hazine_id":1,"operator_id":1,"weaver_id":0,"mablagh":260000,"description":"اصلاح","sanad_no":"S-1",
		"tarikh":"2026-09-01","pay_account":"bank-melli","pay_account_name":"بانک ملی"
	}`))
	update.Header.Set("Content-Type", "application/json")
	updateResponse := httptest.NewRecorder()
	application.expenses(updateResponse, update)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("expense update failed: %d %s", updateResponse.Code, updateResponse.Body.String())
	}
	if err := application.queryRow(`SELECT tarikh_h_rozmare, mablagh_h_rozmare FROM h_rozmare WHERE id_h_rozmare=1`).Scan(&tarikh, new(float64)); err != nil {
		t.Fatal(err)
	}
	if tarikh != "1405/06/10" {
		t.Fatalf("gregorian tarikh was not converted to jalali on update: %q", tarikh)
	}
}

func TestFinancialAccountsHandlerReturnsEmptyOnSQLite(t *testing.T) {
	db, err := sql.Open("sqlite", "file:financial-accounts-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	application := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/financial-accounts", nil)
	application.financialAccounts(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("financial accounts failed: %d", response.Code)
	}
	var payload struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Accounts) != 0 {
		t.Fatalf("sqlite must return an empty account list, got %#v", payload.Accounts)
	}
}

func TestNormalizeExpenseTarikhAcceptsJalaliGregorianAndPersianDigits(t *testing.T) {
	cases := map[string]string{
		"1405/06/10": "1405/06/10",
		"۱۴۰۵/۶/۱۰":  "1405/06/10",
		"1405-6-10":  "1405/06/10",
		"":           "",
	}
	for input, want := range cases {
		got, err := normalizeExpenseTarikh(input)
		if err != nil {
			t.Fatalf("normalizeExpenseTarikh(%q) failed: %v", input, err)
		}
		if want != "" && got != want {
			t.Fatalf("normalizeExpenseTarikh(%q) = %q, want %q", input, got, want)
		}
		if want == "" && len(got) != 10 {
			t.Fatalf("empty input must default to today (YYYY/MM/DD), got %q", got)
		}
	}
	if _, err := normalizeExpenseTarikh("1405/13/40"); err == nil {
		t.Fatal("invalid jalali month/day must be rejected")
	}
	if _, err := normalizeExpenseTarikh("not-a-date"); err == nil {
		t.Fatal("garbage must be rejected")
	}
	if got, err := normalizeExpenseTarikh("2026-09-01"); err != nil || got != "1405/06/10" {
		t.Fatalf("gregorian conversion wrong: %q err=%v", got, err)
	}
}

func TestLabelHeaderSettingDefaultsAndPersists(t *testing.T) {
	db, err := sql.Open("sqlite", "file:label-header-settings-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}

	call := func(method, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api/label-settings", bytes.NewBufferString(body))
		response := httptest.NewRecorder()
		application.labelSettings(response, request)
		return response
	}
	decodeHeader := func(response *httptest.ResponseRecorder) string {
		t.Helper()
		var payload struct {
			Header string `json:"header"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode label settings: %v; body=%s", err, response.Body.String())
		}
		return payload.Header
	}

	if got := decodeHeader(call(http.MethodGet, "")); got != defaultLabelHeader {
		t.Fatalf("default label header = %q, want %q", got, defaultLabelHeader)
	}

	saved := call(http.MethodPost, `{"header":"  نساجی اطلس  "}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("save label header failed: %d %s", saved.Code, saved.Body.String())
	}
	if got := decodeHeader(saved); got != "نساجی اطلس" {
		t.Fatalf("saved label header = %q, want %q", got, "نساجی اطلس")
	}
	if got := decodeHeader(call(http.MethodGet, "")); got != "نساجی اطلس" {
		t.Fatalf("persisted label header = %q, want %q", got, "نساجی اطلس")
	}

	cleared := call(http.MethodPost, `{"header":""}`)
	if cleared.Code != http.StatusOK {
		t.Fatalf("clear label header failed: %d %s", cleared.Code, cleared.Body.String())
	}
	if got := decodeHeader(call(http.MethodGet, "")); got != "" {
		t.Fatalf("cleared label header = %q, want empty", got)
	}

	tooLong := call(http.MethodPost, `{"header":"`+strings.Repeat("ا", labelHeaderMaxRunes+1)+`"}`)
	if tooLong.Code != http.StatusBadRequest {
		t.Fatalf("overlong label header status = %d, want %d", tooLong.Code, http.StatusBadRequest)
	}
	if got := decodeHeader(call(http.MethodGet, "")); got != "" {
		t.Fatalf("rejected label header must not change stored value, got %q", got)
	}
}


func TestOperationalExpenseEditAndDeleteFailClosedUntilLedgerReversal(t *testing.T) {
	db, err := sql.Open("sqlite", "file:operational-expense-reversal-guard-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	application := &app{db: db, dialect: "sqlite", dbLabel: "test"}
	if err := application.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO h_rozmare (tarikh_h_rozmare,onvan_hazine,operator_name,weaver_name,mablagh_h_rozmare,tozih_h_rozmare,shomare_sanad) VALUES ('1405/09/21','برق','اپراتور تست','بافنده تست',125000,'هزینه اولیه','SANAD-EXP-1')`); err != nil {
		t.Fatal(err)
	}
	var expenseID int64
	if err := application.queryRow(`SELECT id_h_rozmare FROM h_rozmare WHERE shomare_sanad='SANAD-EXP-1'`).Scan(&expenseID); err != nil {
		t.Fatal(err)
	}

	callDelete := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodDelete, path, nil)
		response := httptest.NewRecorder()
		application.expenseByID(response, request)
		return response
	}
	if got := callDelete("/api/expenses/not-a-number").Code; got != http.StatusBadRequest {
		t.Fatalf("malformed expense id status=%d, want %d", got, http.StatusBadRequest)
	}
	if got := callDelete("/api/expenses/987654").Code; got != http.StatusNotFound {
		t.Fatalf("missing expense id status=%d, want %d", got, http.StatusNotFound)
	}
	if got := callDelete("/api/expenses/"+strconv.FormatInt(expenseID, 10)).Code; got != http.StatusConflict {
		t.Fatalf("existing expense delete status=%d, want %d", got, http.StatusConflict)
	}

	updateRequest := httptest.NewRequest(http.MethodPost, "/api/expenses", strings.NewReader(`{"id":`+strconv.FormatInt(expenseID, 10)+`, "mablagh":1}`))
	updateResponse := httptest.NewRecorder()
	application.expenses(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusConflict {
		t.Fatalf("existing expense edit status=%d, want %d; body=%s", updateResponse.Code, http.StatusConflict, updateResponse.Body.String())
	}

	var count int
	var amount float64
	if err := application.queryRow(`SELECT COUNT(*),COALESCE(MAX(mablagh_h_rozmare),0) FROM h_rozmare WHERE id_h_rozmare=?`, expenseID).Scan(&count, &amount); err != nil {
		t.Fatal(err)
	}
	if count != 1 || amount != 125000 {
		t.Fatalf("blocked edit/delete changed source expense: count=%d amount=%v", count, amount)
	}
}
