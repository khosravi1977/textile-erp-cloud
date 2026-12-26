package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorOutInvoiceDraft mirrors the out-invoice form that JoJo reads for
// pre-save guidance. Evaluation is a read-only computation: it never calls
// outInvoice, createLoadingSession, confirmLoadingTaghe or any other handler
// that writes a document, reservation or loading session.
type supervisorOutInvoiceDraft struct {
	// EditingID is only the form bridge's edit marker (it sends 1 while
	// editing); outInvoice ignores it. OldInvoiceNo is the invoice number the
	// handler replaces, so it is the actual edit target.
	EditingID           int64                      `json:"editing_id"`
	InvoiceNo           string                     `json:"invoice_no"`
	SanadNo             string                     `json:"sanad_no"`
	Customer            string                     `json:"customer"`
	Kala                string                     `json:"kala"`
	Items               []supervisorOutInvoiceItem `json:"items"`
	OldInvoiceNo        string                     `json:"old_invoice_no"`
	LoadingSessionToken string                     `json:"loading_session_token"`
	// Delete selects the read-only pre-delete preflight instead of the
	// create/update guidance. In that mode InvoiceNo is the only target,
	// because the list page sends it as the DELETE URL's final path segment
	// and outInvoiceByPath() deletes f_khor rows by that exact invoice number.
	Delete bool `json:"delete"`
}

// supervisorOutInvoiceItem is one tagged roll of the draft. The form stores
// the response object of /out-invoice/taghe/{code} in its items array (for
// example {"success":true,"id":101,"metr":...,"weight":...,"kala":"..."})
// while the REST handler receives plain code strings. UnmarshalJSON accepts
// both shapes plus the taghe_code/code aliases some drafts use.
type supervisorOutInvoiceItem struct {
	ID        string `json:"-"`
	TagheCode string `json:"-"`
	Code      string `json:"-"`
	Kala      string `json:"-"`
}

func (item *supervisorOutInvoiceItem) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	switch value := raw.(type) {
	case string:
		item.ID = value
	case json.Number:
		item.ID = value.String()
	case map[string]any:
		item.ID = supervisorOutInvoiceScalar(value["id"])
		item.TagheCode = supervisorOutInvoiceScalar(value["taghe_code"])
		item.Code = supervisorOutInvoiceScalar(value["code"])
		item.Kala = supervisorOutInvoiceScalar(value["kala"])
	case nil:
		// A null item contributes no taghe code.
	default:
		return fmt.Errorf("unsupported out-invoice item type %T", raw)
	}
	return nil
}

func supervisorOutInvoiceScalar(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	}
	return ""
}

// supervisorOutInvoiceTagheCode resolves the code exactly like uniqueCodes
// does in the write handler: the taghe_code and code aliases win, then the id
// from the tagheInfo/outInvoiceDetails response (numeric or string).
func (item supervisorOutInvoiceItem) supervisorTagheCode() string {
	for _, candidate := range []string{item.TagheCode, item.Code, item.ID} {
		if code := normalizeStoredMachine(strings.TrimSpace(candidate)); code != "" {
			return code
		}
	}
	return ""
}

// supervisorOutInvoiceTaghes normalises and de-duplicates the draft items the
// same way uniqueCodes does before outInvoice validates them.
func supervisorOutInvoiceTaghes(items []supervisorOutInvoiceItem) []supervisorOutInvoiceItem {
	seen := make(map[string]bool, len(items))
	out := make([]supervisorOutInvoiceItem, 0, len(items))
	for _, item := range items {
		code := item.supervisorTagheCode()
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		item.Code = code
		out = append(out, item)
	}
	return out
}

// evaluateSupervisorOutInvoice explains the checks outInvoice runs before it
// accepts an out-invoice: required fields, a unique invoice number, every
// taghe existing and matching the invoice kala, no taghe already in another
// f_khor invoice or reserved by another loading session, and a valid active
// loading session when one is supplied or required.
//
// Editing is keyed by old_invoice_no, exactly like outInvoice: the handler
// deletes every f_khor row whose shom_f_khor equals old_invoice_no and inserts
// the draft items again. editing_id is only the form's edit marker (the bridge
// sends 1), not a row id, so editing_id>0 without old_invoice_no cannot
// identify the target and is reported as an incomplete draft. An edit draft
// first verifies that the old invoice still has f_khor rows (GUIDE E-002
// NOT_FOUND otherwise). The old invoice's own rows are excluded from the
// "already invoiced" check with the handler's exact old_invoice_no comparison,
// while every other invoice's rows and other loading reservations remain
// conflicts. The duplicate invoice number check is skipped when the number is
// unchanged (sameText), again matching the handler. Loading-session validation
// and reservation ownership are the same for create and edit.
//
// Every query runs inside a read-only transaction and only SELECTs. The
// writable outInvoice handler stays the sole authority for the final save.
//
// When Delete is true the evaluator runs the delete preflight in
// evaluateSupervisorOutInvoiceDelete instead: only InvoiceNo matters and the
// create/update field, taghe and loading-session checks do not apply.
func (a *app) evaluateSupervisorOutInvoice(ctx context.Context, graph *supervisorgraph.Graph, draft supervisorOutInvoiceDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorOutInvoiceDelete(graph, draft)
	}
	oldInvoice := strings.TrimSpace(draft.OldInvoiceNo)
	isEdit := draft.EditingID > 0 || oldInvoice != ""
	operation := "out_invoice.create"
	if isEdit {
		operation = "out_invoice.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "out-invoice", operation)

	invoiceNo := strings.TrimSpace(draft.InvoiceNo)
	customer := strings.TrimSpace(draft.Customer)
	kala := strings.TrimSpace(draft.Kala)
	token := strings.TrimSpace(draft.LoadingSessionToken)
	items := supervisorOutInvoiceTaghes(draft.Items)

	missing := make([]string, 0, 4)
	if invoiceNo == "" {
		missing = append(missing, "شماره فاکتور")
	}
	if customer == "" {
		missing = append(missing, "مشتری")
	}
	if kala == "" {
		missing = append(missing, "نام کالا")
	}
	if len(items) == 0 {
		missing = append(missing, "طاقه‌ها")
	}
	if isEdit && oldInvoice == "" {
		missing = append(missing, "شماره فاکتور قبلی (برای ویرایش)")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی فاکتور خروج این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "تکمیل فرم فاکتور خروج", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	draftEvidence := fmt.Sprintf("fields=complete items=%d invoice_no=%s", len(items), invoiceNo)
	if isEdit {
		draftEvidence = "edit=true " + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اسناد فاکتور خروج انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	// outInvoice identifies the invoice being replaced by old_invoice_no
	// alone: it deletes every f_khor row with that exact shom_f_khor value and
	// reinserts the draft items. Verify the target rows still exist without
	// deleting anything, and count both rows and distinct taghes so an empty
	// or stale edit target is never reported as an allowed update.
	var oldRows, oldTaghes int64
	if isEdit {
		err := txQueryRow(a.dialect, tx,
			`SELECT COUNT(*), COUNT(DISTINCT taghe_cod_f_khor) FROM f_khor WHERE shom_f_khor=?`, oldInvoice).
			Scan(&oldRows, &oldTaghes)
		switch {
		case err != nil:
			addSupervisorUnknown(&evaluation, "خواندن فاکتور در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case oldRows == 0:
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("فاکتور خروج در حال ویرایش با شمارهٔ «%s» پیدا نشد یا قبلاً حذف شده است؛ فهرست فاکتورها را تازه‌سازی کن و فاکتور موجود را دوباره برای ویرایش باز کن. اگر قصد ثبت فاکتور تازه داری، حالت ویرایش را لغو کن.", oldInvoice),
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "تازه‌سازی فهرست فاکتورهای خروج", Field: "old_invoice_no"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		setSupervisorStep(&evaluation, "draft_fields", "done",
			fmt.Sprintf("edit=true old_invoice_no=%s exists=true old_rows=%d old_taghes=%d fields=complete items=%d invoice_no=%s",
				oldInvoice, oldRows, oldTaghes, len(items), invoiceNo))
	}

	// I-001/I-002: the salon row is the authority for the taghe kala. The
	// kala stored on an item object is only the form's snapshot; outInvoice
	// itself receives codes and re-reads salon before comparing.
	missingCodes := make([]string, 0, len(items))
	mismatchedCodes := make([]string, 0, len(items))
	for _, item := range items {
		var tagheKala string
		err := txQueryRow(a.dialect, tx,
			`SELECT COALESCE(kala_salon,'') FROM salon WHERE id_salon=?`, item.Code).Scan(&tagheKala)
		if errors.Is(err, sql.ErrNoRows) {
			missingCodes = append(missingCodes, item.Code)
			continue
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن کالای طاقه‌های فاکتور خروج انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if !sameText(tagheKala, kala) {
			mismatchedCodes = append(mismatchedCodes, item.Code)
		}
	}
	if len(missingCodes) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "I-001", Decision: "GUIDE", ReasonCode: "TAGHE_NOT_FOUND",
			Message:    fmt.Sprintf("کد طاقه در اسناد تولید پیدا نشد: %s. ابتدا ثبت طاقه/آفلاین را بررسی کن.", supervisorMissingList(missingCodes)),
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "بررسی کد طاقه‌ها", Field: "items"},
		})
	}
	if len(mismatchedCodes) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "I-002", Decision: "GUIDE", ReasonCode: "KALA_MISMATCH",
			Message:    fmt.Sprintf("کالای طاقه‌های %s با کالای فاکتور «%s» یکسان نیست؛ فاکتور یا طاقهٔ درست را انتخاب کن.", supervisorMissingList(mismatchedCodes), kala),
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "بازبینی کالای فاکتور و طاقه‌ها", Field: "kala"},
		})
	}
	if len(missingCodes) > 0 || len(mismatchedCodes) > 0 {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "taghe_available", "done",
		fmt.Sprintf("taghes=%d kala_match=true", len(items)))

	// outInvoice rejects an invoice number already used by f_khor rows unless
	// it is the same invoice being edited (sameText). This mirrors both the
	// pre-transaction and in-transaction duplicate checks of the handler.
	if !sameText(invoiceNo, oldInvoice) {
		var existingRows int64
		if err := txQueryRow(a.dialect, tx,
			`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor=?`, invoiceNo).Scan(&existingRows); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن شمارهٔ فاکتورهای ثبت‌شده انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if existingRows > 0 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DUPLICATE_INVOICE_NO",
				Message:    fmt.Sprintf("شمارهٔ فاکتور «%s» قبلاً برای فاکتور دیگری ثبت شده است؛ برای این فاکتور شمارهٔ دیگری انتخاب کن.", invoiceNo),
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "اصلاح شماره فاکتور", Field: "invoice_no"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	// I-003 (part 1): a taghe already present in any other f_khor row. Mirror
	// the handler's query: on an edit it ignores only rows whose
	// shom_f_khor equals old_invoice_no exactly, because those are the rows
	// this save replaces. Any row of another invoice is still a conflict.
	invoiceConflicts := make([]string, 0, len(items))
	for _, item := range items {
		var existingInvoice string
		err := txQueryRow(a.dialect, tx,
			`SELECT COALESCE(shom_f_khor,'') FROM f_khor WHERE taghe_cod_f_khor=? AND (?='' OR shom_f_khor<>?) LIMIT 1`,
			item.Code, oldInvoice, oldInvoice).Scan(&existingInvoice)
		switch {
		case err == nil:
			if strings.TrimSpace(existingInvoice) == "" {
				invoiceConflicts = append(invoiceConflicts, item.Code)
			} else {
				invoiceConflicts = append(invoiceConflicts, fmt.Sprintf("%s (فاکتور %s)", item.Code, strings.TrimSpace(existingInvoice)))
			}
		case errors.Is(err, sql.ErrNoRows):
		default:
			addSupervisorUnknown(&evaluation, "خواندن فاکتورهای ثبت‌شدهٔ طاقه‌ها انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	if len(invoiceConflicts) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "I-003", Decision: "GUIDE", ReasonCode: "TAGHE_ALREADY_INVOICED",
			Message:    "این طاقه‌ها قبلاً در فاکتور خروج ثبت شده‌اند: " + strings.Join(invoiceConflicts, "، ") + ". برای ردیابی درست، فاکتور موجود را بررسی کن.",
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "بررسی فاکتورهای ثبت‌شدهٔ طاقه‌ها", Field: "items"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// I-004: validate the optional loading token with the same rules as
	// outInvoice: it must exist, be active (not expired/closed) and belong to
	// this exact invoice/customer/kala.
	var loading *loadingSession
	if token != "" {
		var session loadingSession
		err := txQueryRow(a.dialect, tx,
			`SELECT id,token_hash,invoice_no,COALESCE(sanad_no,''),customer,kala,status,created_by,COALESCE(created_by_username,''),created_at,expires_at FROM loading_sessions WHERE token_hash=?`,
			loadingTokenHash(token)).Scan(
			&session.ID, &session.TokenHash, &session.InvoiceNo, &session.SanadNo, &session.Customer, &session.Kala,
			&session.Status, &session.CreatedBy, &session.CreatedByUsername, &session.CreatedAt, &session.ExpiresAt)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "I-004", Decision: "GUIDE", ReasonCode: "INVALID_LOADING_TOKEN",
				Message:    "این جلسهٔ بارگیری معتبر نیست؛ جلسهٔ جدید بساز یا جلسهٔ فعال را دوباره باز کن.",
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "ساخت یا باز کردن جلسهٔ بارگیری", Field: "loading_session_token"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case err != nil:
			addSupervisorUnknown(&evaluation, "خواندن جلسهٔ بارگیری این توکن انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case !a.loadingSessionIsActive(session):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "I-004", Decision: "GUIDE", ReasonCode: "LOADING_SESSION_INACTIVE",
				Message:    "جلسهٔ بارگیری منقضی، لغو یا تکمیل شده است؛ برای ادامه یک جلسهٔ بارگیری فعال بساز یا باز کن.",
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "ساخت یا باز کردن جلسهٔ بارگیری", Field: "loading_session_token"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case session.InvoiceNo != invoiceNo || !sameText(session.Customer, customer) || !sameText(session.Kala, kala):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "I-004", Decision: "GUIDE", ReasonCode: "LOADING_SESSION_MISMATCH",
				Message:    "شمارهٔ فاکتور، مشتری یا کالای این جلسهٔ بارگیری با فرم جاری یکسان نیست؛ جلسهٔ بارگیری را دوباره باز کن یا فیلدهای فاکتور را اصلاح کن.",
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "بازبینی جلسهٔ بارگیری و فیلدهای فاکتور", Field: "loading_session_token"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			sessionCopy := session
			loading = &sessionCopy
		}
	}

	// I-003 (part 2): a reservation of another loading session blocks the
	// taghe. A reservation owned by the validated loading session is the
	// normal desktop/mobile flow outInvoice finalises, so it is not a conflict.
	reservedCodes := make([]string, 0, len(items))
	for _, item := range items {
		var reservationSession string
		err := txQueryRow(a.dialect, tx,
			`SELECT session_id FROM loading_reservations WHERE taghe_code=?`, item.Code).Scan(&reservationSession)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن رزروهای بارگیری طاقه‌ها انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if loading != nil && reservationSession == loading.ID {
			continue
		}
		reservedCodes = append(reservedCodes, item.Code)
	}
	if len(reservedCodes) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "I-003", Decision: "GUIDE", ReasonCode: "TAGHE_RESERVED_IN_LOADING",
			Message:    "این طاقه‌ها در یک جلسهٔ بارگیری دیگر رزرو شده‌اند: " + supervisorMissingList(reservedCodes) + ". تا زمانی که آن جلسه فعال است، فاکتور جدید نمی‌تواند همین طاقه‌ها را بردارد؛ جلسه را لغو کن یا از توکن همان جلسه استفاده کن.",
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "بازبینی جلسهٔ بارگیری و رزرو طاقه‌ها", Field: "loading_session_token"},
		})
		if loading == nil {
			// No token was supplied, but the reservation makes a valid
			// loading-session token required for this draft to succeed.
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "I-004", Decision: "GUIDE", ReasonCode: "LOADING_SESSION_REQUIRED",
				Message:    "این طاقه‌ها در یک جلسهٔ بارگیری رزرو شده‌اند؛ تکمیل این فاکتور به توکن همان جلسهٔ بارگیری فعال نیاز دارد. جلسهٔ بارگیری را بساز یا باز کن.",
				NextAction: &supervisorNext{Tab: "out-invoice", Label: "ساخت یا باز کردن جلسهٔ بارگیری", Field: "loading_session_token"},
			})
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	freeEvidence := fmt.Sprintf("taghes=%d invoices=0 reservations_other=0", len(items))
	if isEdit {
		freeEvidence = fmt.Sprintf("edit=true old_invoice_no=%s old_rows_excluded=%d %s", oldInvoice, oldRows, freeEvidence)
	}
	setSupervisorStep(&evaluation, "taghe_free", "done", freeEvidence)

	if loading != nil {
		setSupervisorStep(&evaluation, "loading_session", "done",
			"loading_session=active session_id="+loading.ID)
	} else {
		setSupervisorStep(&evaluation, "loading_session", "done", "loading_session=not_required")
	}
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorOutInvoiceDelete is the read-only pre-delete preflight
// for one out-invoice. outInvoiceByPath() is the only handler for the list
// page's delete request; its DELETE branch is:
//
//	writeSave(w, execErr(a.exec(`DELETE FROM f_khor WHERE shom_f_khor=?`, pathLast(r.URL.Path))))
//
// The list page calls DELETE /api/out-invoice/<invoice_no>, so the target is
// the invoice number itself (InvoiceNo), not editing_id or old_invoice_no:
// the handler reads no body, ignores the edit marker and deletes every f_khor
// row whose shom_f_khor equals the invoice number exactly.
//
// That DELETE branch has no field, status, dependency or stock guard: it does
// not read or write salon, loading_sessions or loading_reservations, and it
// does not touch stock. Deleting an invoice therefore frees its taghes from
// this invoice only; other invoices, loading sessions, reservations and salon
// rows stay exactly as they were. The handler also answers success when zero
// rows match, so the coach deliberately reports a missing invoice as GUIDE
// E-002 (NOT_FOUND) rather than presenting a stale list row as a safe delete.
//
// Every read runs inside one read-only transaction and only issues SELECTs.
// This never calls outInvoice()/outInvoiceByPath() or any INSERT, UPDATE or
// DELETE: the final delete remains the user's confirmed action and the
// writable handler's own decision.
func (a *app) evaluateSupervisorOutInvoiceDelete(graph *supervisorgraph.Graph, draft supervisorOutInvoiceDraft) supervisorEvaluation {
	invoiceNo := strings.TrimSpace(draft.InvoiceNo)
	evaluation, _ := newSupervisorCoachEvaluation(graph, "out-invoice", "out_invoice.delete")
	if invoiceNo == "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شمارهٔ فاکتور خروج برای حذف مشخص نیست؛ فاکتور موجود را از فهرست فاکتورهای خروج انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "انتخاب فاکتور خروج برای حذف", Field: "invoice_no"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن فاکتور خروج در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	// The handler has no existence check of its own; count the f_khor rows
	// its DELETE would remove and the distinct taghes in them. Zero rows is a
	// stale target, never an allowed delete.
	var rows, taghes int64
	err = txQueryRow(a.dialect, tx,
		`SELECT COUNT(*), COUNT(DISTINCT taghe_cod_f_khor) FROM f_khor WHERE shom_f_khor=?`, invoiceNo).
		Scan(&rows, &taghes)
	switch {
	case err != nil:
		addSupervisorUnknown(&evaluation, "خواندن ردیف‌های فاکتور خروج در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	case rows == 0:
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("فاکتور خروج در حال حذف با شمارهٔ «%s» پیدا نشد یا قبلاً حذف شده است؛ فهرست فاکتورهای خروج را تازه‌سازی کن و فاکتور موجود را دوباره برای حذف انتخاب کن.", invoiceNo),
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "تازه‌سازی فهرست فاکتورهای خروج", Field: "invoice_no"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true invoice_no=%s exists=true handler=outInvoiceByPath rows=%d taghes=%d",
			invoiceNo, rows, taghes))
	setSupervisorStep(&evaluation, "taghe_available", "done",
		fmt.Sprintf("delete=true invoice_no=%s f_khor_rows=%d distinct_taghes=%d field_guard=not_applicable_for_delete taghe_guard=not_applicable_for_delete handler_has_no_kala_guard=true",
			invoiceNo, rows, taghes))
	setSupervisorStep(&evaluation, "taghe_free", "done",
		fmt.Sprintf("delete=true invoice_no=%s f_khor_rows_deleted=%d taghes_released=%d handler_dependency_guard=none other_invoice_rows=not_checked_by_handler",
			invoiceNo, rows, taghes))
	setSupervisorStep(&evaluation, "loading_session", "done",
		"delete=true loading_session_guard=none loading_session_cleanup=none loading_reservation_cleanup=none stock_guard=none")
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true invoice_no=%s final_delete=user_confirmed handler_final_check=outInvoiceByPath awaits_handler=true; coach_deleted=false", invoiceNo))
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف فاکتور خروج «%s»: %d ردیف f_khor با %d طاقهٔ متمایز برای همین شمارهٔ فاکتور وجود دارد. handler حذف فاکتور خروج (outInvoiceByPath) فقط «DELETE FROM f_khor WHERE shom_f_khor=?» را اجرا می‌کند و هیچ گاردی برای فیلدها، طاقه‌ها، فاکتور دیگر، جلسهٔ بارگیری، رزرو بارگیری یا موجودی ندارد. این حذف ردیف‌های همین فاکتور را برمی‌دارد؛ طاقه‌های آزادشده که در فاکتور دیگری نیستند دوباره در فهرست موجودی قابل خروج فاکتور خروج دیده می‌شوند. جلسه‌های بارگیری، رزروهای بارگیری و رکوردهای salon دست‌نخورده می‌مانند؛ اگر جلسهٔ بارگیری مرتبط هنوز باز است، آن را جداگانه بررسی کن. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.", invoiceNo, rows, taghes)
	return evaluation
}
